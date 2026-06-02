package address

import (
	"sort"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

const AddressValidationEvidenceVersion = "address_validation_evidence.v1"

type EvidenceState string

const (
	EvidenceUnknown EvidenceState = "unknown"
	EvidenceYes     EvidenceState = "yes"
	EvidenceNo      EvidenceState = "no"
)

type ValidationDecisionOutcome string

const (
	ValidationDecisionAutoContinue             ValidationDecisionOutcome = "auto_continue"
	ValidationDecisionNeedsUserChoice          ValidationDecisionOutcome = "needs_user_choice"
	ValidationDecisionBlockUndeliverable       ValidationDecisionOutcome = "block_undeliverable"
	ValidationDecisionBlockProviderUnavailable ValidationDecisionOutcome = "block_provider_unavailable"
)

type ValidationCorrectionClass string

const (
	ValidationCorrectionNone                ValidationCorrectionClass = "none"
	ValidationCorrectionSafeStandardization ValidationCorrectionClass = "safe_standardization"
	ValidationCorrectionMaterialCorrection  ValidationCorrectionClass = "material_correction"
	ValidationCorrectionMaterialRisk        ValidationCorrectionClass = "material_risk"
	ValidationCorrectionUndeliverable       ValidationCorrectionClass = "undeliverable"
	ValidationCorrectionProviderUnavailable ValidationCorrectionClass = "provider_unavailable"
)

type ValidationApprovalKind string

const (
	ValidationApprovalAutoEntered      ValidationApprovalKind = "auto_entered"
	ValidationApprovalAutoStandardized ValidationApprovalKind = "auto_standardized"
	ValidationApprovalUserSelected     ValidationApprovalKind = "user_selected_provider"
	ValidationApprovalUserKeptEntered  ValidationApprovalKind = "user_kept_entered"
	ValidationApprovalBlocked          ValidationApprovalKind = "blocked"
)

type ValidationSelectedAddressSource string

const (
	ValidationSelectedAddressEntered            ValidationSelectedAddressSource = "entered"
	ValidationSelectedAddressProviderNormalized ValidationSelectedAddressSource = "provider_normalized"
	ValidationSelectedAddressUserEdited         ValidationSelectedAddressSource = "user_edited"
)

type AddressValidationEvidence struct {
	Provider               string                              `json:"provider"`
	ProviderReferenceID    string                              `json:"provider_reference_id"`
	ProviderMode           string                              `json:"provider_mode,omitempty"`
	ProviderFixture        bool                                `json:"provider_fixture,omitempty"`
	Country                string                              `json:"country"`
	Deliverability         string                              `json:"deliverability"`
	ProviderDeliverability string                              `json:"provider_deliverability"`
	ValidAddress           EvidenceState                       `json:"valid_address"`
	NormalizedName         string                              `json:"normalized_name,omitempty"`
	NormalizedAddress      domain.Address                      `json:"normalized_address,omitempty"`
	Components             AddressValidationComponentEvidence  `json:"components"`
	DeliveryPoint          AddressValidationDeliveryPoint      `json:"delivery_point"`
	Confidence             AddressValidationConfidenceEvidence `json:"confidence"`
}

type AddressValidationComponentEvidence struct {
	PrimaryNumberPresent   EvidenceState `json:"primary_number_present"`
	PrimaryNumberChanged   EvidenceState `json:"primary_number_changed"`
	StreetNameChanged      EvidenceState `json:"street_name_changed"`
	StreetSuffixChanged    EvidenceState `json:"street_suffix_changed"`
	CityChanged            EvidenceState `json:"city_changed"`
	StateChanged           EvidenceState `json:"state_changed"`
	FiveDigitZIPChanged    EvidenceState `json:"five_digit_zip_changed"`
	ZIPPlus4Added          EvidenceState `json:"zip_plus_4_added"`
	CountryChanged         EvidenceState `json:"country_changed"`
	SecondaryPresent       EvidenceState `json:"secondary_present"`
	SecondaryRequired      EvidenceState `json:"secondary_required"`
	SecondaryValid         EvidenceState `json:"secondary_valid"`
	PMBRequired            EvidenceState `json:"pmb_required"`
	PMBPresent             EvidenceState `json:"pmb_present"`
	POBoxOrRRBoxRequired   EvidenceState `json:"po_box_or_rr_box_required"`
	POBoxOrRRBoxValid      EvidenceState `json:"po_box_or_rr_box_valid"`
	AddressType            string        `json:"address_type"`
	RecordType             string        `json:"record_type"`
	ZIPCodeType            string        `json:"zip_code_type"`
	DefaultBuildingAddress EvidenceState `json:"default_building_address"`
}

type AddressValidationDeliveryPoint struct {
	DPVConfirmation      string        `json:"dpv_confirmation"`
	DPVFootnotes         []string      `json:"dpv_footnotes"`
	DPVActive            EvidenceState `json:"dpv_active"`
	DPVVacant            EvidenceState `json:"dpv_vacant"`
	DPVCMRA              EvidenceState `json:"dpv_cmra"`
	DPVThrowback         EvidenceState `json:"dpv_throwback"`
	DPVNoSecureLocation  EvidenceState `json:"dpv_no_secure_location"`
	DPVDoorNotAccessible EvidenceState `json:"dpv_door_not_accessible"`
	EWSMatch             EvidenceState `json:"ews_match"`
	SuiteReturnCode      string        `json:"suite_return_code,omitempty"`
	LACSIndicator        string        `json:"lacs_indicator,omitempty"`
	LACSReturnCode       string        `json:"lacs_return_code,omitempty"`
}

type AddressValidationConfidenceEvidence struct {
	Score *float64 `json:"score,omitempty"`
	Level string   `json:"level"`
}

type ValidationDecision struct {
	Outcome               ValidationDecisionOutcome       `json:"outcome"`
	CorrectionClass       ValidationCorrectionClass       `json:"correction_class"`
	ApprovalKind          ValidationApprovalKind          `json:"approval_kind"`
	SelectedAddressSource ValidationSelectedAddressSource `json:"selected_address_source,omitempty"`
	Reasons               []string                        `json:"reasons"`
	EvidenceVersion       string                          `json:"evidence_version"`
}

func ClassifyValidationEvidence(evidence AddressValidationEvidence) ValidationDecision {
	evidence = normalizeAddressValidationEvidence(evidence)
	deliverability := evidence.Deliverability
	if deliverability == "" {
		deliverability = evidence.ProviderDeliverability
	}

	if evidence.Provider == ProviderLob && evidence.ProviderMode == "test" && !evidence.ProviderFixture {
		return providerUnavailableDecision("lob_test_fixture_required")
	}
	if evidence.Provider == ProviderLob && evidence.ProviderMode == "test" && evidence.ProviderFixture {
		return classifyLobTestFixtureEvidence(deliverability)
	}

	switch deliverability {
	case "deliverable", "deliverable_missing_unit", "deliverable_incorrect_unit", "deliverable_unnecessary_unit", "undeliverable":
	default:
		return providerUnavailableDecision("unknown_deliverability")
	}

	if deliverability == "undeliverable" {
		return undeliverableDecision("provider_undeliverable")
	}
	if evidence.ValidAddress == EvidenceNo {
		return providerUnavailableDecision("valid_address_false")
	}

	if reason := hardUndeliverableReason(evidence); reason != "" {
		return undeliverableDecision(reason)
	}
	if reason := malformedDeliveryPointReason(evidence); reason != "" {
		return providerUnavailableDecision(reason)
	}
	if reason := unknownFootnoteReason(evidence); reason != "" {
		return providerUnavailableDecision(reason)
	}
	if reason := unknownConfidenceReason(evidence); reason != "" {
		return providerUnavailableDecision(reason)
	}
	if reason := materialCorrectionReason(deliverability, evidence); reason != "" {
		return needsUserChoiceDecision(ValidationCorrectionMaterialCorrection, reason)
	}
	if reason := materialRiskReason(evidence); reason != "" {
		return needsUserChoiceDecision(ValidationCorrectionMaterialRisk, reason)
	}

	if deliverability == "deliverable_unnecessary_unit" && !safeStandardizationEvidence(evidence) {
		return needsUserChoiceDecision(ValidationCorrectionMaterialCorrection, "unnecessary_unit_not_proven_safe")
	}
	if !safeStandardizationEvidence(evidence) {
		return providerUnavailableDecision("insufficient_safe_standardization_evidence")
	}

	return ValidationDecision{
		Outcome:               ValidationDecisionAutoContinue,
		CorrectionClass:       ValidationCorrectionSafeStandardization,
		ApprovalKind:          ValidationApprovalAutoStandardized,
		SelectedAddressSource: ValidationSelectedAddressProviderNormalized,
		Reasons:               []string{"dpv_delivery_point_confirmed"},
		EvidenceVersion:       AddressValidationEvidenceVersion,
	}
}

func SnapshotFieldsFromDecision(evidence AddressValidationEvidence, decision ValidationDecision) (domain.AddressValidationStatus, domain.AddressValidationCorrection) {
	deliverability := normalizedDeliverability(evidence.Deliverability)
	if deliverability == "" {
		deliverability = normalizedDeliverability(evidence.ProviderDeliverability)
	}

	switch decision.Outcome {
	case ValidationDecisionAutoContinue:
		return domain.AddressValidationDeliverable, domain.AddressCorrectionNone
	case ValidationDecisionNeedsUserChoice:
		return domain.AddressValidationNeedsCorrection, correctionFromEvidence(deliverability, evidence, decision)
	case ValidationDecisionBlockUndeliverable:
		return domain.AddressValidationUndeliverable, domain.AddressCorrectionUnknown
	default:
		return domain.AddressValidationProviderUnavailable, domain.AddressCorrectionUnknown
	}
}

func classifyLobTestFixtureEvidence(deliverability string) ValidationDecision {
	switch deliverability {
	case "deliverable", "deliverable_unnecessary_unit":
		return ValidationDecision{
			Outcome:               ValidationDecisionAutoContinue,
			CorrectionClass:       ValidationCorrectionSafeStandardization,
			ApprovalKind:          ValidationApprovalAutoStandardized,
			SelectedAddressSource: ValidationSelectedAddressProviderNormalized,
			Reasons:               []string{"lob_test_fixture_deliverable"},
			EvidenceVersion:       AddressValidationEvidenceVersion,
		}
	case "deliverable_missing_unit":
		return needsUserChoiceDecision(ValidationCorrectionMaterialCorrection, "provider_missing_unit")
	case "deliverable_incorrect_unit":
		return needsUserChoiceDecision(ValidationCorrectionMaterialCorrection, "provider_incorrect_unit")
	case "undeliverable":
		return undeliverableDecision("provider_undeliverable")
	default:
		return providerUnavailableDecision("unknown_deliverability")
	}
}

func normalizeAddressValidationEvidence(evidence AddressValidationEvidence) AddressValidationEvidence {
	evidence.Provider = strings.ToLower(strings.TrimSpace(evidence.Provider))
	evidence.ProviderReferenceID = strings.TrimSpace(evidence.ProviderReferenceID)
	evidence.ProviderMode = strings.ToLower(strings.TrimSpace(evidence.ProviderMode))
	evidence.Country = strings.ToUpper(strings.TrimSpace(evidence.Country))
	if evidence.Country == "" {
		evidence.Country = "US"
	}
	evidence.Deliverability = normalizedDeliverability(evidence.Deliverability)
	evidence.ProviderDeliverability = normalizedDeliverability(evidence.ProviderDeliverability)
	evidence.ValidAddress = normalizedEvidenceState(evidence.ValidAddress)
	evidence.Components = normalizeComponentEvidence(evidence.Components)
	evidence.DeliveryPoint = normalizeDeliveryPointEvidence(evidence.DeliveryPoint)
	evidence.Confidence.Level = strings.ToLower(strings.TrimSpace(evidence.Confidence.Level))
	if evidence.Confidence.Level == "" {
		evidence.Confidence.Level = "unknown"
	}
	return evidence
}

func normalizeComponentEvidence(components AddressValidationComponentEvidence) AddressValidationComponentEvidence {
	components.PrimaryNumberPresent = normalizedEvidenceState(components.PrimaryNumberPresent)
	components.PrimaryNumberChanged = normalizedEvidenceState(components.PrimaryNumberChanged)
	components.StreetNameChanged = normalizedEvidenceState(components.StreetNameChanged)
	components.StreetSuffixChanged = normalizedEvidenceState(components.StreetSuffixChanged)
	components.CityChanged = normalizedEvidenceState(components.CityChanged)
	components.StateChanged = normalizedEvidenceState(components.StateChanged)
	components.FiveDigitZIPChanged = normalizedEvidenceState(components.FiveDigitZIPChanged)
	components.ZIPPlus4Added = normalizedEvidenceState(components.ZIPPlus4Added)
	components.CountryChanged = normalizedEvidenceState(components.CountryChanged)
	components.SecondaryPresent = normalizedEvidenceState(components.SecondaryPresent)
	components.SecondaryRequired = normalizedEvidenceState(components.SecondaryRequired)
	components.SecondaryValid = normalizedEvidenceState(components.SecondaryValid)
	components.PMBRequired = normalizedEvidenceState(components.PMBRequired)
	components.PMBPresent = normalizedEvidenceState(components.PMBPresent)
	components.POBoxOrRRBoxRequired = normalizedEvidenceState(components.POBoxOrRRBoxRequired)
	components.POBoxOrRRBoxValid = normalizedEvidenceState(components.POBoxOrRRBoxValid)
	components.AddressType = strings.ToLower(strings.TrimSpace(components.AddressType))
	components.RecordType = strings.ToLower(strings.TrimSpace(components.RecordType))
	components.ZIPCodeType = strings.ToLower(strings.TrimSpace(components.ZIPCodeType))
	components.DefaultBuildingAddress = normalizedEvidenceState(components.DefaultBuildingAddress)
	return components
}

func normalizeDeliveryPointEvidence(deliveryPoint AddressValidationDeliveryPoint) AddressValidationDeliveryPoint {
	deliveryPoint.DPVConfirmation = strings.ToUpper(strings.TrimSpace(deliveryPoint.DPVConfirmation))
	deliveryPoint.DPVFootnotes = normalizeFootnotes(deliveryPoint.DPVFootnotes)
	deliveryPoint.DPVActive = normalizedEvidenceState(deliveryPoint.DPVActive)
	deliveryPoint.DPVVacant = normalizedEvidenceState(deliveryPoint.DPVVacant)
	deliveryPoint.DPVCMRA = normalizedEvidenceState(deliveryPoint.DPVCMRA)
	deliveryPoint.DPVThrowback = normalizedEvidenceState(deliveryPoint.DPVThrowback)
	deliveryPoint.DPVNoSecureLocation = normalizedEvidenceState(deliveryPoint.DPVNoSecureLocation)
	deliveryPoint.DPVDoorNotAccessible = normalizedEvidenceState(deliveryPoint.DPVDoorNotAccessible)
	deliveryPoint.EWSMatch = normalizedEvidenceState(deliveryPoint.EWSMatch)
	deliveryPoint.SuiteReturnCode = strings.ToUpper(strings.TrimSpace(deliveryPoint.SuiteReturnCode))
	deliveryPoint.LACSIndicator = strings.ToUpper(strings.TrimSpace(deliveryPoint.LACSIndicator))
	deliveryPoint.LACSReturnCode = strings.ToUpper(strings.TrimSpace(deliveryPoint.LACSReturnCode))
	return deliveryPoint
}

func normalizedEvidenceState(state EvidenceState) EvidenceState {
	switch strings.ToLower(strings.TrimSpace(string(state))) {
	case string(EvidenceYes), "true", "y", "1":
		return EvidenceYes
	case string(EvidenceNo), "false", "n", "0":
		return EvidenceNo
	default:
		return EvidenceUnknown
	}
}

func normalizedDeliverability(value string) string {
	return strings.ToLower(strings.TrimSpace(value))
}

func providerUnavailableDecision(reason string) ValidationDecision {
	return ValidationDecision{
		Outcome:         ValidationDecisionBlockProviderUnavailable,
		CorrectionClass: ValidationCorrectionProviderUnavailable,
		ApprovalKind:    ValidationApprovalBlocked,
		Reasons:         []string{reason},
		EvidenceVersion: AddressValidationEvidenceVersion,
	}
}

func undeliverableDecision(reason string) ValidationDecision {
	return ValidationDecision{
		Outcome:         ValidationDecisionBlockUndeliverable,
		CorrectionClass: ValidationCorrectionUndeliverable,
		ApprovalKind:    ValidationApprovalBlocked,
		Reasons:         []string{reason},
		EvidenceVersion: AddressValidationEvidenceVersion,
	}
}

func needsUserChoiceDecision(class ValidationCorrectionClass, reason string) ValidationDecision {
	return ValidationDecision{
		Outcome:         ValidationDecisionNeedsUserChoice,
		CorrectionClass: class,
		ApprovalKind:    ValidationApprovalUserSelected,
		Reasons:         []string{reason},
		EvidenceVersion: AddressValidationEvidenceVersion,
	}
}

func hardUndeliverableReason(evidence AddressValidationEvidence) string {
	if evidence.DeliveryPoint.DPVConfirmation == "N" {
		return "dpv_not_confirmed"
	}
	if evidence.Components.PrimaryNumberPresent == EvidenceNo {
		return "primary_number_missing"
	}
	for _, footnote := range evidence.DeliveryPoint.DPVFootnotes {
		switch footnote {
		case "M1", "M3":
			return "primary_number_invalid"
		case "P1", "P3":
			return "box_number_invalid"
		case "R7":
			return "phantom_route"
		}
	}
	if evidence.Components.POBoxOrRRBoxRequired == EvidenceYes && evidence.Components.POBoxOrRRBoxValid == EvidenceNo {
		return "box_number_invalid"
	}
	return ""
}

func malformedDeliveryPointReason(evidence AddressValidationEvidence) string {
	switch evidence.DeliveryPoint.DPVConfirmation {
	case "Y", "D", "S", "N":
		return ""
	default:
		if evidence.DeliveryPoint.DPVConfirmation == "" {
			return "missing_dpv_confirmation"
		}
		return "unknown_dpv_confirmation"
	}
}

func unknownFootnoteReason(evidence AddressValidationEvidence) string {
	for _, footnote := range evidence.DeliveryPoint.DPVFootnotes {
		if _, ok := knownDPVFootnotes[footnote]; !ok {
			return "unknown_dpv_footnote"
		}
	}
	return ""
}

func unknownConfidenceReason(evidence AddressValidationEvidence) string {
	switch evidence.Confidence.Level {
	case "high", "medium", "low", "unknown":
		return ""
	default:
		return "unknown_confidence_level"
	}
}

func materialCorrectionReason(deliverability string, evidence AddressValidationEvidence) string {
	switch deliverability {
	case "deliverable_missing_unit":
		return "provider_missing_unit"
	case "deliverable_incorrect_unit":
		return "provider_incorrect_unit"
	}
	switch evidence.DeliveryPoint.DPVConfirmation {
	case "D":
		return "dpv_secondary_missing"
	case "S":
		return "dpv_secondary_invalid"
	}
	if evidence.Components.PrimaryNumberChanged == EvidenceYes {
		return "primary_number_changed"
	}
	if evidence.Components.StreetNameChanged == EvidenceYes {
		return "street_name_changed"
	}
	if evidence.Components.StreetSuffixChanged == EvidenceYes {
		return "street_suffix_changed"
	}
	if evidence.Components.CityChanged == EvidenceYes {
		return "city_changed"
	}
	if evidence.Components.StateChanged == EvidenceYes {
		return "state_changed"
	}
	if evidence.Components.FiveDigitZIPChanged == EvidenceYes {
		return "five_digit_zip_changed"
	}
	if evidence.Components.CountryChanged == EvidenceYes {
		return "country_changed"
	}
	if evidence.Components.SecondaryRequired == EvidenceYes && evidence.Components.SecondaryPresent == EvidenceNo {
		return "secondary_missing"
	}
	if evidence.Components.SecondaryValid == EvidenceNo {
		return "secondary_invalid"
	}
	if evidence.Components.PMBRequired == EvidenceYes && evidence.Components.PMBPresent == EvidenceNo {
		return "pmb_missing"
	}
	if evidence.Components.DefaultBuildingAddress == EvidenceYes {
		return "default_building_address"
	}
	for _, footnote := range evidence.DeliveryPoint.DPVFootnotes {
		switch footnote {
		case "N1", "C1":
			return "secondary_missing"
		case "CC":
			return "secondary_invalid"
		case "R1":
			return "pmb_missing"
		}
	}
	return ""
}

func materialRiskReason(evidence AddressValidationEvidence) string {
	switch {
	case evidence.DeliveryPoint.DPVActive == EvidenceNo:
		return "dpv_inactive"
	case evidence.DeliveryPoint.DPVVacant == EvidenceYes:
		return "dpv_vacant"
	case evidence.DeliveryPoint.DPVThrowback == EvidenceYes:
		return "dpv_throwback"
	case evidence.DeliveryPoint.DPVNoSecureLocation == EvidenceYes:
		return "dpv_no_secure_location"
	case evidence.DeliveryPoint.DPVDoorNotAccessible == EvidenceYes:
		return "dpv_door_not_accessible"
	case evidence.DeliveryPoint.EWSMatch == EvidenceYes:
		return "ews_match"
	case evidence.DeliveryPoint.DPVCMRA == EvidenceYes && evidence.Components.PMBRequired == EvidenceYes && evidence.Components.PMBPresent == EvidenceNo:
		return "cmra_pmb_missing"
	}
	switch evidence.Confidence.Level {
	case "low":
		return "low_confidence"
	case "medium":
		return "medium_confidence"
	}
	return ""
}

func safeStandardizationEvidence(evidence AddressValidationEvidence) bool {
	if evidence.ValidAddress == EvidenceNo {
		return false
	}
	if evidence.DeliveryPoint.DPVConfirmation != "Y" {
		return false
	}
	if !hasFootnote(evidence, "AA") || !hasFootnote(evidence, "BB") {
		return false
	}
	if materialCorrectionReason(evidence.Deliverability, evidence) != "" {
		return false
	}
	if materialRiskReason(evidence) != "" {
		return false
	}
	if hardUndeliverableReason(evidence) != "" {
		return false
	}
	return true
}

func correctionFromEvidence(deliverability string, evidence AddressValidationEvidence, decision ValidationDecision) domain.AddressValidationCorrection {
	switch deliverability {
	case "deliverable_missing_unit":
		return domain.AddressCorrectionMissingUnit
	case "deliverable_incorrect_unit":
		return domain.AddressCorrectionIncorrectUnit
	case "deliverable_unnecessary_unit":
		return domain.AddressCorrectionUnnecessaryUnit
	}
	for _, reason := range decision.Reasons {
		switch reason {
		case "dpv_secondary_missing", "secondary_missing", "provider_missing_unit":
			return domain.AddressCorrectionMissingUnit
		case "dpv_secondary_invalid", "secondary_invalid", "provider_incorrect_unit":
			return domain.AddressCorrectionIncorrectUnit
		case "unnecessary_unit_not_proven_safe":
			return domain.AddressCorrectionUnnecessaryUnit
		}
	}
	return domain.AddressCorrectionUnknown
}

func hasFootnote(evidence AddressValidationEvidence, code string) bool {
	code = strings.ToUpper(strings.TrimSpace(code))
	for _, footnote := range evidence.DeliveryPoint.DPVFootnotes {
		if footnote == code {
			return true
		}
	}
	return false
}

func normalizeFootnotes(values []string) []string {
	seen := make(map[string]struct{}, len(values))
	for _, value := range values {
		for _, code := range splitFootnoteCodes(value) {
			seen[code] = struct{}{}
		}
	}
	footnotes := make([]string, 0, len(seen))
	for code := range seen {
		footnotes = append(footnotes, code)
	}
	sort.Strings(footnotes)
	return footnotes
}

func splitFootnoteCodes(value string) []string {
	value = strings.ToUpper(strings.TrimSpace(value))
	if value == "" {
		return nil
	}
	value = strings.NewReplacer(",", " ", ";", " ", "|", " ").Replace(value)
	fields := strings.Fields(value)
	if len(fields) > 1 {
		var codes []string
		for _, field := range fields {
			codes = append(codes, splitFootnoteCodes(field)...)
		}
		return codes
	}
	value = strings.TrimSpace(strings.Join(fields, ""))
	if value == "" {
		return nil
	}
	if len(value)%2 != 0 {
		return []string{value}
	}
	codes := make([]string, 0, len(value)/2)
	for i := 0; i < len(value); i += 2 {
		codes = append(codes, value[i:i+2])
	}
	return codes
}

var knownDPVFootnotes = map[string]struct{}{
	"AA": {},
	"BB": {},
	"C1": {},
	"CC": {},
	"F1": {},
	"G1": {},
	"M1": {},
	"M3": {},
	"N1": {},
	"P1": {},
	"P3": {},
	"R1": {},
	"R7": {},
	"U1": {},
}
