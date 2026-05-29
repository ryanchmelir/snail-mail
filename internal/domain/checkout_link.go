package domain

import "time"

type CheckoutLinkID string
type CheckoutLinkStatus string

const (
	CheckoutLinkOpen      CheckoutLinkStatus = "open"
	CheckoutLinkCompleted CheckoutLinkStatus = "completed"
	CheckoutLinkExpired   CheckoutLinkStatus = "expired"
	CheckoutLinkRevoked   CheckoutLinkStatus = "revoked"
)

type CheckoutLink struct {
	ID                        CheckoutLinkID
	UserID                    UserID
	PaymentIntentID           PaymentIntentID
	Provider                  string
	ProviderCheckoutSessionID string
	TokenHash                 string
	TokenNonce                string
	Status                    CheckoutLinkStatus
	ExpiresAt                 time.Time
	CreatedAt                 time.Time
	UpdatedAt                 time.Time
	FirstVisitedAt            time.Time
	LastVisitedAt             time.Time
	VisitCount                int
}

func NewCheckoutLink(userID UserID, paymentIntentID PaymentIntentID, provider, providerCheckoutSessionID, tokenHash, tokenNonce string, expiresAt time.Time) CheckoutLink {
	return CheckoutLink{
		UserID:                    userID,
		PaymentIntentID:           paymentIntentID,
		Provider:                  provider,
		ProviderCheckoutSessionID: providerCheckoutSessionID,
		TokenHash:                 tokenHash,
		TokenNonce:                tokenNonce,
		Status:                    CheckoutLinkOpen,
		ExpiresAt:                 expiresAt,
	}
}

func (l CheckoutLink) Valid() bool {
	return l.UserID != "" &&
		l.PaymentIntentID != "" &&
		l.Provider != "" &&
		l.ProviderCheckoutSessionID != "" &&
		l.TokenHash != "" &&
		l.TokenNonce != "" &&
		l.Status.Valid() &&
		!l.ExpiresAt.IsZero() &&
		l.VisitCount >= 0
}

func (l CheckoutLink) ActiveAt(now time.Time) bool {
	return l.Status == CheckoutLinkOpen && now.Before(l.ExpiresAt)
}

func (s CheckoutLinkStatus) Valid() bool {
	_, ok := allCheckoutLinkStatuses[s]
	return ok
}

var allCheckoutLinkStatuses = map[CheckoutLinkStatus]struct{}{
	CheckoutLinkOpen:      {},
	CheckoutLinkCompleted: {},
	CheckoutLinkExpired:   {},
	CheckoutLinkRevoked:   {},
}
