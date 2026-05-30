package app

import (
	"context"
	"errors"
	"testing"

	validationprovider "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestAddressValidationServiceFakeScenarios(t *testing.T) {
	ctx := context.Background()

	tests := []struct {
		name          string
		address       string
		status        domain.AddressValidationStatus
		correction    domain.AddressValidationCorrection
		rawStatus     string
		normalized    string
		deliverableOK bool
	}{
		{
			name:          "deliverable",
			address:       "123 Deliverable St\nArlington, VA 22201",
			status:        domain.AddressValidationDeliverable,
			correction:    domain.AddressCorrectionNone,
			rawStatus:     "deliverable",
			normalized:    "123 DELIVERABLE ST\nARLINGTON, VA 22201",
			deliverableOK: true,
		},
		{
			name:       "corrected",
			address:    "123 Needs-Correction St\nArlington, VA 22201",
			status:     domain.AddressValidationNeedsCorrection,
			correction: domain.AddressCorrectionStandardized,
			rawStatus:  "needs-correction",
			normalized: "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201",
		},
		{
			name:       "undeliverable",
			address:    "123 Undeliverable St\nArlington, VA 22201",
			status:     domain.AddressValidationUndeliverable,
			correction: domain.AddressCorrectionUnknown,
			rawStatus:  "undeliverable",
			normalized: "123 UNDELIVERABLE ST\nARLINGTON, VA 22201",
		},
		{
			name:       "provider error",
			address:    "123 Provider-Error St\nArlington, VA 22201",
			status:     domain.AddressValidationProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			rawStatus:  "provider_error",
		},
		{
			name:       "unknown provider status",
			address:    "123 Unknown-Status St\nArlington, VA 22201",
			status:     domain.AddressValidationProviderUnavailable,
			correction: domain.AddressCorrectionUnknown,
			rawStatus:  "fake_unknown_status",
			normalized: "123 UNKNOWN-STATUS ST\nARLINGTON, VA 22201",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			store := memory.NewStore()
			user, err := store.CreateUser(ctx)
			if err != nil {
				t.Fatalf("create user: %v", err)
			}
			service := NewAddressValidationService(store, nil)

			validation, err := service.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress(tt.address), "us")
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if validation.ID == "" {
				t.Fatal("validation id should be assigned")
			}
			if validation.Status != tt.status {
				t.Fatalf("status = %s, want %s", validation.Status, tt.status)
			}
			if validation.CorrectionRequired != tt.correction {
				t.Fatalf("correction = %s, want %s", validation.CorrectionRequired, tt.correction)
			}
			if validation.ProviderRawStatus != tt.rawStatus {
				t.Fatalf("raw status = %q, want %q", validation.ProviderRawStatus, tt.rawStatus)
			}
			if validation.InputAddress.String() != tt.address {
				t.Fatalf("input address was not preserved")
			}
			if validation.NormalizedAddress.String() != tt.normalized {
				t.Fatalf("normalized address = %q, want %q", validation.NormalizedAddress.String(), tt.normalized)
			}
			if validation.Status == domain.AddressValidationDeliverable && !tt.deliverableOK {
				t.Fatal("non-deliverable scenario was marked deliverable")
			}

			got, err := store.GetAddressValidation(ctx, validation.ID)
			if err != nil {
				t.Fatalf("get validation snapshot: %v", err)
			}
			if got.ID != validation.ID || got.InputAddress.String() != tt.address {
				t.Fatalf("stored validation = %#v", got)
			}
		})
	}
}

func TestAddressValidationApprovalFailsClosed(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, nil)

	validation, err := service.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Provider-Error St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate provider error: %v", err)
	}
	if validation.Status != domain.AddressValidationProviderUnavailable {
		t.Fatalf("status = %s, want provider_unavailable", validation.Status)
	}
	if _, err := service.ApproveAddressValidation(ctx, validation.ID); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("approve unavailable error = %v, want ErrConflict", err)
	}
}

func TestAddressValidationServiceProviderErrorOverridesDeliverableResult(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, failingDeliverableAddressProvider{})

	validation, err := service.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if validation.Status != domain.AddressValidationProviderUnavailable {
		t.Fatalf("status = %s, want provider_unavailable", validation.Status)
	}
}

type failingDeliverableAddressProvider struct{}

func (failingDeliverableAddressProvider) ProviderName() string {
	return "fake"
}

func (failingDeliverableAddressProvider) ValidateAddress(context.Context, validationprovider.ValidationRequest) (validationprovider.ValidationResult, error) {
	return validationprovider.ValidationResult{
		Status:             domain.AddressValidationDeliverable,
		CorrectionRequired: domain.AddressCorrectionNone,
	}, errors.New("address validation provider unavailable")
}
