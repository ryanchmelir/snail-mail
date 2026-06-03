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

func TestReturnAddressServiceCanonicalizesApprovedCorrection(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	service := NewReturnAddressService(store, validationService)

	missing, err := service.ReviewReturnAddress(ctx, user.ID)
	if err != nil {
		t.Fatalf("review missing return address: %v", err)
	}
	if missing.Configured || missing.Ready || provider.calls != 0 {
		t.Fatalf("missing review = %#v calls=%d", missing, provider.calls)
	}

	saved, err := service.SaveReturnAddress(ctx, user.ID, ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Needs-Correction Way\nNew York, NY 10001",
		Country:      "us",
		ReceiptEmail: " ada@example.test ",
	})
	if err != nil {
		t.Fatalf("save return address: %v", err)
	}
	if !saved.Configured || saved.Ready || saved.Validation.CanUseForMail || provider.calls != 0 {
		t.Fatalf("saved view = %#v calls=%d", saved, provider.calls)
	}
	if saved.ReturnAddress.ReceiptEmail != "ada@example.test" {
		t.Fatalf("saved receipt email = %q", saved.ReturnAddress.ReceiptEmail)
	}

	validated, err := service.ValidateReturnAddressForReview(ctx, user.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls after explicit validation = %d, want 1", provider.calls)
	}
	if validated.Validation.Status != domain.AddressValidationNeedsCorrection || !validated.Validation.CanApprove || validated.Ready {
		t.Fatalf("validated return address = %#v", validated)
	}

	approved, err := service.ApproveReturnAddressValidationForReview(ctx, user.ID, validated.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("approval should not call provider, calls=%d", provider.calls)
	}
	if !approved.Ready || approved.Message != "return address approved" {
		t.Fatalf("approved view = %#v", approved)
	}
	if got := approved.ReturnAddress.Address.String(); got != "1 NEEDS-CORRECTION WAY\nNEW YORK, NY 10001" {
		t.Fatalf("canonical return address = %q", got)
	}
	if approved.ReturnAddress.AddressValidationID != validated.Validation.ValidationID {
		t.Fatalf("return validation id = %s, want %s", approved.ReturnAddress.AddressValidationID, validated.Validation.ValidationID)
	}
	if approved.ReturnAddress.ReceiptEmail != "ada@example.test" {
		t.Fatalf("approval should preserve receipt email, got %q", approved.ReturnAddress.ReceiptEmail)
	}

	snapshot, err := store.GetAddressValidation(ctx, validated.Validation.ValidationID)
	if err != nil {
		t.Fatalf("get validation snapshot: %v", err)
	}
	if snapshot.InputAddress.String() != "1 Needs-Correction Way\nNew York, NY 10001" ||
		snapshot.NormalizedAddress.String() != "1 NEEDS-CORRECTION WAY\nNEW YORK, NY 10001" {
		t.Fatalf("snapshot did not preserve entered and normalized forms: %#v", snapshot)
	}

	reviewed, err := service.ReviewReturnAddress(ctx, user.ID)
	if err != nil {
		t.Fatalf("review approved return address: %v", err)
	}
	if !reviewed.Ready || provider.calls != 1 {
		t.Fatalf("passive review = %#v calls=%d", reviewed, provider.calls)
	}

	stale, err := service.SaveReturnAddress(ctx, user.ID, ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Needs-Correction Way\nNew York, NY 10001",
		Country: "US",
	})
	if err != nil {
		t.Fatalf("save stale return address: %v", err)
	}
	if stale.Ready || stale.Validation.Reason != AddressValidationGateStale || provider.calls != 1 {
		t.Fatalf("original return address after canonical approval = %#v calls=%d", stale, provider.calls)
	}
}

func TestReturnAddressServiceApprovalPreservesEnteredNameWhenProviderNormalizesName(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validationService := NewAddressValidationService(store, supportSummaryProvider{result: supportSummaryProviderResult{
		status:            domain.AddressValidationDeliverable,
		correction:        domain.AddressCorrectionNone,
		decisionOutcome:   domain.AddressValidationDecisionAutoContinue,
		correctionClass:   domain.AddressValidationCorrectionClassSafeStandardization,
		approvalKind:      domain.AddressValidationApprovalAutoStandardized,
		selectedSource:    domain.AddressValidationSelectedAddressProviderNormalized,
		normalizedName:    "ADA LOVELACE",
		normalizedAddress: domain.NewAddress("1 RETURN WAY\nNEW YORK, NY 10001"),
	}})
	service := NewReturnAddressService(store, validationService)

	if _, err := service.SaveReturnAddress(ctx, user.ID, ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Return Way\nNew York, NY 10001",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	validated, err := service.ValidateReturnAddressForReview(ctx, user.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	if validated.Validation.NormalizedName != "ADA LOVELACE" {
		t.Fatalf("normalized name = %q, want provider value", validated.Validation.NormalizedName)
	}

	approved, err := service.ApproveReturnAddressValidationForReview(ctx, user.ID, validated.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	if approved.ReturnAddress.Name != "Ada Lovelace" {
		t.Fatalf("return name = %q, want entered name", approved.ReturnAddress.Name)
	}
	if approved.ReturnAddress.Address.String() != "1 RETURN WAY\nNEW YORK, NY 10001" {
		t.Fatalf("return address = %q, want provider-normalized address", approved.ReturnAddress.Address.String())
	}
}

func TestReturnAddressServiceUpgradesLegacyValidationMetadataWithoutProviderCall(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	service := NewReturnAddressService(store, validationService)

	validation, err := validationService.ValidateReturnAddress(ctx, user.ID, "Ada Lovelace", domain.NewAddress("1 Needs-Correction Way\nNew York, NY 10001"), "US")
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	validation, err = store.ApproveAddressValidation(ctx, validation.ID)
	if err != nil {
		t.Fatalf("legacy approve return snapshot: %v", err)
	}
	legacy := domain.NewReturnAddress(user.ID, validation.NormalizedName, validation.NormalizedAddress, validation.Country)
	legacy.AddressValidationID = validation.ID
	if _, err := store.SaveReturnAddress(ctx, legacy); err != nil {
		t.Fatalf("save legacy checked return address: %v", err)
	}
	before := provider.calls

	review, err := service.ReviewReturnAddress(ctx, user.ID)
	if err != nil {
		t.Fatalf("review legacy return address: %v", err)
	}
	if !review.Ready || review.Validation.ApprovalID == "" {
		t.Fatalf("legacy return review = %#v, want approval-backed reuse", review)
	}
	if provider.calls != before {
		t.Fatalf("provider calls = %d, want unchanged %d", provider.calls, before)
	}
	upgraded, err := store.GetReturnAddress(ctx, user.ID)
	if err != nil {
		t.Fatalf("get upgraded return address: %v", err)
	}
	if upgraded.AddressValidationApprovalID != review.Validation.ApprovalID || !upgraded.HasReusableReturnAddressValidation() {
		t.Fatalf("upgraded return address = %#v, want reusable approval metadata", upgraded)
	}
}

func TestReturnAddressServicePersistsAutoContinueApprovalSelectedAddress(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	provider := &countingAddressProvider{delegate: validationprovider.NewFakeProvider()}
	validationService := NewAddressValidationService(store, provider)
	service := NewReturnAddressService(store, validationService)

	entered := ReturnAddressInput{
		Name:         "Ada Lovelace",
		Address:      "1 Return Way\nNew York, NY 10001",
		Country:      "US",
		ReceiptEmail: "ada@example.test",
	}
	if _, err := service.SaveReturnAddress(ctx, user.ID, entered); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	review, err := validationService.ContinueReturnAddress(ctx, user.ID, entered.Name, domain.NewAddress(entered.Address), entered.Country)
	if err != nil {
		t.Fatalf("continue return address: %v", err)
	}
	if !review.CanUseForMail || review.ApprovalID == "" {
		t.Fatalf("continue review = %#v, want auto-approved selected address", review)
	}

	approved, err := service.ApproveReturnAddressValidationForReview(ctx, user.ID, review.ValidationID)
	if err != nil {
		t.Fatalf("persist auto-approved return address: %v", err)
	}
	if !approved.Ready || provider.calls != 1 {
		t.Fatalf("approved view = %#v calls=%d", approved, provider.calls)
	}
	if review.SelectedAddressSource != domain.AddressValidationSelectedAddressProviderNormalized ||
		review.SavedRecordUpdatePolicy != AddressValidationSavedRecordUpdateSafeStandardization {
		t.Fatalf("continue review = %#v, want provider-normalized safe standardization", review)
	}
	if got := approved.ReturnAddress.Address.String(); got != "1 RETURN WAY\nNEW YORK, NY 10001" {
		t.Fatalf("stored selected return address = %q, want provider-normalized address", got)
	}
	if approved.ReturnAddress.AddressValidationApprovalID != review.ApprovalID || !approved.ReturnAddress.HasReusableReturnAddressValidation() {
		t.Fatalf("stored return metadata = %#v, want reusable approval %s", approved.ReturnAddress, review.ApprovalID)
	}
}

func TestReturnAddressServiceApprovalIsPurposeAndUserScoped(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	owner, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create owner: %v", err)
	}
	other, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create other: %v", err)
	}
	validationService := NewAddressValidationService(store, nil)
	service := NewReturnAddressService(store, validationService)

	recipient, err := validationService.ValidateRecipientAddress(ctx, owner.ID, "Grace Hopper", domain.NewAddress("123 Main St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	if _, err := service.ApproveReturnAddressValidationForReview(ctx, owner.ID, recipient.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("recipient approval as return error = %v, want ErrNotFound", err)
	}

	if _, err := service.SaveReturnAddress(ctx, owner.ID, ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Return Way\nNew York, NY 10001",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	validated, err := service.ValidateReturnAddressForReview(ctx, owner.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	if _, err := service.ApproveReturnAddressValidationForReview(ctx, other.ID, validated.Validation.ValidationID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("cross-user return approval error = %v, want ErrNotFound", err)
	}
}

type countingAddressProvider struct {
	delegate validationprovider.AddressValidationProvider
	calls    int
}

func (p *countingAddressProvider) ProviderName() string {
	if p.delegate == nil {
		return validationprovider.ProviderFake
	}
	return p.delegate.ProviderName()
}

func (p *countingAddressProvider) ValidateAddress(ctx context.Context, request validationprovider.ValidationRequest) (validationprovider.ValidationResult, error) {
	p.calls++
	if p.delegate == nil {
		p.delegate = validationprovider.NewFakeProvider()
	}
	return p.delegate.ValidateAddress(ctx, request)
}
