package domain

import (
	"testing"
	"time"
)

func TestNormalizeInviteCode(t *testing.T) {
	tests := map[string]string{
		" ABC123 ":        "abc123",
		"invite-ABC123":   "abc123",
		"@invite-ABC123 ": "abc123",
	}

	for input, want := range tests {
		if got := NormalizeInviteCode(input); got != want {
			t.Fatalf("NormalizeInviteCode(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestInviteClaimed(t *testing.T) {
	if NewInvite("abc123").Claimed() {
		t.Fatal("new invite should not be claimed")
	}

	now := time.Now()
	invite := NewInvite("abc123")
	invite.ClaimedAt = &now
	if !invite.Claimed() {
		t.Fatal("invite with claimed timestamp should be claimed")
	}
}
