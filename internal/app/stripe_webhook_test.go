package app

import (
	"errors"
	"testing"
	"time"
)

func TestStripeWebhookVerifierAcceptsValidSignature(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","status":"succeeded"}}}`)
	now := time.Unix(1_700_000_000, 0)
	header := NewStripeSignatureHeader("whsec_test", now, payload)

	verifier := StripeWebhookVerifier{
		Secret: "whsec_test",
		Now:    func() time.Time { return now },
	}
	if err := verifier.Verify(payload, header); err != nil {
		t.Fatalf("verify signature: %v", err)
	}
}

func TestStripeWebhookVerifierRejectsBadSignature(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","status":"succeeded"}}}`)
	now := time.Unix(1_700_000_000, 0)
	header := NewStripeSignatureHeader("whsec_test", now, payload)

	verifier := StripeWebhookVerifier{
		Secret: "wrong",
		Now:    func() time.Time { return now },
	}
	if err := verifier.Verify(payload, header); !errors.Is(err, ErrWebhookSignatureInvalid) {
		t.Fatalf("error = %v, want ErrWebhookSignatureInvalid", err)
	}
}

func TestStripeWebhookVerifierRejectsOldTimestamp(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","status":"succeeded"}}}`)
	now := time.Unix(1_700_000_000, 0)
	header := NewStripeSignatureHeader("whsec_test", now.Add(-10*time.Minute), payload)

	verifier := StripeWebhookVerifier{
		Secret:    "whsec_test",
		Tolerance: 5 * time.Minute,
		Now:       func() time.Time { return now },
	}
	if err := verifier.Verify(payload, header); !errors.Is(err, ErrWebhookSignatureInvalid) {
		t.Fatalf("error = %v, want ErrWebhookSignatureInvalid", err)
	}
}

func TestParseStripePaymentWebhookMapsSucceededIntent(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"payment_intent.succeeded","data":{"object":{"id":"pi_1","status":"succeeded"}}}`)

	event, err := ParseStripePaymentWebhook(payload)
	if err != nil {
		t.Fatalf("parse stripe webhook: %v", err)
	}

	if event.Provider != PaymentProviderStripe {
		t.Fatalf("provider = %q, want %q", event.Provider, PaymentProviderStripe)
	}
	if event.ProviderEventID != "evt_1" {
		t.Fatalf("event id = %q", event.ProviderEventID)
	}
	if event.ProviderIntentID != "pi_1" {
		t.Fatalf("intent id = %q", event.ProviderIntentID)
	}
	if event.ProviderPaymentIntentID != "pi_1" {
		t.Fatalf("provider payment intent id = %q", event.ProviderPaymentIntentID)
	}
	if event.Status != PaymentIntentSucceeded {
		t.Fatalf("status = %q, want %q", event.Status, PaymentIntentSucceeded)
	}
}

func TestParseStripePaymentWebhookMapsRequiresCaptureAsAuthorized(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"payment_intent.amount_capturable_updated","data":{"object":{"id":"pi_1","status":"requires_capture"}}}`)

	event, err := ParseStripePaymentWebhook(payload)
	if err != nil {
		t.Fatalf("parse stripe webhook: %v", err)
	}
	if event.Status != PaymentIntentAuthorized {
		t.Fatalf("status = %q, want %q", event.Status, PaymentIntentAuthorized)
	}
}

func TestParseStripeCheckoutSessionCompleted(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.completed","data":{"object":{"id":"cs_test_1","status":"complete","payment_status":"paid","payment_intent":"pi_1"}}}`)

	event, err := ParseStripePaymentWebhook(payload)
	if err != nil {
		t.Fatalf("parse stripe webhook: %v", err)
	}
	if event.ProviderIntentID != "cs_test_1" {
		t.Fatalf("provider intent id = %q", event.ProviderIntentID)
	}
	if event.ProviderCheckoutSessionID != "cs_test_1" {
		t.Fatalf("checkout session id = %q", event.ProviderCheckoutSessionID)
	}
	if event.ProviderPaymentIntentID != "pi_1" {
		t.Fatalf("provider payment intent id = %q", event.ProviderPaymentIntentID)
	}
	if event.Status != PaymentIntentSucceeded {
		t.Fatalf("status = %q, want %q", event.Status, PaymentIntentSucceeded)
	}
}

func TestParseStripeCheckoutSessionExpired(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"checkout.session.expired","data":{"object":{"id":"cs_test_1","status":"expired","payment_status":"unpaid"}}}`)

	event, err := ParseStripePaymentWebhook(payload)
	if err != nil {
		t.Fatalf("parse stripe webhook: %v", err)
	}
	if event.Status != PaymentIntentCanceled {
		t.Fatalf("status = %q, want %q", event.Status, PaymentIntentCanceled)
	}
}

func TestParseStripePaymentWebhookRejectsChargeEvents(t *testing.T) {
	payload := []byte(`{"id":"evt_1","type":"charge.succeeded","data":{"object":{"id":"ch_1","status":"succeeded","payment_intent":"pi_1"}}}`)

	_, err := ParseStripePaymentWebhook(payload)
	if !errors.Is(err, ErrWebhookEventUnsupported) {
		t.Fatalf("error = %v, want ErrWebhookEventUnsupported", err)
	}
}
