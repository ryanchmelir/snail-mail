package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestPaymentReadParityAuditCoversCheckoutStates(t *testing.T) {
	for _, tc := range []struct {
		name       string
		setup      func(*testing.T, context.Context, *memory.Store, *CheckoutService, domain.User) []domain.PaymentIntentID
		assertions func(*testing.T, context.Context, *memory.Store, []domain.PaymentIntentID)
	}{
		{
			name: "open",
			setup: func(t *testing.T, ctx context.Context, _ *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-open", "Open checkout audit parity.")
				return []domain.PaymentIntentID{review.StoredPaymentIntent.ID}
			},
		},
		{
			name: "paid",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-paid", "Paid checkout audit parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentSucceeded)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "failed",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-failed", "Failed checkout audit parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentFailed)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "canceled",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-canceled", "Canceled checkout audit parity.")
				updated := updateParityPaymentStatus(t, ctx, store, review.StoredPaymentIntent.ID, domain.PaymentIntentCanceled)
				return []domain.PaymentIntentID{updated.ID}
			},
		},
		{
			name: "expired",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-expired", "Expired checkout audit parity.")
				link, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID)
				if err != nil {
					t.Fatalf("get checkout link: %v", err)
				}
				if _, err := store.UpdateCheckoutLinkProviderSession(ctx, link.ID, link.ProviderCheckoutSessionID, time.Now().UTC().Add(-time.Hour)); err != nil {
					t.Fatalf("expire checkout link: %v", err)
				}
				return []domain.PaymentIntentID{review.StoredPaymentIntent.ID}
			},
			assertions: func(t *testing.T, ctx context.Context, store *memory.Store, paymentIDs []domain.PaymentIntentID) {
				t.Helper()
				link, err := store.GetCheckoutLinkByPaymentIntent(ctx, paymentIDs[0])
				if err != nil {
					t.Fatalf("get checkout link after audit: %v", err)
				}
				if link.Status != domain.CheckoutLinkOpen {
					t.Fatalf("audit mutated checkout link status = %s, want open", link.Status)
				}
			},
		},
		{
			name: "checkout_session_expired_webhook",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-expired-webhook", "Expired Checkout Session webhook parity.")
				link, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID)
				if err != nil {
					t.Fatalf("get checkout link: %v", err)
				}
				webhooks := NewPaymentWebhookService(store)
				if _, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
					Provider:                  PaymentProviderStripe,
					ProviderEventID:           "evt_audit_parity_checkout_expired",
					ProviderIntentID:          review.StoredPaymentIntent.ProviderCheckoutSessionID,
					ProviderCheckoutSessionID: review.StoredPaymentIntent.ProviderCheckoutSessionID,
					ProviderPaymentIntentID:   review.StoredPaymentIntent.ProviderPaymentIntentID,
					EventType:                 "checkout.session.expired",
					Status:                    PaymentIntentCanceled,
				}); err != nil {
					t.Fatalf("ingest checkout expiration: %v", err)
				}
				if _, err := store.UpdateCheckoutLinkProviderSession(ctx, link.ID, link.ProviderCheckoutSessionID, time.Now().UTC().Add(-time.Hour)); err != nil {
					t.Fatalf("expire checkout link: %v", err)
				}
				return []domain.PaymentIntentID{review.StoredPaymentIntent.ID}
			},
		},
		{
			name: "retry_superseded_historical_attempt",
			setup: func(t *testing.T, ctx context.Context, store *memory.Store, checkout *CheckoutService, user domain.User) []domain.PaymentIntentID {
				first := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-retry", "Retry checkout audit parity.")
				updateParityPaymentStatus(t, ctx, store, first.StoredPaymentIntent.ID, domain.PaymentIntentCanceled)
				retry, err := checkout.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
				if err != nil {
					t.Fatalf("retry checkout: %v", err)
				}
				return []domain.PaymentIntentID{first.StoredPaymentIntent.ID, retry.StoredPaymentIntent.ID}
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store, checkoutLinks, checkout, user := newPaymentStatusParityHarness(t, ctx)
			paymentIDs := tc.setup(t, ctx, store, checkout, user)

			report, err := NewPaymentReadParityAuditService(store, checkoutLinks).Run(ctx, PaymentReadParityAuditOptions{})
			if err != nil {
				t.Fatalf("run parity audit: %v", err)
			}
			if report.HasMismatches() {
				t.Fatalf("mismatches = %#v", report.Mismatches)
			}
			if report.PaymentIntentsScanned != len(paymentIDs) {
				t.Fatalf("payment intents scanned = %d, want %d", report.PaymentIntentsScanned, len(paymentIDs))
			}
			if report.PaymentViewsCompared != len(paymentIDs) {
				t.Fatalf("payment views compared = %d, want %d", report.PaymentViewsCompared, len(paymentIDs))
			}
			if report.UsersScanned != 1 || report.LatestOpenCompared != 1 {
				t.Fatalf("users/latest-open compared = %d/%d, want 1/1", report.UsersScanned, report.LatestOpenCompared)
			}
			if tc.assertions != nil {
				tc.assertions(t, ctx, store, paymentIDs)
			}
		})
	}
}

func TestPaymentReadParityAuditReportsMismatches(t *testing.T) {
	ctx := context.Background()
	store, checkoutLinks, checkout, user := newPaymentStatusParityHarness(t, ctx)
	review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-mismatch", "Mismatch checkout audit parity.")
	attempt, err := store.GetPaymentAttemptByIdempotencyKey(ctx, user.ID, review.StoredPaymentIntent.IdempotencyKey)
	if err != nil {
		t.Fatalf("get attempt: %v", err)
	}
	if _, err := store.UpdatePaymentAttemptStatus(ctx, attempt.ID, domain.PaymentAttemptFailed, "", "forced_mismatch", "forced mismatch"); err != nil {
		t.Fatalf("force attempt mismatch: %v", err)
	}

	report, err := NewPaymentReadParityAuditService(store, checkoutLinks).Run(ctx, PaymentReadParityAuditOptions{})
	if err != nil {
		t.Fatalf("run parity audit: %v", err)
	}
	if !report.HasMismatches() {
		t.Fatal("expected mismatches")
	}
	if report.PaymentViewsCompared != 1 || report.PaymentIntentsScanned != 1 {
		t.Fatalf("counts = compared %d scanned %d, want 1/1", report.PaymentViewsCompared, report.PaymentIntentsScanned)
	}
	foundStateMismatch := false
	for _, mismatch := range report.Mismatches {
		if mismatch.Code == "field_mismatch" && mismatch.Field == "state" {
			foundStateMismatch = true
			break
		}
	}
	if !foundStateMismatch {
		t.Fatalf("mismatches = %#v, want state mismatch", report.Mismatches)
	}
}

func TestPaymentReadParityAuditDoesNotCreateMissingCheckoutLinks(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	checkoutLinks := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
	})
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_missing_link"})
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review := createParityCheckout(t, ctx, checkout, user.ID, "audit-parity-missing-link", "Missing checkout link audit parity.")

	if _, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("checkout link before audit error = %v, want not found", err)
	}
	report, err := NewPaymentReadParityAuditService(store, checkoutLinks).Run(ctx, PaymentReadParityAuditOptions{})
	if err != nil {
		t.Fatalf("run parity audit: %v", err)
	}
	if report.HasMismatches() {
		t.Fatalf("mismatches = %#v", report.Mismatches)
	}
	if _, err := store.GetCheckoutLinkByPaymentIntent(ctx, review.StoredPaymentIntent.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("checkout link after audit error = %v, want not found", err)
	}
}
