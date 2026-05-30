package app

import (
	"context"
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
	return strings.ToUpper(strings.TrimSpace(country))
}
