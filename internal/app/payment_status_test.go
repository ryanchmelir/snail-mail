package app

import (
	"context"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestBuildPaymentStatusViewMapsProviderStates(t *testing.T) {
	for _, tc := range []struct {
		status      domain.PaymentIntentStatus
		state       PaymentStatusState
		paid        bool
		retryable   bool
		refreshable bool
	}{
		{status: domain.PaymentIntentRequiresPaymentMethod, state: PaymentStatusWaiting, refreshable: true},
		{status: domain.PaymentIntentRequiresConfirmation, state: PaymentStatusWaiting, refreshable: true},
		{status: domain.PaymentIntentRequiresAction, state: PaymentStatusWaiting, refreshable: true},
		{status: domain.PaymentIntentProcessing, state: PaymentStatusProcessing, refreshable: true},
		{status: domain.PaymentIntentAuthorized, state: PaymentStatusPaid, paid: true},
		{status: domain.PaymentIntentSucceeded, state: PaymentStatusPaid, paid: true},
		{status: domain.PaymentIntentFailed, state: PaymentStatusFailed, retryable: true},
		{status: domain.PaymentIntentCanceled, state: PaymentStatusCanceled, retryable: true},
	} {
		t.Run(string(tc.status), func(t *testing.T) {
			intent := domain.PaymentIntent{
				Status:      tc.status,
				CheckoutURL: "https://checkout.example.test/pay",
			}
			view := BuildPaymentStatusView(intent, domain.Letter{})
			if view.State != tc.state {
				t.Fatalf("state = %q, want %q", view.State, tc.state)
			}
			if view.Paid != tc.paid {
				t.Fatalf("paid = %v, want %v", view.Paid, tc.paid)
			}
			if view.Retryable != tc.retryable {
				t.Fatalf("retryable = %v, want %v", view.Retryable, tc.retryable)
			}
			if view.Refreshable != tc.refreshable {
				t.Fatalf("refreshable = %v, want %v", view.Refreshable, tc.refreshable)
			}
			if view.CheckoutURL != intent.CheckoutURL {
				t.Fatalf("checkout url = %q, want %q", view.CheckoutURL, intent.CheckoutURL)
			}
		})
	}
}

func TestPaymentStatusServiceLoadsIntentAndLetter(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	statuses := NewPaymentStatusService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from a payment status read model.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	view, err := statuses.GetPayment(ctx, review.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment status: %v", err)
	}
	if view.PaymentIntent.ID != review.StoredPaymentIntent.ID {
		t.Fatalf("payment intent id = %s, want %s", view.PaymentIntent.ID, review.StoredPaymentIntent.ID)
	}
	if view.Letter.ID != review.StoredPaymentIntent.LetterID {
		t.Fatalf("letter id = %s, want %s", view.Letter.ID, review.StoredPaymentIntent.LetterID)
	}
	if view.State != PaymentStatusWaiting {
		t.Fatalf("state = %q, want %q", view.State, PaymentStatusWaiting)
	}
}
