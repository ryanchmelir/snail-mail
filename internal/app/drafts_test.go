package app

import (
	"context"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestDraftServiceSaveDraftCreatesAndUpdatesDraft(t *testing.T) {
	store := memory.NewStore()
	service := NewDraftService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	input := DraftInput{
		FromName: " Ada ",
		ToName:   " Grace ",
		Address:  " 123 Main St ",
		Body:     " Hello ",
	}
	draft, err := service.SaveDraft(ctx, user.ID, "", input)
	if err != nil {
		t.Fatalf("save draft: %v", err)
	}
	if draft.ID == "" {
		t.Fatal("draft id should be assigned")
	}
	if draft.Letter.FromName != "Ada" {
		t.Fatalf("from name = %q, want Ada", draft.Letter.FromName)
	}

	updated, err := service.SaveDraft(ctx, user.ID, draft.ID, DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Updated body",
	})
	if err != nil {
		t.Fatalf("update draft: %v", err)
	}
	if updated.ID != draft.ID {
		t.Fatalf("draft id = %s, want %s", updated.ID, draft.ID)
	}
	if updated.Letter.Body != "Updated body" {
		t.Fatalf("body = %q, want Updated body", updated.Letter.Body)
	}
}
