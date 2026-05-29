package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

var ErrMissingSSHFingerprint = errors.New("missing ssh fingerprint")

type IdentityService struct {
	store storage.Store
}

type SessionIdentity struct {
	User        domain.User
	Fingerprint string
	NewUser     bool
}

func NewIdentityService(store storage.Store) *IdentityService {
	return &IdentityService{store: store}
}

func (s *IdentityService) ResolveSSHUser(ctx context.Context, fingerprint string) (SessionIdentity, error) {
	return s.ResolveSSHUserWithInvite(ctx, fingerprint, "")
}

func (s *IdentityService) ResolveSSHUserWithInvite(ctx context.Context, fingerprint, inviteCode string) (SessionIdentity, error) {
	fingerprint = strings.TrimSpace(fingerprint)
	if fingerprint == "" {
		return SessionIdentity{}, ErrMissingSSHFingerprint
	}

	user, err := s.store.GetUserBySSHFingerprint(ctx, fingerprint)
	if err == nil {
		return SessionIdentity{
			User:        user,
			Fingerprint: fingerprint,
		}, nil
	}
	if !errors.Is(err, storage.ErrNotFound) {
		return SessionIdentity{}, err
	}

	user, err = s.store.CreateUser(ctx)
	if err != nil {
		return SessionIdentity{}, err
	}

	_, err = s.store.LinkSSHIdentity(ctx, domain.NewSSHIdentity(fingerprint, user.ID))
	if err == nil {
		if inviteCode != "" {
			if _, err := s.store.ClaimInvite(ctx, inviteCode, user.ID, fingerprint); err != nil {
				_ = s.store.RevokeSSHIdentity(ctx, fingerprint)
				return SessionIdentity{}, err
			}
		}
		return SessionIdentity{
			User:        user,
			Fingerprint: fingerprint,
			NewUser:     true,
		}, nil
	}
	if !errors.Is(err, storage.ErrConflict) {
		return SessionIdentity{}, err
	}

	user, err = s.store.GetUserBySSHFingerprint(ctx, fingerprint)
	if err != nil {
		return SessionIdentity{}, err
	}
	return SessionIdentity{
		User:        user,
		Fingerprint: fingerprint,
	}, nil
}
