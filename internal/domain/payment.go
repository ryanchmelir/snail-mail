package domain

import "time"

type PaymentIntentID string
type PaymentEventID string
type PaymentIntentStatus string

const (
	PaymentIntentRequiresPaymentMethod PaymentIntentStatus = "requires_payment_method"
	PaymentIntentRequiresConfirmation  PaymentIntentStatus = "requires_confirmation"
	PaymentIntentRequiresAction        PaymentIntentStatus = "requires_action"
	PaymentIntentAuthorized            PaymentIntentStatus = "authorized"
	PaymentIntentProcessing            PaymentIntentStatus = "processing"
	PaymentIntentSucceeded             PaymentIntentStatus = "succeeded"
	PaymentIntentFailed                PaymentIntentStatus = "failed"
	PaymentIntentCanceled              PaymentIntentStatus = "canceled"
)

type PaymentIntent struct {
	ID             PaymentIntentID
	UserID         UserID
	LetterID       LetterID
	ArtifactID     RenderedArtifactID
	IdempotencyKey string
	Provider       string
	// ProviderIntentID is the primary provider object for the chosen checkout path.
	// Hosted Stripe Checkout also stores the more specific references below.
	ProviderIntentID          string
	ProviderCheckoutSessionID string
	ProviderPaymentIntentID   string
	CheckoutURL               string
	Status                    PaymentIntentStatus
	Currency                  string
	AmountCents               int
	ArtifactHash              string
	PageCount                 int
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
}

func NewPaymentIntent(userID UserID, letterID LetterID, artifactID RenderedArtifactID, idempotencyKey string) PaymentIntent {
	return PaymentIntent{
		UserID:         userID,
		LetterID:       letterID,
		ArtifactID:     artifactID,
		IdempotencyKey: idempotencyKey,
	}
}

func (p PaymentIntent) Valid() bool {
	return p.UserID != "" &&
		p.LetterID != "" &&
		p.ArtifactID != "" &&
		p.IdempotencyKey != "" &&
		p.Provider != "" &&
		p.ProviderIntentID != "" &&
		p.Status != "" &&
		p.Currency != "" &&
		p.AmountCents >= 0 &&
		p.ArtifactHash != "" &&
		p.PageCount > 0 &&
		p.Status.Valid()
}

func (p PaymentIntent) MatchesProviderReference(providerIntentID string) bool {
	switch providerIntentID {
	case "":
		return false
	case p.ProviderIntentID, p.ProviderCheckoutSessionID, p.ProviderPaymentIntentID:
		return true
	default:
		return false
	}
}

func (s PaymentIntentStatus) Valid() bool {
	_, ok := allPaymentIntentStatuses[s]
	return ok
}

func (s PaymentIntentStatus) Paid() bool {
	return s == PaymentIntentAuthorized || s == PaymentIntentSucceeded
}

var allPaymentIntentStatuses = map[PaymentIntentStatus]struct{}{
	PaymentIntentRequiresPaymentMethod: {},
	PaymentIntentRequiresConfirmation:  {},
	PaymentIntentRequiresAction:        {},
	PaymentIntentAuthorized:            {},
	PaymentIntentProcessing:            {},
	PaymentIntentSucceeded:             {},
	PaymentIntentFailed:                {},
	PaymentIntentCanceled:              {},
}

type PaymentEvent struct {
	ID               PaymentEventID
	PaymentIntentID  PaymentIntentID
	UserID           UserID
	Provider         string
	ProviderEventID  string
	ProviderIntentID string
	EventType        string
	Status           PaymentIntentStatus
	CreatedAt        time.Time
}

func NewPaymentEvent(intent PaymentIntent, providerEventID, eventType string, status PaymentIntentStatus) PaymentEvent {
	return PaymentEvent{
		PaymentIntentID:  intent.ID,
		UserID:           intent.UserID,
		Provider:         intent.Provider,
		ProviderEventID:  providerEventID,
		ProviderIntentID: intent.ProviderIntentID,
		EventType:        eventType,
		Status:           status,
	}
}

func (e PaymentEvent) Valid() bool {
	return e.PaymentIntentID != "" &&
		e.UserID != "" &&
		e.Provider != "" &&
		e.ProviderEventID != "" &&
		e.ProviderIntentID != "" &&
		e.EventType != "" &&
		e.Status.Valid()
}
