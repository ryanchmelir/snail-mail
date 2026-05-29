package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/storage"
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

func TestResolveSSHUserWithInviteClaimsInviteForNewUser(t *testing.T) {
	store := memory.NewStore()
	identity := NewIdentityService(store)
	invites := NewInviteService(store)
	ctx := context.Background()

	if err := invites.BootstrapCodes(ctx, []string{"abc123"}); err != nil {
		t.Fatalf("bootstrap invite: %v", err)
	}

	session, err := identity.ResolveSSHUserWithInvite(ctx, "SHA256:new", "abc123")
	if err != nil {
		t.Fatalf("resolve invited user: %v", err)
	}
	if !session.NewUser {
		t.Fatal("invited identity should create a new user")
	}

	invite, err := store.GetInviteByCode(ctx, "abc123")
	if err != nil {
		t.Fatalf("get invite: %v", err)
	}
	if !invite.Claimed() {
		t.Fatal("invite should be claimed")
	}
	if invite.ClaimedByUserID != session.User.ID {
		t.Fatalf("claimed user = %s, want %s", invite.ClaimedByUserID, session.User.ID)
	}
}

func TestResolveSSHUserWithInviteRejectsClaimedInvite(t *testing.T) {
	store := memory.NewStore()
	identity := NewIdentityService(store)
	invites := NewInviteService(store)
	ctx := context.Background()

	if err := invites.BootstrapCodes(ctx, []string{"abc123"}); err != nil {
		t.Fatalf("bootstrap invite: %v", err)
	}
	if _, err := identity.ResolveSSHUserWithInvite(ctx, "SHA256:first", "abc123"); err != nil {
		t.Fatalf("resolve first invited user: %v", err)
	}

	_, err := identity.ResolveSSHUserWithInvite(ctx, "SHA256:second", "abc123")
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}
