package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	validationprovider "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type AddressValidationInput struct {
	UserID  domain.UserID
	Purpose domain.AddressValidationPurpose
	Name    string
	Address domain.Address
	Country string
}

type AddressValidationGateReason string

const (
	AddressValidationGateOK                  AddressValidationGateReason = "ok"
	AddressValidationGateMissing             AddressValidationGateReason = "missing"
	AddressValidationGateStale               AddressValidationGateReason = "stale"
	AddressValidationGateUnapproved          AddressValidationGateReason = "unapproved"
	AddressValidationGateUndeliverable       AddressValidationGateReason = "undeliverable"
	AddressValidationGateProviderUnavailable AddressValidationGateReason = "provider_unavailable"
)

var ErrAddressValidationBlocked = errors.New("address validation blocked")

type AddressValidationGateError struct {
	Purpose      domain.AddressValidationPurpose
	Reason       AddressValidationGateReason
	Status       domain.AddressValidationStatus
	ValidationID domain.AddressValidationID
}

func (e AddressValidationGateError) Error() string {
	if e.ValidationID != "" {
		return fmt.Sprintf("address validation blocked: purpose=%s reason=%s status=%s validation_id=%s", e.Purpose, e.Reason, e.Status, e.ValidationID)
	}
	return fmt.Sprintf("address validation blocked: purpose=%s reason=%s status=%s", e.Purpose, e.Reason, e.Status)
}

func (e AddressValidationGateError) Unwrap() error {
	return ErrAddressValidationBlocked
}

type AddressValidationGateView struct {
	Purpose            domain.AddressValidationPurpose
	RequiredName       string
	RequiredAddress    domain.Address
	Country            string
	ValidationID       domain.AddressValidationID
	Status             domain.AddressValidationStatus
	CorrectionRequired domain.AddressValidationCorrection
	Approved           bool
	Ready              bool
	Reason             AddressValidationGateReason
	NormalizedName     string
	NormalizedAddress  domain.Address
}

type AddressValidationService struct {
	store    storage.Store
	provider validationprovider.AddressValidationProvider
}

func NewAddressValidationService(store storage.Store, provider validationprovider.AddressValidationProvider) *AddressValidationService {
	if provider == nil {
		provider = validationprovider.NewFakeProvider()
	}
	return &AddressValidationService{store: store, provider: provider}
}

func (s *AddressValidationService) ValidateRecipientAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ValidateReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ValidateAddress(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, error) {
	if s.store == nil || s.provider == nil || input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return domain.AddressValidation{}, err
	}

	request := validationprovider.ValidationRequest{
		UserID:  input.UserID,
		Purpose: input.Purpose,
		Name:    strings.TrimSpace(input.Name),
		Address: input.Address,
		Country: input.Country,
	}
	result, err := s.provider.ValidateAddress(ctx, request)
	if err != nil && ctx.Err() != nil {
		return domain.AddressValidation{}, ctx.Err()
	}

	validation := domain.NewAddressValidation(input.UserID, input.Purpose, input.Name, input.Address)
	validation.Provider = strings.TrimSpace(s.provider.ProviderName())
	validation.Country = normalizeValidationCountry(input.Country)

	if err != nil {
		validation.Status = domain.AddressValidationProviderUnavailable
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
		validation.ProviderRawStatus = "provider_error"
		validation.Deliverability = "unknown"
	} else {
		applyProviderResult(&validation, result)
		if validation.Provider == "" {
			validation.Provider = strings.TrimSpace(s.provider.ProviderName())
		}
	}

	return s.store.CreateAddressValidation(ctx, validation)
}

func (s *AddressValidationService) ApproveAddressValidation(ctx context.Context, id domain.AddressValidationID) (domain.AddressValidation, error) {
	if s.store == nil || id == "" {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	return s.store.ApproveAddressValidation(ctx, id)
}

func (s *AddressValidationService) CheckApprovedAddress(ctx context.Context, input AddressValidationInput) (AddressValidationGateView, error) {
	view := newAddressValidationGateView(input)
	if s.store == nil || input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return view, storage.ErrInvalidArgument
	}
	validations, err := s.store.ListAddressValidations(ctx, input.UserID, input.Purpose, 100)
	if err != nil {
		return view, err
	}
	if len(validations) == 0 {
		view.Reason = AddressValidationGateMissing
		return view, nil
	}

	for _, validation := range validations {
		if !addressValidationMatchesInput(validation, input) {
			continue
		}
		return addressValidationGateViewFromSnapshot(input, validation), nil
	}

	view.Reason = AddressValidationGateStale
	return view, nil
}

func (s *AddressValidationService) RequireApprovedAddress(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if !view.Ready {
		return domain.AddressValidation{}, AddressValidationGateError{
			Purpose:      view.Purpose,
			Reason:       view.Reason,
			Status:       view.Status,
			ValidationID: view.ValidationID,
		}
	}
	return s.store.GetAddressValidation(ctx, view.ValidationID)
}

func (s *AddressValidationService) CheckAndRequireApprovedAddress(ctx context.Context, input AddressValidationInput) (AddressValidationGateView, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return view, err
	}
	if !view.Ready {
		return view, AddressValidationGateError{
			Purpose:      view.Purpose,
			Reason:       view.Reason,
			Status:       view.Status,
			ValidationID: view.ValidationID,
		}
	}
	return view, nil
}

func applyProviderResult(validation *domain.AddressValidation, result validationprovider.ValidationResult) {
	validation.NormalizedName = strings.TrimSpace(result.NormalizedName)
	validation.NormalizedAddress = result.NormalizedAddress
	validation.Country = normalizeValidationCountry(result.Country)
	validation.Status = result.Status
	validation.Deliverability = strings.TrimSpace(result.Deliverability)
	validation.CorrectionRequired = result.CorrectionRequired
	validation.Provider = strings.TrimSpace(result.Provider)
	validation.ProviderReferenceID = strings.TrimSpace(result.ProviderReferenceID)
	validation.ProviderRawStatus = strings.TrimSpace(result.ProviderRawStatus)
	validation.ConfidenceScore = result.ConfidenceScore

	if validation.Country == "" {
		validation.Country = "US"
	}
	if validation.ProviderRawStatus == "" {
		validation.ProviderRawStatus = string(result.Status)
	}

	switch {
	case !result.Status.Valid():
		validation.Status = domain.AddressValidationProviderUnavailable
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
		if validation.ProviderRawStatus == "" {
			validation.ProviderRawStatus = "unknown_status"
		}
	case validation.Status == domain.AddressValidationDeliverable && validation.CorrectionRequired == "":
		validation.CorrectionRequired = domain.AddressCorrectionNone
	case !validation.CorrectionRequired.Valid():
		if validation.Status == domain.AddressValidationDeliverable {
			validation.Status = domain.AddressValidationProviderUnavailable
		}
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
	}
}

func normalizeValidationCountry(country string) string {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		return "US"
	}
	return country
}

func newAddressValidationGateView(input AddressValidationInput) AddressValidationGateView {
	return AddressValidationGateView{
		Purpose:         input.Purpose,
		RequiredName:    strings.TrimSpace(input.Name),
		RequiredAddress: input.Address,
		Country:         normalizeValidationCountry(input.Country),
		Reason:          AddressValidationGateMissing,
	}
}

func addressValidationGateViewFromSnapshot(input AddressValidationInput, validation domain.AddressValidation) AddressValidationGateView {
	view := newAddressValidationGateView(input)
	view.ValidationID = validation.ID
	view.Status = validation.Status
	view.CorrectionRequired = validation.CorrectionRequired
	view.Approved = validation.Approved
	view.NormalizedName = validation.NormalizedName
	view.NormalizedAddress = validation.NormalizedAddress

	switch validation.Status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
		if validation.Approved {
			view.Ready = true
			view.Reason = AddressValidationGateOK
			return view
		}
		view.Reason = AddressValidationGateUnapproved
	case domain.AddressValidationUndeliverable:
		view.Reason = AddressValidationGateUndeliverable
	default:
		view.Reason = AddressValidationGateProviderUnavailable
	}
	return view
}

func addressValidationMatchesInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	if validation.UserID != input.UserID || validation.Purpose != input.Purpose {
		return false
	}
	if strings.TrimSpace(validation.InputName) != strings.TrimSpace(input.Name) {
		return false
	}
	if normalizeValidationCountry(validation.Country) != normalizeValidationCountry(input.Country) {
		return false
	}
	return addressLinesEqual(validation.InputAddress, input.Address)
}

func addressLinesEqual(left, right domain.Address) bool {
	leftLines := left.Lines()
	rightLines := right.Lines()
	if len(leftLines) != len(rightLines) {
		return false
	}
	for i := range leftLines {
		if strings.TrimSpace(leftLines[i]) != strings.TrimSpace(rightLines[i]) {
			return false
		}
	}
	return true
}
