package app

import (
	"context"
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestContactServiceSavesContact(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	contact, err := service.SaveContact(ctx, user.ID, "", ContactInput{
		Name:    " Grace Hopper ",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save contact: %v", err)
	}
	if contact.ID == "" {
		t.Fatal("contact id should be assigned")
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("name = %q", contact.Name)
	}

	contacts, err := service.ListContacts(ctx, user.ID)
	if err != nil {
		t.Fatalf("list contacts: %v", err)
	}
	if len(contacts) != 1 || contacts[0].ID != contact.ID {
		t.Fatalf("contacts = %#v", contacts)
	}
}

func TestContactServiceRejectsIncompleteContact(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	_, err = service.SaveContact(ctx, user.ID, "", ContactInput{Name: "No Address"})
	if !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatalf("error = %v, want ErrInvalidArgument", err)
	}
}

func TestContactServiceSavesRecipientFromDraft(t *testing.T) {
	store := memory.NewStore()
	service := NewContactService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	contact, err := service.SaveFromDraft(ctx, user.ID, DraftInput{
		ToName:  "Grace Hopper",
		Address: "123 Main St\nArlington, VA 22201",
	})
	if err != nil {
		t.Fatalf("save from draft: %v", err)
	}
	if contact.Name != "Grace Hopper" {
		t.Fatalf("name = %q", contact.Name)
	}
}
