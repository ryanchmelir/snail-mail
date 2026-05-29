package domain

import "time"

type DraftID string

type Draft struct {
	ID        DraftID
	UserID    UserID
	Letter    Letter
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewDraft(userID UserID, letter Letter) Draft {
	return Draft{
		UserID: userID,
		Letter: letter,
	}
}

