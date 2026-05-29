package runtime

import (
	"os"
	"path/filepath"
	"testing"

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
