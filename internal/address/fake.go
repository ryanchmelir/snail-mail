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

	return result, nil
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
