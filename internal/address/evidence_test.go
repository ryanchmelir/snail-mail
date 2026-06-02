package address

import (
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

func TestClassifyValidationEvidence(t *testing.T) {
	tests := []struct {
		name       string
		mutate     func(*AddressValidationEvidence)
		outcome    ValidationDecisionOutcome
		class      ValidationCorrectionClass
		correction domain.AddressValidationCorrection
		reason     string
	}{
		{
			name:       "dpv y full match auto continues",
			outcome:    ValidationDecisionAutoContinue,
			class:      ValidationCorrectionSafeStandardization,
			correction: domain.AddressCorrectionNone,
			reason:     "dpv_delivery_point_confirmed",
		},
		{
			name: "zip plus four addition remains safe standardization",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.ZIPPlus4Added = EvidenceYes
			},
			outcome:    ValidationDecisionAutoContinue,
			class:      ValidationCorrectionSafeStandardization,
			correction: domain.AddressCorrectionNone,
			reason:     "dpv_delivery_point_confirmed",
		},
		{
			name: "deliverable unnecessary unit auto continues when dpv proves safe",
			mutate: func(e *AddressValidationEvidence) {
				e.Deliverability = "deliverable_unnecessary_unit"
				e.ProviderDeliverability = "deliverable_unnecessary_unit"
				e.Components.SecondaryRequired = EvidenceNo
			},
			outcome:    ValidationDecisionAutoContinue,
			class:      ValidationCorrectionSafeStandardization,
			correction: domain.AddressCorrectionNone,
			reason:     "dpv_delivery_point_confirmed",
		},
		{
			name: "dpv d requires missing unit choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Deliverability = "deliverable_missing_unit"
				e.ProviderDeliverability = "deliverable_missing_unit"
				e.DeliveryPoint.DPVConfirmation = "D"
				e.DeliveryPoint.DPVFootnotes = []string{"AA", "N1"}
				e.Components.SecondaryRequired = EvidenceYes
				e.Components.SecondaryPresent = EvidenceNo
				e.Components.SecondaryValid = EvidenceNo
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionMissingUnit,
			reason:     "provider_missing_unit",
		},
		{
			name: "dpv s requires invalid unit choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Deliverability = "deliverable_incorrect_unit"
				e.ProviderDeliverability = "deliverable_incorrect_unit"
				e.DeliveryPoint.DPVConfirmation = "S"
				e.DeliveryPoint.DPVFootnotes = []string{"AA", "CC"}
				e.Components.SecondaryRequired = EvidenceYes
				e.Components.SecondaryPresent = EvidenceYes
				e.Components.SecondaryValid = EvidenceNo
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionIncorrectUnit,
			reason:     "provider_incorrect_unit",
		},
		{
			name: "dpv n blocks undeliverable",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVConfirmation = "N"
				e.DeliveryPoint.DPVFootnotes = []string{"AA"}
			},
			outcome:    ValidationDecisionBlockUndeliverable,
			class:      ValidationCorrectionUndeliverable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "dpv_not_confirmed",
		},
		{
			name: "missing primary number blocks undeliverable",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.PrimaryNumberPresent = EvidenceNo
			},
			outcome:    ValidationDecisionBlockUndeliverable,
			class:      ValidationCorrectionUndeliverable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "primary_number_missing",
		},
		{
			name: "primary number changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.PrimaryNumberChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "primary_number_changed",
		},
		{
			name: "street name changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.StreetNameChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "street_name_changed",
		},
		{
			name: "street suffix changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.StreetSuffixChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "street_suffix_changed",
		},
		{
			name: "city changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.CityChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "city_changed",
		},
		{
			name: "state changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.StateChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "state_changed",
		},
		{
			name: "five digit zip changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.FiveDigitZIPChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "five_digit_zip_changed",
		},
		{
			name: "country changed needs user choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Components.CountryChanged = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialCorrection,
			correction: domain.AddressCorrectionUnknown,
			reason:     "country_changed",
		},
		{
			name: "inactive dpv needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVActive = EvidenceNo
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "dpv_inactive",
		},
		{
			name: "vacant dpv needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVVacant = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "dpv_vacant",
		},
		{
			name: "ews match needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.EWSMatch = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "ews_match",
		},
		{
			name: "no secure location needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVNoSecureLocation = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "dpv_no_secure_location",
		},
		{
			name: "door inaccessible needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVDoorNotAccessible = EvidenceYes
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "dpv_door_not_accessible",
		},
		{
			name: "low confidence needs risk choice",
			mutate: func(e *AddressValidationEvidence) {
				e.Confidence.Level = "low"
			},
			outcome:    ValidationDecisionNeedsUserChoice,
			class:      ValidationCorrectionMaterialRisk,
			correction: domain.AddressCorrectionUnknown,
			reason:     "low_confidence",
		},
		{
			name: "unknown deliverability blocks provider unavailable",
			mutate: func(e *AddressValidationEvidence) {
				e.Deliverability = "new_lob_status"
				e.ProviderDeliverability = "new_lob_status"
			},
			outcome:    ValidationDecisionBlockProviderUnavailable,
			class:      ValidationCorrectionProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "unknown_deliverability",
		},
		{
			name: "unknown dpv confirmation blocks provider unavailable",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVConfirmation = "Z"
			},
			outcome:    ValidationDecisionBlockProviderUnavailable,
			class:      ValidationCorrectionProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "unknown_dpv_confirmation",
		},
		{
			name: "unknown dpv footnote blocks provider unavailable",
			mutate: func(e *AddressValidationEvidence) {
				e.DeliveryPoint.DPVFootnotes = []string{"AA", "BB", "ZZ"}
			},
			outcome:    ValidationDecisionBlockProviderUnavailable,
			class:      ValidationCorrectionProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "unknown_dpv_footnote",
		},
		{
			name: "valid address false blocks provider unavailable",
			mutate: func(e *AddressValidationEvidence) {
				e.ValidAddress = EvidenceNo
			},
			outcome:    ValidationDecisionBlockProviderUnavailable,
			class:      ValidationCorrectionProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "valid_address_false",
		},
		{
			name: "unknown confidence level blocks provider unavailable",
			mutate: func(e *AddressValidationEvidence) {
				e.Confidence.Level = "surprising"
			},
			outcome:    ValidationDecisionBlockProviderUnavailable,
			class:      ValidationCorrectionProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			reason:     "unknown_confidence_level",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			evidence := safeEvidenceFixture()
			if tt.mutate != nil {
				tt.mutate(&evidence)
			}
			decision := ClassifyValidationEvidence(evidence)
			if decision.Outcome != tt.outcome || decision.CorrectionClass != tt.class {
				t.Fatalf("decision = %#v, want outcome=%s class=%s", decision, tt.outcome, tt.class)
			}
			if !hasReason(decision, tt.reason) {
				t.Fatalf("decision reasons = %#v, want %q", decision.Reasons, tt.reason)
			}
			status, correction := SnapshotFieldsFromDecision(evidence, decision)
			if correction != tt.correction {
				t.Fatalf("snapshot correction = %s, want %s for status %s", correction, tt.correction, status)
			}
			switch tt.outcome {
			case ValidationDecisionAutoContinue:
				if status != domain.AddressValidationDeliverable {
					t.Fatalf("status = %s, want deliverable", status)
				}
				if decision.SelectedAddressSource != ValidationSelectedAddressProviderNormalized {
					t.Fatalf("selected address source = %s, want provider_normalized", decision.SelectedAddressSource)
				}
			case ValidationDecisionNeedsUserChoice:
				if status != domain.AddressValidationNeedsCorrection {
					t.Fatalf("status = %s, want needs_correction", status)
				}
			case ValidationDecisionBlockUndeliverable:
				if status != domain.AddressValidationUndeliverable {
					t.Fatalf("status = %s, want undeliverable", status)
				}
			case ValidationDecisionBlockProviderUnavailable:
				if status != domain.AddressValidationProviderUnavailable {
					t.Fatalf("status = %s, want provider_unavailable", status)
				}
			}
		})
	}
}

func safeEvidenceFixture() AddressValidationEvidence {
	score := 97.0
	return AddressValidationEvidence{
		Provider:               ProviderLob,
		ProviderReferenceID:    "us_ver_test",
		Country:                "US",
		Deliverability:         "deliverable",
		ProviderDeliverability: "deliverable",
		ValidAddress:           EvidenceYes,
		Components: AddressValidationComponentEvidence{
			PrimaryNumberPresent:   EvidenceYes,
			SecondaryPresent:       EvidenceNo,
			SecondaryRequired:      EvidenceNo,
			SecondaryValid:         EvidenceUnknown,
			DefaultBuildingAddress: EvidenceNo,
		},
		DeliveryPoint: AddressValidationDeliveryPoint{
			DPVConfirmation: "Y",
			DPVFootnotes:    []string{"AA", "BB"},
			DPVActive:       EvidenceYes,
			DPVVacant:       EvidenceNo,
			EWSMatch:        EvidenceNo,
		},
		Confidence: AddressValidationConfidenceEvidence{
			Score: &score,
			Level: "high",
		},
	}
}

func hasReason(decision ValidationDecision, reason string) bool {
	for _, got := range decision.Reasons {
		if got == reason {
			return true
		}
	}
	return false
}
