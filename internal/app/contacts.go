package app

import (
	"context"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type ContactInput struct {
	Name    string
	Address string
}

type ContactService struct {
	store storage.Store
}

func NewContactService(store storage.Store) *ContactService {
	return &ContactService{store: store}
}

func (s *ContactService) SaveContact(ctx context.Context, userID domain.UserID, contactID domain.ContactID, input ContactInput) (domain.Contact, error) {
	if s.store == nil || userID == "" {
		return domain.Contact{}, storage.ErrInvalidArgument
	}
	contact := domain.NewContact(userID, input.Name, domain.NewAddress(input.Address))
	contact.ID = contactID
	return s.store.SaveContact(ctx, contact)
}

func (s *ContactService) SaveFromDraft(ctx context.Context, userID domain.UserID, input DraftInput) (domain.Contact, error) {
	return s.SaveContact(ctx, userID, "", ContactInput{
		Name:    input.ToName,
		Address: strings.TrimSpace(input.Address),
	})
}

func (s *ContactService) ListContacts(ctx context.Context, userID domain.UserID) ([]domain.Contact, error) {
	if s.store == nil || userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	return s.store.ListContacts(ctx, userID)
}
