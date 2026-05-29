package app

import (
	"context"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestInvitePolicyAllowsWhenNotRequired(t *testing.T) {
	policy := NewInvitePolicy(false)

	if !policy.AllowsUser("") {
		t.Fatal("open policy should allow empty user")
	}
}

func TestInviteServiceBootstrapsAndChecksAvailableInvites(t *testing.T) {
	store := memory.NewStore()
	service := NewInviteService(store)
	ctx := context.Background()

	if err := service.BootstrapCodes(ctx, []string{"ABC123", "abc123", ""}); err != nil {
		t.Fatalf("bootstrap codes: %v", err)
	}
	if !service.AvailableForSSHUser(ctx, "abc123") {
		t.Fatal("policy should allow matching code")
	}
	if !service.AvailableForSSHUser(ctx, "invite-abc123") {
		t.Fatal("policy should allow invite-prefixed code")
	}
	if service.AvailableForSSHUser(ctx, "wrong") {
		t.Fatal("policy should reject unknown code")
	}

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	if _, err := store.ClaimInvite(ctx, "abc123", user.ID, "SHA256:abc"); err != nil {
		t.Fatalf("claim invite: %v", err)
	}
	if service.AvailableForSSHUser(ctx, "abc123") {
		t.Fatal("claimed invite should not be available")
	}
}

func TestInvitePolicyRequiresAnyInviteShapedUser(t *testing.T) {
	policy := NewInvitePolicy(true)

	if !policy.AllowsUser("invite-abc123") {
		t.Fatal("required policy should allow invite-shaped username for store check")
	}
	if policy.AllowsUser("") {
		t.Fatal("required policy should reject empty username")
	}
}

func TestInviteCodeFromSSHUser(t *testing.T) {
	tests := map[string]string{
		" ABC123 ":        "abc123",
		"invite-ABC123":   "abc123",
		"@invite-ABC123 ": "abc123",
	}

	for input, want := range tests {
		if got := InviteCodeFromSSHUser(input); got != want {
			t.Fatalf("InviteCodeFromSSHUser(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInviteCodeFromSSHUserMatchesDomainNormalization(t *testing.T) {
	if got, want := InviteCodeFromSSHUser("invite-ABC123"), domain.NormalizeInviteCode("ABC123"); got != want {
		t.Fatalf("invite code = %q, want %q", got, want)
	}
}
