package app

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const PaymentProviderStripe = "stripe"

var (
	ErrWebhookSignatureInvalid = errors.New("webhook signature invalid")
	ErrWebhookEventUnsupported = errors.New("webhook event unsupported")
)

type WebhookSignatureVerifier interface {
	Verify(payload []byte, signatureHeader string) error
}

type StripeWebhookVerifier struct {
	Secret    string
	Tolerance time.Duration
	Now       func() time.Time
}

func (v StripeWebhookVerifier) Verify(payload []byte, signatureHeader string) error {
	if v.Secret == "" || strings.TrimSpace(signatureHeader) == "" {
		return ErrWebhookSignatureInvalid
	}

	timestamp, signatures, err := parseStripeSignatureHeader(signatureHeader)
	if err != nil {
		return err
	}
	if v.Tolerance == 0 {
		v.Tolerance = 5 * time.Minute
	}
	now := v.Now
	if now == nil {
		now = time.Now
	}
	if timestamp.After(now().Add(v.Tolerance)) || timestamp.Before(now().Add(-v.Tolerance)) {
		return ErrWebhookSignatureInvalid
	}

	mac := hmac.New(sha256.New, []byte(v.Secret))
	_, _ = fmt.Fprintf(mac, "%d.%s", timestamp.Unix(), payload)
	expected := hex.EncodeToString(mac.Sum(nil))
	for _, signature := range signatures {
		if hmac.Equal([]byte(expected), []byte(signature)) {
			return nil
		}
	}
	return ErrWebhookSignatureInvalid
}

type FakeWebhookVerifier struct{}

func (FakeWebhookVerifier) Verify(_ []byte, _ string) error {
	return nil
}

type StripeWebhookDecoder struct {
	Verifier WebhookSignatureVerifier
}

func (d StripeWebhookDecoder) Decode(payload []byte, signatureHeader string) (PaymentWebhookEvent, error) {
	verifier := d.Verifier
	if verifier == nil {
		verifier = FakeWebhookVerifier{}
	}
	if err := verifier.Verify(payload, signatureHeader); err != nil {
		return PaymentWebhookEvent{}, err
	}
	return ParseStripePaymentWebhook(payload)
}

func ParseStripePaymentWebhook(payload []byte) (PaymentWebhookEvent, error) {
	var event stripeWebhookPayload
	if err := json.Unmarshal(payload, &event); err != nil {
		return PaymentWebhookEvent{}, err
	}
	if event.ID == "" || event.Type == "" || event.Data.Object.ID == "" {
		return PaymentWebhookEvent{}, storage.ErrInvalidArgument
	}

	if strings.HasPrefix(event.Type, "checkout.session.") {
		status, err := stripeCheckoutPaymentStatus(event.Type, event.Data.Object.Status, event.Data.Object.PaymentStatus)
		if err != nil {
			return PaymentWebhookEvent{}, err
		}
		return PaymentWebhookEvent{
			Provider:                  PaymentProviderStripe,
			ProviderEventID:           event.ID,
			ProviderIntentID:          event.Data.Object.ID,
			ProviderCheckoutSessionID: event.Data.Object.ID,
			ProviderPaymentIntentID:   event.Data.Object.PaymentIntent,
			EventType:                 event.Type,
			Status:                    status,
		}, nil
	}

	if !strings.HasPrefix(event.Type, "payment_intent.") {
		return PaymentWebhookEvent{}, ErrWebhookEventUnsupported
	}

	status, err := stripePaymentStatus(event.Type, event.Data.Object.Status)
	if err != nil {
		return PaymentWebhookEvent{}, err
	}
	return PaymentWebhookEvent{
		Provider:                PaymentProviderStripe,
		ProviderEventID:         event.ID,
		ProviderIntentID:        event.Data.Object.ID,
		ProviderPaymentIntentID: event.Data.Object.ID,
		EventType:               event.Type,
		Status:                  status,
	}, nil
}

func NewStripeSignatureHeader(secret string, timestamp time.Time, payload []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	_, _ = fmt.Fprintf(mac, "%d.%s", timestamp.Unix(), payload)
	return fmt.Sprintf("t=%d,v1=%s", timestamp.Unix(), hex.EncodeToString(mac.Sum(nil)))
}

func parseStripeSignatureHeader(header string) (time.Time, []string, error) {
	var (
		timestamp  time.Time
		signatures []string
	)
	for _, part := range strings.Split(header, ",") {
		key, value, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		switch key {
		case "t":
			seconds, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				return time.Time{}, nil, ErrWebhookSignatureInvalid
			}
			timestamp = time.Unix(seconds, 0)
		case "v1":
			if value != "" {
				signatures = append(signatures, value)
			}
		}
	}
	if timestamp.IsZero() || len(signatures) == 0 {
		return time.Time{}, nil, ErrWebhookSignatureInvalid
	}
	return timestamp, signatures, nil
}

func stripePaymentStatus(eventType, objectStatus string) (PaymentIntentStatus, error) {
	switch objectStatus {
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
	}

	switch eventType {
	case "payment_intent.amount_capturable_updated":
		return PaymentIntentAuthorized, nil
	case "payment_intent.succeeded":
		return PaymentIntentSucceeded, nil
	case "payment_intent.payment_failed":
		return PaymentIntentFailed, nil
	case "payment_intent.canceled":
		return PaymentIntentCanceled, nil
	default:
		return "", ErrWebhookEventUnsupported
	}
}

type stripeWebhookPayload struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Data struct {
		Object struct {
			ID            string `json:"id"`
			Status        string `json:"status"`
			PaymentStatus string `json:"payment_status"`
			PaymentIntent string `json:"payment_intent"`
		} `json:"object"`
	} `json:"data"`
}
