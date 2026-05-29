package domain

import (
	"strings"
	"time"
)

type ContactID string

type Contact struct {
	ID        ContactID
	UserID    UserID
	Name      string
	Address   Address
	CreatedAt time.Time
	UpdatedAt time.Time
}

func NewContact(userID UserID, name string, address Address) Contact {
	return Contact{
		UserID:  userID,
		Name:    strings.TrimSpace(name),
		Address: address,
	}
}

func (c Contact) Valid() bool {
	return c.UserID != "" &&
		strings.TrimSpace(c.Name) != "" &&
		!c.Address.Empty()
}
