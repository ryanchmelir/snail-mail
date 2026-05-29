package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const stripeAPIBaseURL = "https://api.stripe.com"

type StripePaymentProvider struct {
	SecretKey  string
	BaseURL    string
	HTTPClient *http.Client
}

type StripeAPIError struct {
	StatusCode int
	Type       string
	Code       string
	Message    string
}

func (e StripeAPIError) Error() string {
	if e.Message != "" {
		return fmt.Sprintf("stripe api error (%d): %s", e.StatusCode, e.Message)
	}
	return fmt.Sprintf("stripe api error (%d)", e.StatusCode)
}

func NewStripePaymentProvider(secretKey string) *StripePaymentProvider {
	return &StripePaymentProvider{
		SecretKey:  secretKey,
		BaseURL:    stripeAPIBaseURL,
		HTTPClient: defaultStripeHTTPClient(nil),
	}
}

func (p *StripePaymentProvider) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	if strings.TrimSpace(p.SecretKey) == "" || request.Amount.Cents <= 0 || request.Amount.Currency == "" {
		return PaymentIntent{}, storage.ErrInvalidArgument
	}

	form := url.Values{}
	form.Set("amount", strconv.Itoa(request.Amount.Cents))
	form.Set("currency", strings.ToLower(request.Amount.Currency))
	form.Set("automatic_payment_methods[enabled]", "true")
	form.Set("description", "snail-mail letter")
	if request.ArtifactID != "" {
		form.Set("metadata[rendered_artifact_id]", request.ArtifactID)
	}
	if request.ArtifactHash != "" {
		form.Set("metadata[artifact_hash]", request.ArtifactHash)
	}
	if request.PageCount > 0 {
		form.Set("metadata[page_count]", strconv.Itoa(request.PageCount))
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(stripeBaseURL(p.BaseURL), "/")+"/v1/payment_intents", strings.NewReader(form.Encode()))
	if err != nil {
		return PaymentIntent{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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

	var out stripePaymentIntentResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return PaymentIntent{}, err
	}
	if out.ID == "" || out.Status == "" {
		return PaymentIntent{}, storage.ErrInvalidArgument
	}
	status, err := stripeProviderPaymentStatus(out.Status)
	if err != nil {
		return PaymentIntent{}, err
	}
	currency := strings.ToUpper(out.Currency)
	if currency == "" {
		currency = request.Amount.Currency
	}
	amount := out.Amount
	if amount == 0 {
		amount = request.Amount.Cents
	}

	return PaymentIntent{
		ID:                      out.ID,
		Provider:                PaymentProviderStripe,
		ProviderPaymentIntentID: out.ID,
		Amount:                  Money{Currency: currency, Cents: amount},
		Status:                  status,
		ArtifactHash:            request.ArtifactHash,
		PageCount:               request.PageCount,
	}, nil
}

func (p *StripePaymentProvider) httpClient() *http.Client {
	if p.HTTPClient != nil {
		return p.HTTPClient
	}
	return http.DefaultClient
}

func stripeBaseURL(baseURL string) string {
	if baseURL != "" {
		return baseURL
	}
	return stripeAPIBaseURL
}

func readStripeBody(body io.Reader) ([]byte, error) {
	return io.ReadAll(io.LimitReader(body, 1<<20))
}

func parseStripeAPIError(statusCode int, body []byte) error {
	var payload struct {
		Error struct {
			Type    string `json:"type"`
			Code    string `json:"code"`
			Message string `json:"message"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &payload); err != nil {
		return StripeAPIError{StatusCode: statusCode, Message: strings.TrimSpace(string(body))}
	}
	return StripeAPIError{
		StatusCode: statusCode,
		Type:       payload.Error.Type,
		Code:       payload.Error.Code,
		Message:    payload.Error.Message,
	}
}

func stripeProviderPaymentStatus(status string) (PaymentIntentStatus, error) {
	switch status {
	case "requires_payment_method":
		return PaymentIntentRequiresPaymentMethod, nil
	case "requires_confirmation":
		return PaymentIntentRequiresConfirmation, nil
	case "requires_action":
		return PaymentIntentRequiresAction, nil
	case "requires_capture":
		return PaymentIntentAuthorized, nil
	case "processing":
		return PaymentIntentProcessing, nil
	case "succeeded":
		return PaymentIntentSucceeded, nil
	case "canceled":
		return PaymentIntentCanceled, nil
	default:
		return "", errors.New("unsupported stripe payment intent status")
	}
}

type stripePaymentIntentResponse struct {
	ID       string `json:"id"`
	Status   string `json:"status"`
	Currency string `json:"currency"`
	Amount   int    `json:"amount"`
}
