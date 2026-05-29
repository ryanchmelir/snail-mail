package domain

import "time"

type PaymentIntentID string
type PaymentIntentStatus string

const (
	PaymentIntentRequiresConfirmation PaymentIntentStatus = "requires_confirmation"
	PaymentIntentRequiresAction       PaymentIntentStatus = "requires_action"
	PaymentIntentAuthorized           PaymentIntentStatus = "authorized"
	PaymentIntentSucceeded            PaymentIntentStatus = "succeeded"
	PaymentIntentFailed               PaymentIntentStatus = "failed"
	PaymentIntentCanceled             PaymentIntentStatus = "canceled"
)

type PaymentIntent struct {
	ID               PaymentIntentID
	UserID           UserID
	LetterID         LetterID
	ArtifactID       RenderedArtifactID
	IdempotencyKey   string
	Provider         string
	ProviderIntentID string
	Status           PaymentIntentStatus
	Currency         string
	AmountCents      int
	ArtifactHash     string
	PageCount        int
	CreatedAt        time.Time
	UpdatedAt        time.Time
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
		p.PageCount > 0
}
