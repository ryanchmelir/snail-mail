package app

import "testing"

func TestInvitePolicyAllowsWhenNotRequired(t *testing.T) {
	policy := NewInvitePolicy(false, nil)

	if !policy.AllowsUser("") {
		t.Fatal("open policy should allow empty user")
	}
}

func TestInvitePolicyAllowsKnownCodes(t *testing.T) {
	policy := NewInvitePolicy(true, []string{"ABC123"})

	if !policy.AllowsUser("abc123") {
		t.Fatal("policy should allow matching code")
	}
	if !policy.AllowsUser("invite-abc123") {
		t.Fatal("policy should allow invite-prefixed code")
	}
	if policy.AllowsUser("wrong") {
		t.Fatal("policy should reject unknown code")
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
