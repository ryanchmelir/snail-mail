package domain

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidLetterState      = errors.New("invalid letter state")
	ErrInvalidLetterTransition = errors.New("invalid letter state transition")
)

type LetterState string

const (
	StateDraft               LetterState = "draft"
	StateValidatingAddress   LetterState = "validating_address"
	StateAddressValidated    LetterState = "address_validated"
	StateRendering           LetterState = "rendering"
	StateRendered            LetterState = "rendered"
	StatePricing             LetterState = "pricing"
	StatePriced              LetterState = "priced"
	StatePaymentRequired     LetterState = "payment_required"
	StatePaymentAuthorized   LetterState = "payment_authorized"
	StateQueued              LetterState = "queued"
	StateSubmittedToProvider LetterState = "submitted_to_provider"
	StateAcceptedByProvider  LetterState = "accepted_by_provider"
	StateMailed              LetterState = "mailed"
	StateFailed              LetterState = "failed"
	StateCancelled           LetterState = "cancelled"
	StateRefunded            LetterState = "refunded"
)

type LetterID string

type Letter struct {
	ID                           LetterID
	UserID                       UserID
	State                        LetterState
	FromName                     string
	ToName                       string
	ToAddress                    Address
	Body                         string
	RecipientAddressValidationID AddressValidationID
	CreatedAt                    time.Time
	UpdatedAt                    time.Time
}

func NewLetterDraft(fromName, toName string, toAddress Address, body string) Letter {
	return Letter{
		State:     StateDraft,
		FromName:  strings.TrimSpace(fromName),
		ToName:    strings.TrimSpace(toName),
		ToAddress: toAddress,
		Body:      strings.TrimSpace(body),
	}
}

func (l Letter) CanTransitionTo(next LetterState) bool {
	if !l.State.Valid() || !next.Valid() {
		return false
	}

	for _, allowed := range allowedLetterTransitions[l.State] {
		if next == allowed {
			return true
		}
	}
	return false
}

func (l *Letter) TransitionTo(next LetterState) error {
	if !l.State.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidLetterState, l.State)
	}
	if !next.Valid() {
		return fmt.Errorf("%w: %q", ErrInvalidLetterState, next)
	}
	if !l.CanTransitionTo(next) {
		return fmt.Errorf("%w: %s -> %s", ErrInvalidLetterTransition, l.State, next)
	}

	l.State = next
	return nil
}

func (s LetterState) Valid() bool {
	_, ok := allLetterStates[s]
	return ok
}

func (s LetterState) Terminal() bool {
	switch s {
	case StateMailed, StateFailed, StateCancelled, StateRefunded:
		return true
	default:
		return false
	}
}

var allLetterStates = map[LetterState]struct{}{
	StateDraft:               {},
	StateValidatingAddress:   {},
	StateAddressValidated:    {},
	StateRendering:           {},
	StateRendered:            {},
	StatePricing:             {},
	StatePriced:              {},
	StatePaymentRequired:     {},
	StatePaymentAuthorized:   {},
	StateQueued:              {},
	StateSubmittedToProvider: {},
	StateAcceptedByProvider:  {},
	StateMailed:              {},
	StateFailed:              {},
	StateCancelled:           {},
	StateRefunded:            {},
}

var allowedLetterTransitions = map[LetterState][]LetterState{
	StateDraft: {
		StateValidatingAddress,
		StateCancelled,
	},
	StateValidatingAddress: {
		StateDraft,
		StateAddressValidated,
		StateFailed,
		StateCancelled,
	},
	StateAddressValidated: {
		StateDraft,
		StateRendering,
		StateCancelled,
	},
	StateRendering: {
		StateRendered,
		StateFailed,
		StateCancelled,
	},
	StateRendered: {
		StateDraft,
		StatePricing,
		StateCancelled,
	},
	StatePricing: {
		StatePriced,
		StateFailed,
		StateCancelled,
	},
	StatePriced: {
		StateDraft,
		StatePaymentRequired,
		StatePaymentAuthorized,
		StateCancelled,
	},
	StatePaymentRequired: {
		StateDraft,
		StatePaymentAuthorized,
		StateCancelled,
	},
	StatePaymentAuthorized: {
		StateQueued,
		StateCancelled,
		StateRefunded,
	},
	StateQueued: {
		StateSubmittedToProvider,
		StateFailed,
		StateCancelled,
	},
	StateSubmittedToProvider: {
		StateAcceptedByProvider,
		StateFailed,
	},
	StateAcceptedByProvider: {
		StateMailed,
		StateFailed,
	},
	StateMailed:    {},
	StateFailed:    {},
	StateCancelled: {},
	StateRefunded:  {},
}
