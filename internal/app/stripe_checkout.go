package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type StripeCheckoutConfig struct {
	SecretKey  string
	SuccessURL string
	CancelURL  string
	BaseURL    string
	APIVersion string
	Branding   StripeCheckoutBranding
	HTTPClient *http.Client
}

type StripeCheckoutBranding struct {
	DisplayName     string
	BackgroundColor string
	ButtonColor     string
	BorderStyle     string
	FontFamily      string
}

type StripeCheckoutProvider struct {
	SecretKey  string
	SuccessURL string
	CancelURL  string
	BaseURL    string
	APIVersion string
	Branding   StripeCheckoutBranding
	HTTPClient *http.Client
}

func NewStripeCheckoutProvider(config StripeCheckoutConfig) *StripeCheckoutProvider {
	return &StripeCheckoutProvider{
		SecretKey:  config.SecretKey,
		SuccessURL: config.SuccessURL,
		CancelURL:  config.CancelURL,
		BaseURL:    config.BaseURL,
		APIVersion: config.APIVersion,
		Branding:   config.Branding,
		HTTPClient: defaultStripeHTTPClient(config.HTTPClient),
	}
}

func (p *StripeCheckoutProvider) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	successURL := strings.TrimSpace(request.SuccessURL)
	if successURL == "" {
		successURL = p.SuccessURL
	}
	cancelURL := strings.TrimSpace(request.CancelURL)
	if cancelURL == "" {
		cancelURL = p.CancelURL
	}
	if strings.TrimSpace(p.SecretKey) == "" || request.Amount.Cents <= 0 || request.Amount.Currency == "" || successURL == "" || cancelURL == "" {
		return PaymentIntent{}, storage.ErrInvalidArgument
	}

	form := url.Values{}
	form.Set("mode", "payment")
	form.Set("success_url", successURL)
	form.Set("cancel_url", cancelURL)
	form.Set("client_reference_id", request.IdempotencyKey)
	setStripeFormIfValidEmail(form, "customer_email", request.CustomerEmail)
	form.Set("payment_method_types[0]", "card")
	form.Set("wallet_options[link][display]", "never")
	form.Set("line_items[0][quantity]", "1")
	form.Set("line_items[0][price_data][currency]", strings.ToLower(request.Amount.Currency))
	form.Set("line_items[0][price_data][unit_amount]", strconv.Itoa(request.Amount.Cents))
	form.Set("line_items[0][price_data][product_data][name]", "stamps.sh letter")
	form.Set("line_items[0][price_data][product_data][description]", checkoutDescription(request.PageCount))
	setStripeCheckoutPreviewText(form, request.PreviewURL)
	setStripeMetadata(form, "metadata", request)
	setStripeMetadata(form, "payment_intent_data[metadata]", request)
	setStripeCheckoutBranding(form, p.Branding)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(stripeBaseURL(p.BaseURL), "/")+"/v1/checkout/sessions", strings.NewReader(form.Encode()))
	if err != nil {
		return PaymentIntent{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if apiVersion := strings.TrimSpace(p.APIVersion); apiVersion != "" {
		req.Header.Set("Stripe-Version", apiVersion)
	}
	req.SetBasicAuth(strings.TrimSpace(p.SecretKey), "")
	if request.IdempotencyKey != "" {
		req.Header.Set("Idempotency-Key", request.IdempotencyKey)
	}

	resp, err := p.httpClient().Do(req)
	if err != nil {
		return PaymentIntent{}, err
	}
	defer resp.Body.Close()

	body, err := readStripeBody(resp.Body)
	if err != nil {
		return PaymentIntent{}, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return PaymentIntent{}, parseStripeAPIError(resp.StatusCode, body)
	}

	var out stripeCheckoutSessionResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return PaymentIntent{}, err
	}
	if out.ID == "" || out.URL == "" {
		return PaymentIntent{}, storage.ErrInvalidArgument
	}
	status, err := stripeCheckoutPaymentStatus("", out.Status, out.PaymentStatus)
	if err != nil {
		return PaymentIntent{}, err
	}
	currency := strings.ToUpper(out.Currency)
	if currency == "" {
		currency = request.Amount.Currency
	}
	amount := out.AmountTotal
	if amount == 0 {
		amount = request.Amount.Cents
	}
	var expiresAt time.Time
	if out.ExpiresAt > 0 {
		expiresAt = time.Unix(out.ExpiresAt, 0).UTC()
	}

	return PaymentIntent{
		ID:                        out.ID,
		Provider:                  PaymentProviderStripe,
		ProviderCheckoutSessionID: out.ID,
		ProviderPaymentIntentID:   out.PaymentIntent,
		CheckoutURL:               out.URL,
		CheckoutExpiresAt:         expiresAt,
		Amount:                    Money{Currency: currency, Cents: amount},
		Status:                    status,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}

func (p *StripeCheckoutProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return http.DefaultClient
}

func (p *StripeCheckoutProvider) PaymentProviderName() string {
	return PaymentProviderStripe
}

func defaultStripeHTTPClient(client *http.Client) *http.Client {
	if client != nil {
		return client
	}
	return &http.Client{Timeout: 10 * time.Second}
}

func checkoutDescription(pageCount int) string {
	if pageCount == 1 {
		return "1 page letter"
	}
	if pageCount > 1 {
		return strconv.Itoa(pageCount) + " page letter"
	}
	return "letter"
}

func setStripeMetadata(form url.Values, prefix string, request PaymentIntentRequest) {
	if request.ArtifactID != "" {
		form.Set(prefix+"[rendered_artifact_id]", request.ArtifactID)
	}
	if request.ArtifactHash != "" {
		form.Set(prefix+"[artifact_hash]", request.ArtifactHash)
	}
	if request.PageCount > 0 {
		form.Set(prefix+"[page_count]", strconv.Itoa(request.PageCount))
	}
}

func setStripeCheckoutBranding(form url.Values, branding StripeCheckoutBranding) {
	setStripeFormIfNotEmpty(form, "branding_settings[display_name]", branding.DisplayName)
	setStripeFormIfNotEmpty(form, "branding_settings[background_color]", branding.BackgroundColor)
	setStripeFormIfNotEmpty(form, "branding_settings[button_color]", branding.ButtonColor)
	setStripeFormIfNotEmpty(form, "branding_settings[border_style]", branding.BorderStyle)
	setStripeFormIfNotEmpty(form, "branding_settings[font_family]", branding.FontFamily)
}

func setStripeCheckoutPreviewText(form url.Values, previewURL string) {
	previewURL = strings.TrimSpace(previewURL)
	if previewURL == "" {
		return
	}
	form.Set("custom_text[submit][message]", "Letter Preview: [open preview]("+previewURL+")")
}

func setStripeFormIfNotEmpty(form url.Values, key, value string) {
	if value = strings.TrimSpace(value); value != "" {
		form.Set(key, value)
	}
}

func setStripeFormIfValidEmail(form url.Values, key, value string) {
	if email := stripeCustomerEmail(value); email != "" {
		form.Set(key, email)
	}
}

func stripeCustomerEmail(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || strings.ContainsAny(value, "\r\n") || len(value) > 320 {
		return ""
	}
	address, err := mail.ParseAddress(value)
	if err != nil || strings.TrimSpace(address.Name) != "" || address.Address != value {
		return ""
	}
	if !strings.Contains(address.Address, "@") {
		return ""
	}
	return address.Address
}

func stripeCheckoutPaymentStatus(eventType, sessionStatus, paymentStatus string) (PaymentIntentStatus, error) {
	switch eventType {
	case "checkout.session.async_payment_succeeded":
		return PaymentIntentSucceeded, nil
	case "checkout.session.async_payment_failed":
		return PaymentIntentFailed, nil
	case "checkout.session.expired":
		return PaymentIntentCanceled, nil
	}

	switch paymentStatus {
	case "paid", "no_payment_required":
		return PaymentIntentSucceeded, nil
	case "unpaid":
		if sessionStatus == "complete" {
			return PaymentIntentProcessing, nil
		}
		if sessionStatus == "expired" {
			return PaymentIntentCanceled, nil
		}
		return PaymentIntentRequiresAction, nil
	default:
		if sessionStatus == "open" {
			return PaymentIntentRequiresAction, nil
		}
		if sessionStatus == "expired" {
			return PaymentIntentCanceled, nil
		}
		return "", ErrWebhookEventUnsupported
	}
}

type stripeCheckoutSessionResponse struct {
	ID            string `json:"id"`
	Status        string `json:"status"`
	PaymentStatus string `json:"payment_status"`
	PaymentIntent string `json:"payment_intent"`
	Currency      string `json:"currency"`
	AmountTotal   int    `json:"amount_total"`
	URL           string `json:"url"`
	ExpiresAt     int64  `json:"expires_at"`
}
