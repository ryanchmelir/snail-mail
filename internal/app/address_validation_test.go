package app

import (
	"context"
	"errors"
	"strings"
	"sync"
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

func TestAddressValidationApprovalGateAcceptsEquivalentStructuredCanonicalFormat(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, supportSummaryProvider{result: supportSummaryProviderResult{
		status:            domain.AddressValidationDeliverable,
		correction:        domain.AddressCorrectionNone,
		decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
		correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
		approvalKind:      domain.AddressValidationApprovalAutoStandardized,
		selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
		normalizedAddress: domain.NewAddress("1 TELEGRAPH HILL BLVD\nSAN FRANCISCO CA 94133-3106"),
	}})

	review, err := service.ContinueStructuredRecipientAddress(
		ctx,
		user.ID,
		"Grace Hopper",
		domain.NewStructuredAddress("deliverable", "", "Test", "CA", "11111", "US"),
	)
	if err != nil {
		t.Fatalf("continue fixture address: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" {
		t.Fatalf("review = %#v, want ready approval", review)
	}

	view, err := service.CheckApprovedAddress(ctx, AddressValidationInput{
		UserID:            user.ID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              "Grace Hopper",
		StructuredAddress: domain.NewStructuredAddress("1 TELEGRAPH HILL BLVD", "", "SAN FRANCISCO", "CA", "94133-3106", "US"),
	})
	if err != nil {
		t.Fatalf("check structured canonical address: %v", err)
	}
	if !view.Ready || view.Reason != AddressValidationGateOK || view.ValidationID != review.ValidationID || view.ApprovalID != review.ApprovalID {
		t.Fatalf("view = %#v, want ready canonical approval", view)
	}
}

func TestAddressValidationApprovalPreservesEnteredNameWhenProviderNormalizesName(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, supportSummaryProvider{result: supportSummaryProviderResult{
		status:            domain.AddressValidationDeliverable,
		correction:        domain.AddressCorrectionNone,
		decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
		correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
		approvalKind:      domain.AddressValidationApprovalAutoStandardized,
		selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
		normalizedName:    "GRACE HOPPER",
		normalizedAddress: domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201"),
	}})

	review, err := service.ContinueRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("continue recipient address: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" {
		t.Fatalf("review = %#v, want ready approval", review)
	}
	if review.NormalizedName != "GRACE HOPPER" {
		t.Fatalf("normalized name = %q, want provider value", review.NormalizedName)
	}
	if review.CanonicalName != "Grace Hopper" {
		t.Fatalf("canonical name = %q, want entered name", review.CanonicalName)
	}
	approval, err := store.GetAddressValidationApprovalByValidation(ctx, review.ValidationID)
	if err != nil {
		t.Fatalf("get approval: %v", err)
	}
	if approval.SelectedName != "Grace Hopper" {
		t.Fatalf("selected name = %q, want entered name", approval.SelectedName)
	}
	if approval.SelectedAddress.String() != "123 MAIN ST\nARLINGTON, VA 22201" {
		t.Fatalf("selected address = %q, want provider-normalized address", approval.SelectedAddress.String())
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

func TestAddressValidationContinueAutoApprovesAndReusesWithoutDuplicateProviderCalls(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	service := NewAddressValidationService(store, provider)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Deliverable St\nArlington, VA 22201"),
		Country: "US",
	}

	review, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue address: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" || review.ValidationID == "" {
		t.Fatalf("continue review = %#v, want ready approval", review)
	}
	if review.CanonicalAddress.String() != "123 DELIVERABLE ST\nARLINGTON, VA 22201" ||
		review.SelectedAddressSource != domain.AddressValidationSelectedAddressProviderNormalized ||
		review.SavedRecordUpdatePolicy != AddressValidationSavedRecordUpdateSafeStandardization {
		t.Fatalf("auto selected review = %#v, want provider-normalized safe standardization", review)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.Count())
	}

	again, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue address again: %v", err)
	}
	if !again.CanUseForMail || again.ApprovalID != review.ApprovalID || provider.Count() != 1 {
		t.Fatalf("second review = %#v provider calls=%d, want reuse", again, provider.Count())
	}
}

func TestAddressValidationContinueSharesInflightProviderCall(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{
		delegate: validationprovider.NewFakeProvider(),
		wait:     make(chan struct{}),
	}
	service := NewAddressValidationService(store, provider)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Deliverable St\nArlington, VA 22201"),
		Country: "US",
	}

	type result struct {
		review AddressValidationReview
		err    error
	}
	results := make(chan result, 2)
	for i := 0; i < 2; i++ {
		go func() {
			review, err := service.ContinueAddress(ctx, input)
			results <- result{review: review, err: err}
		}()
	}
	provider.WaitForCall(t)
	close(provider.wait)

	first := <-results
	second := <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("continue errors = %v / %v", first.err, second.err)
	}
	if !first.review.CanUseForMail || !second.review.CanUseForMail || first.review.ApprovalID != second.review.ApprovalID {
		t.Fatalf("reviews = %#v / %#v, want shared approval", first.review, second.review)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.Count())
	}
}

func TestSavedRecipientReviewUsesApprovalWithoutProviderCall(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	contacts := NewContactService(store)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Deliverable St\nArlington, VA 22201"),
		Country: "US",
	}
	review, err := validationService.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue address: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:                review.CanonicalName,
		Address:             review.CanonicalAddress.String(),
		AddressValidationID: review.ValidationID,
	})
	if err != nil {
		t.Fatalf("save checked contact: %v", err)
	}
	before := provider.Count()
	review, err = validationService.ReviewSavedRecipientValidation(ctx, contact)
	if err != nil {
		t.Fatalf("review saved recipient: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" {
		t.Fatalf("saved recipient review = %#v, want checked", review)
	}
	if provider.Count() != before {
		t.Fatalf("provider calls = %d, want unchanged %d", provider.Count(), before)
	}
}

func TestStructuredSavedRecipientAndReturnAddressReuseWithoutDuplicateProviderCalls(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	contacts := NewContactService(store)
	returnAddresses := NewReturnAddressService(store, validationService)

	recipientAddress := domain.NewStructuredAddress("123 Deliverable St", "", "Arlington", "VA", "22201", "US")
	recipientReview, err := validationService.ContinueStructuredRecipientAddress(ctx, user.ID, "Grace Hopper", recipientAddress)
	if err != nil {
		t.Fatalf("continue structured recipient: %v", err)
	}
	contact, err := contacts.SaveContact(ctx, user.ID, "", ContactInput{
		Name:                recipientReview.CanonicalName,
		StructuredAddress:   recipientAddress,
		AddressValidationID: recipientReview.ValidationID,
	})
	if err != nil {
		t.Fatalf("save structured checked contact: %v", err)
	}
	beforeRecipientReview := provider.Count()
	savedReview, err := validationService.ReviewSavedRecipientValidation(ctx, contact)
	if err != nil {
		t.Fatalf("review structured saved recipient: %v", err)
	}
	if !savedReview.CanUseForMail || savedReview.ApprovalID == "" || provider.Count() != beforeRecipientReview {
		t.Fatalf("saved structured recipient review = %#v calls=%d, want reuse from %d", savedReview, provider.Count(), beforeRecipientReview)
	}

	returnAddress := domain.NewStructuredAddress("2 Return Way", "", "New York", "NY", "10001", "US")
	if _, err := returnAddresses.SaveReturnAddress(ctx, user.ID, ReturnAddressInput{
		Name:              "Ada Lovelace",
		StructuredAddress: returnAddress,
		Country:           "US",
	}); err != nil {
		t.Fatalf("save structured return address: %v", err)
	}
	returnReview, err := validationService.ContinueStructuredReturnAddress(ctx, user.ID, "Ada Lovelace", returnAddress)
	if err != nil {
		t.Fatalf("continue structured return address: %v", err)
	}
	if _, err := returnAddresses.ApproveReturnAddressValidationForReview(ctx, user.ID, returnReview.ValidationID); err != nil {
		t.Fatalf("approve structured return address: %v", err)
	}
	beforeReturnReview := provider.Count()
	reviewedReturn, err := returnAddresses.ReviewReturnAddress(ctx, user.ID)
	if err != nil {
		t.Fatalf("review structured return address: %v", err)
	}
	if !reviewedReturn.Ready || provider.Count() != beforeReturnReview {
		t.Fatalf("structured return review = %#v calls=%d, want reuse from %d", reviewedReturn, provider.Count(), beforeReturnReview)
	}
}

func TestSavedRecipientReviewUpgradesLegacyValidationMetadataWithoutProviderCall(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	service := NewAddressValidationService(store, provider)
	validation, err := service.ValidateRecipientAddress(ctx, user.ID, "Grace Hopper", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = store.ApproveAddressValidation(ctx, validation.ID)
	if err != nil {
		t.Fatalf("legacy approve recipient snapshot: %v", err)
	}
	checkedAt := validation.UpdatedAt
	if validation.ApprovedAt != nil {
		checkedAt = *validation.ApprovedAt
	}
	legacy := domain.NewContact(user.ID, validation.NormalizedName, validation.NormalizedAddress)
	legacy.AddressValidationID = validation.ID
	legacy.AddressValidationCheckedAt = &checkedAt
	legacy.AddressValidationFingerprint = legacy.RecipientAddressValidationFingerprint()
	legacy, err = store.SaveContact(ctx, legacy)
	if err != nil {
		t.Fatalf("save legacy checked contact: %v", err)
	}
	before := provider.Count()

	review, err := service.ReviewSavedRecipientValidation(ctx, legacy)
	if err != nil {
		t.Fatalf("review legacy saved recipient: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" {
		t.Fatalf("legacy saved recipient review = %#v, want approval-backed reuse", review)
	}
	if provider.Count() != before {
		t.Fatalf("provider calls = %d, want unchanged %d", provider.Count(), before)
	}
	upgraded, err := store.GetContact(ctx, legacy.ID)
	if err != nil {
		t.Fatalf("get upgraded contact: %v", err)
	}
	if upgraded.AddressValidationApprovalID != review.ApprovalID || !upgraded.HasReusableRecipientAddressValidation() {
		t.Fatalf("upgraded contact = %#v, want reusable approval metadata", upgraded)
	}
}

func TestReturnAddressContinueUsesApprovalWithoutDuplicateProviderCalls(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    "Ada Lovelace",
		Address: domain.NewAddress("987 Deliverable Rd\nArlington, VA 22201"),
		Country: "US",
	}

	first, err := validationService.ContinueReturnAddress(ctx, user.ID, input.Name, input.Address, input.Country)
	if err != nil {
		t.Fatalf("continue return address: %v", err)
	}
	second, err := validationService.ContinueReturnAddress(ctx, user.ID, input.Name, input.Address, input.Country)
	if err != nil {
		t.Fatalf("continue return address again: %v", err)
	}
	if !first.CanUseForMail || !second.CanUseForMail || first.ApprovalID != second.ApprovalID {
		t.Fatalf("return reviews = %#v / %#v, want approval reuse", first, second)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.Count())
	}
}

func TestAddressValidationContinueReusesBlockedSnapshotsWithoutProviderRetry(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	service := NewAddressValidationService(store, provider)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Provider-Error St\nArlington, VA 22201"),
		Country: "US",
	}
	review, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue provider-error address: %v", err)
	}
	if review.State != AddressValidationReviewBlocked || review.Reason != AddressValidationGateProviderUnavailable {
		t.Fatalf("blocked review = %#v", review)
	}
	again, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue provider-error address again: %v", err)
	}
	if again.Reason != AddressValidationGateProviderUnavailable || provider.Count() != 1 {
		t.Fatalf("second blocked review = %#v provider calls=%d, want snapshot reuse", again, provider.Count())
	}
}

func TestAddressValidationContinueRejectsSelectedAddressMismatchWithoutProviderRetry(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingContinueAddressProvider{delegate: validationprovider.NewFakeProvider()}
	service := NewAddressValidationService(store, provider)
	input := AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"),
		Country: "US",
	}
	review, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue needs-correction address: %v", err)
	}
	if review.State != AddressValidationReviewNeedsReview || review.PrimaryAction != AddressValidationActionApprove {
		t.Fatalf("needs-correction review = %#v, want user choice", review)
	}
	if _, err := service.ApproveAddressValidationForReview(ctx, user.ID, review.ValidationID); err != nil {
		t.Fatalf("approve suggested correction: %v", err)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls after approval = %d, want 1", provider.Count())
	}

	originalAgain, err := service.ContinueAddress(ctx, input)
	if err != nil {
		t.Fatalf("continue original after corrected approval: %v", err)
	}
	if originalAgain.State != AddressValidationReviewNeedsValidate || originalAgain.Reason != AddressValidationGateStale {
		t.Fatalf("original review after corrected approval = %#v, want stale", originalAgain)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls after stale reuse = %d, want 1", provider.Count())
	}

	canonicalInput := input
	canonicalInput.Name = originalAgain.CanonicalName
	canonicalInput.Address = originalAgain.CanonicalAddress
	canonical, err := service.ContinueAddress(ctx, canonicalInput)
	if err != nil {
		t.Fatalf("continue canonical after corrected approval: %v", err)
	}
	if !canonical.CanUseForMail || canonical.ApprovalID != originalAgain.ApprovalID {
		t.Fatalf("canonical review = %#v, want approved selected address", canonical)
	}
	if provider.Count() != 1 {
		t.Fatalf("provider calls after canonical reuse = %d, want 1", provider.Count())
	}
}

func TestAddressValidationSupportSummaryLabels(t *testing.T) {
	tests := []struct {
		name           string
		result         supportSummaryProviderResult
		approve        bool
		inputAddress   domain.Address
		summaryAddress domain.Address
		wantState      AddressValidationSupportState
		wantCategory   AddressValidationEvidenceCategory
	}{
		{
			name: "exact deliverable",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationDeliverable,
				correction:        domain.AddressCorrectionNone,
				decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
				correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
				approvalKind:      domain.AddressValidationApprovalAutoStandardized,
				selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
				normalizedAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			},
			approve:        true,
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			wantState:      AddressValidationSupportChecked,
			wantCategory:   AddressValidationEvidenceCategoryExactDeliverable,
		},
		{
			name: "safe standardization",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationDeliverable,
				correction:        domain.AddressCorrectionNone,
				decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
				correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
				approvalKind:      domain.AddressValidationApprovalAutoStandardized,
				selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
				normalizedAddress: domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201-1000"),
			},
			approve:        true,
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201-1000"),
			wantState:      AddressValidationSupportStandardizedForMail,
			wantCategory:   AddressValidationEvidenceCategorySafeStandardization,
		},
		{
			name: "material correction",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationNeedsCorrection,
				correction:        domain.AddressCorrectionMissingUnit,
				decisionOutcome:   domain.AddressValidationDecisionNeedsUserChoice,
				correctionClass:   domain.AddressValidationCorrectionClassMaterialCorrection,
				approvalKind:      domain.AddressValidationApprovalUserSelected,
				selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
				normalizedAddress: domain.NewAddress("123 MAIN ST\nAPT 4\nARLINGTON, VA 22201"),
			},
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			wantState:      AddressValidationSupportNeedsUserChoice,
			wantCategory:   AddressValidationEvidenceCategoryMaterialCorrection,
		},
		{
			name: "undeliverable",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationUndeliverable,
				correction:        domain.AddressCorrectionUnknown,
				decisionOutcome:   domain.AddressValidationDecisionBlockUndeliverable,
				correctionClass:   domain.AddressValidationCorrectionClassUndeliverable,
				approvalKind:      domain.AddressValidationApprovalBlocked,
				normalizedAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			},
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			wantState:      AddressValidationSupportUndeliverable,
			wantCategory:   AddressValidationEvidenceCategoryUndeliverable,
		},
		{
			name: "provider unavailable",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationProviderUnavailable,
				correction:        domain.AddressCorrectionUnknown,
				decisionOutcome:   domain.AddressValidationDecisionBlockProviderUnavailable,
				correctionClass:   domain.AddressValidationCorrectionClassProviderUnavailable,
				approvalKind:      domain.AddressValidationApprovalBlocked,
				normalizedAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			},
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			wantState:      AddressValidationSupportProviderUnavailable,
			wantCategory:   AddressValidationEvidenceCategoryProviderUnavailable,
		},
		{
			name: "stale fingerprint",
			result: supportSummaryProviderResult{
				status:            domain.AddressValidationDeliverable,
				correction:        domain.AddressCorrectionNone,
				decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
				correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
				approvalKind:      domain.AddressValidationApprovalAutoStandardized,
				selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
				normalizedAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
			},
			approve:        true,
			inputAddress:   domain.NewAddress("123 Main St\nArlington, VA 22201"),
			summaryAddress: domain.NewAddress("999 Changed St\nArlington, VA 22201"),
			wantState:      AddressValidationSupportStaleMismatch,
			wantCategory:   AddressValidationEvidenceCategoryStaleMismatch,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := context.Background()
			store := memory.NewStore()
			user, err := store.CreateUser(ctx)
			if err != nil {
				t.Fatalf("create user: %v", err)
			}
			service := NewAddressValidationService(store, supportSummaryProvider{result: tt.result})
			input := AddressValidationInput{
				UserID:  user.ID,
				Purpose: domain.AddressValidationPurposeRecipient,
				Name:    "Grace Hopper",
				Address: tt.inputAddress,
				Country: "US",
			}
			validation, err := service.ValidateAddress(ctx, input)
			if err != nil {
				t.Fatalf("validate address: %v", err)
			}
			if tt.approve {
				if _, err := service.ApproveAddressValidation(ctx, user.ID, validation.ID); err != nil {
					t.Fatalf("approve address: %v", err)
				}
			}
			summary, err := service.SupportSummaryForValidation(ctx, AddressValidationInput{
				UserID:  user.ID,
				Purpose: domain.AddressValidationPurposeRecipient,
				Name:    "Grace Hopper",
				Address: tt.summaryAddress,
				Country: "US",
			}, validation.ID)
			if err != nil {
				t.Fatalf("support summary: %v", err)
			}
			if summary.State != tt.wantState || summary.EvidenceCategory != tt.wantCategory {
				t.Fatalf("summary = %#v, want state=%s category=%s", summary, tt.wantState, tt.wantCategory)
			}
			if summary.Provider != validationprovider.ProviderLob || summary.ProviderMode != "test" {
				t.Fatalf("provider summary = %q/%q, want lob/test", summary.Provider, summary.ProviderMode)
			}
		})
	}
}

func TestAddressValidationSupportSummaryUpdatedForThisLetter(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	canonical := domain.NewAddress("123 MAIN ST\nAPT 4\nARLINGTON, VA 22201")
	service := NewAddressValidationService(store, supportSummaryProvider{result: supportSummaryProviderResult{
		status:            domain.AddressValidationNeedsCorrection,
		correction:        domain.AddressCorrectionMissingUnit,
		decisionOutcome:   domain.AddressValidationDecisionNeedsUserChoice,
		correctionClass:   domain.AddressValidationCorrectionClassMaterialCorrection,
		approvalKind:      domain.AddressValidationApprovalUserSelected,
		selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
		normalizedAddress: canonical,
	}})
	validation, err := service.ValidateAddress(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nArlington, VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate address: %v", err)
	}
	if _, err := service.ApproveAddressValidation(ctx, user.ID, validation.ID); err != nil {
		t.Fatalf("approve address: %v", err)
	}
	summary, err := service.SupportSummaryForValidation(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: canonical,
		Country: "US",
	}, validation.ID)
	if err != nil {
		t.Fatalf("support summary: %v", err)
	}
	if summary.State != AddressValidationSupportUpdatedForThisLetter || summary.EvidenceCategory != AddressValidationEvidenceCategoryMaterialCorrection {
		t.Fatalf("summary = %#v, want updated_for_this_letter/material_correction", summary)
	}
}

func TestAddressValidationSupportSummaryMissing(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	service := NewAddressValidationService(store, supportSummaryProvider{})
	summary, err := service.SupportSummary(ctx, AddressValidationInput{
		UserID:  user.ID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    "Grace Hopper",
		Address: domain.NewAddress("123 Main St\nArlington, VA 22201"),
		Country: "US",
	})
	if err != nil {
		t.Fatalf("support summary: %v", err)
	}
	if summary.State != AddressValidationSupportMissing || summary.EvidenceCategory != AddressValidationEvidenceCategoryMissing || summary.Provider != "" {
		t.Fatalf("summary = %#v, want missing without provider metadata", summary)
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

type supportSummaryProviderResult struct {
	status            domain.AddressValidationStatus
	correction        domain.AddressValidationCorrection
	decisionOutcome   domain.AddressValidationDecisionOutcome
	correctionClass   domain.AddressValidationCorrectionClass
	approvalKind      domain.AddressValidationApprovalKind
	selectedSource    domain.AddressValidationSelectedAddressSource
	normalizedName    string
	normalizedAddress domain.Address
}

type supportSummaryProvider struct {
	result supportSummaryProviderResult
}

func (p supportSummaryProvider) ProviderName() string {
	return validationprovider.ProviderLob
}

func (p supportSummaryProvider) ValidateAddress(_ context.Context, request validationprovider.ValidationRequest) (validationprovider.ValidationResult, error) {
	normalized := p.result.normalizedAddress
	if normalized.Empty() {
		normalized = request.Address
	}
	status := p.result.status
	if status == "" {
		status = domain.AddressValidationProviderUnavailable
	}
	correction := p.result.correction
	if correction == "" {
		correction = domain.AddressCorrectionUnknown
	}
	decisionOutcome := p.result.decisionOutcome
	if decisionOutcome == "" {
		decisionOutcome = domain.AddressValidationDecisionBlockProviderUnavailable
	}
	correctionClass := p.result.correctionClass
	if correctionClass == "" {
		correctionClass = domain.AddressValidationCorrectionClassProviderUnavailable
	}
	approvalKind := p.result.approvalKind
	if approvalKind == "" {
		approvalKind = domain.AddressValidationApprovalBlocked
	}
	selectedSource := p.result.selectedSource
	if selectedSource == "" && status == domain.AddressValidationDeliverable {
		selectedSource = domain.AddressValidationSelectedAddressProviderNormalized
	}
	normalizedName := p.result.normalizedName
	if normalizedName == "" {
		normalizedName = request.Name
	}
	return validationprovider.ValidationResult{
		NormalizedName:     normalizedName,
		NormalizedAddress:  normalized,
		Country:            request.Country,
		Status:             status,
		Deliverability:     string(status),
		CorrectionRequired: correction,
		Provider:           validationprovider.ProviderLob,
		ProviderRawStatus:  string(status),
		Evidence: validationprovider.AddressValidationEvidence{
			Provider:          validationprovider.ProviderLob,
			ProviderMode:      "test",
			Country:           request.Country,
			Deliverability:    string(status),
			ValidAddress:      validationprovider.EvidenceYes,
			NormalizedName:    normalizedName,
			NormalizedAddress: normalized,
		},
		Decision: validationprovider.ValidationDecision{
			Outcome:               validationprovider.ValidationDecisionOutcome(decisionOutcome),
			CorrectionClass:       validationprovider.ValidationCorrectionClass(correctionClass),
			ApprovalKind:          validationprovider.ValidationApprovalKind(approvalKind),
			SelectedAddressSource: validationprovider.ValidationSelectedAddressSource(selectedSource),
			Reasons:               []string{"support_summary_test"},
			EvidenceVersion:       validationprovider.AddressValidationEvidenceVersion,
		},
	}, nil
}

func (failingDeliverableAddressProvider) ProviderName() string {
	return "fake"
}

func (failingDeliverableAddressProvider) ValidateAddress(context.Context, validationprovider.ValidationRequest) (validationprovider.ValidationResult, error) {
	return validationprovider.ValidationResult{
		Status:             domain.AddressValidationDeliverable,
		CorrectionRequired: domain.AddressCorrectionNone,
	}, errors.New("address validation provider unavailable")
}

type countingContinueAddressProvider struct {
	delegate validationprovider.AddressValidationProvider
	wait     chan struct{}
	entered  chan struct{}
	once     sync.Once
	mu       sync.Mutex
	calls    int
}

func (p *countingContinueAddressProvider) ProviderName() string {
	if p.delegate == nil {
		return "counting"
	}
	return p.delegate.ProviderName()
}

func (p *countingContinueAddressProvider) ValidateAddress(ctx context.Context, request validationprovider.ValidationRequest) (validationprovider.ValidationResult, error) {
	p.mu.Lock()
	p.calls++
	p.mu.Unlock()
	p.once.Do(func() {
		p.mu.Lock()
		defer p.mu.Unlock()
		if p.entered == nil {
			p.entered = make(chan struct{})
		}
		close(p.entered)
	})
	if p.wait != nil {
		select {
		case <-p.wait:
		case <-ctx.Done():
			return validationprovider.ValidationResult{}, ctx.Err()
		}
	}
	if p.delegate == nil {
		return validationprovider.ValidationResult{}, validationprovider.ErrProviderUnavailable
	}
	return p.delegate.ValidateAddress(ctx, request)
}

func (p *countingContinueAddressProvider) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.calls
}

func (p *countingContinueAddressProvider) WaitForCall(t *testing.T) {
	t.Helper()
	p.mu.Lock()
	if p.entered == nil {
		p.entered = make(chan struct{})
	}
	entered := p.entered
	p.mu.Unlock()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("provider was not called")
	}
}
