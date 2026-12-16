# Tutorial: สร้าง User Management API ด้วย Go ทีละขั้น

เอกสารนี้เป็นแผนที่สำหรับเรียนสร้างโปรเจคนี้เองตั้งแต่ศูนย์ แต่ละบทตรงกับ commit หนึ่งใน repo
คุณจึงเปิดดู "เฉลย" ของบทนั้นได้เสมอ

## วิธีใช้เอกสารนี้

1. สร้างโฟลเดอร์ใหม่แยกจาก repo นี้ แล้วเขียนโค้ดเองทั้งหมด
2. ทำทีละบทตามลำดับ อ่าน **แนวคิด** ก่อน แล้วค่อยทำ **ลงมือ**
3. บทหนึ่งถือว่าผ่านเมื่อทำ **Checkpoint** ได้ครบ
4. ตอบ **คำถามทบทวน** ในใจหรือจดไว้ ก่อนเปิดดูคำตอบ
5. ติดตรงไหน ให้เปิดเฉลยของบทนั้นใน repo นี้:

```bash
git show <hash>
```

ดูเฉพาะไฟล์ที่บทนั้นเพิ่ม:

```bash
git show <hash> --stat
```

ดูไฟล์เดียวตามที่เป็นอยู่ ณ commit นั้น:

```bash
git show <hash>:internal/domain/user.go
```

> เคล็ดลับ: พยายามเขียนเองให้ได้ก่อนอย่างน้อย 20–30 นาที แล้วค่อยเปิดเฉลย
> เทียบความต่างแล้วถามตัวเองว่า "ทำไมเฉลยเลือกทำแบบนี้"

### ภาพรวมหลักสูตร

| บท | เรื่อง | เฉลย |
|---|---|---|
| -1 | Go เบื้องต้นที่ต้องรู้ก่อน | – |
| 0 | ปูพื้นโปรเจค | `536fd24` |
| 1 | Domain: entity, validation, error | `3118b93` |
| 2 | Port: interface | `da35341` |
| 3 | Security: bcrypt + JWT | `88a7a8e` |
| 4 | MongoDB repository | `ee3261d` |
| 5 | Application: use case + mock | `6d2041c` |
| 6 | HTTP: handler, router, middleware | `8d36c79` |
| 7 | Background worker | `0da9714` |
| 8 | ประกอบร่าง: config, main, graceful shutdown | `bad3fa2`, `f3227db` |
| 9 | gRPC (โบนัส) | `9eb0ea8` |
| 10 | Docker (โบนัส) | `c5b4475` |
| 11 | เอกสาร | `d9592ce` |
| 12 | System design: Lottery Search | `3218dc9` |

---

## บท -1: Go เบื้องต้นที่ต้องรู้ก่อน

ข้ามบทนี้ได้ถ้าคุณตอบได้ทุกข้อในหัวข้อ "เช็คตัวเอง"

### หัวข้อที่ต้องรู้

| หัวข้อ | ใช้ในบทไหน | แหล่งเรียน |
|---|---|---|
| package, import, exported (ตัวพิมพ์ใหญ่) vs unexported | ทุกบท | [A Tour of Go](https://go.dev/tour/) |
| struct, method, pointer receiver | 1 เป็นต้นไป | Tour: Methods |
| interface และการ implement แบบไม่ต้องประกาศ | 2, 5 | Tour: Interfaces |
| error เป็นค่า, `errors.Is`, `errors.As`, `%w` | 1 เป็นต้นไป | [Working with Errors](https://go.dev/blog/go1.13-errors) |
| `testing` package และ table-driven test | ทุกบท | [Go wiki: TableDrivenTests](https://go.dev/wiki/TableDrivenTests) |
| goroutine, channel, `select` | 7, 8 | Tour: Concurrency |
| `context.Context` | 4 เป็นต้นไป | [Go blog: Context](https://go.dev/blog/context) |

### เช็คตัวเอง

1. `func (u User) Name()` กับ `func (u *User) SetName()` ต่างกันอย่างไร?
2. type หนึ่งจะ "implement" interface ได้อย่างไร ต้องเขียนคำว่า implements ไหม?
3. ทำไมใน Go ถึงคืน `error` เป็นค่าสุดท้าย แทนที่จะใช้ exception?
4. `errors.Is(err, ErrNotFound)` ทำงานได้แม้ `err` ถูกห่อด้วย `fmt.Errorf("...: %w", ErrNotFound)` เพราะอะไร?
5. ถ้าเปิด goroutine แล้วไม่มีทางสั่งให้หยุด จะเกิดอะไรขึ้น?

<details><summary>คำตอบ</summary>

1. ตัวแรกได้สำเนาของ `User` แก้อะไรก็ไม่กระทบตัวจริง ตัวที่สองได้ pointer จึงแก้ค่าตัวจริงได้
2. แค่มี method ครบตามที่ interface กำหนด ไม่ต้องประกาศอะไร (implicit implementation)
3. ทำให้เห็นชัดว่าจุดไหนพังได้ และบังคับให้ผู้เรียกตัดสินใจจัดการ error ทันที
4. `%w` ห่อ error เดิมไว้ข้างใน และ `errors.Is` จะไล่แกะดูทีละชั้น
5. goroutine leak: กินหน่วยความจำไปเรื่อยๆ และโปรแกรมปิดไม่สะอาด (บทที่ 7 แก้ด้วย `context`)

</details>

---

## บท 0: ปูพื้นโปรเจค

**เป้าหมาย:** มีโปรเจคเปล่าที่พร้อมเขียนโค้ด และเข้าใจว่าจะวางโครงสร้างอย่างไร

### แนวคิด: Hexagonal Architecture (Ports & Adapters)

ความคิดหลัก: **business logic ต้องไม่รู้จัก framework หรือ database**

```
         adapter/http  ─┐
         adapter/grpc  ─┤ เรียกใช้
                        ▼
                  application  (use case)
                        │ ใช้ผ่าน interface
                        ▼
                      port     (interface)
                        ▲ implement โดย
       adapter/mongodb ─┤
      adapter/security ─┘

       domain  ← ทุกชั้น import ได้ แต่ domain ไม่ import ใครเลย
```

ประโยชน์:
- test business logic ได้โดยไม่ต้องมี DB
- เปลี่ยน MongoDB เป็น PostgreSQL ได้โดยแก้แค่ adapter
- เพิ่มช่องทางใหม่ (เช่น gRPC) ได้โดยไม่แตะ logic

### ลงมือ

1. สร้างโฟลเดอร์และ module:

```bash
mkdir user-api && cd user-api
```

```bash
go mod init github.com/<your-name>/user-api
```

2. สร้าง `.gitignore` (bin/, .env, coverage files)
3. สร้าง `Makefile` ที่มีอย่างน้อย `test`, `build`, `run`
4. `git init` แล้ว commit แรก

### Checkpoint
- [ ] `go mod tidy` รันผ่าน
- [ ] `make test` รันได้ (ยังไม่มี test ก็ไม่เป็นไร)

### คำถามทบทวน
1. ทำไมโค้ดถึงอยู่ใต้ `internal/`?
2. ถ้า `domain` import `mongo-driver` จะเสียอะไร?

<details><summary>คำตอบ</summary>

1. Go ไม่ยอมให้ module อื่น import package ใต้ `internal/` จึงเปลี่ยนโค้ดภายในได้โดยไม่ทำให้คนอื่นพัง
2. domain จะผูกติดกับ MongoDB ทำให้ test ยาก เปลี่ยน DB ยาก และทุกชั้นที่ import domain ต้องลาก Mongo ไปด้วย

</details>

---

## บท 1: Domain

**เป้าหมาย:** สร้าง entity `User` และกฎตรวจ input โดยไม่พึ่งใครเลย

### แนวคิด
- **Entity** คือข้อมูลหลักของระบบ (`User`)
- **Input struct** แยกจาก entity: ข้อมูลที่ client ส่งมา (`RegisterUserInput`) ไม่ใช่สิ่งเดียวกับที่เก็บใน DB (มี `PasswordHash` ไม่ใช่ `Password`)
- **Sentinel error** เช่น `var ErrUserNotFound = errors.New(...)` ทำให้ทุกชั้นเช็ค error แบบเดียวกันได้
- **ValidationError** รวม error ของทุกช่องไว้ในก้อนเดียว ผู้ใช้จะได้เห็นปัญหาทั้งหมดในครั้งเดียว

### ลงมือ
สร้างไฟล์ใน `internal/domain/`:

1. `user.go`
   - `User{ID, Name, Email, PasswordHash, CreatedAt}`
   - `RegisterUserInput`, `LoginInput`
   - `UpdateUserInput` ที่ใช้ `*string` (nil หมายถึง "ไม่แก้ช่องนี้")
   - `ListUsersFilter{Limit, Offset}` และ method `Normalize()` ที่ใส่ค่า default 20 และจำกัดไม่เกิน 100
2. `errors.go`
   - `ErrUserNotFound`, `ErrEmailAlreadyExists`, `ErrInvalidCredentials`, `ErrInvalidToken`, `ErrValidation`
   - `FieldError{Field, Message}` และ `ValidationError{Fields}`
   - ให้ `errors.Is(err, ErrValidation)` เป็น true เมื่อ err เป็น `*ValidationError` (ใบ้: method `Is(target error) bool`)
3. `validation.go`
   - `Validate()` ของแต่ละ input
   - กฎ: name ห้ามว่างและไม่เกิน 100 ตัวอักษร, email ต้องถูกรูปแบบ (ใช้ `net/mail`), password 8–72 bytes
   - `NormalizeEmail()` ตัดช่องว่างและแปลงเป็นตัวพิมพ์เล็ก
4. `validation_test.go` เขียนแบบ table-driven

### Checkpoint
- [ ] `go test ./internal/domain/` ผ่าน
- [ ] มี test case ทั้งแบบถูกและแบบผิดอย่างน้อย 6 กรณี

### คำถามทบทวน
1. ทำไม password จำกัดที่ 72 bytes?
2. ทำไม `UpdateUserInput` ใช้ `*string` แทน `string`?
3. ทำไมต้อง normalize email ก่อนเก็บ?

<details><summary>คำตอบ</summary>

1. bcrypt ใช้แค่ 72 bytes แรก ส่วนที่เกินจะถูกเพิกเฉย password สองตัวที่ต่างกันหลัง byte ที่ 72 จะผ่านเหมือนกัน
2. แยกให้ออกระหว่าง "ไม่ได้ส่งช่องนี้มา" (nil) กับ "ส่งมาเป็นค่าว่าง" (`""`)
3. ให้ `Alice@x.com` กับ `alice@x.com` นับเป็น email เดียวกัน unique index จึงทำงานแบบไม่สนตัวพิมพ์

</details>

### แบบฝึกหัดต่อยอด
- เพิ่มกฎว่า password ต้องมีตัวเลขอย่างน้อย 1 ตัว พร้อม test

---

## บท 2: Port

**เป้าหมาย:** กำหนด interface ที่ business logic ต้องการ โดยยังไม่ต้องเขียนตัว implement

### แนวคิด
interface คือ "สัญญา" ที่บอกว่าต้องทำอะไรได้บ้าง โดยไม่บอกว่าทำอย่างไร
`UserService` จะรู้จักแค่ `UserRepository` ไม่รู้ว่าข้างหลังเป็น MongoDB, PostgreSQL หรือ map ใน memory

กฎการตั้งชื่อ: interface ตั้งตามความสามารถ (`UserRepository`, `PasswordHasher`) ส่วน method เป็นกริยาตรงตัว (`Create`, `FindByID`)

### ลงมือ
สร้างไฟล์ใน `internal/port/`:

1. `user_repository.go` มี `UserRepository` ที่มี `Create`, `FindByID`, `FindByEmail`, `List`, `Update`, `Delete`, `Count` ทุก method รับ `context.Context` เป็นตัวแรก
2. `security.go` มี `PasswordHasher` (`Hash`, `Compare`), `TokenClaims` และ `TokenManager` (`GenerateToken`, `ParseToken`)
3. เขียน comment บอกว่า method ไหนต้องคืน error ตัวไหน เช่น "หาไม่เจอให้คืน `domain.ErrUserNotFound`"

### Checkpoint
- [ ] `go build ./...` ผ่าน

### คำถามทบทวน
1. ทำไมทุก method ของ repository รับ `context.Context`?
2. ทำไม interface ต้องกำหนดว่าคืน error ตัวไหน?

<details><summary>คำตอบ</summary>

1. ให้ยกเลิกหรือกำหนด timeout ของการเรียก DB ได้ เช่น เมื่อ client ปิด request ไป
2. ชั้นบนจะได้เช็ค error ได้โดยไม่ต้องรู้จัก error ของ MongoDB ถ้าวันหนึ่งเปลี่ยน DB โค้ดชั้นบนก็ยังทำงานเหมือนเดิม

</details>

### แบบฝึกหัดต่อยอด
- ลองเขียน `InMemoryUserRepository` ที่เก็บข้อมูลใน `map[string]domain.User` (อย่าลืม `sync.Mutex`)

---

## บท 3: Security (bcrypt + JWT)

**เป้าหมาย:** เขียน adapter ตัวแรกที่ implement port จริง

### แนวคิด
- **bcrypt** เป็น hash ที่ตั้งใจให้ช้า (ปรับด้วยค่า `cost`) เพื่อให้เดารหัสผ่านทีละตัวได้ยาก และใส่ salt ให้อัตโนมัติ
- **JWT** มี 3 ส่วนคั่นด้วยจุด: `header.payload.signature`
  - payload อ่านได้ทุกคน (แค่ base64) **ห้ามใส่ข้อมูลลับ**
  - signature = HMAC-SHA256(header.payload, secret) ถ้ามีใครแก้ payload signature จะไม่ตรง
- ช่องโหว่ที่ต้องกัน: `alg: none`, token หมดอายุ, issuer ไม่ตรง, secret สั้นเกินไป

### ลงมือ
สร้างไฟล์ใน `internal/adapter/security/`:

1. `password_hasher.go` มี `BcryptPasswordHasher` และให้ `Compare` คืน `domain.ErrInvalidCredentials` เมื่อรหัสผ่านไม่ตรง
2. `token_manager.go` มี `JWTTokenManager`
   - `NewJWTTokenManager(secret, issuer, ttl)` ปฏิเสธ secret ที่สั้นกว่า 32 bytes
   - `GenerateToken` ใส่ `sub` = user ID, `iss`, `iat`, `exp`
   - `ParseToken` ใช้ `jwt.WithValidMethods([]string{"HS256"})`, `WithIssuer` และ `WithExpirationRequired`
3. ใส่ `var _ port.TokenManager = (*JWTTokenManager)(nil)` เพื่อให้ compiler ตรวจว่า implement ครบ
4. test: สร้างแล้ว parse ได้, token ถูกแก้, signature ผิด, issuer ผิด, หมดอายุ, `alg=none`

```bash
go get github.com/golang-jwt/jwt/v5 golang.org/x/crypto
```

### Checkpoint
- [ ] test ทุกกรณีด้านบนผ่าน
- [ ] ลองเอา token ที่ได้ไปวางที่ [jwt.io](https://jwt.io) แล้วดู payload

### คำถามทบทวน
1. บรรทัด `var _ port.TokenManager = (*JWTTokenManager)(nil)` มีไว้ทำอะไร?
2. ทำไม test ใช้ bcrypt cost 4 แต่ production ใช้ 12?
3. ถ้าไม่ใส่ `WithValidMethods` จะเกิดอะไรได้?

<details><summary>คำตอบ</summary>

1. ให้ compiler ตรวจตอน build ว่า type นี้ implement interface ครบ ถ้าขาด method จะ build ไม่ผ่านทันที
2. cost ยิ่งสูงยิ่งช้า (เพิ่ม 1 คือช้าลง 2 เท่า) test จะได้เร็ว ส่วน production ต้องการให้เดายาก
3. ผู้โจมตีอาจส่ง token ที่ใช้ algorithm อื่น (เช่น `none`) เพื่อข้ามการตรวจ signature

</details>

---

## บท 4: MongoDB Repository

**เป้าหมาย:** implement `UserRepository` กับ MongoDB จริง

### แนวคิด
- แยก **document struct** (มี tag `bson:"..."` และใช้ `ObjectID`) ออกจาก `domain.User` เพื่อให้รายละเอียดของ Mongo อยู่แค่ใน adapter
- **unique index** ที่ `email` ให้ DB เป็นตัวกันข้อมูลซ้ำ (เช็คในโค้ดอย่างเดียวไม่พอ เพราะสอง request อาจมาพร้อมกัน)
- แปลง error: `mongo.ErrNoDocuments` เป็น `domain.ErrUserNotFound` และ duplicate key เป็น `domain.ErrEmailAlreadyExists`

### ลงมือ
สร้างไฟล์ใน `internal/adapter/mongodb/`:

1. `client.go` มี `Connect(ctx, uri, timeout)` ที่ ping ก่อนคืน client
2. `user_repository.go`
   - `userDocument`, `toDocument()`, `toDomain()`
   - `EnsureIndexes()` สร้าง unique index ที่ email และ index ที่ created_at
   - CRUD ทั้ง 7 method (ใช้ `FindOneAndUpdate` คู่กับ `ReturnDocument(After)` สำหรับ update)
   - id ที่ไม่ใช่ ObjectID ให้คืน `ErrUserNotFound`
3. integration test ที่จะข้ามถ้าไม่ได้ตั้ง `MONGODB_TEST_URI`

```bash
go get go.mongodb.org/mongo-driver/v2
```

```bash
docker run -d --name mongo -p 27017:27017 mongo:7
```

```bash
MONGODB_TEST_URI=mongodb://localhost:27017 go test ./internal/adapter/mongodb/ -v
```

### Checkpoint
- [ ] integration test ผ่านกับ Mongo จริง
- [ ] เมื่อสร้าง email ซ้ำ ได้ `ErrEmailAlreadyExists`

### คำถามทบทวน
1. ทำไมต้องมี struct `userDocument` แยก ไม่ใส่ bson tag ใน `domain.User` เลย?
2. ทำไมเช็ค "email ซ้ำหรือยัง" ด้วย `FindByEmail` ก่อน `Create` อย่างเดียวไม่พอ?

<details><summary>คำตอบ</summary>

1. domain จะได้ไม่ผูกกับ Mongo (ไม่ต้อง import bson) และเปลี่ยนโครงสร้างใน DB ได้โดยไม่กระทบ domain
2. race condition: สอง request เช็คพร้อมกันแล้วเห็นว่า "ยังไม่มี" ทั้งคู่ จากนั้นต่างคนต่าง insert มีแค่ unique index ใน DB ที่กันได้จริง

</details>

---

## บท 5: Application (Use Case + Mock)

**เป้าหมาย:** เขียน business logic ทั้งหมด และ test โดยไม่ใช้ DB

### แนวคิด
- **Dependency Injection:** `NewUserService(repo, hasher, tokens)` รับ interface เข้ามา ไม่สร้างเอง
- **Mock แบบเขียนเอง:** struct ที่มี field เป็นฟังก์ชัน test กำหนดเฉพาะพฤติกรรมที่ต้องการ

```go
repo := &mock.UserRepository{
    FindByIDFunc: func(ctx context.Context, id string) (domain.User, error) {
        return domain.User{ID: id}, nil
    },
}
```

- **ความปลอดภัย:** login ผิดต้องตอบเหมือนกันไม่ว่าจะ email ไม่มีอยู่หรือ password ผิด เพื่อกันการสืบว่ามีบัญชีไหนอยู่ในระบบ

### ลงมือ
1. `internal/port/mock/mock.go` มี mock ของทั้ง 3 port
2. `internal/application/user_service.go`
   - `CreateUser`: validate → hash → normalize → `repo.Create`
   - `RegisterUser` เรียก `CreateUser`
   - `AuthenticateUser`: validate → `FindByEmail` → `Compare` → `GenerateToken`
   - `GetUserByID`, `ListUsers`, `UpdateUser`, `DeleteUser`, `CountUsers`
   - ใส่ field `now func() time.Time` เพื่อให้ test กำหนดเวลาได้
3. test ทั้งกรณีสำเร็จและล้มเหลว

### Checkpoint
- [ ] coverage ของ package application มากกว่า 85%:

```bash
go test ./internal/application/ -cover
```

### คำถามทบทวน
1. ทำไมใส่ `now func() time.Time` เป็น field แทนที่จะเรียก `time.Now()` ตรงๆ?
2. test "validation error ต้องไม่เรียก repository" พิสูจน์ได้อย่างไรโดยไม่ต้องนับจำนวนครั้งที่เรียก?

<details><summary>คำตอบ</summary>

1. test จะกำหนดเวลาตายตัวได้ ผลจึงแน่นอนทุกครั้ง
2. ส่ง mock เปล่าที่ไม่ได้ stub method ไหนเลย ถ้ามีการเรียก repository จะได้ error `not stubbed` ซึ่งไม่ใช่ `ErrValidation` ทำให้ test ตก

</details>

---

## บท 6: HTTP Adapter

**เป้าหมาย:** เปิด REST API พร้อม middleware

### แนวคิด
- **Go 1.22+ ServeMux** รองรับ method และ path parameter ในตัว: `mux.HandleFunc("GET /users/{id}", h)` แล้วอ่านค่าด้วย `r.PathValue("id")`
- **Middleware** คือฟังก์ชัน `func(http.Handler) http.Handler` ที่ห่อ handler ไว้

```go
func Logger(next http.Handler) http.Handler {
    return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        start := time.Now()
        next.ServeHTTP(w, r)            // เรียก handler ข้างใน
        log.Println(r.Method, r.URL.Path, time.Since(start))
    })
}
```

- **แปลง error เป็น status code ในที่เดียว** (`writeError`) handler ทุกตัวจะได้ไม่ต้องเขียนซ้ำ
- **ห้ามส่ง password hash ออกไป** จึงต้องมี `UserResponse` แยกต่างหาก

### ลงมือ
1. `middleware/logging.go` มี `RequestLogger` ที่ log method, path, status และ duration (ใบ้: ห่อ `ResponseWriter` เพื่อจับ status code)
2. `middleware/auth.go` มี `RequireAuthentication`: อ่าน `Authorization: Bearer <token>` → `ParseToken` → เก็บ claims ไว้ใน context
3. `response.go` มี `writeJSON`, `decodeJSON` (ใช้ `DisallowUnknownFields`) และ `writeError`
4. `user_handler.go` มี handler ครบ 7 ตัว
5. `router.go` แยก route สาธารณะ (register, login) ออกจาก route ที่ต้องใช้ token (`/users`)
6. test ด้วย `httptest.NewRecorder()` ทดสอบผ่าน router จริง และใช้ mock repository

### Checkpoint
- [ ] เรียก `/api/v1/users` โดยไม่มี token ได้ 401
- [ ] ข้อมูลผิดได้ 400 พร้อมรายการช่องที่ผิด, email ซ้ำได้ 409, หาไม่เจอได้ 404
- [ ] ใน response ไม่มีคำว่า password

### คำถามทบทวน
1. ทำไมต้องห่อ `ResponseWriter` เพื่อจับ status code?
2. ทำไม key ของ context ใช้ `type contextKey struct{}` แทน string?
3. ทำไม error 500 ถึงไม่ส่งข้อความ error จริงกลับไปให้ client?

<details><summary>คำตอบ</summary>

1. `http.ResponseWriter` ไม่มี method ให้อ่าน status ย้อนหลัง จึงต้องดักตอนที่ handler เรียก `WriteHeader`
2. กันชื่อชนกับ package อื่น type ที่ unexported จึงรับประกันว่ามีแค่ package นี้ที่อ่านหรือเขียนค่านี้ได้
3. อาจรั่วข้อมูลภายใน เช่น ชื่อ DB หรือ stack trace จึง log ไว้ฝั่ง server แทน

</details>

---

## บท 7: Background Worker

**เป้าหมาย:** goroutine ที่ log จำนวน user ทุก 10 วินาที และหยุดได้อย่างสะอาด

### แนวคิด

```go
func (r *Reporter) Run(ctx context.Context) {
    ticker := time.NewTicker(10 * time.Second)
    defer ticker.Stop()
    for {
        select {
        case <-ctx.Done():   // มีคนสั่งหยุด
            return
        case <-ticker.C:     // ครบ 10 วินาที
            r.reportOnce(ctx)
        }
    }
}
```

- ให้ worker รู้จักแค่ interface `UserCounter` (method เดียว) ตามหลัก "รับ interface ที่เล็กที่สุดที่ต้องใช้"
- query แต่ละรอบต้องมี timeout ไม่อย่างนั้น DB ที่ช้าจะทำให้ query ค้างซ้อนกัน

### ลงมือ
1. `internal/worker/user_count_reporter.go`
2. test ด้วย interval 10ms ให้ตรวจว่า log อย่างน้อย 3 ครั้ง และ `Run` คืนค่าเมื่อ cancel context

```bash
go test -race ./internal/worker/
```

### Checkpoint
- [ ] test ผ่านเมื่อใช้ `-race`

### คำถามทบทวน
1. ทำไมต้อง `defer ticker.Stop()`?
2. ทำไมใน test ต้องใช้ buffer ที่มี mutex (`syncBuffer`)?

<details><summary>คำตอบ</summary>

1. ถ้าไม่ stop ทรัพยากรของ ticker จะไม่ถูกคืน
2. goroutine ของ worker เขียน log ขณะที่ test อ่าน buffer พร้อมกัน ถ้าไม่มี mutex `-race` จะจับได้

</details>

---

## บท 8: ประกอบร่าง (Config, Main, Graceful Shutdown)

**เป้าหมาย:** ให้โปรแกรมรันได้จริง และปิดได้อย่างสะอาด

### แนวคิด
- **Composition root:** `main.go` เป็นที่เดียวที่รู้จักทุก adapter และประกอบทุกส่วนเข้าด้วยกัน
- **Config จาก env** ตามหลัก [12-factor](https://12factor.net/config) ค่าลับอย่าง `JWT_SECRET` ต้องไม่มีค่า default
- **Graceful shutdown:**

```go
ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
defer stop()
// ... start servers ...
<-ctx.Done()                       // รอ Ctrl+C หรือ SIGTERM
server.Shutdown(timeoutCtx)        // รอ request ที่ค้างอยู่ให้เสร็จ
wg.Wait()                          // รอ worker หยุด
```

### ลงมือ
1. `internal/config/config.go` มี `Load()` ที่รวม error ทุกข้อด้วย `errors.Join`
2. `cmd/api/main.go`: connect Mongo → `EnsureIndexes` → สร้าง service → เปิด worker → เปิด HTTP server → รอสัญญาณปิด
3. `.env.example`
4. ทดสอบจริง:

```bash
JWT_SECRET=0123456789abcdef0123456789abcdef go run ./cmd/api
```

แล้วลองใช้ curl ตาม `docs/api-examples.md` จากนั้นกด Ctrl+C

> ดูเฉลย `bad3fa2` ด้วย เป็น bug ที่เจอตอนทดสอบจริง: MongoDB เก็บเวลาละเอียดแค่ระดับ millisecond
> ค่า `created_at` ตอนสร้างจึงไม่ตรงกับตอนอ่านกลับ บทเรียนคือ unit test ที่ใช้ mock จับปัญหาแบบนี้ไม่ได้

### Checkpoint
- [ ] register → login → CRUD ใช้งานได้ครบผ่าน curl
- [ ] เห็น log `total users` ทุก 10 วินาที
- [ ] กด Ctrl+C แล้วเห็น `shutdown complete`

### คำถามทบทวน
1. ถ้าไม่ทำ graceful shutdown จะเกิดอะไรกับ request ที่กำลังทำงานอยู่ตอน deploy เวอร์ชันใหม่?
2. ทำไม `JWT_SECRET` ถึงไม่มีค่า default?

<details><summary>คำตอบ</summary>

1. ถูกตัดกลางทาง client ได้ error ทั้งที่ข้อมูลอาจถูกเขียนลง DB ไปแล้วครึ่งหนึ่ง
2. ถ้ามี default คนอาจลืมตั้งค่าใน production แล้วใช้ secret ที่ทุกคนรู้ ใครก็ปลอม token ได้

</details>

---

## บท 9: gRPC (โบนัส)

**เป้าหมาย:** เพิ่มช่องทาง gRPC สำหรับ `CreateUser` และ `GetUser` โดยไม่แตะ business logic

### แนวคิด
- เขียนสัญญาใน `.proto` แล้ว generate โค้ด Go ด้วย `buf generate`
- **Interceptor** คือ middleware ของ gRPC ส่วน JWT ส่งมาใน metadata (`authorization: Bearer ...`)
- `bufconn` ทำ network ปลอมใน memory ใช้ test gRPC ได้โดยไม่ต้องเปิด port

### ลงมือ
1. ติดตั้งเครื่องมือ:

```bash
go install google.golang.org/protobuf/cmd/protoc-gen-go@latest
```

```bash
go install google.golang.org/grpc/cmd/protoc-gen-go-grpc@latest
```

```bash
go install github.com/bufbuild/buf/cmd/buf@latest
```

2. `api/proto/user/v1/user.proto`, `buf.yaml`, `buf.gen.yaml` แล้วรัน `buf generate`
3. `internal/adapter/grpc/`: interceptor ตรวจ auth, interceptor log, `UserServer` และฟังก์ชันแปลง error เป็น gRPC code
4. แก้ `main.go` ให้เปิด gRPC ที่ `:9090` และหยุดอย่างนุ่มนวลเมื่อปิดโปรแกรม

### Checkpoint
- [ ] ทดสอบด้วย grpcurl ตาม `docs/api-examples.md` ได้ผลตามนั้น

### คำถามทบทวน
1. บทนี้ไม่ต้องแก้ไฟล์ใน `application/` เลย บอกอะไรเกี่ยวกับโครงสร้างของเรา?

<details><summary>คำตอบ</summary>

1. Hexagonal ทำงานตามที่ตั้งใจ: ช่องทางใหม่เป็นแค่ adapter อีกตัวที่เรียก use case เดิม

</details>

---

## บท 10: Docker (โบนัส)

**เป้าหมาย:** รันทั้งระบบด้วยคำสั่งเดียว

### แนวคิด
- **Multi-stage build:** stage แรกมี Go compiler ไว้ build ส่วน stage สุดท้ายมีแค่ binary ทำให้ image เล็กและปลอดภัย
- `CGO_ENABLED=0` ได้ static binary ที่รันบน image `distroless` ได้
- `depends_on: condition: service_healthy` ให้ API รอจน Mongo พร้อมจริงก่อนเริ่ม

### ลงมือ
1. `Dockerfile` และ `.dockerignore`
2. `docker-compose.yml` ที่มี service `mongo` (พร้อม healthcheck และ volume) และ `api`

```bash
docker compose up --build -d
```

### Checkpoint
- [ ] `docker compose ps` เห็นทั้งสอง service ขึ้น และ mongo เป็น healthy
- [ ] เรียก API ผ่าน `localhost:8080` ได้

---

## บท 11: เอกสาร

**เป้าหมาย:** ให้คนอื่นอ่านแล้วรันได้ภายใน 5 นาที

README ที่ดีควรมี:
- โปรเจคนี้คืออะไร และทำอะไรได้บ้าง
- วิธีรัน (ทางที่ง่ายที่สุดมาก่อน)
- ตาราง config
- ตาราง endpoint และรูปแบบ error
- โครงสร้างโปรเจค
- วิธี test
- **ข้อสมมติและการตัดสินใจออกแบบ** (ส่วนนี้ผู้ตรวจงานมักให้ความสำคัญ)

แบบฝึกหัด: ให้เพื่อนลองทำตาม README ของคุณโดยไม่ถามอะไรเลย แล้วจดว่าเขาติดตรงไหน

---

## บท 12: System Design (Lottery Search)

**เป้าหมาย:** ฝึกคิดออกแบบระบบก่อนดูเฉลย

### ลองคิดเองก่อน (ใช้เวลา 30–60 นาที)
1. เลข 6 หลักมีได้กี่แบบ? เทียบกับตั๋ว 10 ล้านใบแล้วได้ข้อสังเกตอะไร?
2. ถ้าเก็บเลขเป็น string แล้วใช้ `LIKE '%23'` จะใช้ index ได้ไหม? เพราะอะไร?
3. ผู้ใช้สองคนค้น `****23` พร้อมกัน จะกันไม่ให้ได้ตั๋วใบเดียวกันอย่างไร?
4. ถ้าผู้ใช้ค้นแล้วจองไว้แต่ไม่ซื้อ ตั๋วควรกลับเข้าระบบอย่างไร?
5. เลือก database อะไร เพราะอะไร?

### แนวคิดที่จะได้เจอในเฉลย
- index ตาม "เลข" (1 ล้านแบบ) แทน "ตั๋ว" (10 ล้านใบ) ด้วย bitmap
- ค้นแล้วจองทันที (search-and-reserve) ด้วยคำสั่งที่ทำงานแบบ atomic
- Redis Lua + `SPOP` และ PostgreSQL `FOR UPDATE SKIP LOCKED`
- การจองมี TTL และจำกัดจำนวนที่แต่ละคนจองค้างได้

เฉลย: `docs/lottery-search-design.md` (commit `3218dc9`)

---

## หลังเรียนจบ: โจทย์ท้าทาย

1. **Authorization:** ให้แก้หรือลบได้เฉพาะเจ้าของบัญชี หรือคนที่มี role `admin`
2. **Refresh token:** access token อายุ 15 นาที และ refresh token อายุ 7 วัน
3. **Rate limit:** จำกัดการ login ผิดได้ไม่เกิน 5 ครั้งต่อนาทีต่อ IP
4. **CI:** GitHub Actions ที่รัน `go vet` และ `go test -race` ทุกครั้งที่ push
5. **PostgreSQL adapter:** เขียน `UserRepository` อีกตัวด้วย PostgreSQL โดยไม่แก้ชั้นอื่นเลย
