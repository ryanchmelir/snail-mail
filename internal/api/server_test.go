package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestHealthz(t *testing.T) {
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/healthz", nil)

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if rec.Body.String() != "ok\n" {
		t.Fatalf("body = %q", rec.Body.String())
	}
}

func TestStripePaymentReturnPages(t *testing.T) {
	handler := NewHandler(memory.NewStore(), Options{})

	for _, tc := range []struct {
		path string
		want string
	}{
		{path: "/payments/stripe/success", want: "Payment received. You can return to the terminal.\n"},
		{path: "/payments/stripe/cancel", want: "Payment canceled. You can return to the terminal.\n"},
	} {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodGet, tc.path, nil)
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d", tc.path, rec.Code, http.StatusOK)
		}
		if rec.Body.String() != tc.want {
			t.Fatalf("%s body = %q", tc.path, rec.Body.String())
		}
	}
}

func TestStripeWebhookUpdatesPaymentIntent(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response stripeWebhookResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if !response.Received || response.Duplicate {
		t.Fatalf("response = %#v", response)
	}

	got, err := store.GetPaymentIntentByProviderIntent(context.Background(), app.PaymentProviderStripe, review.PaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if got.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("status = %s, want %s", got.Status, domain.PaymentIntentSucceeded)
	}
	letter, err := store.GetLetter(context.Background(), got.LetterID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", letter.State, domain.StatePaymentAuthorized)
	}
}

func TestStripeWebhookAcceptsCheckoutSessionEvents(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_checkout_000001","type":"checkout.session.completed","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"complete","payment_status":"paid","payment_intent":"` + review.PaymentIntent.ID + `"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	got, err := store.GetPaymentIntentByProviderIntent(context.Background(), app.PaymentProviderStripe, review.PaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if got.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("status = %s, want %s", got.Status, domain.PaymentIntentSucceeded)
	}
	if got.ProviderPaymentIntentID != review.PaymentIntent.ID {
		t.Fatalf("provider payment intent id = %q", got.ProviderPaymentIntentID)
	}
}

func TestStripeWebhookMarksDuplicateEvents(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)
	header := app.NewStripeSignatureHeader(secret, now, payload)
	handler := NewHandler(store, Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	})

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
		req.Header.Set("Stripe-Signature", header)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d status = %d, body = %s", i+1, rec.Code, rec.Body.String())
		}
		if i == 1 {
			var response stripeWebhookResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if !response.Duplicate {
				t.Fatalf("duplicate response = %#v", response)
			}
		}
	}
}

func TestStripeWebhookIgnoresUnsupportedSignedEvents(t *testing.T) {
	secret := "whsec_test"
	now := time.Unix(1_700_000_000, 0)
	handler := NewHandler(memory.NewStore(), Options{
		StripeWebhookSecret: secret,
		StripeNow:           func() time.Time { return now },
	})

	for _, payload := range [][]byte{
		[]byte(`{"id":"evt_customer_000001","type":"customer.created","data":{"object":{"id":"cus_123"}}}`),
		[]byte(`{"id":"evt_charge_000001","type":"charge.succeeded","data":{"object":{"id":"ch_123","status":"succeeded","payment_intent":"pi_123"}}}`),
	} {
		req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
		req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader(secret, now, payload))
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
		}
		var response stripeWebhookResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("decode response: %v", err)
		}
		if !response.Received || !response.Ignored || response.IgnoreReason != "unsupported_event" {
			t.Fatalf("response = %#v", response)
		}
	}
}

func TestStripeWebhookRejectsInvalidSignature(t *testing.T) {
	store := memory.NewStore()
	review := createStripeCheckout(t, store)
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)

	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(string(payload)))
	req.Header.Set("Stripe-Signature", app.NewStripeSignatureHeader("wrong", now, payload))
	rec := httptest.NewRecorder()

	NewHandler(store, Options{
		StripeWebhookSecret: "whsec_test",
		StripeNow:           func() time.Time { return now },
	}).ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusBadRequest)
	}
}

func TestStripeWebhookRequiresSecret(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/webhooks/stripe", strings.NewReader(`{}`))
	rec := httptest.NewRecorder()

	NewHandler(memory.NewStore(), Options{}).ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusServiceUnavailable)
	}
}

func createStripeCheckout(t *testing.T, store *memory.Store) app.CheckoutReview {
	t.Helper()
	ctx := context.Background()
	checkout := app.NewPersistentCheckoutService(
		store,
		app.DefaultPricingPolicy(),
		app.NewFakePaymentProviderFor(app.PaymentProviderStripe, "pi_stripe_fake"),
	)
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", app.DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from the Stripe webhook endpoint.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	return review
}
