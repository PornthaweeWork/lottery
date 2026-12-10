# Lottery Search System – Design Proposal

> Design exercise only, no implementation. It covers the architecture, data
> structures, algorithms, storage choice, performance analysis and the
> concurrency strategy that keeps two users from getting the same ticket.

---

## 1. Problem summary

| Item | Value |
|------|-------|
| Dataset | **10,000,000** tickets per draw |
| Ticket number | 6 digits, `000000` – `999999` → only **1,000,000 distinct numbers** |
| Copies per number | ≈ 10 on average (the same number is printed in several sets) |
| Query | 6-character pattern of digits and `*`, e.g. `****23`, `1****5`, `123***` |
| Constraint | The same pattern must **never return the same ticket to two users at the same time** |
| Goal | Low latency at 10M+ records and high concurrency (sales peaks before a draw) |

Two facts shape the whole design:

1. **The number space is tiny (10⁶) compared with the ticket count (10⁷).** We
   index *numbers*, not tickets. Anything indexed by number fits in memory
   (1M bits = 125 KB).
2. **The constraint is about allocation, not search.** A result shown to a user
   must be *held* for that user. So the search is really "search **and
   reserve**", and the reserve step has to be atomic.

---

## 2. Architecture overview

```mermaid
flowchart LR
    U[Users / Apps] --> GW[API Gateway<br/>auth, rate limit]
    GW --> S[Ticket Search Service<br/>stateless Go, N replicas]
    S -- "1. candidate numbers<br/>(in-memory bitmap index)" --> S
    S -- "2. atomic reserve (Lua)" --> R[(Redis<br/>allocation engine)]
    R -- "3. reservation events<br/>(Redis Stream)" --> W[Persistence Worker]
    W --> P[(PostgreSQL<br/>source of truth)]
    X[Hold Expiry Reaper] --> R
    PAY[Checkout / Payment Service] --> R
    PAY --> P
    P -. "rebuild on cold start" .-> R
```

| Component | Responsibility |
|-----------|----------------|
| **PostgreSQL** | Durable source of truth for tickets, holds and sales. ACID transitions `available → reserved → sold`. |
| **Redis** | In-memory allocation engine. Holds the available ticket IDs per number and does the reservations atomically. Can be rebuilt from PostgreSQL. |
| **Ticket Search Service** | Stateless. Parses the pattern, finds candidate numbers in a local bitmap index, and asks Redis to reserve tickets from them. |
| **Persistence Worker** | Reads reservation events from a Redis Stream and writes them to PostgreSQL (idempotent). |
| **Hold Expiry Reaper** | Returns expired holds to the pool. |
| **Checkout Service** | Confirms a hold, takes payment, marks the ticket sold. |

Main idea: **search is optimistic, allocation is atomic.** Search may use
slightly stale data. The reserve step is the one authority that hands out a
ticket, and it hands each ticket out at most once.

---

## 3. Data model

### 3.1 PostgreSQL (source of truth)

```sql
CREATE TYPE ticket_status AS ENUM ('available', 'reserved', 'sold');

CREATE TABLE tickets (
    id              BIGINT       PRIMARY KEY,           -- integer IDs keep Redis sets compact
    draw_id         INT          NOT NULL,
    number          INT          NOT NULL CHECK (number BETWEEN 0 AND 999999),
    set_no          SMALLINT     NOT NULL,
    status          ticket_status NOT NULL DEFAULT 'available',
    reserved_by     BIGINT,
    reserved_until  TIMESTAMPTZ,
    sold_to         BIGINT,
    version         INT          NOT NULL DEFAULT 0,    -- optimistic concurrency
    updated_at      TIMESTAMPTZ  NOT NULL DEFAULT now(),
    UNIQUE (draw_id, number, set_no)
) PARTITION BY LIST (draw_id);

-- Per-digit columns so any wildcard pattern can use an index (see 5.3).
ALTER TABLE tickets
  ADD COLUMN d1 SMALLINT GENERATED ALWAYS AS (number / 100000 % 10) STORED,
  ADD COLUMN d2 SMALLINT GENERATED ALWAYS AS (number / 10000  % 10) STORED,
  ADD COLUMN d3 SMALLINT GENERATED ALWAYS AS (number / 1000   % 10) STORED,
  ADD COLUMN d4 SMALLINT GENERATED ALWAYS AS (number / 100    % 10) STORED,
  ADD COLUMN d5 SMALLINT GENERATED ALWAYS AS (number / 10     % 10) STORED,
  ADD COLUMN d6 SMALLINT GENERATED ALWAYS AS (number          % 10) STORED;

-- Partial indexes only cover sellable rows, so they shrink as tickets sell.
CREATE INDEX tickets_available_number ON tickets (draw_id, number) WHERE status = 'available';
CREATE INDEX tickets_available_d1 ON tickets (draw_id, d1) WHERE status = 'available';
-- ... same for d2 … d6
CREATE INDEX tickets_reserved_until ON tickets (reserved_until) WHERE status = 'reserved';
```

The number is stored as `INT`, not text: 4 bytes, range queries are cheap
(`123***` → `number BETWEEN 123000 AND 123999`), and digits come from plain
arithmetic.

### 3.2 Redis (allocation engine)

The hash tag `{d:<draw>}` keeps all keys of one draw in the same cluster slot,
so a Lua script can touch them atomically.

| Key | Type | Content |
|-----|------|---------|
| `lt:{d:42}:n:<number>` | SET of ticket IDs | Available tickets for that number (≈ 10 integers, stored as a compact *intset*) |
| `lt:{d:42}:stock` | BITMAP (1M bits = 125 KB) | Bit *n* = 1 when number *n* still has an available ticket |
| `lt:{d:42}:hold:<ticketId>` | STRING (with TTL) | `userId` holding the ticket |
| `lt:{d:42}:holds` | ZSET | ticketId → hold expiry time (used by the reaper) |
| `lt:{d:42}:user:<userId>` | SET | Tickets held by a user (enforces a per-user hold limit) |
| `lt:{d:42}:events` | STREAM | Outbox: `reserved`, `released`, `sold` events for PostgreSQL |

### 3.3 Search Service in-memory index (per draw)

| Structure | Size | Purpose |
|-----------|------|---------|
| `stock` bitmap copy | 125 KB | Which numbers still have tickets (refreshed from Redis every ~200 ms) |
| 60 position bitmaps `pos[p][d]` | 60 × 125 KB = 7.5 MB | Bit *n* = 1 when digit *p* of *n* equals *d*. These never change: they depend only on arithmetic, not on data. |

---

## 4. Search algorithm (wildcard matching)

### 4.1 Pattern compilation

A pattern becomes a list of `(position, digit)` constraints:

```
"1****5" → [(1, 1), (6, 5)]       wildcards k = 4 → 10^4 = 10,000 matching numbers
"****23" → [(5, 2), (6, 3)]       k = 4 → 10,000 numbers
"123***" → [(1,1),(2,2),(3,3)]    k = 3 → 1,000 numbers, contiguous range 123000–123999
"******" → []                     k = 6 → every number
"123456" → exact                  k = 0 → 1 number
```

Validation: exactly 6 characters, each `0-9` or `*`. Optional business rule:
require at least one fixed digit so a full-wildcard search cannot drain the
pool quickly.

### 4.2 Candidate generation with bitmaps

```
match = stock AND pos[p1][d1] AND pos[p2][d2] AND ...
```

* Each bitmap is 15,625 × 64-bit words, so the AND is a tight, cache-friendly
  loop: about 15K–100K word operations, **well under 100 µs** on one core.
* Special cases skip the AND entirely:
  * **Prefix pattern** (`123***`): the matches form one contiguous range, so
    scan only those bits of `stock`.
  * **Exact number** (`123456`): a single bit lookup.
* Start iterating the set bits at a **random word offset** and wrap around.
  Concurrent users searching the same pattern start at different numbers,
  which spreads them across the inventory and cuts contention on the same
  Redis sets. It also gives a fair, varied result list.
* Stop after collecting `M` candidate numbers, where `M ≈ ⌈need / avg_stock⌉ × 3`.
  Only the page the user needs is built. With 100,000 matching tickets, a
  page of 10 only needs a handful of numbers.

A simpler alternative without position bitmaps: enumerate the `10^k`
matching numbers arithmetically (an odometer over the wildcard positions) from
a random start and test each one against `stock`. That is O(10^k) in the worst
case but stops early when stock is dense. Bitmaps win when stock is sparse
(near sell-out), because empty numbers are skipped 64 at a time.

### 4.3 Total-count queries (optional)

`popcount(match)` gives the number of matching *numbers* immediately. For a
ticket-level count, keep a `uint8[1_000_000]` stock-count array (1 MB) next to
the bitmap and sum it over the set bits.

---

## 5. Allocation – no duplicate results under concurrency

### 5.1 Reservation (hold) model

A ticket that appears in a user's result is **held** for that user for a short
TTL (e.g. 5–10 minutes). While it is held, no other search can return it.

```mermaid
stateDiagram-v2
    [*] --> available
    available --> reserved: search & reserve (atomic)
    reserved --> sold: checkout confirmed by holder
    reserved --> available: hold expired / user released
    sold --> [*]
```

### 5.2 Atomic reserve in Redis (Lua script)

Redis runs Lua scripts one at a time, so the whole script is atomic. `SPOP`
removes a ticket ID from the available set, which means the ID can be returned
by **exactly one** script execution. Two users can never receive the same
ticket, even when they search the same pattern at the same moment.

```lua
-- KEYS: none (all keys built from the draw hash tag, same slot)
-- ARGV: draw, userId, holdSeconds, need, maxHoldsPerUser, now, candidate1, candidate2, ...
local prefix  = 'lt:{d:' .. ARGV[1] .. '}:'
local user    = ARGV[2]
local ttl     = tonumber(ARGV[3])
local need    = tonumber(ARGV[4])
local maxHold = tonumber(ARGV[5])
local now     = tonumber(ARGV[6])

-- Anti-hoarding: a user may hold at most maxHold tickets.
local held = redis.call('SCARD', prefix .. 'user:' .. user)
need = math.min(need, maxHold - held)
if need <= 0 then return {} end

local reserved = {}
for i = 7, #ARGV do
  if #reserved >= need then break end
  local number = ARGV[i]
  local setKey = prefix .. 'n:' .. number
  local ids = redis.call('SPOP', setKey, need - #reserved)   -- atomic removal
  for _, id in ipairs(ids) do
    redis.call('SET',  prefix .. 'hold:' .. id, user, 'EX', ttl)
    redis.call('ZADD', prefix .. 'holds', now + ttl, id)
    redis.call('SADD', prefix .. 'user:' .. user, id)
    redis.call('XADD', prefix .. 'events', '*', 'type', 'reserved',
               'ticket', id, 'number', number, 'user', user, 'until', now + ttl)
    table.insert(reserved, id)
  end
  if redis.call('SCARD', setKey) == 0 then
    redis.call('SETBIT', prefix .. 'stock', tonumber(number), 0)
  end
end
return reserved
```

Properties:

* **No duplicates**: `SPOP` plus single-threaded script execution.
* **Bounded work**: the script only touches the candidates it was given
  (O(M)). It never scans the whole key space, so it cannot block Redis.
* **Stale search data is safe**: if the service's bitmap copy is out of date,
  the worst case is that `SPOP` returns nothing for some candidate. The
  service then asks again with the next candidates (up to 3 rounds). A stale
  index can cost a retry, but it can never cause a duplicate.
* **Atomic outbox**: the `XADD` event is written in the same atomic step as
  the reservation, so a reservation and its event cannot get out of sync.

### 5.3 Fallback: PostgreSQL only

Without Redis (small deployments, or a degraded mode), the same guarantee
comes from row locks with `SKIP LOCKED`:

```sql
WITH picked AS (
    SELECT id
    FROM   tickets
    WHERE  draw_id = $1
      AND  status  = 'available'
      AND  d1 = 1 AND d6 = 5              -- built from the pattern "1****5"
      AND  number >= $random_start        -- random start spreads users; wrap to 0 if too few rows
    ORDER  BY number
    LIMIT  $need
    FOR UPDATE SKIP LOCKED                -- rows locked by others are skipped, not waited on
)
UPDATE tickets t
SET    status = 'reserved', reserved_by = $user,
       reserved_until = now() + interval '10 minutes', version = version + 1
FROM   picked
WHERE  t.id = picked.id
RETURNING t.id, t.number, t.set_no;
```

* `FOR UPDATE SKIP LOCKED` lets concurrent transactions skip each other's rows
  instead of waiting or double-selecting. This is the standard queue-claim
  pattern.
* PostgreSQL combines the per-digit partial indexes with a **BitmapAnd**, and
  prefix patterns use the `(draw_id, number)` range index.
* This handles hundreds to low thousands of reservations per second. Redis is
  added on top for peak traffic.

### 5.4 Persisting to PostgreSQL

The Persistence Worker reads `lt:{d:N}:events` with a consumer group and
applies each event inside a transaction with guarded transitions:

```sql
UPDATE tickets SET status='reserved', reserved_by=$user, reserved_until=$until, version=version+1
WHERE id=$id AND status='available';
```

* Idempotent: replaying an event changes nothing when the row is already in
  the target state. Messages are acknowledged (`XACK`) only after commit.
* If a guarded update hits 0 rows (Redis and PostgreSQL disagree), the worker
  emits a compensation event that releases the ticket in Redis and raises an
  alert. A nightly reconciliation job compares the two stores.

### 5.5 Release, expiry and purchase

| Flow | Mechanism |
|------|-----------|
| **Expiry** | A reaper (a Lua script run every second, leader-elected) takes the expired IDs from the `holds` ZSET with `ZRANGEBYSCORE … LIMIT 500`, `SADD`s them back into their number set, sets the `stock` bit to 1 and emits `released`. The `hold:` key TTL is a second safety net. |
| **Manual release** | Same as expiry, but triggered by the user. |
| **Purchase** | A Lua `confirm` script checks that `hold:<id>` == userId, removes the hold (the ticket stays out of the pool) and emits `sold`. Checkout then runs a PostgreSQL transaction `UPDATE … SET status='sold' WHERE id=$id AND status='reserved' AND reserved_by=$user`. Idempotency keys make payment retries safe. |
| **Payment fails** | The hold is released, or simply allowed to expire. |

### 5.6 Abuse protection

Holds lock inventory, so they need limits:

* A per-user hold cap (enforced inside the Lua script) and a per-user rate
  limit at the gateway.
* A short hold TTL, with an optional short extension during checkout.
* An optional rule that a pattern must have at least N fixed digits.

---

## 6. Recommended storage technology

| Option | Search on wildcards | Atomic, duplicate-free allocation | Ops complexity | Verdict |
|--------|--------------------|-----------------------------------|----------------|---------|
| **PostgreSQL** | Good (digit columns + BitmapAnd, range for prefixes) | **Excellent** (ACID, `SKIP LOCKED`) | Low, well known | ✅ Source of truth |
| **Redis** | Excellent (sets + bitmaps, all in memory) | **Excellent** (single-threaded Lua, `SPOP`) | Low–medium | ✅ Hot path for peak load |
| MongoDB | OK (per-digit fields + compound indexes) | Per-document atomic only, so batch claim needs loops or transactions | Medium | Workable, weaker for batch claims |
| Elasticsearch / OpenSearch | Good (wildcard / regexp queries) | ❌ No locking; near-real-time refresh would show the same ticket to several users | High | ❌ Not suitable for allocation |
| Plain `LIKE '%23'` on a B-tree | ❌ Leading wildcard forces a full scan | – | – | ❌ |

**Recommendation: PostgreSQL + Redis.**

* PostgreSQL keeps money-related state (who owns what) durable and consistent,
  with simple SQL for reporting and audit.
* Redis serves the high-QPS search-and-reserve path in memory with a simple,
  provable atomicity guarantee.
* Redis holds no data that cannot be rebuilt: on a cold start, load
  `SELECT id, number FROM tickets WHERE draw_id=$1 AND status='available'`
  with pipelined `SADD`/`SETBIT`. 10M rows load in well under a minute.
  Enable AOF (`appendfsync everysec`) and a replica with Sentinel / Redis
  Cluster failover to shorten recovery.
* Phase 1 can ship with PostgreSQL only (section 5.3). Redis is added when load
  tests show the need, and the API does not change.

---

## 7. Performance analysis

### 7.1 Memory

| Item | Estimate |
|------|----------|
| Redis number sets: 1M keys × (~70 B key/overhead + intset 10 × 4 B) | **≈ 110–150 MB per draw** |
| Redis `stock` bitmap | 125 KB |
| Redis holds (100k concurrent holds × ~150 B across key + ZSET + user set) | ≈ 15 MB |
| Search Service index (stock copy + 60 position bitmaps) | ≈ 7.7 MB per draw per replica |
| PostgreSQL `tickets` (10M rows × ~80 B + indexes) | ≈ 1.5–2 GB per draw, partitioned by draw |

Everything hot fits comfortably in RAM.

### 7.2 Latency (per search request returning 10 tickets)

| Step | Cost |
|------|------|
| Pattern compile | < 1 µs |
| Bitmap AND + set-bit iteration (local memory) | 10–100 µs |
| Redis Lua reserve (M ≈ 3–10 candidate numbers) | 20–100 µs inside Redis, plus ~0.3–1 ms network RTT |
| **Total server-side** | **≈ 1–2 ms p50, < 10 ms p99** |

Worst case is near sell-out, when most candidates are empty. The bitmap AND
skips empty numbers 64 at a time, and stale entries only add a bounded retry
(at most 3 rounds).

### 7.3 Throughput

* One Redis shard runs scripts serially. At ~50–100 µs per script that is
  **≈ 10k–20k reservations/second per shard**, far above typical lottery
  purchase rates.
* Scaling further: shard numbers by `number mod S` (each draw spread over S
  hash tags or shards). Each ticket lives on exactly one shard, so per-shard
  atomicity is still global atomicity. A request visits shards in random order
  until it has enough tickets.
* Search Service replicas are stateless and scale horizontally.
* PostgreSQL only takes the asynchronous, batched writes from the worker
  (thousands of row updates per second on one primary). Reads for history and
  reporting go to replicas.

### 7.4 Complexity summary

| Operation | Complexity |
|-----------|-----------|
| Candidate search | O(W × (k_fixed + 1)) word operations, W = 15,625 words; effectively constant |
| Reserve | O(M + need), M = candidates passed |
| Release / expire | O(1) per ticket |
| Rebuild Redis from PostgreSQL | O(available tickets), streamed |

### 7.5 Trade-offs

| Decision | Benefit | Cost |
|----------|---------|------|
| Reserve-on-search (holds) | Meets the "no duplicate results" constraint exactly | Held tickets are temporarily invisible to others, so holds need a TTL and per-user caps |
| Redis as allocation engine | Sub-millisecond, simple atomicity | A second datastore; async sync to PostgreSQL needs an outbox and reconciliation |
| Index by number, not by ticket | 1M-bit structures, tiny and fast | Needs the "≈10 tickets per number" layout (still holds with 100+ copies; only the set sizes grow) |
| Stale local bitmap | No network round trip for search | Occasional retry (never a duplicate) |
| Random start offset | Fairness, lower contention on hot patterns | Results are not in sorted order (they can be sorted for display after reserving) |

---

## 8. End-to-end request flow

```mermaid
sequenceDiagram
    autonumber
    participant A as User A
    participant B as User B
    participant S as Search Service
    participant R as Redis
    participant W as Persistence Worker
    participant P as PostgreSQL

    A->>S: search "****23" (need 5)
    B->>S: search "****23" (need 5)
    S->>S: AND bitmaps, random start → candidates
    S->>R: EVALSHA reserve(A, candidates)
    R-->>S: [t1..t5] (SPOP, held for A)
    S-->>A: tickets t1..t5 (held 10 min)
    S->>R: EVALSHA reserve(B, candidates')
    R-->>S: [t6..t10] (t1..t5 no longer in sets)
    S-->>B: tickets t6..t10
    R-->>W: stream events (reserved ×10)
    W->>P: UPDATE … WHERE status='available'
    A->>S: checkout t1
    S->>R: confirm(t1, A)
    S->>P: UPDATE status='sold' WHERE reserved_by=A
```

---

## 9. Operational concerns

* **Observability**: metrics for reservations/sec, empty-candidate ratio
  (index staleness), hold expiries, stream lag between Redis and PostgreSQL,
  and reconciliation mismatches.
* **Draw lifecycle**: load the draw into Redis when sales open. At cut-off,
  stop reserving, let holds expire or convert, then drop the draw's keys.
  PostgreSQL partitions per draw make archiving cheap.
* **Testing**: property-based tests asserting that no ticket ID is ever
  returned twice across thousands of concurrent simulated users. Chaos tests
  that kill Redis, rebuild it and reconcile.

---

## 10. Summary

* Index the **1M-number space** with bitmaps, not the 10M tickets. Any wildcard
  pattern becomes a bitwise AND that finishes in microseconds.
* Treat search as **search-and-reserve**. A single atomic step (`SPOP` inside a
  Redis Lua script, or `FOR UPDATE SKIP LOCKED` in PostgreSQL) hands each
  ticket to exactly one user, so the same pattern never returns the same
  ticket to two users at once.
* **PostgreSQL** is the durable source of truth and **Redis** is the fast
  allocation engine, connected by an atomic outbox stream with holds that
  expire automatically.
