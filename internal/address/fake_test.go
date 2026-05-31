package address

import (
	"context"
	"errors"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

func TestFakeProviderDeterministicScenarios(t *testing.T) {
	provider := NewFakeProvider()
	ctx := context.Background()

	tests := []struct {
		name       string
		address    string
		status     domain.AddressValidationStatus
		correction domain.AddressValidationCorrection
		wantErr    error
	}{
		{
			name:       "deliverable",
			address:    "123 Deliverable St\nArlington, VA 22201",
			status:     domain.AddressValidationDeliverable,
			correction: domain.AddressCorrectionNone,
		},
		{
			name:       "needs correction",
			address:    "123 Needs-Correction St\nArlington, VA 22201",
			status:     domain.AddressValidationNeedsCorrection,
			correction: domain.AddressCorrectionStandardized,
		},
		{
			name:       "missing unit",
			address:    "123 Missing-Unit St\nArlington, VA 22201",
			status:     domain.AddressValidationNeedsCorrection,
			correction: domain.AddressCorrectionMissingUnit,
		},
		{
			name:       "undeliverable",
			address:    "123 Undeliverable St\nArlington, VA 22201",
			status:     domain.AddressValidationUndeliverable,
			correction: domain.AddressCorrectionUnknown,
		},
		{
			name:    "provider error",
			address: "123 Provider-Error St\nArlington, VA 22201",
			wantErr: ErrProviderUnavailable,
		},
		{
			name:       "unknown status",
			address:    "123 Unknown-Status St\nArlington, VA 22201",
			status:     domain.AddressValidationStatus("fake_unknown_status"),
			correction: domain.AddressCorrectionUnknown,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := provider.ValidateAddress(ctx, ValidationRequest{
				UserID:  "user_1",
				Purpose: domain.AddressValidationPurposeRecipient,
				Name:    "Grace Hopper",
				Address: domain.NewAddress(tt.address),
				Country: "US",
			})
			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("error = %v, want %v", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if result.Status != tt.status {
				t.Fatalf("status = %s, want %s", result.Status, tt.status)
			}
			if result.CorrectionRequired != tt.correction {
				t.Fatalf("correction = %s, want %s", result.CorrectionRequired, tt.correction)
			}
			if result.ProviderReferenceID == "" {
				t.Fatal("provider reference id should be assigned")
			}
			if result.Evidence.Provider != ProviderFake || result.Decision.Outcome == "" {
				t.Fatalf("provider evidence/decision should be assigned: evidence=%#v decision=%#v", result.Evidence, result.Decision)
			}
		})
	}
}
