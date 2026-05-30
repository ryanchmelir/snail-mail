package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type AddressValidationID string
type AddressValidationPurpose string
type AddressValidationStatus string
type AddressValidationCorrection string

type AddressValidationUsageFilter struct {
	Since    time.Time
	Until    time.Time
	Provider string
	Purpose  AddressValidationPurpose
}

type AddressValidationUsageBucket struct {
	Provider           string
	Purpose            AddressValidationPurpose
	Status             AddressValidationStatus
	Deliverability     string
	CorrectionRequired AddressValidationCorrection
	ProviderRawStatus  string
	RequestCount       int
	ApprovedCount      int
	FirstCreatedAt     time.Time
	LastCreatedAt      time.Time
}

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

func NormalizeAddressValidationUsageFilter(filter AddressValidationUsageFilter) AddressValidationUsageFilter {
	filter.Provider = strings.ToLower(strings.TrimSpace(filter.Provider))
	filter.Purpose = AddressValidationPurpose(strings.TrimSpace(string(filter.Purpose)))
	if !filter.Since.IsZero() {
		filter.Since = filter.Since.UTC()
	}
	if !filter.Until.IsZero() {
		filter.Until = filter.Until.UTC()
	}
	return filter
}

func (f AddressValidationUsageFilter) Valid() bool {
	f = NormalizeAddressValidationUsageFilter(f)
	if f.Purpose != "" && !f.Purpose.Valid() {
		return false
	}
	if !f.Since.IsZero() && !f.Until.IsZero() && !f.Until.After(f.Since) {
		return false
	}
	return true
}

func AddressValidationFingerprint(userID UserID, purpose AddressValidationPurpose, name string, address Address, country string) string {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		country = "US"
	}

	hash := sha256.New()
	for _, part := range []string{
		string(userID),
		string(purpose),
		strings.TrimSpace(name),
		country,
	} {
		_, _ = hash.Write([]byte(part))
		_, _ = hash.Write([]byte{0})
	}
	for _, line := range address.Lines() {
		_, _ = hash.Write([]byte(line))
		_, _ = hash.Write([]byte{0})
	}
	return hex.EncodeToString(hash.Sum(nil))
}
