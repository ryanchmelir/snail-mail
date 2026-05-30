package domain

import (
	"strings"
	"time"
)

type AddressValidationID string
type AddressValidationPurpose string
type AddressValidationStatus string
type AddressValidationCorrection string

const (
	AddressValidationPurposeRecipient AddressValidationPurpose = "recipient"
	AddressValidationPurposeReturn    AddressValidationPurpose = "return"
)

const (
	AddressValidationDeliverable         AddressValidationStatus = "deliverable"
	AddressValidationNeedsCorrection     AddressValidationStatus = "needs_correction"
	AddressValidationUndeliverable       AddressValidationStatus = "undeliverable"
	AddressValidationProviderUnavailable AddressValidationStatus = "provider_unavailable"
)

const (
	AddressCorrectionNone            AddressValidationCorrection = "none"
	AddressCorrectionMissingUnit     AddressValidationCorrection = "missing_unit"
	AddressCorrectionIncorrectUnit   AddressValidationCorrection = "incorrect_unit"
	AddressCorrectionUnnecessaryUnit AddressValidationCorrection = "unnecessary_unit"
	AddressCorrectionStandardized    AddressValidationCorrection = "standardized"
	AddressCorrectionUnknown         AddressValidationCorrection = "unknown"
)

type AddressValidation struct {
	ID                  AddressValidationID
	UserID              UserID
	Purpose             AddressValidationPurpose
	InputName           string
	InputAddress        Address
	NormalizedName      string
	NormalizedAddress   Address
	Country             string
	Status              AddressValidationStatus
	Deliverability      string
	CorrectionRequired  AddressValidationCorrection
	Approved            bool
	Provider            string
	ProviderReferenceID string
	ProviderRawStatus   string
	ConfidenceScore     float64
	CreatedAt           time.Time
	UpdatedAt           time.Time
	ApprovedAt          *time.Time
}

func NewAddressValidation(userID UserID, purpose AddressValidationPurpose, inputName string, inputAddress Address) AddressValidation {
	return AddressValidation{
		UserID:             userID,
		Purpose:            purpose,
		InputName:          strings.TrimSpace(inputName),
		InputAddress:       inputAddress,
		Status:             AddressValidationProviderUnavailable,
		CorrectionRequired: AddressCorrectionUnknown,
	}
}

func (v AddressValidation) Valid() bool {
	return v.UserID != "" &&
		v.Purpose.Valid() &&
		strings.TrimSpace(v.InputName) != "" &&
		!v.InputAddress.Empty() &&
		v.Status.Valid() &&
		v.CorrectionRequired.Valid() &&
		strings.TrimSpace(v.Provider) != ""
}

func (p AddressValidationPurpose) Valid() bool {
	switch p {
	case AddressValidationPurposeRecipient, AddressValidationPurposeReturn:
		return true
	default:
		return false
	}
}

func (s AddressValidationStatus) Valid() bool {
	switch s {
	case AddressValidationDeliverable,
		AddressValidationNeedsCorrection,
		AddressValidationUndeliverable,
		AddressValidationProviderUnavailable:
		return true
	default:
		return false
	}
}

func (s AddressValidationStatus) BlocksMail() bool {
	return s != AddressValidationDeliverable
}

func (c AddressValidationCorrection) Valid() bool {
	switch c {
	case AddressCorrectionNone,
		AddressCorrectionMissingUnit,
		AddressCorrectionIncorrectUnit,
		AddressCorrectionUnnecessaryUnit,
		AddressCorrectionStandardized,
		AddressCorrectionUnknown:
		return true
	default:
		return false
	}
}
