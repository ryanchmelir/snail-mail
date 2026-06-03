package app

import (
	"context"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type ContactInput struct {
	Name                string
	Address             string
	StructuredAddress   domain.StructuredAddress
	AddressValidationID domain.AddressValidationID
}

type ContactService struct {
	store storage.Store
}

func NewContactService(store storage.Store) *ContactService {
	return &ContactService{store: store}
}

func (s *ContactService) SaveContact(ctx context.Context, userID domain.UserID, contactID domain.ContactID, input ContactInput) (domain.Contact, error) {
	if s == nil || s.store == nil || userID == "" {
		return domain.Contact{}, storage.ErrInvalidArgument
	}
	contact := contactFromInput(userID, input)
	contact.ID = contactID
	if input.AddressValidationID != "" {
		if err := s.applyApprovedContactAddressValidation(ctx, &contact, input.AddressValidationID); err != nil {
			return domain.Contact{}, err
		}
	}
	return s.store.SaveContact(ctx, contact)
}

func (s *ContactService) SaveFromDraft(ctx context.Context, userID domain.UserID, input DraftInput) (domain.Contact, error) {
	address := domain.NewAddress(input.Address)
	structured, _ := domain.StructuredAddressFromLegacyLines(address, "US")
	return s.SaveContact(ctx, userID, "", ContactInput{
		Name:              input.ToName,
		Address:           strings.TrimSpace(input.Address),
		StructuredAddress: structured,
	})
}

func (s *ContactService) ListContacts(ctx context.Context, userID domain.UserID) ([]domain.Contact, error) {
	if s == nil || s.store == nil || userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	return s.store.ListContacts(ctx, userID)
}

func (s *ContactService) DeleteContact(ctx context.Context, userID domain.UserID, contactID domain.ContactID) error {
	if s == nil || s.store == nil || userID == "" || contactID == "" {
		return storage.ErrInvalidArgument
	}
	contact, err := s.store.GetContact(ctx, contactID)
	if err != nil {
		return err
	}
	if contact.UserID != userID {
		return storage.ErrNotFound
	}
	return s.store.DeleteContact(ctx, contactID)
}

func (s *ContactService) AttachApprovedAddressValidation(ctx context.Context, userID domain.UserID, contactID domain.ContactID, validationID domain.AddressValidationID) (domain.Contact, error) {
	if s == nil || s.store == nil || userID == "" || contactID == "" || validationID == "" {
		return domain.Contact{}, storage.ErrInvalidArgument
	}
	contact, err := s.store.GetContact(ctx, contactID)
	if err != nil {
		return domain.Contact{}, err
	}
	if contact.UserID != userID {
		return domain.Contact{}, storage.ErrNotFound
	}
	if err := s.applyApprovedContactAddressValidation(ctx, &contact, validationID); err != nil {
		return domain.Contact{}, err
	}
	return s.store.SaveContact(ctx, contact)
}

func (s *ContactService) applyApprovedContactAddressValidation(ctx context.Context, contact *domain.Contact, validationID domain.AddressValidationID) error {
	validation, err := s.store.GetAddressValidation(ctx, validationID)
	if err != nil {
		return err
	}
	if validation.UserID != contact.UserID {
		return storage.ErrNotFound
	}
	if validation.Purpose != domain.AddressValidationPurposeRecipient {
		return storage.ErrConflict
	}
	validation, approval, err := ensureStoredAddressValidationApproval(ctx, s.store, validation, addressValidationApprovalSelectionForValidation(validation))
	if err != nil {
		return err
	}
	input := AddressValidationInput{
		UserID:            contact.UserID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              contact.Name,
		Address:           contact.MailingAddress(),
		StructuredAddress: contact.StructuredAddress,
		Country:           approval.SelectedCountry,
	}
	if !addressValidationApprovalMatchesInput(approval, input) &&
		!addressValidationApprovalCanUpdateSavedRecord(validation, approval, input) {
		return storage.ErrConflict
	}

	applyAddressValidationApprovalToContact(contact, validation, approval)
	return nil
}

func contactFromInput(userID domain.UserID, input ContactInput) domain.Contact {
	structured := input.StructuredAddress.Normalize()
	if structured.ValidUS() {
		return domain.NewStructuredContact(userID, input.Name, structured)
	}
	contact := domain.NewContact(userID, input.Name, domain.NewAddress(input.Address))
	if !structured.Empty() {
		contact.StructuredAddress = structured
	}
	return contact
}
