package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"
)

func TestStripeCheckoutProviderCreatesHostedSession(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/v1/checkout/sessions" {
			t.Fatalf("request = %s %s, want POST /v1/checkout/sessions", r.Method, r.URL.Path)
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
		assertFormValue(t, r, "mode", "payment")
		assertFormValue(t, r, "success_url", "https://example.test/success?session_id={CHECKOUT_SESSION_ID}")
		assertFormValue(t, r, "cancel_url", "https://example.test/cancel")
		assertFormValue(t, r, "client_reference_id", "checkout-key")
		assertFormValue(t, r, "payment_method_types[0]", "card")
		assertFormMissing(t, r, "payment_method_types[1]")
		assertFormMissing(t, r, "automatic_payment_methods[enabled]")
		assertFormValue(t, r, "wallet_options[link][display]", "never")
		assertFormMissing(t, r, "customer_email")
		assertFormMissing(t, r, "payment_intent_data[receipt_email]")
		assertFormValue(t, r, "line_items[0][quantity]", "1")
		assertFormValue(t, r, "line_items[0][price_data][currency]", "usd")
		assertFormValue(t, r, "line_items[0][price_data][unit_amount]", "348")
		assertFormValue(t, r, "line_items[0][price_data][product_data][name]", "stamps.sh letter")
		assertFormValue(t, r, "line_items[0][price_data][product_data][description]", "2 page letter")
		assertFormMissing(t, r, "custom_text[submit][message]")
		productCopy := r.PostForm.Get("line_items[0][price_data][product_data][name]") + " " + r.PostForm.Get("line_items[0][price_data][product_data][description]")
		for _, internalTerm := range []string{"usps", "render", "lob"} {
			if strings.Contains(strings.ToLower(productCopy), internalTerm) {
				t.Fatalf("hosted checkout product copy = %q, must not expose %q", productCopy, internalTerm)
			}
		}
		assertFormValue(t, r, "metadata[rendered_artifact_id]", "artifact_123")
		assertFormValue(t, r, "payment_intent_data[metadata][artifact_hash]", "hash_123")

		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_123","status":"open","payment_status":"unpaid","payment_intent":"pi_test_123","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_123"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success?session_id={CHECKOUT_SESSION_ID}",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
	})

	intent, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "checkout-key",
		ArtifactID:     "artifact_123",
		ArtifactHash:   "hash_123",
		PageCount:      2,
	})
	if err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
	if intent.ID != "cs_test_123" {
		t.Fatalf("intent id = %q", intent.ID)
	}
	if intent.ProviderCheckoutSessionID != "cs_test_123" {
		t.Fatalf("checkout session id = %q", intent.ProviderCheckoutSessionID)
	}
	if intent.ProviderPaymentIntentID != "pi_test_123" {
		t.Fatalf("payment intent id = %q", intent.ProviderPaymentIntentID)
	}
	if intent.Provider != PaymentProviderStripe {
		t.Fatalf("provider = %q, want %q", intent.Provider, PaymentProviderStripe)
	}
	if intent.Status != PaymentIntentRequiresAction {
		t.Fatalf("status = %q, want %q", intent.Status, PaymentIntentRequiresAction)
	}
	if intent.CheckoutURL != "https://checkout.stripe.com/c/pay/cs_test_123" {
		t.Fatalf("checkout url = %q", intent.CheckoutURL)
	}
}

func TestStripeCheckoutProviderUsesRequestReturnURLs(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormValue(t, r, "success_url", "https://stamps.sh/pay/token/success")
		assertFormValue(t, r, "cancel_url", "https://stamps.sh/pay/token/cancel")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_override","status":"open","payment_status":"unpaid","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_override"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
	})

	if _, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "checkout-key",
		ArtifactHash:   "hash_123",
		PageCount:      1,
		SuccessURL:     "https://stamps.sh/pay/token/success",
		CancelURL:      "https://stamps.sh/pay/token/cancel",
	}); err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
}

func TestStripeCheckoutProviderSetsCustomerEmailWhenValid(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormValue(t, r, "customer_email", "ada@example.test")
		assertFormMissing(t, r, "payment_intent_data[receipt_email]")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_email","status":"open","payment_status":"unpaid","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_email"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
	})

	if _, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:        Money{Currency: "USD", Cents: 348},
		CustomerEmail: " ada@example.test ",
		ArtifactHash:  "hash_123",
		PageCount:     1,
	}); err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
}

func TestStripeCheckoutProviderOmitsInvalidCustomerEmail(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormMissing(t, r, "customer_email")
		assertFormMissing(t, r, "payment_intent_data[receipt_email]")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_invalid_email","status":"open","payment_status":"unpaid","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_invalid_email"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
	})

	if _, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:        Money{Currency: "USD", Cents: 348},
		CustomerEmail: "not an email",
		ArtifactHash:  "hash_123",
		PageCount:     1,
	}); err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
}

func TestStripeCheckoutProviderAddsPreviewCustomText(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormValue(t, r, "custom_text[submit][message]", "Letter Preview: [open preview](https://stamps.sh/pay/token/preview)")
		assertFormValue(t, r, "success_url", "https://stamps.sh/pay/token/success")
		assertFormValue(t, r, "cancel_url", "https://stamps.sh/pay/token/cancel")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_preview_text","status":"open","payment_status":"unpaid","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_preview_text"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
	})

	if _, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "checkout-key",
		ArtifactHash:   "hash_123",
		PageCount:      1,
		SuccessURL:     "https://stamps.sh/pay/token/success",
		CancelURL:      "https://stamps.sh/pay/token/cancel",
		PreviewURL:     "https://stamps.sh/pay/token/preview",
	}); err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
}

func TestStripeCheckoutProviderAppliesHostedBranding(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Stripe-Version"); got != "2025-09-30.clover" {
			t.Fatalf("stripe version = %q", got)
		}
		if err := r.ParseForm(); err != nil {
			t.Fatalf("parse form: %v", err)
		}
		assertFormValue(t, r, "branding_settings[display_name]", "stamps.sh")
		assertFormValue(t, r, "branding_settings[background_color]", "#050505")
		assertFormValue(t, r, "branding_settings[button_color]", "#e5483e")
		assertFormValue(t, r, "branding_settings[border_style]", "rectangular")
		assertFormValue(t, r, "branding_settings[font_family]", "inconsolata")
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cs_test_branding","status":"open","payment_status":"unpaid","currency":"usd","amount_total":348,"url":"https://checkout.stripe.com/c/pay/cs_test_branding"}`))
	}))
	defer server.Close()

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  "sk_test_secret",
		SuccessURL: "https://example.test/success",
		CancelURL:  "https://example.test/cancel",
		BaseURL:    server.URL,
		APIVersion: "2025-09-30.clover",
		Branding: StripeCheckoutBranding{
			DisplayName:     "stamps.sh",
			BackgroundColor: "#050505",
			ButtonColor:     "#e5483e",
			BorderStyle:     "rectangular",
			FontFamily:      "inconsolata",
		},
	})

	if _, err := provider.CreatePaymentIntent(context.Background(), PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "checkout-branding-key",
		ArtifactHash:   "hash_123",
		PageCount:      1,
	}); err != nil {
		t.Fatalf("create checkout session: %v", err)
	}
}

func TestStripeCheckoutProviderLiveSmoke(t *testing.T) {
	if os.Getenv("SNAILMAIL_STRIPE_LIVE_SMOKE") != "true" {
		t.Skip("set SNAILMAIL_STRIPE_LIVE_SMOKE=true to create a Stripe test-mode Checkout Session")
	}
	secretKey := os.Getenv("STRIPE_SECRET_KEY")
	if secretKey == "" {
		t.Skip("STRIPE_SECRET_KEY is required for live smoke testing")
	}

	provider := NewStripeCheckoutProvider(StripeCheckoutConfig{
		SecretKey:  secretKey,
		SuccessURL: "http://127.0.0.1:23235/payments/stripe/success?session_id={CHECKOUT_SESSION_ID}",
		CancelURL:  "http://127.0.0.1:23235/payments/stripe/cancel",
	})

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	intent, err := provider.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:         Money{Currency: "USD", Cents: 348},
		IdempotencyKey: "stripe-live-smoke-" + time.Now().UTC().Format("20060102T150405.000000000Z"),
		ArtifactID:     "artifact_live_smoke",
		ArtifactHash:   "hash_live_smoke",
		PageCount:      1,
	})
	if err != nil {
		t.Fatalf("create live checkout session: %v", err)
	}
	if intent.Provider != PaymentProviderStripe {
		t.Fatalf("provider = %q, want %q", intent.Provider, PaymentProviderStripe)
	}
	if intent.ProviderCheckoutSessionID == "" {
		t.Fatal("checkout session id should be returned")
	}
	if intent.CheckoutURL == "" {
		t.Fatal("checkout url should be returned")
	}
	if intent.Amount.Cents != 348 || intent.Amount.Currency != "USD" {
		t.Fatalf("amount = %#v", intent.Amount)
	}
}
