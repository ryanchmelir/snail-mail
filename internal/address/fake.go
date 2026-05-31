package address

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

var ErrProviderUnavailable = errors.New("address validation provider unavailable")

type FakeProvider struct{}

func NewFakeProvider() *FakeProvider {
	return &FakeProvider{}
}

func (p *FakeProvider) ProviderName() string {
	return ProviderFake
}

func (p *FakeProvider) ValidateAddress(ctx context.Context, request ValidationRequest) (ValidationResult, error) {
	if err := ctx.Err(); err != nil {
		return ValidationResult{}, err
	}
	if request.UserID == "" || !request.Purpose.Valid() || strings.TrimSpace(request.Name) == "" || request.Address.Empty() {
		return ValidationResult{}, errors.New("invalid address validation request")
	}

	text := strings.ToLower(request.Name + "\n" + strings.Join(request.Address.Lines(), "\n"))
	scenario := "deliverable"
	switch {
	case strings.Contains(text, "provider-error"):
		return ValidationResult{}, ErrProviderUnavailable
	case strings.Contains(text, "unknown-status"):
		scenario = "unknown-status"
	case strings.Contains(text, "undeliverable"):
		scenario = "undeliverable"
	case strings.Contains(text, "needs-correction"),
		strings.Contains(text, "missing-unit"),
		strings.Contains(text, "incorrect-unit"),
		strings.Contains(text, "unnecessary-unit"),
		strings.Contains(text, "standardized"):
		scenario = "needs-correction"
	}

	country := strings.ToUpper(strings.TrimSpace(request.Country))
	if country == "" {
		country = "US"
	}

	result := ValidationResult{
		NormalizedName:      strings.TrimSpace(request.Name),
		NormalizedAddress:   fakeNormalizedAddress(request.Address),
		Country:             country,
		Provider:            ProviderFake,
		ProviderReferenceID: fakeReferenceID(scenario, request),
		ProviderRawStatus:   scenario,
	}

	switch scenario {
	case "deliverable":
		result.Status = domain.AddressValidationDeliverable
		result.Deliverability = "deliverable"
		result.CorrectionRequired = domain.AddressCorrectionNone
		result.ConfidenceScore = 0.99
	case "needs-correction":
		result.Status = domain.AddressValidationNeedsCorrection
		result.Deliverability = "deliverable"
		result.CorrectionRequired = fakeCorrectionRequired(text)
		result.ConfidenceScore = 0.86
	case "undeliverable":
		result.Status = domain.AddressValidationUndeliverable
		result.Deliverability = "undeliverable"
		result.CorrectionRequired = domain.AddressCorrectionUnknown
		result.ConfidenceScore = 0.12
	case "unknown-status":
		result.Status = domain.AddressValidationStatus("fake_unknown_status")
		result.Deliverability = "unknown"
		result.CorrectionRequired = domain.AddressCorrectionUnknown
		result.ConfidenceScore = 0
		result.ProviderRawStatus = "fake_unknown_status"
	}

	result.Evidence = fakeEvidence(result)
	result.Decision = fakeDecision(scenario)
	return result, nil
}

func fakeEvidence(result ValidationResult) AddressValidationEvidence {
	score := result.ConfidenceScore * 100
	return AddressValidationEvidence{
		Provider:               ProviderFake,
		ProviderReferenceID:    result.ProviderReferenceID,
		Country:                result.Country,
		Deliverability:         result.Deliverability,
		ProviderDeliverability: result.ProviderRawStatus,
		ValidAddress:           fakeValidAddressState(result.Status),
		NormalizedName:         result.NormalizedName,
		NormalizedAddress:      result.NormalizedAddress,
		Components: AddressValidationComponentEvidence{
			PrimaryNumberPresent: EvidenceUnknown,
			SecondaryPresent:     EvidenceUnknown,
			SecondaryRequired:    EvidenceUnknown,
			SecondaryValid:       EvidenceUnknown,
		},
		DeliveryPoint: AddressValidationDeliveryPoint{
			DPVConfirmation: "Y",
			DPVFootnotes:    []string{"AA", "BB"},
			DPVActive:       EvidenceYes,
			DPVVacant:       EvidenceNo,
		},
		Confidence: AddressValidationConfidenceEvidence{
			Score: &score,
			Level: fakeConfidenceLevel(result.Status),
		},
	}
}

func fakeDecision(scenario string) ValidationDecision {
	switch scenario {
	case "deliverable":
		return ValidationDecision{
			Outcome:               ValidationDecisionAutoContinue,
			CorrectionClass:       ValidationCorrectionSafeStandardization,
			ApprovalKind:          ValidationApprovalAutoStandardized,
			SelectedAddressSource: ValidationSelectedAddressEntered,
			Reasons:               []string{"fake_deliverable"},
			EvidenceVersion:       AddressValidationEvidenceVersion,
		}
	case "needs-correction":
		return needsUserChoiceDecision(ValidationCorrectionMaterialCorrection, "fake_needs_correction")
	case "undeliverable":
		return undeliverableDecision("fake_undeliverable")
	default:
		return providerUnavailableDecision("fake_provider_unavailable")
	}
}

func fakeValidAddressState(status domain.AddressValidationStatus) EvidenceState {
	switch status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
		return EvidenceYes
	case domain.AddressValidationUndeliverable:
		return EvidenceNo
	default:
		return EvidenceUnknown
	}
}

func fakeConfidenceLevel(status domain.AddressValidationStatus) string {
	switch status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
		return "high"
	case domain.AddressValidationUndeliverable:
		return "low"
	default:
		return "unknown"
	}
}

func fakeNormalizedAddress(input domain.Address) domain.Address {
	lines := input.Lines()
	normalized := make([]string, 0, len(lines))
	for _, line := range lines {
		normalized = append(normalized, strings.ToUpper(strings.TrimSpace(line)))
	}
	return domain.NewAddressLines(normalized)
}

func fakeCorrectionRequired(text string) domain.AddressValidationCorrection {
	switch {
	case strings.Contains(text, "missing-unit"):
		return domain.AddressCorrectionMissingUnit
	case strings.Contains(text, "incorrect-unit"):
		return domain.AddressCorrectionIncorrectUnit
	case strings.Contains(text, "unnecessary-unit"):
		return domain.AddressCorrectionUnnecessaryUnit
	case strings.Contains(text, "standardized"):
		return domain.AddressCorrectionStandardized
	default:
		return domain.AddressCorrectionStandardized
	}
}

func fakeReferenceID(scenario string, request ValidationRequest) string {
	h := sha256.Sum256([]byte(scenario + "\x00" + request.Name + "\x00" + strings.Join(request.Address.Lines(), "\n")))
	return "av_fake_" + hex.EncodeToString(h[:])[:16]
}
