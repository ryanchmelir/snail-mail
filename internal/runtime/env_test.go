package runtime

import (
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/app"
)

func TestPaymentProviderFromEnvDefaultsToFake(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_PROVIDER", "")
	t.Setenv("STRIPE_SECRET_KEY", "")

	provider, name, err := PaymentProviderFromEnv()
	if err != nil {
		t.Fatalf("payment provider: %v", err)
	}
	if name != "fake" {
		t.Fatalf("name = %q, want fake", name)
	}
	if _, ok := provider.(*app.FakePaymentProvider); !ok {
		t.Fatalf("provider = %T, want *app.FakePaymentProvider", provider)
	}
}

func TestPaymentProviderFromEnvBuildsStripeProvider(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_PROVIDER", "stripe")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_secret")

	provider, name, err := PaymentProviderFromEnv()
	if err != nil {
		t.Fatalf("payment provider: %v", err)
	}
	if name != "stripe" {
		t.Fatalf("name = %q, want stripe", name)
	}
	stripeProvider, ok := provider.(*app.StripeCheckoutProvider)
	if !ok {
		t.Fatalf("provider = %T, want *app.StripeCheckoutProvider", provider)
	}
	if stripeProvider.SecretKey != "sk_test_secret" {
		t.Fatalf("secret key not passed through")
	}
	if stripeProvider.SuccessURL != "http://127.0.0.1:23235/payments/stripe/success?session_id={CHECKOUT_SESSION_ID}" {
		t.Fatalf("success url = %q", stripeProvider.SuccessURL)
	}
}

func TestPaymentProviderFromEnvRequiresStripeSecret(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_PROVIDER", "stripe")
	t.Setenv("STRIPE_SECRET_KEY", "")

	_, _, err := PaymentProviderFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "stripe payments require STRIPE_SECRET_KEY" {
		t.Fatalf("error = %v", err)
	}
}
