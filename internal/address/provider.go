package address

import (
	"context"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const (
	ProviderFake = "fake"
	ProviderLob  = "lob"
)

type ValidationRequest struct {
	UserID  domain.UserID
	Purpose domain.AddressValidationPurpose
	Name    string
	Address domain.Address
	Country string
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
