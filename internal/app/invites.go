package app

import "strings"

type InvitePolicy struct {
	Required bool
	codes    map[string]struct{}
}

func NewInvitePolicy(required bool, codes []string) InvitePolicy {
	policy := InvitePolicy{
		Required: required,
		codes:    make(map[string]struct{}),
	}
	for _, code := range codes {
		code = normalizeInviteCode(code)
		if code == "" {
			continue
		}
		policy.codes[code] = struct{}{}
	}
	return policy
}

func (p InvitePolicy) AllowsUser(user string) bool {
	if !p.Required {
		return true
	}
	code := InviteCodeFromSSHUser(user)
	if code == "" {
		return false
	}
	_, ok := p.codes[code]
	return ok
}

func InviteCodeFromSSHUser(user string) string {
	user = normalizeInviteCode(user)
	user = strings.TrimPrefix(user, "invite-")
	return normalizeInviteCode(user)
}

func normalizeInviteCode(code string) string {
	code = strings.TrimSpace(code)
	code = strings.TrimPrefix(code, "@")
	return strings.ToLower(code)
}
