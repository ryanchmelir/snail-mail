package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestStripePaymentProviderCreatesPaymentIntent(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodPost || r.URL.Path != "/v1/payment_intents" {
			t.Fatalf("request = %s %s, want POST /v1/payment_intents", r.Method, r.URL.Path)
		}
		key, password, ok := r.BasicAuth()
		if !ok || key != "sk_test_secret" || password != "" {
			t.Fatalf("basic auth key = %q, password = %q, ok = %v", key, password, ok)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "checkout-key" {
			t.Fatalf("idempotency key = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormValue(t, r, "amount", "348")
		assertFormValue(t, r, "currency", "usd")
		assertFormValue(t, r, "automatic_payment_methods[enabled]", "true")
		assertFormValue(t, r, "description", "stamps.sh letter")
		assertFormValue(t, r, "metadata[rendered_artifact_id]", "artifact_123")
		assertFormValue(t, r, "metadata[artifact_hash]", "hash_123")
		assertFormValue(t, r, "metadata[page_count]", "2")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"pi_test_123","status":"requires_payment_method","currency":"usd","amount":348}`))
	}))
	defer server.Close()

	provider := NewStripePaymentProvider("sk_test_secret")
	provider.BaseURL = server.URL

	intent, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "checkout-key",
		ArtifactID:     "artifact_123",
		ArtifactHash:   "hash_123",
		PageCount:      2,
	})
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	if !sawRequest {
		t.Fatal("server did not receive request")
	}
	if intent.ID != "pi_test_123" {
		t.Fatalf("intent id = %q", intent.ID)
	}
	if intent.ProviderPaymentIntentID != "pi_test_123" {
		t.Fatalf("provider payment intent id = %q", intent.ProviderPaymentIntentID)
	}
	if intent.Provider != PaymentProviderStripe {
		t.Fatalf("provider = %q, want %q", intent.Provider, PaymentProviderStripe)
	}
	if intent.Status != PaymentIntentRequiresPaymentMethod {
		t.Fatalf("status = %q, want %q", intent.Status, PaymentIntentRequiresPaymentMethod)
	}
	if intent.Amount.Currency != "USD" || intent.Amount.Cents != 348 {
		t.Fatalf("amount = %#v", intent.Amount)
	}
}

func TestStripePaymentProviderReturnsAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":{"type":"invalid_request_error","code":"api_key_invalid","message":"Invalid API Key provided"}}`))
	}))
	defer server.Close()

	provider := NewStripePaymentProvider("sk_test_secret")
	provider.BaseURL = server.URL

	_, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount: Money{Currency: "USD", Cents: 299},
	})
	var stripeErr StripeAPIError
	if !errors.As(err, &stripeErr) {
		t.Fatalf("error = %T %[1]v, want StripeAPIError", err)
	}
	if stripeErr.StatusCode != http.StatusUnauthorized || stripeErr.Code != "api_key_invalid" {
		t.Fatalf("stripe error = %#v", stripeErr)
	}
}

func assertFormValue(t *testing.T, r *http.Request, key, want string) {
	t.Helper()
	if got := r.PostForm.Get(key); got != want {
		t.Fatalf("form %s = %q, want %q", key, got, want)
	}
}

func assertFormMissing(t *testing.T, r *http.Request, key string) {
	t.Helper()
	if got := r.PostForm.Get(key); got != "" {
		t.Fatalf("form %s = %q, want empty", key, got)
	}
}
