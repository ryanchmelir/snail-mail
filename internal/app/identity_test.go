package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestResolveSSHUserCreatesAndReusesUser(t *testing.T) {
	store := memory.NewStore()
	service := NewIdentityService(store)
	ctx := context.Background()

	first, err := service.ResolveSSHUser(ctx, " SHA256:abc123 ")
	if err != nil {
		t.Fatalf("resolve first user: %v", err)
	}
	if !first.NewUser {
		t.Fatal("first resolution should create a user")
	}
	if first.Fingerprint != "SHA256:abc123" {
		t.Fatalf("fingerprint = %q", first.Fingerprint)
	}

	second, err := service.ResolveSSHUser(ctx, "SHA256:abc123")
	if err != nil {
		t.Fatalf("resolve existing user: %v", err)
	}
	if second.NewUser {
		t.Fatal("second resolution should reuse existing user")
	}
	if second.User.ID != first.User.ID {
		t.Fatalf("user id = %s, want %s", second.User.ID, first.User.ID)
	}
}

func TestResolveSSHUserRequiresFingerprint(t *testing.T) {
	service := NewIdentityService(memory.NewStore())

	_, err := service.ResolveSSHUser(context.Background(), " ")
	if !errors.Is(err, ErrMissingSSHFingerprint) {
		t.Fatalf("error = %v, want ErrMissingSSHFingerprint", err)
	}
}
