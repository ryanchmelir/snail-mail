package app

import (
	"context"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestPaymentWebhookServiceUpdatesIntentAndAuthorizesLetter(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from webhook land.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	result, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_000001",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("ingest webhook: %v", err)
	}

	if result.PaymentIntent.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("payment status = %s, want %s", result.PaymentIntent.Status, domain.PaymentIntentSucceeded)
	}
	if result.Letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", result.Letter.State, domain.StatePaymentAuthorized)
	}

	events, err := store.ListMailEvents(ctx, result.Letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 1 || events[0].ToState != domain.StatePaymentAuthorized {
		t.Fatalf("events = %#v, want payment authorized event", events)
	}
}

func TestPaymentWebhookServiceIsIdempotentForDuplicateProviderEvents(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello twice.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	event := PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_000001",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	}
	first, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("first webhook: %v", err)
	}
	second, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("second webhook: %v", err)
	}

	if !second.Duplicate {
		t.Fatal("second webhook should be marked duplicate")
	}
	if second.Event.ID != first.Event.ID {
		t.Fatalf("duplicate event id = %s, want %s", second.Event.ID, first.Event.ID)
	}

	events, err := store.ListMailEvents(ctx, first.Letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("mail event count = %d, want 1", len(events))
	}
}
