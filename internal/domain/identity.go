package domain

import (
	"strings"
	"time"
)

type UserID string

type User struct {
	ID        UserID
	CreatedAt time.Time
	UpdatedAt time.Time
}

type SSHIdentity struct {
	Fingerprint string
	UserID      UserID
	Revoked     bool
	CreatedAt   time.Time
	LastSeenAt  time.Time
}

func NewSSHIdentity(fingerprint string, userID UserID) SSHIdentity {
	return SSHIdentity{
		Fingerprint: strings.TrimSpace(fingerprint),
		UserID:      userID,
	}
}

