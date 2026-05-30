package domain

import "time"

type FulfillmentSubmissionID string
type FulfillmentEventID string
type FulfillmentSubmissionStatus string

const (
	FulfillmentStatusPending           FulfillmentSubmissionStatus = "pending"
	FulfillmentStatusSubmissionUnknown FulfillmentSubmissionStatus = "submission_unknown"
	FulfillmentStatusRetryExhausted    FulfillmentSubmissionStatus = "retry_exhausted"
	FulfillmentStatusSubmitted         FulfillmentSubmissionStatus = "submitted"
	FulfillmentStatusAccepted          FulfillmentSubmissionStatus = "accepted"
	FulfillmentStatusMailed            FulfillmentSubmissionStatus = "mailed"
	FulfillmentStatusFailed            FulfillmentSubmissionStatus = "failed"
	FulfillmentStatusCancelled         FulfillmentSubmissionStatus = "cancelled"
)

type FulfillmentSubmission struct {
	ID                   FulfillmentSubmissionID
	UserID               UserID
	LetterID             LetterID
	ArtifactID           RenderedArtifactID
	PaymentIntentID      PaymentIntentID
	IdempotencyKey       string
	Provider             string
	ProviderSubmissionID string
	Status               FulfillmentSubmissionStatus
	FailureCode          string
	FailureMessage       string
	AttemptCount         int
	CreatedAt            time.Time
	UpdatedAt            time.Time
	LastAttemptAt        *time.Time
	NextAttemptAt        *time.Time
	LeaseOwner           string
	LeaseExpiresAt       *time.Time
	SubmittedAt          *time.Time
	AcceptedAt           *time.Time
	MailedAt             *time.Time
	CancelledAt          *time.Time
}

func NewFulfillmentSubmission(userID UserID, letterID LetterID, artifactID RenderedArtifactID, paymentIntentID PaymentIntentID, idempotencyKey string) FulfillmentSubmission {
	return FulfillmentSubmission{
		UserID:          userID,
		LetterID:        letterID,
		ArtifactID:      artifactID,
		PaymentIntentID: paymentIntentID,
		IdempotencyKey:  idempotencyKey,
		Status:          FulfillmentStatusPending,
	}
}

func (s FulfillmentSubmission) Valid() bool {
	return s.UserID != "" &&
		s.LetterID != "" &&
		s.ArtifactID != "" &&
		s.PaymentIntentID != "" &&
		s.IdempotencyKey != "" &&
		s.Provider != "" &&
		s.Status.Valid()
}

func (s FulfillmentSubmissionStatus) Valid() bool {
	_, ok := allFulfillmentSubmissionStatuses[s]
	return ok
}

func (s FulfillmentSubmissionStatus) Terminal() bool {
	switch s {
	case FulfillmentStatusMailed, FulfillmentStatusFailed, FulfillmentStatusCancelled:
		return true
	default:
		return false
	}
}

func (s FulfillmentSubmissionStatus) LetterState() (LetterState, bool) {
	switch s {
	case FulfillmentStatusPending, FulfillmentStatusSubmissionUnknown, FulfillmentStatusRetryExhausted:
		return StateQueued, true
	case FulfillmentStatusSubmitted:
		return StateSubmittedToProvider, true
	case FulfillmentStatusAccepted:
		return StateAcceptedByProvider, true
	case FulfillmentStatusMailed:
		return StateMailed, true
	case FulfillmentStatusFailed:
		return StateFailed, true
	case FulfillmentStatusCancelled:
		return StateCancelled, true
	default:
		return "", false
	}
}

var allFulfillmentSubmissionStatuses = map[FulfillmentSubmissionStatus]struct{}{
	FulfillmentStatusPending:           {},
	FulfillmentStatusSubmissionUnknown: {},
	FulfillmentStatusRetryExhausted:    {},
	FulfillmentStatusSubmitted:         {},
	FulfillmentStatusAccepted:          {},
	FulfillmentStatusMailed:            {},
	FulfillmentStatusFailed:            {},
	FulfillmentStatusCancelled:         {},
}

type FulfillmentEvent struct {
	ID                   FulfillmentEventID
	SubmissionID         FulfillmentSubmissionID
	LetterID             LetterID
	UserID               UserID
	Provider             string
	ProviderEventID      string
	ProviderSubmissionID string
	EventType            string
	FromStatus           FulfillmentSubmissionStatus
	ToStatus             FulfillmentSubmissionStatus
	Message              string
	RawPayloadRedacted   string
	CreatedAt            time.Time
}

func NewFulfillmentEvent(submission FulfillmentSubmission, providerEventID, eventType string, toStatus FulfillmentSubmissionStatus) FulfillmentEvent {
	return FulfillmentEvent{
		SubmissionID:         submission.ID,
		LetterID:             submission.LetterID,
		UserID:               submission.UserID,
		Provider:             submission.Provider,
		ProviderEventID:      providerEventID,
		ProviderSubmissionID: submission.ProviderSubmissionID,
		EventType:            eventType,
		FromStatus:           submission.Status,
		ToStatus:             toStatus,
	}
}

func (e FulfillmentEvent) Valid() bool {
	return e.SubmissionID != "" &&
		e.LetterID != "" &&
		e.UserID != "" &&
		e.Provider != "" &&
		e.ProviderSubmissionID != "" &&
		e.EventType != "" &&
		e.FromStatus.Valid() &&
		e.ToStatus.Valid()
}
