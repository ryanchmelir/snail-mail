package memory

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

func TestStoreLinksAndRevokesSSHIdentity(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	identity, err := store.LinkSSHIdentity(ctx, domain.NewSSHIdentity(" SHA256:abc123 ", user.ID))
	if err != nil {
		t.Fatalf("link identity: %v", err)
	}
	if identity.Fingerprint != "SHA256:abc123" {
		t.Fatalf("fingerprint = %q", identity.Fingerprint)
	}

	got, err := store.GetUserBySSHFingerprint(ctx, "SHA256:abc123")
	if err != nil {
		t.Fatalf("get user by fingerprint: %v", err)
	}
	if got.ID != user.ID {
		t.Fatalf("user id = %s, want %s", got.ID, user.ID)
	}

	if _, err := store.LinkSSHIdentity(ctx, domain.NewSSHIdentity("SHA256:abc123", user.ID)); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("duplicate link error = %v, want ErrConflict", err)
	}

	if err := store.RevokeSSHIdentity(ctx, "SHA256:abc123"); err != nil {
		t.Fatalf("revoke identity: %v", err)
	}
	if _, err := store.GetUserBySSHFingerprint(ctx, "SHA256:abc123"); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("revoked identity lookup error = %v, want ErrNotFound", err)
	}
}

func TestStoreCreatesAndClaimsInvite(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	invite, err := store.CreateInvite(ctx, domain.NewInvite(" ABC123 "))
	if err != nil {
		t.Fatalf("create invite: %v", err)
	}
	if invite.ID == "" {
		t.Fatal("invite id should be assigned")
	}
	if invite.Code != "abc123" {
		t.Fatalf("invite code = %q, want abc123", invite.Code)
	}
	if invite.Claimed() {
		t.Fatal("new invite should not be claimed")
	}

	if _, err := store.CreateInvite(ctx, domain.NewInvite("abc123")); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("duplicate invite error = %v, want ErrConflict", err)
	}

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	claimed, err := store.ClaimInvite(ctx, "invite-abc123", user.ID, "SHA256:abc")
	if err != nil {
		t.Fatalf("claim invite: %v", err)
	}
	if !claimed.Claimed() {
		t.Fatal("claimed invite should be claimed")
	}
	if claimed.ClaimedByUserID != user.ID {
		t.Fatalf("claimed user = %s, want %s", claimed.ClaimedByUserID, user.ID)
	}
	if claimed.ClaimedFingerprint != "SHA256:abc" {
		t.Fatalf("claimed fingerprint = %q", claimed.ClaimedFingerprint)
	}

	if _, err := store.ClaimInvite(ctx, "abc123", user.ID, "SHA256:again"); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("second claim error = %v, want ErrConflict", err)
	}
}

func TestStoreSavesDraftAndPreservesCreatedAt(t *testing.T) {
	clock := &stepClock{current: time.Date(2026, 5, 29, 10, 0, 0, 0, time.UTC)}
	store := NewStoreWithClock(clock.Now)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
	draft, err := store.SaveDraft(ctx, domain.NewDraft(user.ID, letter))
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if draft.ID == "" {
		t.Fatal("draft id should be assigned")
	}
	if draft.CreatedAt.IsZero() || draft.UpdatedAt.IsZero() {
		t.Fatal("draft timestamps should be assigned")
	}
	if draft.Letter.UserID != user.ID {
		t.Fatalf("draft letter user id = %s, want %s", draft.Letter.UserID, user.ID)
	}

	createdAt := draft.CreatedAt
	draft.Letter.Body = "Updated"
	updated, err := store.SaveDraft(ctx, draft)
	if err != nil {
		t.Fatalf("update draft: %v", err)
	}
	if !updated.CreatedAt.Equal(createdAt) {
		t.Fatalf("created at changed from %s to %s", createdAt, updated.CreatedAt)
	}
	if !updated.UpdatedAt.After(createdAt) {
		t.Fatalf("updated at %s should be after created at %s", updated.UpdatedAt, createdAt)
	}

	got, err := store.GetDraft(ctx, draft.ID)
	if err != nil {
		t.Fatalf("get draft: %v", err)
	}
	if got.Letter.Body != "Updated" {
		t.Fatalf("body = %q, want %q", got.Letter.Body, "Updated")
	}
}

func TestStoreSavesLetterAndMailEvents(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
	letter.UserID = user.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	if letter.ID == "" {
		t.Fatal("letter id should be assigned")
	}

	event, err := store.AppendMailEvent(ctx, domain.NewLetterStateEvent(letter, domain.StateDraft, domain.StateValidatingAddress, "address validation started"))
	if err != nil {
		t.Fatalf("append event: %v", err)
	}
	if event.ID == "" {
		t.Fatal("event id should be assigned")
	}
	if event.UserID != user.ID {
		t.Fatalf("event user id = %s, want %s", event.UserID, user.ID)
	}

	events, err := store.ListMailEvents(ctx, letter.ID)
	if err != nil {
		t.Fatalf("list events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("event count = %d, want 1", len(events))
	}
	if events[0].Message != "address validation started" {
		t.Fatalf("message = %q", events[0].Message)
	}

	events[0].Message = "mutated"
	again, err := store.ListMailEvents(ctx, letter.ID)
	if err != nil {
		t.Fatalf("list events again: %v", err)
	}
	if again[0].Message != "address validation started" {
		t.Fatalf("events were mutated through returned slice")
	}
}

func TestStoreRejectsUnknownUserForDraft(t *testing.T) {
	store := newFixedTimeStore()

	_, err := store.SaveDraft(context.Background(), domain.NewDraft("missing", domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")))
	if !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("error = %v, want ErrNotFound", err)
	}
}

func TestStoreRejectsCrossUserDraftOverwrite(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	userA, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user A: %v", err)
	}
	userB, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user B: %v", err)
	}

	draft, err := store.SaveDraft(ctx, domain.NewDraft(userA.ID, domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")))
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}

	draft.UserID = userB.ID
	_, err = store.SaveDraft(ctx, draft)
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}

func TestStoreRejectsCrossUserLetterOverwrite(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	userA, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user A: %v", err)
	}
	userB, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user B: %v", err)
	}

	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello")
	letter.UserID = userA.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}

	letter.UserID = userB.ID
	_, err = store.SaveLetter(ctx, letter)
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}

func TestStoreRejectsInvalidLetterState(t *testing.T) {
	store := newFixedTimeStore()
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	_, err = store.SaveLetter(ctx, domain.Letter{UserID: user.ID, State: domain.LetterState("unknown")})
	if !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatalf("error = %v, want ErrInvalidArgument", err)
	}
}

func newFixedTimeStore() *Store {
	return NewStoreWithClock((&stepClock{
		current: time.Date(2026, 5, 29, 10, 0, 0, 0, time.UTC),
	}).Now)
}

type stepClock struct {
	current time.Time
}

func (c *stepClock) Now() time.Time {
	now := c.current
	c.current = c.current.Add(time.Second)
	return now
}
