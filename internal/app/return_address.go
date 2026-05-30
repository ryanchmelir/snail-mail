package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type ReturnAddressInput struct {
	Name         string
	Address      string
	Country      string
	ReceiptEmail string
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
	address := domain.NewReturnAddress(userID, input.Name, domain.NewAddress(input.Address), input.Country)
	address.ReceiptEmail = strings.TrimSpace(input.ReceiptEmail)
	address.AddressValidationID = ""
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
	if !addressValidationMatchesInput(validation, returnAddressValidationInput(current)) {
		return ReturnAddressView{}, AddressValidationGateError{
			Purpose:      domain.AddressValidationPurposeReturn,
			Reason:       AddressValidationGateStale,
			Status:       validation.Status,
			ValidationID: validation.ID,
		}
	}
	validation, err = s.addressValidation.ApproveAddressValidation(ctx, userID, id)
	if err != nil {
		return ReturnAddressView{}, err
	}
	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		return ReturnAddressView{}, storage.ErrConflict
	}
	address := domain.NewReturnAddress(userID, canonical.Name, canonical.Address, canonical.Country)
	address.ReceiptEmail = current.ReceiptEmail
	address.AddressValidationID = canonical.ValidationID
	saved, err := s.store.SaveReturnAddress(ctx, address)
	if err != nil {
		return ReturnAddressView{}, err
	}
	return s.reviewSavedReturnAddress(ctx, saved)
}

func (s *ReturnAddressService) reviewSavedReturnAddress(ctx context.Context, address domain.ReturnAddress) (ReturnAddressView, error) {
	if !address.Valid() {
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
	if address.AddressValidationID != "" {
		gate, err = s.addressValidation.CheckApprovedAddressValidation(ctx, input, address.AddressValidationID)
	} else {
		gate, err = s.addressValidation.CheckApprovedAddress(ctx, input)
	}
	if err != nil {
		return ReturnAddressView{}, err
	}
	return returnAddressView(address, addressValidationReviewFromGateView(gate)), nil
}

func returnAddressValidationInput(address domain.ReturnAddress) AddressValidationInput {
	return AddressValidationInput{
		UserID:  address.UserID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    address.Name,
		Address: address.Address,
		Country: address.Country,
	}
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
