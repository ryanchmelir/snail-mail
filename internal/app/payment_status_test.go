package app

import (
	"context"
	"fmt"
	"testing"
	"time"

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

func TestPaymentStatusServiceListsPaymentsAndFindsLatestOpenCheckout(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_open"})
	statuses := NewPaymentStatusService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	openReview, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-open", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Open checkout.",
	})
	if err != nil {
		t.Fatalf("create open checkout: %v", err)
	}

	checkout = NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_paid"})
	paidReview, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-paid", DraftInput{
		FromName: "Ada",
		ToName:   "Katherine",
		Address:  "456 Main St",
		Body:     "Paid checkout.",
	})
	if err != nil {
		t.Fatalf("create paid checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, paidReview.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded); err != nil {
		t.Fatalf("mark paid: %v", err)
	}

	views, err := statuses.ListPayments(ctx, user.ID)
	if err != nil {
		t.Fatalf("list payments: %v", err)
	}
	if len(views) != 2 {
		t.Fatalf("payment count = %d, want 2", len(views))
	}

	open, err := statuses.GetLatestOpenPayment(ctx, user.ID)
	if err != nil {
		t.Fatalf("latest open payment: %v", err)
	}
	if open.PaymentIntent.ID != openReview.StoredPaymentIntent.ID {
		t.Fatalf("open payment id = %s, want %s", open.PaymentIntent.ID, openReview.StoredPaymentIntent.ID)
	}
	if open.CheckoutURL == "" {
		t.Fatal("open payment should include checkout url")
	}
}

func TestPaymentStatusServiceAddsShortCheckoutURL(t *testing.T) {
	store := memory.NewStore()
	checkoutLinks := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "44444433445566778899aabbccddeeff", nil
		},
	})
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_status"}).
		WithCheckoutLinkService(checkoutLinks)
	statuses := NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-short", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Status read model should include the short link.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}

	view, err := statuses.GetPayment(ctx, review.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment status: %v", err)
	}
	if view.ShortCheckoutURL == "" || view.ShortCheckoutURL != review.Presentation.ShortCheckoutURL {
		t.Fatalf("short checkout url = %q, want %q", view.ShortCheckoutURL, review.Presentation.ShortCheckoutURL)
	}
	if view.RawProviderURL != "https://checkout.stripe.com/c/pay/cs_test_status" {
		t.Fatalf("raw provider url = %q", view.RawProviderURL)
	}
}

func TestPaymentStatusServiceTreatsExpiredCheckoutLinkAsRetryable(t *testing.T) {
	store := memory.NewStore()
	checkoutLinks := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "55555533445566778899aabbccddeeff", nil
		},
	})
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_expired_status"}).
		WithCheckoutLinkService(checkoutLinks)
	statuses := NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-expired-status", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Status read model should mark expired checkout links retryable.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	link, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdateCheckoutLinkProviderSession(ctx, link.ID, link.ProviderCheckoutSessionID, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatalf("expire checkout link: %v", err)
	}

	view, err := statuses.GetPayment(ctx, review.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment status: %v", err)
	}
	if view.State != PaymentStatusExpired {
		t.Fatalf("state = %q, want %q", view.State, PaymentStatusExpired)
	}
	if !view.Retryable || view.Refreshable {
		t.Fatalf("retryable/refreshable = %v/%v, want true/false", view.Retryable, view.Refreshable)
	}
	if view.CheckoutURL != "" || view.RawProviderURL != "" || view.Presentation.RawProviderURL != "" {
		t.Fatalf("expired checkout URLs should be hidden: %#v", view)
	}
	if view.Attempt.State != CheckoutAttemptExpired {
		t.Fatalf("attempt state = %q, want %q", view.Attempt.State, CheckoutAttemptExpired)
	}
	if view.AttemptHistory.AttemptCount != 1 {
		t.Fatalf("attempt count = %d, want 1", view.AttemptHistory.AttemptCount)
	}
	if view.AttemptHistory.RetryableAttemptID != review.StoredPaymentIntent.ID {
		t.Fatalf("retryable attempt id = %s, want %s", view.AttemptHistory.RetryableAttemptID, review.StoredPaymentIntent.ID)
	}
}

func TestPaymentStatusServiceBuildsRetryAttemptHistory(t *testing.T) {
	store := memory.NewStore()
	var nonce int
	checkoutLinks := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("attempt-history-nonce-%d", nonce), nil
		},
	})
	provider := &coordinatorProvider{ids: []string{"cs_test_attempt_first", "cs_test_attempt_retry"}}
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, checkoutLinks, PaymentProviderStripe))
	statuses := NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	first, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-attempt-history", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Retry history should be readable as attempts.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentCanceled); err != nil {
		t.Fatalf("cancel first checkout: %v", err)
	}
	retry, err := checkout.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry checkout: %v", err)
	}

	firstView, err := statuses.GetPayment(ctx, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get first payment status: %v", err)
	}
	if firstView.State != PaymentStatusSuperseded || firstView.Attempt.State != CheckoutAttemptSuperseded {
		t.Fatalf("first state = %q/%q, want superseded", firstView.State, firstView.Attempt.State)
	}
	if firstView.Retryable || firstView.Refreshable || firstView.ShortCheckoutURL != "" || firstView.RawProviderURL != "" {
		t.Fatalf("superseded first attempt should not expose retry/link state: %#v", firstView)
	}
	if firstView.Attempt.SupersededBy != retry.StoredPaymentIntent.ID {
		t.Fatalf("superseded by = %s, want %s", firstView.Attempt.SupersededBy, retry.StoredPaymentIntent.ID)
	}
	if firstView.AttemptHistory.AttemptCount != 2 {
		t.Fatalf("first attempt count = %d, want 2", firstView.AttemptHistory.AttemptCount)
	}
	if firstView.AttemptHistory.Latest.PaymentIntentID != retry.StoredPaymentIntent.ID {
		t.Fatalf("latest attempt = %s, want %s", firstView.AttemptHistory.Latest.PaymentIntentID, retry.StoredPaymentIntent.ID)
	}
	if firstView.AttemptHistory.ActiveAttemptID != retry.StoredPaymentIntent.ID {
		t.Fatalf("active attempt = %s, want %s", firstView.AttemptHistory.ActiveAttemptID, retry.StoredPaymentIntent.ID)
	}

	retryView, err := statuses.GetPayment(ctx, retry.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get retry payment status: %v", err)
	}
	if retryView.State != PaymentStatusWaiting || retryView.Attempt.State != CheckoutAttemptOpen {
		t.Fatalf("retry state = %q/%q, want waiting/open", retryView.State, retryView.Attempt.State)
	}
	if retryView.Attempt.AttemptNumber != 2 || retryView.Attempt.AttemptCount != 2 {
		t.Fatalf("retry attempt number/count = %d/%d, want 2/2", retryView.Attempt.AttemptNumber, retryView.Attempt.AttemptCount)
	}
	if !retryView.Refreshable || retryView.Retryable {
		t.Fatalf("retry refreshable/retryable = %v/%v, want true/false", retryView.Refreshable, retryView.Retryable)
	}
	if retryView.ShortCheckoutURL == "" || retryView.ShortCheckoutURL != retry.Presentation.ShortCheckoutURL {
		t.Fatalf("retry short checkout url = %q, want %q", retryView.ShortCheckoutURL, retry.Presentation.ShortCheckoutURL)
	}
	if retryView.AttemptHistory.Attempts[0].State != CheckoutAttemptSuperseded {
		t.Fatalf("first history attempt state = %q, want superseded", retryView.AttemptHistory.Attempts[0].State)
	}
}
