package runtime

import (
	"os"
	"path/filepath"
	"testing"

	addressvalidation "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/app"
)

func TestLoadEnvPrefersEnvLocalOverEnv(t *testing.T) {
	dir := t.TempDir()
	key := "SNAILMAIL_LOADENV_TEST_KEY"
	localOnlyKey := "SNAILMAIL_LOADENV_LOCAL_ONLY"
	_ = os.Unsetenv(key)
	_ = os.Unsetenv(localOnlyKey)
	t.Cleanup(func() {
		_ = os.Unsetenv(key)
		_ = os.Unsetenv(localOnlyKey)
	})
	if err := os.WriteFile(filepath.Join(dir, ".env.local"), []byte(key+"=local\n"+localOnlyKey+"=present\n"), 0o600); err != nil {
		t.Fatalf("write .env.local: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte(key+"=env\n"), 0o600); err != nil {
		t.Fatalf("write .env: %v", err)
	}
	chdir(t, dir)

	if err := LoadEnv(); err != nil {
		t.Fatalf("load env: %v", err)
	}
	if got := os.Getenv(key); got != "local" {
		t.Fatalf("%s = %q, want local", key, got)
	}
	if got := os.Getenv(localOnlyKey); got != "present" {
		t.Fatalf("%s = %q, want present", localOnlyKey, got)
	}
}

func TestLoadEnvAllowsMissingFiles(t *testing.T) {
	chdir(t, t.TempDir())
	if err := LoadEnv(); err != nil {
		t.Fatalf("load env with no files: %v", err)
	}
}

func chdir(t *testing.T, dir string) {
	t.Helper()
	previous, err := os.Getwd()
	if err != nil {
		t.Fatalf("get cwd: %v", err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatalf("chdir: %v", err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(previous); err != nil {
			t.Fatalf("restore cwd: %v", err)
		}
	})
}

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

func TestCheckoutLinkConfigFromEnv(t *testing.T) {
	t.Setenv("SNAILMAIL_PUBLIC_BASE_URL", "https://stamps.sh/")
	t.Setenv("SNAILMAIL_CHECKOUT_LINK_SECRET", "secret")

	config, err := CheckoutLinkConfigFromEnv()
	if err != nil {
		t.Fatalf("checkout link config: %v", err)
	}
	if config.PublicBaseURL != "https://stamps.sh" {
		t.Fatalf("public base url = %q", config.PublicBaseURL)
	}
	if config.Secret != "secret" {
		t.Fatalf("secret not passed through")
	}
}

func TestCheckoutLinkConfigAllowsDevFallbackOnlyForLocalBaseURL(t *testing.T) {
	t.Setenv("SNAILMAIL_PUBLIC_BASE_URL", "http://127.0.0.1:23235")
	t.Setenv("SNAILMAIL_CHECKOUT_LINK_SECRET", "")
	t.Setenv("SNAILMAIL_ENV", "")
	t.Setenv("APP_ENV", "")
	t.Setenv("GO_ENV", "")
	t.Setenv("ENV", "")

	config, err := CheckoutLinkConfigFromEnv()
	if err != nil {
		t.Fatalf("checkout link config: %v", err)
	}
	if config.Secret != devCheckoutLinkSecret {
		t.Fatalf("secret = %q, want dev fallback", config.Secret)
	}
}

func TestCheckoutLinkConfigRejectsDevFallbackForNonLocalBaseURL(t *testing.T) {
	for _, publicBaseURL := range []string{"https://stamps.sh", "stamps.sh"} {
		t.Run(publicBaseURL, func(t *testing.T) {
			t.Setenv("SNAILMAIL_PUBLIC_BASE_URL", publicBaseURL)
			t.Setenv("SNAILMAIL_CHECKOUT_LINK_SECRET", "")
			t.Setenv("SNAILMAIL_ENV", "")
			t.Setenv("APP_ENV", "")
			t.Setenv("GO_ENV", "")
			t.Setenv("ENV", "")

			_, err := CheckoutLinkConfigFromEnv()
			if err == nil {
				t.Fatal("expected error")
			}
			if err.Error() != "SNAILMAIL_CHECKOUT_LINK_SECRET must be set to a non-development value outside local development" {
				t.Fatalf("error = %v", err)
			}
		})
	}
}

func TestCheckoutLinkConfigRejectsDevFallbackForProductionEnv(t *testing.T) {
	t.Setenv("SNAILMAIL_PUBLIC_BASE_URL", "http://127.0.0.1:23235")
	t.Setenv("SNAILMAIL_CHECKOUT_LINK_SECRET", devCheckoutLinkSecret)
	t.Setenv("SNAILMAIL_ENV", "production")

	_, err := CheckoutLinkConfigFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestPaymentProviderFromEnvBuildsStripeProvider(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_PROVIDER", "stripe")
	t.Setenv("STRIPE_SECRET_KEY", "sk_test_secret")
	t.Setenv("STRIPE_API_VERSION", "2025-09-30.clover")
	t.Setenv("STRIPE_CHECKOUT_BRANDING_DISPLAY_NAME", "stamps.sh")
	t.Setenv("STRIPE_CHECKOUT_BRANDING_BACKGROUND_COLOR", "#050505")
	t.Setenv("STRIPE_CHECKOUT_BRANDING_BUTTON_COLOR", "#e5483e")
	t.Setenv("STRIPE_CHECKOUT_BRANDING_BORDER_STYLE", "rectangular")
	t.Setenv("STRIPE_CHECKOUT_BRANDING_FONT_FAMILY", "inconsolata")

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
	if stripeProvider.APIVersion != "2025-09-30.clover" {
		t.Fatalf("api version = %q", stripeProvider.APIVersion)
	}
	if stripeProvider.Branding.DisplayName != "stamps.sh" ||
		stripeProvider.Branding.BackgroundColor != "#050505" ||
		stripeProvider.Branding.ButtonColor != "#e5483e" ||
		stripeProvider.Branding.BorderStyle != "rectangular" ||
		stripeProvider.Branding.FontFamily != "inconsolata" {
		t.Fatalf("branding config = %#v", stripeProvider.Branding)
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

func TestPaymentReadModelFromEnvDefaultsToLegacy(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_READ_MODEL", "")

	readModel, name, err := PaymentReadModelFromEnv()
	if err != nil {
		t.Fatalf("payment read model: %v", err)
	}
	if readModel != app.PaymentReadModelLegacy || name != "legacy" {
		t.Fatalf("read model = %q/%q, want legacy", readModel, name)
	}
}

func TestPaymentReadModelFromEnvBuildsOrderAttemptReader(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_READ_MODEL", "order_attempt")

	readModel, name, err := PaymentReadModelFromEnv()
	if err != nil {
		t.Fatalf("payment read model: %v", err)
	}
	if readModel != app.PaymentReadModelOrderAttempt || name != "order_attempt" {
		t.Fatalf("read model = %q/%q, want order_attempt", readModel, name)
	}
}

func TestPaymentReadModelFromEnvRejectsUnknownValue(t *testing.T) {
	t.Setenv("SNAILMAIL_PAYMENT_READ_MODEL", "mailbox")

	_, _, err := PaymentReadModelFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != `unknown SNAILMAIL_PAYMENT_READ_MODEL "mailbox"` {
		t.Fatalf("error = %v", err)
	}
}

func TestFulfillmentProviderFromEnvDefaultsToFake(t *testing.T) {
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "")
	t.Setenv("LOB_API_KEY", "")

	provider, name, err := FulfillmentProviderFromEnv()
	if err != nil {
		t.Fatalf("fulfillment provider: %v", err)
	}
	if name != "fake" {
		t.Fatalf("name = %q, want fake", name)
	}
	if _, ok := provider.(*app.FakeFulfillmentProvider); !ok {
		t.Fatalf("provider = %T, want *app.FakeFulfillmentProvider", provider)
	}
}

func TestFulfillmentProviderFromEnvBuildsLobProvider(t *testing.T) {
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_WEBHOOK_SECRET", "lob_whsec")
	t.Setenv("LOB_API_BASE_URL", "http://127.0.0.1:9999")
	t.Setenv("SNAILMAIL_RETURN_NAME", "Snail Mail")
	t.Setenv("SNAILMAIL_RETURN_ADDRESS", "1 Return Way\nNew York, NY 10001")
	t.Setenv("SNAILMAIL_FULFILLMENT_LIVE_SENDS", "false")

	provider, name, err := FulfillmentProviderFromEnv()
	if err != nil {
		t.Fatalf("fulfillment provider: %v", err)
	}
	if name != "lob" {
		t.Fatalf("name = %q, want lob", name)
	}
	lobProvider, ok := provider.(*app.LobFulfillmentProvider)
	if !ok {
		t.Fatalf("provider = %T, want *app.LobFulfillmentProvider", provider)
	}
	if lobProvider.APIKey != "test_lob_key" || lobProvider.WebhookSecret != "lob_whsec" {
		t.Fatalf("lob provider config not passed through")
	}
	if lobProvider.BaseURL != "http://127.0.0.1:9999" {
		t.Fatalf("lob base url = %q", lobProvider.BaseURL)
	}
	if lobProvider.AllowLiveSends {
		t.Fatal("live sends should default false")
	}
}

func TestFulfillmentProviderFromEnvRequiresLobAPIKey(t *testing.T) {
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "")

	_, _, err := FulfillmentProviderFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "lob fulfillment requires LOB_API_KEY" {
		t.Fatalf("error = %v", err)
	}
}

func TestAddressValidationProviderFromEnvDefaultsToFake(t *testing.T) {
	t.Setenv("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "")

	provider, name, err := AddressValidationProviderFromEnv()
	if err != nil {
		t.Fatalf("address validation provider: %v", err)
	}
	if name != "fake" {
		t.Fatalf("name = %q, want fake", name)
	}
	if _, ok := provider.(*addressvalidation.FakeProvider); !ok {
		t.Fatalf("provider = %T, want *address.FakeProvider", provider)
	}
}

func TestAddressValidationProviderFromEnvBuildsLobProvider(t *testing.T) {
	t.Setenv("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", "http://127.0.0.1:9999")

	provider, name, err := AddressValidationProviderFromEnv()
	if err != nil {
		t.Fatalf("address validation provider: %v", err)
	}
	if name != "lob" {
		t.Fatalf("name = %q, want lob", name)
	}
	lobProvider, ok := provider.(*addressvalidation.LobProvider)
	if !ok {
		t.Fatalf("provider = %T, want *address.LobProvider", provider)
	}
	if lobProvider.APIKey != "test_lob_key" || lobProvider.BaseURL != "http://127.0.0.1:9999" {
		t.Fatalf("lob provider config not passed through")
	}
}

func TestAddressValidationProviderFromEnvRequiresLobAPIKey(t *testing.T) {
	t.Setenv("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "")

	_, _, err := AddressValidationProviderFromEnv()
	if err == nil {
		t.Fatal("expected error")
	}
	if err.Error() != "lob address validation requires LOB_API_KEY" {
		t.Fatalf("error = %v", err)
	}
}
