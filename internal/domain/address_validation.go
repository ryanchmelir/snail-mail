package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"time"
)

type AddressValidationID string
type AddressValidationApprovalID string
type AddressValidationPurpose string
type AddressValidationStatus string
type AddressValidationCorrection string
type AddressValidationDecisionOutcome string
type AddressValidationCorrectionClass string
type AddressValidationApprovalKind string
type AddressValidationSelectedAddressSource string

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

const (
	AddressValidationDecisionAutoContinue             AddressValidationDecisionOutcome = "auto_continue"
	AddressValidationDecisionNeedsUserChoice          AddressValidationDecisionOutcome = "needs_user_choice"
	AddressValidationDecisionBlockUndeliverable       AddressValidationDecisionOutcome = "block_undeliverable"
	AddressValidationDecisionBlockProviderUnavailable AddressValidationDecisionOutcome = "block_provider_unavailable"
)

const (
	AddressValidationCorrectionClassNone                AddressValidationCorrectionClass = "none"
	AddressValidationCorrectionClassSafeStandardization AddressValidationCorrectionClass = "safe_standardization"
	AddressValidationCorrectionClassMaterialCorrection  AddressValidationCorrectionClass = "material_correction"
	AddressValidationCorrectionClassMaterialRisk        AddressValidationCorrectionClass = "material_risk"
	AddressValidationCorrectionClassUndeliverable       AddressValidationCorrectionClass = "undeliverable"
	AddressValidationCorrectionClassProviderUnavailable AddressValidationCorrectionClass = "provider_unavailable"
)

const (
	AddressValidationApprovalAutoEntered      AddressValidationApprovalKind = "auto_entered"
	AddressValidationApprovalAutoStandardized AddressValidationApprovalKind = "auto_standardized"
	AddressValidationApprovalUserSelected     AddressValidationApprovalKind = "user_selected_provider"
	AddressValidationApprovalUserKeptEntered  AddressValidationApprovalKind = "user_kept_entered"
	AddressValidationApprovalBlocked          AddressValidationApprovalKind = "blocked"
)

const (
	AddressValidationSelectedAddressEntered            AddressValidationSelectedAddressSource = "entered"
	AddressValidationSelectedAddressProviderNormalized AddressValidationSelectedAddressSource = "provider_normalized"
	AddressValidationSelectedAddressUserEdited         AddressValidationSelectedAddressSource = "user_edited"
)

type AddressValidation struct {
	ID                   AddressValidationID
	UserID               UserID
	Purpose              AddressValidationPurpose
	InputName            string
	InputAddress         Address
	NormalizedName       string
	NormalizedAddress    Address
	Country              string
	Status               AddressValidationStatus
	Deliverability       string
	CorrectionRequired   AddressValidationCorrection
	Approved             bool
	Provider             string
	ProviderReferenceID  string
	ProviderRawStatus    string
	ConfidenceScore      float64
	EvidenceVersion      string
	ProviderEvidenceJSON string
	EvidenceHash         string
	DecisionOutcome      AddressValidationDecisionOutcome
	CorrectionClass      AddressValidationCorrectionClass
	DecisionReasonCodes  []string
	CreatedAt            time.Time
	UpdatedAt            time.Time
	ApprovedAt           *time.Time
}

type AddressValidationApproval struct {
	ID                         AddressValidationApprovalID
	ValidationID               AddressValidationID
	UserID                     UserID
	Purpose                    AddressValidationPurpose
	DecisionOutcome            AddressValidationDecisionOutcome
	CorrectionClass            AddressValidationCorrectionClass
	ApprovalKind               AddressValidationApprovalKind
	SelectedName               string
	SelectedAddress            Address
	SelectedCountry            string
	SelectedAddressFingerprint string
	SelectedAddressSource      AddressValidationSelectedAddressSource
	ReasonCodes                []string
	EvidenceVersion            string
	EvidenceHash               string
	CreatedAt                  time.Time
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
		strings.TrimSpace(v.Provider) != "" &&
		v.DecisionOutcome.ValidOrEmpty() &&
		v.CorrectionClass.ValidOrEmpty()
}

func (a AddressValidationApproval) Valid() bool {
	return a.ValidationID != "" &&
		a.UserID != "" &&
		a.Purpose.Valid() &&
		a.DecisionOutcome.Valid() &&
		a.CorrectionClass.Valid() &&
		a.ApprovalKind.Valid() &&
		strings.TrimSpace(a.SelectedName) != "" &&
		!a.SelectedAddress.Empty() &&
		strings.TrimSpace(a.SelectedCountry) != "" &&
		a.SelectedAddressSource.Valid() &&
		strings.TrimSpace(a.SelectedAddressFingerprint) == AddressValidationFingerprint(a.UserID, a.Purpose, a.SelectedName, a.SelectedAddress, a.SelectedCountry)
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

func (o AddressValidationDecisionOutcome) Valid() bool {
	switch o {
	case AddressValidationDecisionAutoContinue,
		AddressValidationDecisionNeedsUserChoice,
		AddressValidationDecisionBlockUndeliverable,
		AddressValidationDecisionBlockProviderUnavailable:
		return true
	default:
		return false
	}
}

func (o AddressValidationDecisionOutcome) ValidOrEmpty() bool {
	return o == "" || o.Valid()
}

func (c AddressValidationCorrectionClass) Valid() bool {
	switch c {
	case AddressValidationCorrectionClassNone,
		AddressValidationCorrectionClassSafeStandardization,
		AddressValidationCorrectionClassMaterialCorrection,
		AddressValidationCorrectionClassMaterialRisk,
		AddressValidationCorrectionClassUndeliverable,
		AddressValidationCorrectionClassProviderUnavailable:
		return true
	default:
		return false
	}
}

func (c AddressValidationCorrectionClass) ValidOrEmpty() bool {
	return c == "" || c.Valid()
}

func (k AddressValidationApprovalKind) Valid() bool {
	switch k {
	case AddressValidationApprovalAutoEntered,
		AddressValidationApprovalAutoStandardized,
		AddressValidationApprovalUserSelected,
		AddressValidationApprovalUserKeptEntered,
		AddressValidationApprovalBlocked:
		return true
	default:
		return false
	}
}

func (s AddressValidationSelectedAddressSource) Valid() bool {
	switch s {
	case AddressValidationSelectedAddressEntered,
		AddressValidationSelectedAddressProviderNormalized,
		AddressValidationSelectedAddressUserEdited:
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
