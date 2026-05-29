package domain

import (
	"strings"
	"time"
)

type InviteID string

type Invite struct {
	ID                 InviteID
	Code               string
	CreatedByUserID    UserID
	ClaimedByUserID    UserID
	ClaimedFingerprint string
	CreatedAt          time.Time
	ClaimedAt          *time.Time
}

func NewInvite(code string) Invite {
	return Invite{Code: NormalizeInviteCode(code)}
}

func (i Invite) Claimed() bool {
	return i.ClaimedAt != nil || i.ClaimedByUserID != "" || i.ClaimedFingerprint != ""
}

func NormalizeInviteCode(code string) string {
	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "@")
	code = strings.ToLower(code)
	code = strings.TrimPrefix(code, "invite-")
	return strings.TrimSpace(code)
}
