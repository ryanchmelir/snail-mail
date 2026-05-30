package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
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

func TestPaymentStatusServiceOrderAttemptReadModelParity(t *testing.T) {
	for _, tc := range []struct {
		name       string
		setup      func(*testing.T, context.Context, *memory.Store, *CheckoutService, domain.User) []domain.PaymentIntentID
		expectOpen bool
	}{
		{
			name: "open",
			setup: func(t *testing.T, ctx context.Context, _ *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-open", "Open checkout parity.")
				return []domain.PaymentIntentID{review.StoredPaymentIntent.ID}
			},
			expectOpen: true,
		},
		{
			name: "paid",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-paid", "Paid checkout parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "failed",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-failed", "Failed checkout parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentFailed)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "canceled",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-canceled", "Canceled checkout parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentCanceled)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "expired",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-expired", "Expired checkout parity.")
				link, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID)
				if err != nil {
					t.Fatalf("get checkout link: %v", err)
				}
				if _, err := store.UpdateCheckoutLinkProviderSession(ctx, link.ID, link.ProviderCheckoutSessionID, time.Now().UTC().Add(-time.Hour)); err != nil {
					t.Fatalf("expire checkout link: %v", err)
				}
				return []domain.PaymentIntentID{review.StoredPaymentIntent.ID}
			},
		},
		{
			name: "retry_superseded",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				first := createParityCheckout(t, ctx, checkout, user.ID, "checkout-parity-retry", "Retry checkout parity.")
				updateParityPaymentStatus(t, ctx, store, first.StoredPaymentIntent.ID, domain.PaymentIntentCanceled)
				retry, err := checkout.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
				if err != nil {
					t.Fatalf("retry checkout: %v", err)
				}
				return []domain.PaymentIntentID{first.StoredPaymentIntent.ID, retry.StoredPaymentIntent.ID}
			},
			expectOpen: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store, checkoutLinks, checkout, user := newPaymentStatusParityHarness(t, ctx)
			paymentIDs := tc.setup(t, ctx, store, checkout, user)
			legacy := NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks)
			orderAttempt := NewPaymentStatusServiceWithCheckoutLinks(store, checkoutLinks).
				WithReadModel(PaymentReadModelOrderAttempt)

			for _, paymentID := range paymentIDs {
				legacyView, err := legacy.GetPayment(ctx, paymentID)
				if err != nil {
					t.Fatalf("legacy get payment %s: %v", paymentID, err)
				}
				orderView, err := orderAttempt.GetPayment(ctx, paymentID)
				if err != nil {
					t.Fatalf("order attempt get payment %s: %v", paymentID, err)
				}
				assertPaymentStatusParity(t, legacyView, orderView)
			}

			legacyList, err := legacy.ListPayments(ctx, user.ID)
			if err != nil {
				t.Fatalf("legacy list payments: %v", err)
			}
			orderList, err := orderAttempt.ListPayments(ctx, user.ID)
			if err != nil {
				t.Fatalf("order attempt list payments: %v", err)
			}
			assertPaymentStatusListParity(t, legacyList, orderList)

			legacyOpen, legacyErr := legacy.GetLatestOpenPayment(ctx, user.ID)
			orderOpen, orderErr := orderAttempt.GetLatestOpenPayment(ctx, user.ID)
			if tc.expectOpen {
				if legacyErr != nil || orderErr != nil {
					t.Fatalf("latest open errors legacy/order = %v/%v", legacyErr, orderErr)
				}
				assertPaymentStatusParity(t, legacyOpen, orderOpen)
				return
			}
			if !errors.Is(legacyErr, storage.ErrNotFound) || !errors.Is(orderErr, storage.ErrNotFound) {
				t.Fatalf("latest open errors legacy/order = %v/%v, want not found", legacyErr, orderErr)
			}
		})
	}
}

func newPaymentStatusParityHarness(t *testing.T, ctx context.Context) (*memory.Store, *CheckoutLinkService, *CheckoutService, domain.User) {
	t.Helper()
	store := memory.NewStore()
	var nonce int
	checkoutLinks := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("payment-status-parity-nonce-%d", nonce), nil
		},
	})
	provider := &coordinatorProvider{ids: []string{"cs_test_parity_first", "cs_test_parity_retry"}}
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, checkoutLinks, PaymentProviderStripe))
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return store, checkoutLinks, checkout, user
}

func createParityCheckout(t *testing.T, ctx context.Context, checkout *CheckoutService, userID domain.UserID, idempotencyKey string, body string) CheckoutReview {
	t.Helper()
	review, err := checkout.CreatePaymentIntentForUser(ctx, userID, idempotencyKey, DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     body,
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	return review
}

func updateParityPaymentStatus(t *testing.T, ctx context.Context, store *memory.Store, id domain.PaymentIntentID, status domain.PaymentIntentStatus) domain.PaymentIntent {
	t.Helper()
	updated, err := store.UpdatePaymentIntentStatus(ctx, id, status)
	if err != nil {
		t.Fatalf("update payment status: %v", err)
	}
	if _, _, err := syncPaymentAttemptForIntent(ctx, store, updated, paymentAttemptSyncOptions{}); err != nil {
		t.Fatalf("sync payment attempt: %v", err)
	}
	return updated
}

func assertPaymentStatusListParity(t *testing.T, legacy []PaymentStatusView, orderAttempt []PaymentStatusView) {
	t.Helper()
	if len(orderAttempt) != len(legacy) {
		t.Fatalf("list length = %d, want %d", len(orderAttempt), len(legacy))
	}
	for i := range legacy {
		assertPaymentStatusParity(t, legacy[i], orderAttempt[i])
	}
}

func assertPaymentStatusParity(t *testing.T, legacy PaymentStatusView, orderAttempt PaymentStatusView) {
	t.Helper()
	if orderAttempt.OrderID == "" {
		t.Fatalf("order attempt view missing order id for payment %s", orderAttempt.PaymentIntent.ID)
	}
	if orderAttempt.AttemptID == "" {
		t.Fatalf("order attempt view missing attempt id for payment %s", orderAttempt.PaymentIntent.ID)
	}
	if legacy.PaymentIntent.ID != orderAttempt.PaymentIntent.ID {
		t.Fatalf("payment intent id = %s, want %s", orderAttempt.PaymentIntent.ID, legacy.PaymentIntent.ID)
	}
	if legacy.Letter.ID != orderAttempt.Letter.ID {
		t.Fatalf("letter id = %s, want %s", orderAttempt.Letter.ID, legacy.Letter.ID)
	}
	if legacy.State != orderAttempt.State ||
		legacy.Paid != orderAttempt.Paid ||
		legacy.Retryable != orderAttempt.Retryable ||
		legacy.Refreshable != orderAttempt.Refreshable ||
		legacy.ShortCheckoutURL != orderAttempt.ShortCheckoutURL ||
		legacy.RawProviderURL != orderAttempt.RawProviderURL {
		t.Fatalf("view mismatch\nlegacy=%#v\norder=%#v", legacy, orderAttempt)
	}
	assertCheckoutPresentationParity(t, legacy.Presentation, orderAttempt.Presentation)
	assertCheckoutAttemptParity(t, legacy.Attempt, orderAttempt.Attempt)
	assertCheckoutAttemptHistoryParity(t, legacy.AttemptHistory, orderAttempt.AttemptHistory)
}

func assertCheckoutPresentationParity(t *testing.T, legacy CheckoutPresentation, orderAttempt CheckoutPresentation) {
	t.Helper()
	if legacy.PaymentIntentID != orderAttempt.PaymentIntentID ||
		legacy.Status != orderAttempt.Status ||
		legacy.Amount != orderAttempt.Amount ||
		legacy.ShortCheckoutURL != orderAttempt.ShortCheckoutURL ||
		legacy.RawProviderURL != orderAttempt.RawProviderURL ||
		legacy.CanRefresh != orderAttempt.CanRefresh ||
		legacy.CanRetry != orderAttempt.CanRetry ||
		!legacy.ExpiresAt.Equal(orderAttempt.ExpiresAt) {
		t.Fatalf("presentation mismatch\nlegacy=%#v\norder=%#v", legacy, orderAttempt)
	}
}

func assertCheckoutAttemptHistoryParity(t *testing.T, legacy CheckoutAttemptHistory, orderAttempt CheckoutAttemptHistory) {
	t.Helper()
	if legacy.LetterID != orderAttempt.LetterID ||
		legacy.ArtifactID != orderAttempt.ArtifactID ||
		legacy.AttemptCount != orderAttempt.AttemptCount ||
		legacy.Paid != orderAttempt.Paid ||
		legacy.PaidAttemptID != orderAttempt.PaidAttemptID ||
		legacy.ActiveAttemptID != orderAttempt.ActiveAttemptID ||
		legacy.RetryableAttemptID != orderAttempt.RetryableAttemptID ||
		len(legacy.Attempts) != len(orderAttempt.Attempts) {
		t.Fatalf("history mismatch\nlegacy=%#v\norder=%#v", legacy, orderAttempt)
	}
	assertCheckoutAttemptParity(t, legacy.Current, orderAttempt.Current)
	assertCheckoutAttemptParity(t, legacy.Latest, orderAttempt.Latest)
	for i := range legacy.Attempts {
		assertCheckoutAttemptParity(t, legacy.Attempts[i], orderAttempt.Attempts[i])
	}
}

func assertCheckoutAttemptParity(t *testing.T, legacy CheckoutAttemptView, orderAttempt CheckoutAttemptView) {
	t.Helper()
	if legacy.PaymentIntentID != orderAttempt.PaymentIntentID ||
		legacy.LetterID != orderAttempt.LetterID ||
		legacy.ArtifactID != orderAttempt.ArtifactID ||
		legacy.AttemptNumber != orderAttempt.AttemptNumber ||
		legacy.AttemptCount != orderAttempt.AttemptCount ||
		legacy.State != orderAttempt.State ||
		legacy.PaymentStatus != orderAttempt.PaymentStatus ||
		legacy.ProviderStatus != orderAttempt.ProviderStatus ||
		legacy.Amount != orderAttempt.Amount ||
		legacy.ShortCheckoutURL != orderAttempt.ShortCheckoutURL ||
		legacy.RawProviderURL != orderAttempt.RawProviderURL ||
		!legacy.ExpiresAt.Equal(orderAttempt.ExpiresAt) ||
		legacy.CheckoutLinkID != orderAttempt.CheckoutLinkID ||
		legacy.CheckoutLinkStatus != orderAttempt.CheckoutLinkStatus ||
		legacy.IsCurrent != orderAttempt.IsCurrent ||
		legacy.IsLatest != orderAttempt.IsLatest ||
		legacy.SupersededBy != orderAttempt.SupersededBy ||
		legacy.CanRefresh != orderAttempt.CanRefresh ||
		legacy.CanRetry != orderAttempt.CanRetry ||
		legacy.Paid != orderAttempt.Paid {
		t.Fatalf("attempt mismatch\nlegacy=%#v\norder=%#v", legacy, orderAttempt)
	}
}
