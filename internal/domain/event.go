package domain

import "time"

type MailEventID string
type MailEventType string

const (
	MailEventLetterStateChanged MailEventType = "letter_state_changed"
	MailEventDraftSaved         MailEventType = "draft_saved"
	MailEventIdentityLinked     MailEventType = "identity_linked"
	MailEventSupportOutcome     MailEventType = "support_outcome"
)

type MailEvent struct {
	ID        MailEventID
	LetterID  LetterID
	UserID    UserID
	Type      MailEventType
	FromState LetterState
	ToState   LetterState
	Message   string
	CreatedAt time.Time
}

func NewLetterStateEvent(letter Letter, from, to LetterState, message string) MailEvent {
	return MailEvent{
		LetterID:  letter.ID,
		UserID:    letter.UserID,
		Type:      MailEventLetterStateChanged,
		FromState: from,
		ToState:   to,
		Message:   message,
	}
}

func NewSupportOutcomeEvent(letter Letter, message string) MailEvent {
	return MailEvent{
		LetterID: letter.ID,
		UserID:   letter.UserID,
		Type:     MailEventSupportOutcome,
		Message:  message,
	}
}
