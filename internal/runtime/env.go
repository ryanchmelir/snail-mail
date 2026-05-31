package runtime

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strconv"
	"strings"

	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"

	addressvalidation "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
	pgstore "github.com/ryanchmelir/snail-mail/internal/storage/postgres"
)

type StoreHandle struct {
	Store storage.Store
	Name  string
	Close func() error
}

const devCheckoutLinkSecret = "snail-mail-dev-checkout-link-secret"

func CheckoutLinkConfigFromEnv() (app.CheckoutLinkConfig, error) {
	publicBaseURL := strings.TrimRight(String("SNAILMAIL_PUBLIC_BASE_URL", "http://127.0.0.1:23235"), "/")
	secret, explicitSecret := os.LookupEnv("SNAILMAIL_CHECKOUT_LINK_SECRET")
	secret = strings.TrimSpace(secret)
	if secret == "" {
		secret = devCheckoutLinkSecret
		explicitSecret = false
	}
	if checkoutLinkSecretGuardRequired(publicBaseURL) && (!explicitSecret || secret == devCheckoutLinkSecret) {
		return app.CheckoutLinkConfig{}, errors.New("SNAILMAIL_CHECKOUT_LINK_SECRET must be set to a non-development value outside local development")
	}
	return app.CheckoutLinkConfig{
		Secret:        secret,
		PublicBaseURL: publicBaseURL,
	}, nil
}

func checkoutLinkSecretGuardRequired(publicBaseURL string) bool {
	if productionLikeEnvironment() {
		return true
	}
	return !localPublicBaseURL(publicBaseURL)
}

func productionLikeEnvironment() bool {
	for _, key := range []string{"SNAILMAIL_ENV", "APP_ENV", "GO_ENV", "ENV"} {
		switch strings.ToLower(strings.TrimSpace(os.Getenv(key))) {
		case "prod", "production":
			return true
		}
	}
	return false
}

func localPublicBaseURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	host := strings.ToLower(u.Hostname())
	if host == "" {
		return false
	}
	switch host {
	case "localhost", "127.0.0.1", "::1":
		return true
	default:
		return strings.HasSuffix(host, ".localhost")
	}
}

func LoadEnv() error {
	var loadErr error
	for _, filename := range []string{".env.local", ".env"} {
		if _, err := os.Stat(filename); err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			loadErr = errors.Join(loadErr, err)
			continue
		}
		if err := godotenv.Load(filename); err != nil {
			loadErr = errors.Join(loadErr, err)
		}
	}
	return loadErr
}

func OpenStore(ctx context.Context) (StoreHandle, error) {
	backend := String("SNAILMAIL_STORAGE", "")
	databaseURL := String("SNAILMAIL_DATABASE_URL", String("DATABASE_URL", ""))
	if backend == "" {
		if databaseURL != "" {
			backend = "postgres"
		} else {
			backend = "memory"
		}
	}

	switch backend {
	case "memory":
		return StoreHandle{
			Store: memory.NewStore(),
			Name:  "memory",
			Close: func() error { return nil },
		}, nil
	case "postgres":
		if databaseURL == "" {
			return StoreHandle{}, errors.New("postgres storage requires SNAILMAIL_DATABASE_URL or DATABASE_URL")
		}
		db, err := sql.Open("pgx", databaseURL)
		if err != nil {
			return StoreHandle{}, err
		}
		if err := db.PingContext(ctx); err != nil {
			_ = db.Close()
			return StoreHandle{}, err
		}
		if Bool("SNAILMAIL_RUN_MIGRATIONS", true) {
			dir := String("SNAILMAIL_MIGRATIONS_DIR", "migrations")
			if err := pgstore.RunMigrations(ctx, db, dir); err != nil {
				_ = db.Close()
				return StoreHandle{}, err
			}
		}
		return StoreHandle{
			Store: pgstore.NewStore(db),
			Name:  "postgres",
			Close: db.Close,
		}, nil
	default:
		return StoreHandle{}, fmt.Errorf("unknown SNAILMAIL_STORAGE %q", backend)
	}
}

func PaymentProviderFromEnv() (app.PaymentProvider, string, error) {
	provider := strings.ToLower(String("SNAILMAIL_PAYMENT_PROVIDER", "fake"))
	switch provider {
	case "", "fake":
		return app.NewFakePaymentProvider(), "fake", nil
	case "stripe":
		secretKey := String("STRIPE_SECRET_KEY", "")
		if secretKey == "" {
			return nil, "", errors.New("stripe payments require STRIPE_SECRET_KEY")
		}
		publicBaseURL := strings.TrimRight(String("SNAILMAIL_PUBLIC_BASE_URL", "http://127.0.0.1:23235"), "/")
		successURL := String("STRIPE_CHECKOUT_SUCCESS_URL", publicBaseURL+"/payments/stripe/success?session_id={CHECKOUT_SESSION_ID}")
		cancelURL := String("STRIPE_CHECKOUT_CANCEL_URL", publicBaseURL+"/payments/stripe/cancel")
		return app.NewStripeCheckoutProvider(app.StripeCheckoutConfig{
			SecretKey:  secretKey,
			SuccessURL: successURL,
			CancelURL:  cancelURL,
			APIVersion: String("STRIPE_API_VERSION", ""),
			Branding: app.StripeCheckoutBranding{
				DisplayName:     String("STRIPE_CHECKOUT_BRANDING_DISPLAY_NAME", ""),
				BackgroundColor: String("STRIPE_CHECKOUT_BRANDING_BACKGROUND_COLOR", ""),
				ButtonColor:     String("STRIPE_CHECKOUT_BRANDING_BUTTON_COLOR", ""),
				BorderStyle:     String("STRIPE_CHECKOUT_BRANDING_BORDER_STYLE", ""),
				FontFamily:      String("STRIPE_CHECKOUT_BRANDING_FONT_FAMILY", ""),
			},
		}), "stripe", nil
	default:
		return nil, "", fmt.Errorf("unknown SNAILMAIL_PAYMENT_PROVIDER %q", provider)
	}
}

func PaymentReadModelFromEnv() (app.PaymentReadModel, string, error) {
	raw := String("SNAILMAIL_PAYMENT_READ_MODEL", "")
	readModel := app.NormalizePaymentReadModel(raw)
	if !readModel.Valid() {
		return "", "", fmt.Errorf("unknown SNAILMAIL_PAYMENT_READ_MODEL %q", raw)
	}
	return readModel, string(readModel), nil
}

func FulfillmentProviderFromEnv() (app.FulfillmentProvider, string, error) {
	provider := strings.ToLower(String("SNAILMAIL_FULFILLMENT_PROVIDER", "fake"))
	switch provider {
	case "", "fake":
		return app.NewFakeFulfillmentProvider(), "fake", nil
	case "lob":
		apiKey := String("LOB_API_KEY", "")
		if apiKey == "" {
			return nil, "", errors.New("lob fulfillment requires LOB_API_KEY")
		}
		returnName := String("SNAILMAIL_RETURN_NAME", "")
		returnAddress := String("SNAILMAIL_RETURN_ADDRESS", "")
		return app.NewLobFulfillmentProvider(app.LobConfig{
			APIKey:         apiKey,
			WebhookSecret:  String("LOB_WEBHOOK_SECRET", ""),
			BaseURL:        String("LOB_API_BASE_URL", ""),
			AllowLiveSends: Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false),
			ReturnName:     returnName,
			ReturnAddress:  domain.NewAddress(returnAddress),
		}), "lob", nil
	default:
		return nil, "", fmt.Errorf("unknown SNAILMAIL_FULFILLMENT_PROVIDER %q", provider)
	}
}

func AddressValidationProviderFromEnv() (addressvalidation.AddressValidationProvider, string, error) {
	provider := strings.ToLower(String("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "fake"))
	switch provider {
	case "", "fake":
		return addressvalidation.NewFakeProvider(), "fake", nil
	case "lob":
		apiKey := String("LOB_API_KEY", "")
		if apiKey == "" {
			return nil, "", errors.New("lob address validation requires LOB_API_KEY")
		}
		return addressvalidation.NewLobProvider(addressvalidation.LobConfig{
			APIKey:  apiKey,
			BaseURL: String("LOB_API_BASE_URL", ""),
		}), "lob", nil
	default:
		return nil, "", fmt.Errorf("unknown SNAILMAIL_ADDRESS_VALIDATION_PROVIDER %q", provider)
	}
}

func String(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		return v
	}
	return fallback
}

func Bool(key string, fallback bool) bool {
	v, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(v) == "" {
		return fallback
	}
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "on":
		return true
	case "0", "false", "no", "off":
		return false
	default:
		return fallback
	}
}

func CSV(key string) []string {
	raw := String(key, "")
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		out = append(out, part)
	}
	return out
}

func Int(key string, fallback int) int {
	if v, ok := os.LookupEnv(key); ok && v != "" {
		n, err := strconv.Atoi(v)
		if err == nil {
			return n
		}
	}
	return fallback
}
