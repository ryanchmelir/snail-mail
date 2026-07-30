package domain

import (
	"strings"
	"time"
)

type MailOrderID string
type MailOrderStatus string

const (
	MailOrderPaymentRequired   MailOrderStatus = "payment_required"
	MailOrderPaymentProcessing MailOrderStatus = "payment_processing"
	MailOrderPaid              MailOrderStatus = "paid"
	MailOrderCancelled         MailOrderStatus = "cancelled"
	MailOrderRefunded          MailOrderStatus = "refunded"
)

type MailOrder struct {
	ID                           MailOrderID
	UserID                       UserID
	LetterID                     LetterID
	ArtifactID                   RenderedArtifactID
	IdempotencyKey               string
	Status                       MailOrderStatus
	Currency                     string
	AmountCents                  int
	ArtifactHash                 string
	PageCount                    int
	ReceiptEmail                 string
	ReturnName                   string
	ReturnAddress                Address
	RecipientAddressValidationID AddressValidationID
	ReturnAddressValidationID    AddressValidationID
	CurrentAttemptID             PaymentAttemptID
	PaidAttemptID                PaymentAttemptID
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
	PaidAt                       time.Time
	CancelledAt                  time.Time
	RefundedAt                   time.Time
}

func NewMailOrder(userID UserID, letterID LetterID, artifactID RenderedArtifactID, idempotencyKey string) MailOrder {
	return MailOrder{
		UserID:         userID,
		LetterID:       letterID,
		ArtifactID:     artifactID,
		IdempotencyKey: strings.TrimSpace(idempotencyKey),
		Status:         MailOrderPaymentRequired,
	}
}

func (o MailOrder) Valid() bool {
	return o.UserID != "" &&
		o.LetterID != "" &&
		o.ArtifactID != "" &&
		strings.TrimSpace(o.IdempotencyKey) != "" &&
		o.Status.Valid() &&
		strings.TrimSpace(o.Currency) != "" &&
		o.AmountCents >= 0 &&
		strings.TrimSpace(o.ArtifactHash) != "" &&
		o.PageCount > 0
}

func (s MailOrderStatus) Valid() bool {
	_, ok := allMailOrderStatuses[s]
	return ok
}

func (s MailOrderStatus) Paid() bool {
	return s == MailOrderPaid
}

var allMailOrderStatuses = map[MailOrderStatus]struct{}{
	MailOrderPaymentRequired:   {},
	MailOrderPaymentProcessing: {},
	MailOrderPaid:              {},
	MailOrderCancelled:         {},
	MailOrderRefunded:          {},
}

type PaymentAttemptID string
type PaymentAttemptStatus string

const (
	PaymentAttemptOpen       PaymentAttemptStatus = "open"
	PaymentAttemptProcessing PaymentAttemptStatus = "processing"
	PaymentAttemptPaid       PaymentAttemptStatus = "paid"
	PaymentAttemptFailed     PaymentAttemptStatus = "failed"
	PaymentAttemptCanceled   PaymentAttemptStatus = "canceled"
	PaymentAttemptExpired    PaymentAttemptStatus = "expired"
	PaymentAttemptSuperseded PaymentAttemptStatus = "superseded"
)

type PaymentAttempt struct {
	ID                        PaymentAttemptID
	OrderID                   MailOrderID
	UserID                    UserID
	AttemptNumber             int
	RetryOfAttemptID          PaymentAttemptID
	SupersededByAttemptID     PaymentAttemptID
	IdempotencyKey            string
	Provider                  string
	ProviderIntentID          string
	ProviderCheckoutSessionID string
	ProviderPaymentIntentID   string
	CheckoutURL               string
	Status                    PaymentAttemptStatus
	Currency                  string
	AmountCents               int
	ProviderStatus            string
	FailureCode               string
	FailureMessage            string
	ExpiresAt                 time.Time
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	ProcessingAt              time.Time
	PaidAt                    time.Time
	FailedAt                  time.Time
	CancelledAt               time.Time
	ExpiredAt                 time.Time
	SupersededAt              time.Time
}

func NewPaymentAttempt(userID UserID, orderID MailOrderID, attemptNumber int, idempotencyKey string) PaymentAttempt {
	return PaymentAttempt{
		OrderID:        orderID,
		UserID:         userID,
		AttemptNumber:  attemptNumber,
		IdempotencyKey: strings.TrimSpace(idempotencyKey),
		Status:         PaymentAttemptOpen,
	}
}

func (a PaymentAttempt) Valid() bool {
	if a.OrderID == "" ||
		a.UserID == "" ||
		a.AttemptNumber <= 0 ||
		strings.TrimSpace(a.IdempotencyKey) == "" ||
		strings.TrimSpace(a.Provider) == "" ||
		strings.TrimSpace(a.ProviderIntentID) == "" ||
		!a.Status.Valid() ||
		strings.TrimSpace(a.Currency) == "" ||
		a.AmountCents < 0 {
		return false
	}
	if a.Status == PaymentAttemptSuperseded && a.SupersededByAttemptID == "" {
		return false
	}
	return true
}

func (a PaymentAttempt) MatchesProviderReference(providerReferenceID string) bool {
	switch strings.TrimSpace(providerReferenceID) {
	case "":
		return false
	case a.ProviderIntentID, a.ProviderCheckoutSessionID, a.ProviderPaymentIntentID:
		return true
	default:
		return false
	}
}

func (s PaymentAttemptStatus) Valid() bool {
	_, ok := allPaymentAttemptStatuses[s]
	return ok
}

func (s PaymentAttemptStatus) Active() bool {
	return s == PaymentAttemptOpen || s == PaymentAttemptProcessing
}

func (s PaymentAttemptStatus) Paid() bool {
	return s == PaymentAttemptPaid
}

var allPaymentAttemptStatuses = map[PaymentAttemptStatus]struct{}{
	PaymentAttemptOpen:       {},
	PaymentAttemptProcessing: {},
	PaymentAttemptPaid:       {},
	PaymentAttemptFailed:     {},
	PaymentAttemptCanceled:   {},
	PaymentAttemptExpired:    {},
	PaymentAttemptSuperseded: {},
}
