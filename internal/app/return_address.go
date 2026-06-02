package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type ReturnAddressInput struct {
	Name              string
	Address           string
	StructuredAddress domain.StructuredAddress
	Country           string
	ReceiptEmail      string
}

type ReturnAddressView struct {
	Configured    bool
	ReturnAddress domain.ReturnAddress
	Validation    AddressValidationReview
	Ready         bool
	Message       string
}

type ReturnAddressService struct {
	store             storage.Store
	addressValidation *AddressValidationService
}

func NewReturnAddressService(store storage.Store, addressValidation *AddressValidationService) *ReturnAddressService {
	return &ReturnAddressService{store: store, addressValidation: addressValidation}
}

func (s *ReturnAddressService) SaveReturnAddress(ctx context.Context, userID domain.UserID, input ReturnAddressInput) (ReturnAddressView, error) {
	if s.store == nil || userID == "" {
		return ReturnAddressView{}, storage.ErrInvalidArgument
	}
	address := returnAddressFromInput(userID, input)
	address.ReceiptEmail = strings.TrimSpace(input.ReceiptEmail)
	address.ClearAddressValidation()
	saved, err := s.store.SaveReturnAddress(ctx, address)
	if err != nil {
		return ReturnAddressView{}, err
	}
	return s.reviewSavedReturnAddress(ctx, saved)
}

func (s *ReturnAddressService) ReviewReturnAddress(ctx context.Context, userID domain.UserID) (ReturnAddressView, error) {
	if s.store == nil || userID == "" {
		return ReturnAddressView{}, storage.ErrInvalidArgument
	}
	address, err := s.store.GetReturnAddress(ctx, userID)
	if errors.Is(err, storage.ErrNotFound) {
		return ReturnAddressView{
			Message: "return address not set",
		}, nil
	}
	if err != nil {
		return ReturnAddressView{}, err
	}
	return s.reviewSavedReturnAddress(ctx, address)
}

func (s *ReturnAddressService) ValidateReturnAddressForReview(ctx context.Context, userID domain.UserID) (ReturnAddressView, error) {
	if s.store == nil || userID == "" || s.addressValidation == nil {
		return ReturnAddressView{}, storage.ErrInvalidArgument
	}
	address, err := s.store.GetReturnAddress(ctx, userID)
	if err != nil {
		return ReturnAddressView{}, err
	}
	review, err := s.addressValidation.ValidateAddressForReview(ctx, returnAddressValidationInput(address))
	if err != nil {
		return ReturnAddressView{}, err
	}
	return returnAddressView(address, review), nil
}

func (s *ReturnAddressService) ApproveReturnAddressValidationForReview(ctx context.Context, userID domain.UserID, id domain.AddressValidationID) (ReturnAddressView, error) {
	if s.store == nil || userID == "" || id == "" || s.addressValidation == nil {
		return ReturnAddressView{}, storage.ErrInvalidArgument
	}
	validation, err := s.store.GetAddressValidation(ctx, id)
	if err != nil {
		return ReturnAddressView{}, err
	}
	if validation.UserID != userID || validation.Purpose != domain.AddressValidationPurposeReturn {
		return ReturnAddressView{}, storage.ErrNotFound
	}
	current, err := s.store.GetReturnAddress(ctx, userID)
	if err != nil {
		return ReturnAddressView{}, err
	}
	currentInput := returnAddressValidationInput(current)
	matchesCurrent := addressValidationMatchesInput(validation, currentInput)
	if approval, approvalErr := s.store.GetAddressValidationApprovalByValidation(ctx, validation.ID); approvalErr == nil {
		matchesCurrent = addressValidationApprovalMatchesInput(approval, currentInput) ||
			addressValidationApprovalCanSilentlyUpdateSavedRecord(validation, approval, currentInput)
	} else if approvalErr != nil && !errors.Is(approvalErr, storage.ErrNotFound) {
		return ReturnAddressView{}, approvalErr
	}
	if !matchesCurrent {
		return ReturnAddressView{}, AddressValidationGateError{
			Purpose:      domain.AddressValidationPurposeReturn,
			Reason:       AddressValidationGateStale,
			Status:       validation.Status,
			ValidationID: validation.ID,
		}
	}
	review, err := s.addressValidation.ApproveAddressValidationForReview(ctx, userID, id)
	if err != nil {
		return ReturnAddressView{}, err
	}
	if review.ApprovalID == "" || review.ValidationID == "" || review.CanonicalName == "" || review.CanonicalAddress.Empty() {
		return ReturnAddressView{}, storage.ErrConflict
	}
	address := domain.NewReturnAddress(userID, review.CanonicalName, review.CanonicalAddress, review.Country)
	if structured, ok := domain.StructuredAddressFromLegacyLines(review.CanonicalAddress, review.Country); ok && structured.MailingAddress().String() == review.CanonicalAddress.String() {
		address.StructuredAddress = structured
	}
	address.ReceiptEmail = current.ReceiptEmail
	address.ApplyReturnAddressValidationApproval(review.ApprovalID, review.ValidationID)
	saved, err := s.store.SaveReturnAddress(ctx, address)
	if err != nil {
		return ReturnAddressView{}, err
	}
	return s.reviewSavedReturnAddress(ctx, saved)
}

func (s *ReturnAddressService) reviewSavedReturnAddress(ctx context.Context, address domain.ReturnAddress) (ReturnAddressView, error) {
	if address.UserID == "" || strings.TrimSpace(address.Name) == "" || address.Address.Empty() || strings.TrimSpace(address.Country) == "" {
		return ReturnAddressView{}, storage.ErrInvalidArgument
	}
	if s.addressValidation == nil {
		return ReturnAddressView{
			Configured:    true,
			ReturnAddress: address,
			Message:       "return address saved; validation unavailable",
		}, nil
	}

	input := returnAddressValidationInput(address)
	var (
		gate AddressValidationGateView
		err  error
	)
	if address.AddressValidationID != "" && !address.HasReusableReturnAddressValidation() {
		upgraded, ok, upgradeErr := s.upgradeReturnAddressValidationApproval(ctx, address)
		if upgradeErr != nil {
			return ReturnAddressView{}, upgradeErr
		}
		if ok {
			address = upgraded
			input = returnAddressValidationInput(address)
			gate, err = s.addressValidation.CheckApprovedAddressValidation(ctx, input, address.AddressValidationID)
		} else {
			gate = newAddressValidationGateView(input)
			gate.ValidationID = address.AddressValidationID
			gate.ApprovalID = address.AddressValidationApprovalID
			gate.Reason = AddressValidationGateStale
		}
	} else if address.AddressValidationID != "" {
		gate, err = s.addressValidation.CheckApprovedAddressValidation(ctx, input, address.AddressValidationID)
	} else {
		gate, err = s.addressValidation.CheckApprovedAddress(ctx, input)
	}
	if err != nil {
		return ReturnAddressView{}, err
	}
	return returnAddressView(address, addressValidationReviewFromGateView(gate)), nil
}

func (s *ReturnAddressService) upgradeReturnAddressValidationApproval(ctx context.Context, address domain.ReturnAddress) (domain.ReturnAddress, bool, error) {
	if s == nil || s.store == nil || s.addressValidation == nil || address.AddressValidationID == "" || address.AddressValidationApprovalID != "" {
		return domain.ReturnAddress{}, false, nil
	}
	if strings.TrimSpace(address.AddressValidationFingerprint) != "" &&
		strings.TrimSpace(address.AddressValidationFingerprint) != address.ReturnAddressValidationFingerprint() {
		return domain.ReturnAddress{}, false, nil
	}
	validation, err := s.store.GetAddressValidation(ctx, address.AddressValidationID)
	if errors.Is(err, storage.ErrNotFound) {
		return domain.ReturnAddress{}, false, nil
	}
	if err != nil {
		return domain.ReturnAddress{}, false, err
	}
	if validation.UserID != address.UserID || validation.Purpose != domain.AddressValidationPurposeReturn {
		return domain.ReturnAddress{}, false, nil
	}
	validation, approval, err := ensureStoredAddressValidationApproval(ctx, s.store, validation, addressValidationApprovalSelectionForValidation(validation))
	if errors.Is(err, storage.ErrConflict) {
		return domain.ReturnAddress{}, false, nil
	}
	if err != nil {
		return domain.ReturnAddress{}, false, err
	}
	input := returnAddressValidationInput(address)
	input.Country = approval.SelectedCountry
	if !addressValidationApprovalMatchesInput(approval, input) {
		return domain.ReturnAddress{}, false, nil
	}
	upgraded := address
	upgraded.ApplyReturnAddressValidationApproval(approval.ID, validation.ID)
	saved, err := s.store.SaveReturnAddress(ctx, upgraded)
	if err != nil {
		return domain.ReturnAddress{}, false, err
	}
	return saved, true, nil
}

func returnAddressValidationInput(address domain.ReturnAddress) AddressValidationInput {
	return AddressValidationInput{
		UserID:            address.UserID,
		Purpose:           domain.AddressValidationPurposeReturn,
		Name:              address.Name,
		Address:           address.MailingAddress(),
		StructuredAddress: address.StructuredAddress,
		Country:           address.Country,
	}
}

func returnAddressFromInput(userID domain.UserID, input ReturnAddressInput) domain.ReturnAddress {
	structured := input.StructuredAddress.Normalize()
	if structured.ValidUS() {
		return domain.NewStructuredReturnAddress(userID, input.Name, structured)
	}
	address := domain.NewReturnAddress(userID, input.Name, domain.NewAddress(input.Address), input.Country)
	if !structured.Empty() {
		address.StructuredAddress = structured
	}
	return address
}

func returnAddressView(address domain.ReturnAddress, review AddressValidationReview) ReturnAddressView {
	review.Message = returnAddressValidationMessage(review)
	return ReturnAddressView{
		Configured:    true,
		ReturnAddress: address,
		Validation:    review,
		Ready:         review.CanUseForMail,
		Message:       review.Message,
	}
}

func returnAddressValidationMessage(review AddressValidationReview) string {
	switch review.Reason {
	case AddressValidationGateOK:
		return "return address approved"
	case AddressValidationGateMissing:
		return "validate return address before mailing"
	case AddressValidationGateStale:
		return "return address changed; validate again"
	case AddressValidationGateUnapproved:
		if review.Status == domain.AddressValidationNeedsCorrection {
			return "review suggested return address"
		}
		return "approve validated return address"
	case AddressValidationGateUndeliverable:
		return "return address is undeliverable; edit before mailing"
	case AddressValidationGateProviderUnavailable:
		return "return address validation unavailable; try again"
	default:
		message := strings.TrimSpace(review.Message)
		if message != "" {
			return message
		}
		return "validate return address before mailing"
	}
}
