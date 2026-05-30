package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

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
	if _, err := service.ApproveAddressValidation(ctx, user.ID, validation.ID); !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("approve unavailable error = %v, want ErrConflict", err)
	}
}

func TestAddressValidationApprovalIsUserScoped(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	owner, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	other, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create other user: %v", err)
	}
	service := NewAddressValidationService(store, nil)

	validation, err := service.ValidateRecipientAddress(ctx, owner.ID, "Grace Hopper", domain.NewAddress("123 Deliverable St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate owner address: %v", err)
	}
	if _, err := service.ApproveAddressValidation(ctx, other.ID, validation.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("cross-user approve error = %v, want ErrNotFound", err)
	}
	got, err := store.GetAddressValidation(ctx, validation.ID)
	if err != nil {
		t.Fatalf("get validation: %v", err)
	}
	if got.Approved {
		t.Fatal("cross-user approval should not approve the snapshot")
	}

	approved, err := service.ApproveAddressValidation(ctx, owner.ID, validation.ID)
	if err != nil {
		t.Fatalf("owner approve: %v", err)
	}
	if !approved.Approved {
		t.Fatal("owner approval should approve the snapshot")
	}
}

func TestAddressValidationReviewReadModel(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, nil)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"),
		Country: "us",
	}

	review, err := service.ReviewAddressValidation(ctx, input)
	if err != nil {
		t.Fatalf("review missing validation: %v", err)
	}
	if review.State != AddressValidationReviewNeedsValidate || !review.CanValidate || review.CanUseForMail {
		t.Fatalf("missing review = %#v", review)
	}

	review, err = service.ValidateAddressForReview(ctx, input)
	if err != nil {
		t.Fatalf("validate for review: %v", err)
	}
	if review.State != AddressValidationReviewNeedsReview || !review.CanApprove || review.CanUseForMail {
		t.Fatalf("corrected review = %#v", review)
	}
	if review.Status != domain.AddressValidationNeedsCorrection || review.NormalizedAddress.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("corrected normalized review = %#v", review)
	}

	review, err = service.ApproveAddressValidationForReview(ctx, user.ID, review.ValidationID)
	if err != nil {
		t.Fatalf("approve for review: %v", err)
	}
	if review.State != AddressValidationReviewReady || !review.Ready || !review.CanUseForMail || review.PrimaryAction != AddressValidationActionNone {
		t.Fatalf("approved review = %#v", review)
	}
	if review.InputAddress.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" ||
		review.CanonicalAddress.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" ||
		review.NormalizedAddress.String() != "123 NEEDS-CORRECTION ST\nARLINGTON, VA 22201" {
		t.Fatalf("approved canonical review = %#v", review)
	}

	undeliverable, err := service.ValidateAddressForReview(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Undeliverable St\nArlington, VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate undeliverable for review: %v", err)
	}
	if undeliverable.State != AddressValidationReviewBlocked || !undeliverable.CanEdit || undeliverable.CanApprove || undeliverable.CanUseForMail {
		t.Fatalf("undeliverable review = %#v", undeliverable)
	}

	unavailable, err := service.ValidateAddressForReview(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Unknown-Status St\nArlington, VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate unknown status for review: %v", err)
	}
	if unavailable.State != AddressValidationReviewBlocked || !unavailable.CanValidate || unavailable.CanApprove || unavailable.CanUseForMail {
		t.Fatalf("unknown-status review = %#v", unavailable)
	}
}

func TestAddressValidationApprovalGate(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, nil)

	deliverableAddress := domain.NewAddress("123 Deliverable St\nArlington, VA 22201")
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: deliverableAddress,
		Country: "US",
	}

	view, err := service.CheckApprovedAddress(ctx, input)
	if err != nil {
		t.Fatalf("check missing approval: %v", err)
	}
	if view.Ready || view.Reason != AddressValidationGateMissing {
		t.Fatalf("missing view = %#v", view)
	}
	_, err = service.RequireApprovedAddress(ctx, input)
	assertAddressGateError(t, err, AddressValidationGateMissing)

	validation, err := service.ValidateRecipientAddress(ctx, user.ID, input.Name, input.Address, input.Country)
	if err != nil {
		t.Fatalf("validate deliverable: %v", err)
	}
	view, err = service.CheckApprovedAddress(ctx, input)
	if err != nil {
		t.Fatalf("check unapproved deliverable: %v", err)
	}
	if view.Ready || view.Reason != AddressValidationGateUnapproved || view.ValidationID != validation.ID {
		t.Fatalf("unapproved view = %#v", view)
	}

	approved, err := service.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve deliverable: %v", err)
	}
	view, err = service.CheckApprovedAddress(ctx, input)
	if err != nil {
		t.Fatalf("check original deliverable after canonical approval: %v", err)
	}
	if view.Ready || view.Reason != AddressValidationGateStale {
		t.Fatalf("original input after canonical approval view = %#v", view)
	}
	canonical, ok := ApprovedCanonicalAddress(approved)
	if !ok {
		t.Fatalf("approved validation missing canonical address: %#v", approved)
	}
	canonicalInput := input
	canonicalInput.Name = canonical.Name
	canonicalInput.Address = canonical.Address
	view, err = service.CheckApprovedAddress(ctx, canonicalInput)
	if err != nil {
		t.Fatalf("check approved canonical deliverable: %v", err)
	}
	if !view.Ready || view.Reason != AddressValidationGateOK || view.ValidationID != approved.ID || view.Status != domain.AddressValidationDeliverable || view.CanonicalAddress.String() != canonical.Address.String() {
		t.Fatalf("approved view = %#v", view)
	}

	staleInput := input
	staleInput.Address = domain.NewAddress("124 Deliverable St\nArlington, VA 22201")
	view, err = service.CheckApprovedAddress(ctx, staleInput)
	if err != nil {
		t.Fatalf("check stale approval: %v", err)
	}
	if view.Ready || view.Reason != AddressValidationGateStale {
		t.Fatalf("stale view = %#v", view)
	}
	_, err = service.RequireApprovedAddress(ctx, staleInput)
	assertAddressGateError(t, err, AddressValidationGateStale)

	correctedAddress := domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201")
	corrected, err := service.ValidateRecipientAddress(ctx, user.ID, input.Name, correctedAddress, input.Country)
	if err != nil {
		t.Fatalf("validate corrected: %v", err)
	}
	corrected, err = service.ApproveAddressValidation(ctx, user.ID, corrected.ID)
	if err != nil {
		t.Fatalf("approve corrected: %v", err)
	}
	view, err = service.CheckApprovedAddress(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    input.Name,
		Address: correctedAddress,
		Country: input.Country,
	})
	if err != nil {
		t.Fatalf("check original correction after canonical approval: %v", err)
	}
	if view.Ready || view.Reason != AddressValidationGateStale {
		t.Fatalf("original correction view = %#v", view)
	}
	correctedCanonical, ok := ApprovedCanonicalAddress(corrected)
	if !ok {
		t.Fatalf("approved correction missing canonical address: %#v", corrected)
	}
	view, err = service.CheckApprovedAddress(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    correctedCanonical.Name,
		Address: correctedCanonical.Address,
		Country: correctedCanonical.Country,
	})
	if err != nil {
		t.Fatalf("check approved canonical correction: %v", err)
	}
	if !view.Ready || view.Reason != AddressValidationGateOK || view.Status != domain.AddressValidationNeedsCorrection || view.CorrectionRequired != domain.AddressCorrectionStandardized || view.CanonicalAddress.String() != correctedCanonical.Address.String() {
		t.Fatalf("corrected view = %#v", view)
	}

	for _, tt := range []struct {
		name    string
		address domain.Address
		reason  AddressValidationGateReason
		status  domain.AddressValidationStatus
	}{
		{
			name:    "undeliverable",
			address: domain.NewAddress("123 Undeliverable St\nArlington, VA 22201"),
			reason:  AddressValidationGateUndeliverable,
			status:  domain.AddressValidationUndeliverable,
		},
		{
			name:    "provider error",
			address: domain.NewAddress("123 Provider-Error St\nArlington, VA 22201"),
			reason:  AddressValidationGateProviderUnavailable,
			status:  domain.AddressValidationProviderUnavailable,
		},
		{
			name:    "unknown status",
			address: domain.NewAddress("123 Unknown-Status St\nArlington, VA 22201"),
			reason:  AddressValidationGateProviderUnavailable,
			status:  domain.AddressValidationProviderUnavailable,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			validation, err := service.ValidateRecipientAddress(ctx, user.ID, input.Name, tt.address, input.Country)
			if err != nil {
				t.Fatalf("validate %s: %v", tt.name, err)
			}
			view, err := service.CheckApprovedAddress(ctx, AddressValidationInput{
				UserID:  user.ID,
				Purpose: domain.AddressValidationPurposeRecipient,
				Name:    input.Name,
				Address: tt.address,
				Country: input.Country,
			})
			if err != nil {
				t.Fatalf("check %s: %v", tt.name, err)
			}
			if view.Ready || view.Reason != tt.reason || view.Status != tt.status || view.ValidationID != validation.ID {
				t.Fatalf("%s view = %#v", tt.name, view)
			}
			_, err = service.RequireApprovedAddress(ctx, AddressValidationInput{
				UserID:  user.ID,
				Purpose: domain.AddressValidationPurposeRecipient,
				Name:    input.Name,
				Address: tt.address,
				Country: input.Country,
			})
			assertAddressGateError(t, err, tt.reason)
		})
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

func TestAddressValidationUsageReportSummarizesSnapshots(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	createUsageSnapshot := func(provider string, purpose domain.AddressValidationPurpose, status domain.AddressValidationStatus, deliverability string, correction domain.AddressValidationCorrection, rawStatus string, approved bool) {
		t.Helper()
		validation := domain.NewAddressValidation(user.ID, purpose, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"))
		validation.NormalizedName = "Grace Hopper"
		validation.NormalizedAddress = domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201")
		validation.Country = "US"
		validation.Provider = provider
		validation.Status = status
		validation.Deliverability = deliverability
		validation.CorrectionRequired = correction
		validation.ProviderRawStatus = rawStatus
		created, err := store.CreateAddressValidation(ctx, validation)
		if err != nil {
			t.Fatalf("create usage snapshot: %v", err)
		}
		if approved {
			if _, err := store.ApproveAddressValidation(ctx, created.ID); err != nil {
				t.Fatalf("approve usage snapshot: %v", err)
			}
		}
	}
	createUsageSnapshot("lob", domain.AddressValidationPurposeRecipient, domain.AddressValidationDeliverable, "deliverable", domain.AddressCorrectionNone, "deliverable", true)
	createUsageSnapshot("lob", domain.AddressValidationPurposeReturn, domain.AddressValidationProviderUnavailable, "unknown", domain.AddressCorrectionUnknown, "provider_error", false)
	createUsageSnapshot("fake", domain.AddressValidationPurposeRecipient, domain.AddressValidationUndeliverable, "undeliverable", domain.AddressCorrectionUnknown, "undeliverable", false)

	service := NewAddressValidationUsageService(store)
	service.now = func() time.Time { return time.Date(2026, 5, 30, 12, 0, 0, 0, time.UTC) }
	report, err := service.Report(ctx, AddressValidationUsageOptions{LobUnitCostCents: 2.5})
	if err != nil {
		t.Fatalf("usage report: %v", err)
	}
	if report.TotalRequests != 3 || report.ApprovedRequests != 1 || report.LobRequests != 2 {
		t.Fatalf("usage report counts = %#v", report)
	}
	if report.LobEstimatedCostUSD != 0.05 {
		t.Fatalf("lob estimated cost = %.4f, want 0.05", report.LobEstimatedCostUSD)
	}
	if report.GeneratedAt.Format(time.RFC3339) != "2026-05-30T12:00:00Z" {
		t.Fatalf("generated at = %s", report.GeneratedAt)
	}

	fakeOnly, err := service.Report(ctx, AddressValidationUsageOptions{Provider: "FAKE", LobUnitCostCents: 2.5})
	if err != nil {
		t.Fatalf("fake usage report: %v", err)
	}
	if fakeOnly.TotalRequests != 1 || fakeOnly.LobRequests != 0 || fakeOnly.LobEstimatedCostUSD != 0 {
		t.Fatalf("fake usage report = %#v, want one non-Lob request", fakeOnly)
	}

	_, err = service.Report(ctx, AddressValidationUsageOptions{LobUnitCostCents: -1})
	if !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatalf("negative unit cost error = %v, want ErrInvalidArgument", err)
	}
}

func assertAddressGateError(t *testing.T, err error, reason AddressValidationGateReason) {
	t.Helper()
	if !errors.Is(err, ErrAddressValidationBlocked) {
		t.Fatalf("error = %v, want ErrAddressValidationBlocked", err)
	}
	var gateErr AddressValidationGateError
	if !errors.As(err, &gateErr) {
		t.Fatalf("error = %T, want AddressValidationGateError", err)
	}
	if gateErr.Reason != reason {
		t.Fatalf("gate reason = %s, want %s", gateErr.Reason, reason)
	}
	if strings.Contains(err.Error(), "123 ") || strings.Contains(err.Error(), "Arlington") {
		t.Fatalf("gate error leaks address: %q", err.Error())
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
