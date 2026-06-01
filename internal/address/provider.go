package address

import (
	"context"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const (
	ProviderFake = "fake"
	ProviderLob  = "lob"
)

type ValidationRequest struct {
	UserID            domain.UserID
	Purpose           domain.AddressValidationPurpose
	Name              string
	Address           domain.Address
	StructuredAddress domain.StructuredAddress
	Country           string
}

type ValidationResult struct {
	NormalizedName      string
	NormalizedAddress   domain.Address
	Country             string
	Evidence            AddressValidationEvidence
	Decision            ValidationDecision
	Status              domain.AddressValidationStatus
	Deliverability      string
	CorrectionRequired  domain.AddressValidationCorrection
	Provider            string
	ProviderReferenceID string
	ProviderRawStatus   string
	ConfidenceScore     float64
}

type AddressValidationProvider interface {
	ProviderName() string
	ValidateAddress(ctx context.Context, request ValidationRequest) (ValidationResult, error)
}

func normalizeValidationRequest(request ValidationRequest) ValidationRequest {
	request.Name = strings.TrimSpace(request.Name)
	request.Country = strings.ToUpper(strings.TrimSpace(request.Country))
	if request.Country == "" {
		request.Country = "US"
	}
	request.StructuredAddress = request.StructuredAddress.Normalize()
	if request.StructuredAddress.ValidUS() {
		request.Address = request.StructuredAddress.MailingAddress()
		request.Country = request.StructuredAddress.Country
	}
	return request
}

func validationRequestValid(request ValidationRequest) bool {
	if request.UserID == "" || !request.Purpose.Valid() || strings.TrimSpace(request.Name) == "" || request.Address.Empty() {
		return false
	}
	if !request.StructuredAddress.Empty() && !request.StructuredAddress.ValidUS() {
		return false
	}
	return true
}
