package mongodb

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"

	"github.com/PornthaweeWork/lottery/internal/domain"
)

func TestDocumentMapping(t *testing.T) {
	created := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	user := domain.User{Name: "Alice", Email: "a@b.com", PasswordHash: "hash", CreatedAt: created}

	doc := toDocument(user)
	doc.ID = bson.NewObjectID()
	got := doc.toDomain()

	if got.ID != doc.ID.Hex() || got.Name != user.Name || got.Email != user.Email ||
		got.PasswordHash != user.PasswordHash || !got.CreatedAt.Equal(created) {
		t.Fatalf("round trip mismatch: %+v", got)
	}
}

func TestParseObjectID_InvalidIDIsNotFound(t *testing.T) {
	if _, err := parseObjectID("not-an-object-id"); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("parseObjectID() error = %v, want ErrUserNotFound", err)
	}
}

// TestUserRepository_Integration runs against a real MongoDB when
// MONGODB_TEST_URI is set, e.g.:
//
//	MONGODB_TEST_URI=mongodb://localhost:27017 go test ./internal/adapter/mongodb/...
func TestUserRepository_Integration(t *testing.T) {
	uri := os.Getenv("MONGODB_TEST_URI")
	if uri == "" {
		t.Skip("MONGODB_TEST_URI not set; skipping integration test")
	}

	ctx := context.Background()
	client, err := Connect(ctx, uri, 5*time.Second)
	if err != nil {
		t.Fatalf("Connect() error = %v", err)
	}
	db := client.Database("user_api_test_" + bson.NewObjectID().Hex())
	t.Cleanup(func() {
		_ = db.Drop(context.Background())
		_ = client.Disconnect(context.Background())
	})

	repo := NewUserRepository(db)
	if err := repo.EnsureIndexes(ctx); err != nil {
		t.Fatalf("EnsureIndexes() error = %v", err)
	}

	alice, err := repo.Create(ctx, domain.User{Name: "Alice", Email: "alice@example.com", PasswordHash: "h", CreatedAt: time.Now().UTC()})
	if err != nil {
		t.Fatalf("Create() error = %v", err)
	}
	if _, err := repo.Create(ctx, domain.User{Name: "Dup", Email: "alice@example.com"}); !errors.Is(err, domain.ErrEmailAlreadyExists) {
		t.Fatalf("Create() duplicate error = %v, want ErrEmailAlreadyExists", err)
	}

	if got, err := repo.FindByID(ctx, alice.ID); err != nil || got.Email != alice.Email {
		t.Fatalf("FindByID() = %+v, %v", got, err)
	}
	if got, err := repo.FindByEmail(ctx, "alice@example.com"); err != nil || got.ID != alice.ID {
		t.Fatalf("FindByEmail() = %+v, %v", got, err)
	}

	newName := "Alice Updated"
	updated, err := repo.Update(ctx, alice.ID, domain.UpdateUserInput{Name: &newName})
	if err != nil || updated.Name != newName {
		t.Fatalf("Update() = %+v, %v", updated, err)
	}

	users, err := repo.List(ctx, domain.ListUsersFilter{})
	if err != nil || len(users) != 1 {
		t.Fatalf("List() = %d users, %v", len(users), err)
	}
	if count, err := repo.Count(ctx); err != nil || count != 1 {
		t.Fatalf("Count() = %d, %v", count, err)
	}

	if err := repo.Delete(ctx, alice.ID); err != nil {
		t.Fatalf("Delete() error = %v", err)
	}
	if err := repo.Delete(ctx, alice.ID); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("Delete() twice error = %v, want ErrUserNotFound", err)
	}
	if _, err := repo.FindByID(ctx, alice.ID); !errors.Is(err, domain.ErrUserNotFound) {
		t.Fatalf("FindByID() after delete error = %v", err)
	}
}
