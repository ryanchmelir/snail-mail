package app

import (
	"context"
	"errors"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type InvitePolicy struct {
	Required bool
}

func NewInvitePolicy(required bool) InvitePolicy {
	return InvitePolicy{Required: required}
}

type InviteService struct {
	store storage.Store
}

func NewInviteService(store storage.Store) *InviteService {
	return &InviteService{store: store}
}

func (s *InviteService) BootstrapCodes(ctx context.Context, codes []string) error {
	for _, code := range codes {
		invite := domain.NewInvite(code)
		if invite.Code == "" {
			continue
		}
		if _, err := s.store.CreateInvite(ctx, invite); err != nil && !errors.Is(err, storage.ErrConflict) {
			return err
		}
	}
	return nil
}

func (s *InviteService) AvailableForSSHUser(ctx context.Context, user string) bool {
	code := InviteCodeFromSSHUser(user)
	if code == "" {
		return false
	}
	invite, err := s.store.GetInviteByCode(ctx, code)
	return err == nil && !invite.Claimed()
}

func (p InvitePolicy) AllowsUser(user string) bool {
	return !p.Required || InviteCodeFromSSHUser(user) != ""
}

func InviteCodeFromSSHUser(user string) string {
	return domain.NormalizeInviteCode(user)
}
