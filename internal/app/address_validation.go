package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"

	validationprovider "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type AddressValidationInput struct {
	UserID            domain.UserID
	Purpose           domain.AddressValidationPurpose
	Name              string
	Address           domain.Address
	StructuredAddress domain.StructuredAddress
	Country           string
}

type AddressValidationGateReason string

const (
	AddressValidationGateOK                  AddressValidationGateReason = "ok"
	AddressValidationGateMissing             AddressValidationGateReason = "missing"
	AddressValidationGateStale               AddressValidationGateReason = "stale"
	AddressValidationGateUnapproved          AddressValidationGateReason = "unapproved"
	AddressValidationGateUndeliverable       AddressValidationGateReason = "undeliverable"
	AddressValidationGateProviderUnavailable AddressValidationGateReason = "provider_unavailable"
)

var ErrAddressValidationBlocked = errors.New("address validation blocked")

type AddressValidationGateError struct {
	Purpose      domain.AddressValidationPurpose
	Reason       AddressValidationGateReason
	Status       domain.AddressValidationStatus
	ValidationID domain.AddressValidationID
	ApprovalID   domain.AddressValidationApprovalID
}

func (e AddressValidationGateError) Error() string {
	if e.ValidationID != "" {
		return fmt.Sprintf("address validation blocked: purpose=%s reason=%s status=%s validation_id=%s", e.Purpose, e.Reason, e.Status, e.ValidationID)
	}
	return fmt.Sprintf("address validation blocked: purpose=%s reason=%s status=%s", e.Purpose, e.Reason, e.Status)
}

func (e AddressValidationGateError) Unwrap() error {
	return ErrAddressValidationBlocked
}

type AddressValidationGateView struct {
	Purpose                           domain.AddressValidationPurpose
	RequiredName                      string
	RequiredAddress                   domain.Address
	Country                           string
	ValidationID                      domain.AddressValidationID
	ApprovalID                        domain.AddressValidationApprovalID
	Status                            domain.AddressValidationStatus
	CorrectionRequired                domain.AddressValidationCorrection
	Approved                          bool
	Ready                             bool
	Reason                            AddressValidationGateReason
	Provider                          string
	ProviderMode                      string
	DecisionOutcome                   domain.AddressValidationDecisionOutcome
	CorrectionClass                   domain.AddressValidationCorrectionClass
	ApprovalKind                      domain.AddressValidationApprovalKind
	DecisionReasonCodes               []string
	SelectedAddressFingerprint        string
	SelectedAddressSource             domain.AddressValidationSelectedAddressSource
	SelectedAddressChangedFromEntered bool
	NormalizedName                    string
	NormalizedAddress                 domain.Address
	CanonicalName                     string
	CanonicalAddress                  domain.Address
}

type AddressValidationReviewState string

const (
	AddressValidationReviewUnknown       AddressValidationReviewState = "unknown"
	AddressValidationReviewReady         AddressValidationReviewState = "ready"
	AddressValidationReviewNeedsReview   AddressValidationReviewState = "needs_review"
	AddressValidationReviewNeedsValidate AddressValidationReviewState = "needs_validate"
	AddressValidationReviewBlocked       AddressValidationReviewState = "blocked"
)

type AddressValidationReviewAction string

const (
	AddressValidationActionNone     AddressValidationReviewAction = "none"
	AddressValidationActionValidate AddressValidationReviewAction = "validate"
	AddressValidationActionApprove  AddressValidationReviewAction = "approve"
	AddressValidationActionEdit     AddressValidationReviewAction = "edit"
)

type AddressValidationSavedRecordUpdatePolicy string

const (
	AddressValidationSavedRecordUpdateNone                AddressValidationSavedRecordUpdatePolicy = "none"
	AddressValidationSavedRecordUpdateMetadataOnly        AddressValidationSavedRecordUpdatePolicy = "metadata_only"
	AddressValidationSavedRecordUpdateSafeStandardization AddressValidationSavedRecordUpdatePolicy = "safe_standardization"
	AddressValidationSavedRecordUpdateUserChoiceRequired  AddressValidationSavedRecordUpdatePolicy = "user_choice_required"
	AddressValidationSavedRecordUpdateBlocked             AddressValidationSavedRecordUpdatePolicy = "blocked"
)

type AddressValidationReview struct {
	Purpose                           domain.AddressValidationPurpose
	InputName                         string
	InputAddress                      domain.Address
	Country                           string
	ValidationID                      domain.AddressValidationID
	ApprovalID                        domain.AddressValidationApprovalID
	Status                            domain.AddressValidationStatus
	CorrectionRequired                domain.AddressValidationCorrection
	Approved                          bool
	Ready                             bool
	Reason                            AddressValidationGateReason
	State                             AddressValidationReviewState
	PrimaryAction                     AddressValidationReviewAction
	Provider                          string
	ProviderMode                      string
	DecisionOutcome                   domain.AddressValidationDecisionOutcome
	CorrectionClass                   domain.AddressValidationCorrectionClass
	ApprovalKind                      domain.AddressValidationApprovalKind
	DecisionReasonCodes               []string
	SelectedAddressFingerprint        string
	SelectedAddressSource             domain.AddressValidationSelectedAddressSource
	SelectedAddressChangedFromEntered bool
	CanValidate                       bool
	CanApprove                        bool
	CanEdit                           bool
	CanUseForMail                     bool
	SavedRecordUpdatePolicy           AddressValidationSavedRecordUpdatePolicy
	Message                           string
	NormalizedName                    string
	NormalizedAddress                 domain.Address
	CanonicalName                     string
	CanonicalAddress                  domain.Address
}

type AddressValidationSupportState string

const (
	AddressValidationSupportChecked              AddressValidationSupportState = "checked"
	AddressValidationSupportStandardizedForMail  AddressValidationSupportState = "standardized_for_mailing"
	AddressValidationSupportUpdatedForThisLetter AddressValidationSupportState = "updated_for_this_letter"
	AddressValidationSupportNeedsUserChoice      AddressValidationSupportState = "needs_user_choice"
	AddressValidationSupportUndeliverable        AddressValidationSupportState = "undeliverable"
	AddressValidationSupportProviderUnavailable  AddressValidationSupportState = "provider_unavailable"
	AddressValidationSupportStaleMismatch        AddressValidationSupportState = "stale_mismatch"
	AddressValidationSupportMissing              AddressValidationSupportState = "missing"
)

type AddressValidationEvidenceCategory string

const (
	AddressValidationEvidenceCategoryExactDeliverable    AddressValidationEvidenceCategory = "exact_deliverable"
	AddressValidationEvidenceCategorySafeStandardization AddressValidationEvidenceCategory = "safe_standardization"
	AddressValidationEvidenceCategoryMaterialCorrection  AddressValidationEvidenceCategory = "material_correction"
	AddressValidationEvidenceCategoryMaterialRisk        AddressValidationEvidenceCategory = "material_risk"
	AddressValidationEvidenceCategoryUndeliverable       AddressValidationEvidenceCategory = "undeliverable"
	AddressValidationEvidenceCategoryProviderUnavailable AddressValidationEvidenceCategory = "provider_unavailable"
	AddressValidationEvidenceCategoryStaleMismatch       AddressValidationEvidenceCategory = "stale_mismatch"
	AddressValidationEvidenceCategoryMissing             AddressValidationEvidenceCategory = "missing"
	AddressValidationEvidenceCategoryUnknown             AddressValidationEvidenceCategory = "unknown"
)

type AddressValidationSupportSummary struct {
	Purpose                    domain.AddressValidationPurpose
	State                      AddressValidationSupportState
	EvidenceCategory           AddressValidationEvidenceCategory
	Provider                   string
	ProviderMode               string
	Reason                     AddressValidationGateReason
	Status                     domain.AddressValidationStatus
	DecisionOutcome            domain.AddressValidationDecisionOutcome
	CorrectionClass            domain.AddressValidationCorrectionClass
	ApprovalKind               domain.AddressValidationApprovalKind
	SelectedAddressSource      domain.AddressValidationSelectedAddressSource
	ValidationIDPresent        bool
	ApprovalIDPresent          bool
	SelectedFingerprintPresent bool
	DecisionReasonCodes        []string
}

type AddressValidationCanonicalAddress struct {
	Name         string
	Address      domain.Address
	Country      string
	ValidationID domain.AddressValidationID
	ApprovalID   domain.AddressValidationApprovalID
}

type AddressValidationService struct {
	store    storage.Store
	provider validationprovider.AddressValidationProvider
	mu       sync.Mutex
	inFlight map[string]*addressValidationInFlight
}

type addressValidationInFlight struct {
	done   chan struct{}
	review AddressValidationReview
	err    error
}

func NewAddressValidationService(store storage.Store, provider validationprovider.AddressValidationProvider) *AddressValidationService {
	if provider == nil {
		provider = validationprovider.NewFakeProvider()
	}
	return &AddressValidationService{store: store, provider: provider, inFlight: make(map[string]*addressValidationInFlight)}
}

func (s *AddressValidationService) ValidateRecipientAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ValidateStructuredRecipientAddress(ctx context.Context, userID domain.UserID, name string, address domain.StructuredAddress) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:            userID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              name,
		StructuredAddress: address,
	})
}

func (s *AddressValidationService) ValidateReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ValidateStructuredReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.StructuredAddress) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:            userID,
		Purpose:           domain.AddressValidationPurposeReturn,
		Name:              name,
		StructuredAddress: address,
	})
}

func (s *AddressValidationService) ContinueRecipientAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (AddressValidationReview, error) {
	return s.ContinueAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ContinueStructuredRecipientAddress(ctx context.Context, userID domain.UserID, name string, address domain.StructuredAddress) (AddressValidationReview, error) {
	return s.ContinueAddress(ctx, AddressValidationInput{
		UserID:            userID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              name,
		StructuredAddress: address,
	})
}

func (s *AddressValidationService) ContinueReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (AddressValidationReview, error) {
	return s.ContinueAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ContinueStructuredReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.StructuredAddress) (AddressValidationReview, error) {
	return s.ContinueAddress(ctx, AddressValidationInput{
		UserID:            userID,
		Purpose:           domain.AddressValidationPurposeReturn,
		Name:              name,
		StructuredAddress: address,
	})
}

func (s *AddressValidationService) ContinueAddress(ctx context.Context, input AddressValidationInput) (AddressValidationReview, error) {
	input = normalizeAddressValidationInput(input)
	if s.store == nil || s.provider == nil || !addressValidationInputValid(input) {
		return AddressValidationReview{}, storage.ErrInvalidArgument
	}
	if review, done, err := s.reuseAddressValidationDecision(ctx, input); done || err != nil {
		return review, err
	}

	key := addressValidationInputFingerprint(input)
	call, leader := s.beginAddressValidationCall(key)
	if !leader {
		select {
		case <-call.done:
			return call.review, call.err
		case <-ctx.Done():
			return AddressValidationReview{}, ctx.Err()
		}
	}
	defer s.finishAddressValidationCall(key, call)

	if review, done, err := s.reuseAddressValidationDecision(ctx, input); done || err != nil {
		call.review, call.err = review, err
		return review, err
	}

	validation, err := s.ValidateAddress(ctx, input)
	if err != nil {
		call.err = err
		return AddressValidationReview{}, err
	}
	review, err := s.reviewValidationForContinue(ctx, input, validation)
	call.review, call.err = review, err
	return review, err
}

func (s *AddressValidationService) ValidateAddress(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, error) {
	input = normalizeAddressValidationInput(input)
	if s.store == nil || s.provider == nil || !addressValidationInputValid(input) {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return domain.AddressValidation{}, err
	}

	request := validationprovider.ValidationRequest{
		UserID:            input.UserID,
		Purpose:           input.Purpose,
		Name:              strings.TrimSpace(input.Name),
		Address:           input.Address,
		StructuredAddress: input.StructuredAddress,
		Country:           input.Country,
	}
	result, err := s.provider.ValidateAddress(ctx, request)
	if err != nil && ctx.Err() != nil {
		return domain.AddressValidation{}, ctx.Err()
	}

	validation := domain.NewAddressValidation(input.UserID, input.Purpose, input.Name, input.Address)
	validation.Provider = strings.TrimSpace(s.provider.ProviderName())
	validation.Country = normalizeValidationCountry(input.Country)

	if err != nil {
		validation.Status = domain.AddressValidationProviderUnavailable
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
		validation.ProviderRawStatus = "provider_error"
		validation.Deliverability = "unknown"
		validation.EvidenceVersion = validationprovider.AddressValidationEvidenceVersion
		validation.ProviderEvidenceJSON = "{}"
		validation.EvidenceHash = addressValidationEvidenceHash(validation.ProviderEvidenceJSON)
		validation.DecisionOutcome = domain.AddressValidationDecisionBlockProviderUnavailable
		validation.CorrectionClass = domain.AddressValidationCorrectionClassProviderUnavailable
		validation.DecisionReasonCodes = []string{"provider_error"}
	} else {
		applyProviderResult(&validation, result)
		if validation.Provider == "" {
			validation.Provider = strings.TrimSpace(s.provider.ProviderName())
		}
	}

	return s.store.CreateAddressValidation(ctx, validation)
}

func (s *AddressValidationService) ApproveAddressValidation(ctx context.Context, userID domain.UserID, id domain.AddressValidationID) (domain.AddressValidation, error) {
	if s.store == nil || userID == "" || id == "" {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	validation, err := s.store.GetAddressValidation(ctx, id)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if validation.UserID != userID {
		return domain.AddressValidation{}, storage.ErrNotFound
	}
	validation, _, err = ensureStoredAddressValidationApproval(ctx, s.store, validation, addressValidationApprovalSelectionForValidation(validation))
	return validation, err
}

func (s *AddressValidationService) ReviewAddressValidation(ctx context.Context, input AddressValidationInput) (AddressValidationReview, error) {
	input = normalizeAddressValidationInput(input)
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromGateView(view), nil
}

func (s *AddressValidationService) SupportSummary(ctx context.Context, input AddressValidationInput) (AddressValidationSupportSummary, error) {
	input = normalizeAddressValidationInput(input)
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return AddressValidationSupportSummary{}, err
	}
	return AddressValidationSupportSummaryFromGateView(view), nil
}

func (s *AddressValidationService) SupportSummaryForValidation(ctx context.Context, input AddressValidationInput, id domain.AddressValidationID) (AddressValidationSupportSummary, error) {
	input = normalizeAddressValidationInput(input)
	if id == "" {
		return AddressValidationSupportSummaryFromGateView(newAddressValidationGateView(input)), nil
	}
	view, err := s.CheckApprovedAddressValidation(ctx, input, id)
	if err != nil {
		return AddressValidationSupportSummary{}, err
	}
	return AddressValidationSupportSummaryFromGateView(view), nil
}

func MissingAddressValidationSupportSummary(purpose domain.AddressValidationPurpose) AddressValidationSupportSummary {
	return AddressValidationSupportSummary{
		Purpose:          purpose,
		State:            AddressValidationSupportMissing,
		EvidenceCategory: AddressValidationEvidenceCategoryMissing,
		Reason:           AddressValidationGateMissing,
	}
}

func (s *AddressValidationService) ValidateAddressForReview(ctx context.Context, input AddressValidationInput) (AddressValidationReview, error) {
	input = normalizeAddressValidationInput(input)
	validation, err := s.ValidateAddress(ctx, input)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromSnapshot(validation), nil
}

func (s *AddressValidationService) ApproveAddressValidationForReview(ctx context.Context, userID domain.UserID, id domain.AddressValidationID) (AddressValidationReview, error) {
	validation, err := s.ApproveAddressValidation(ctx, userID, id)
	if err != nil {
		return AddressValidationReview{}, err
	}
	if approval, err := s.store.GetAddressValidationApprovalByValidation(ctx, validation.ID); err == nil {
		return addressValidationReviewFromGateView(addressValidationGateViewFromApproval(AddressValidationInput{
			UserID:  validation.UserID,
			Purpose: validation.Purpose,
			Name:    approval.SelectedName,
			Address: approval.SelectedAddress,
			Country: approval.SelectedCountry,
		}, validation, approval)), nil
	} else if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromSnapshot(validation), nil
}

func (s *AddressValidationService) ReviewSavedRecipientValidation(ctx context.Context, contact domain.Contact) (AddressValidationReview, error) {
	if s == nil || s.store == nil || contact.UserID == "" || strings.TrimSpace(contact.Name) == "" || contact.MailingAddress().Empty() {
		return AddressValidationReview{}, storage.ErrInvalidArgument
	}
	input := AddressValidationInput{
		UserID:            contact.UserID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              contact.Name,
		Address:           contact.MailingAddress(),
		StructuredAddress: contact.StructuredAddress,
		Country:           contact.Country(),
	}
	if contact.AddressValidationID == "" {
		return addressValidationReviewFromGateView(newAddressValidationGateView(input)), nil
	}
	if !contact.HasReusableRecipientAddressValidation() {
		upgraded, ok, err := s.upgradeSavedRecipientAddressValidationApproval(ctx, contact)
		if err != nil {
			return AddressValidationReview{}, err
		}
		if ok {
			input.Name = upgraded.Name
			input.Address = upgraded.MailingAddress()
			input.StructuredAddress = upgraded.StructuredAddress
			view, err := s.CheckApprovedAddressValidation(ctx, input, upgraded.AddressValidationID)
			if err != nil {
				return AddressValidationReview{}, err
			}
			return addressValidationReviewFromGateView(view), nil
		}
		view := newAddressValidationGateView(input)
		view.ValidationID = contact.AddressValidationID
		view.ApprovalID = contact.AddressValidationApprovalID
		view.Reason = AddressValidationGateStale
		return addressValidationReviewFromGateView(view), nil
	}
	view, err := s.CheckApprovedAddressValidation(ctx, input, contact.AddressValidationID)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromGateView(view), nil
}

func (s *AddressValidationService) upgradeSavedRecipientAddressValidationApproval(ctx context.Context, contact domain.Contact) (domain.Contact, bool, error) {
	if s == nil || s.store == nil || contact.ID == "" || contact.AddressValidationID == "" || contact.AddressValidationApprovalID != "" {
		return domain.Contact{}, false, nil
	}
	if contact.AddressValidationCheckedAt == nil ||
		strings.TrimSpace(contact.AddressValidationFingerprint) == "" ||
		strings.TrimSpace(contact.AddressValidationFingerprint) != contact.RecipientAddressValidationFingerprint() {
		return domain.Contact{}, false, nil
	}
	validation, err := s.store.GetAddressValidation(ctx, contact.AddressValidationID)
	if errors.Is(err, storage.ErrNotFound) {
		return domain.Contact{}, false, nil
	}
	if err != nil {
		return domain.Contact{}, false, err
	}
	if validation.UserID != contact.UserID || validation.Purpose != domain.AddressValidationPurposeRecipient {
		return domain.Contact{}, false, nil
	}
	validation, approval, err := ensureStoredAddressValidationApproval(ctx, s.store, validation, addressValidationApprovalSelectionForValidation(validation))
	if errors.Is(err, storage.ErrConflict) {
		return domain.Contact{}, false, nil
	}
	if err != nil {
		return domain.Contact{}, false, err
	}
	input := AddressValidationInput{
		UserID:            contact.UserID,
		Purpose:           domain.AddressValidationPurposeRecipient,
		Name:              contact.Name,
		Address:           contact.MailingAddress(),
		StructuredAddress: contact.StructuredAddress,
		Country:           approval.SelectedCountry,
	}
	if !addressValidationApprovalMatchesInput(approval, input) &&
		!addressValidationApprovalCanUpdateSavedRecord(validation, approval, input) {
		return domain.Contact{}, false, nil
	}
	upgraded := contact
	applyAddressValidationApprovalToContact(&upgraded, validation, approval)
	saved, err := s.store.SaveContact(ctx, upgraded)
	if err != nil {
		return domain.Contact{}, false, err
	}
	return saved, true, nil
}

func (s *AddressValidationService) CheckApprovedAddress(ctx context.Context, input AddressValidationInput) (AddressValidationGateView, error) {
	input = normalizeAddressValidationInput(input)
	view := newAddressValidationGateView(input)
	if s.store == nil || !addressValidationInputValid(input) {
		return view, storage.ErrInvalidArgument
	}
	if approvals, err := s.store.ListAddressValidationApprovals(ctx, input.UserID, input.Purpose, 100); err == nil {
		for _, approval := range approvals {
			if !addressValidationApprovalMatchesInput(approval, input) {
				continue
			}
			validation, err := s.store.GetAddressValidation(ctx, approval.ValidationID)
			if err != nil {
				return view, err
			}
			return addressValidationGateViewFromApproval(input, validation, approval), nil
		}
	} else if !errors.Is(err, storage.ErrNotFound) {
		return view, err
	}

	validations, err := s.store.ListAddressValidations(ctx, input.UserID, input.Purpose, 100)
	if err != nil {
		return view, err
	}
	if len(validations) == 0 {
		view.Reason = AddressValidationGateMissing
		return view, nil
	}

	for _, validation := range validations {
		if !addressValidationMatchesInput(validation, input) {
			continue
		}
		return s.addressValidationGateViewFromSnapshot(ctx, input, validation)
	}

	view.Reason = AddressValidationGateStale
	return view, nil
}

func (s *AddressValidationService) RequireApprovedAddress(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return domain.AddressValidation{}, err
	}
	if !view.Ready {
		return domain.AddressValidation{}, AddressValidationGateError{
			Purpose:      view.Purpose,
			Reason:       view.Reason,
			Status:       view.Status,
			ValidationID: view.ValidationID,
			ApprovalID:   view.ApprovalID,
		}
	}
	return s.store.GetAddressValidation(ctx, view.ValidationID)
}

func (s *AddressValidationService) CheckAndRequireApprovedAddress(ctx context.Context, input AddressValidationInput) (AddressValidationGateView, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return view, err
	}
	if !view.Ready {
		return view, AddressValidationGateError{
			Purpose:      view.Purpose,
			Reason:       view.Reason,
			Status:       view.Status,
			ValidationID: view.ValidationID,
			ApprovalID:   view.ApprovalID,
		}
	}
	return view, nil
}

func (s *AddressValidationService) CheckAndRequireApprovedAddressValidation(ctx context.Context, input AddressValidationInput, id domain.AddressValidationID) (AddressValidationGateView, error) {
	view, err := s.CheckApprovedAddressValidation(ctx, input, id)
	if err != nil {
		return view, err
	}
	if !view.Ready {
		return view, AddressValidationGateError{
			Purpose:      view.Purpose,
			Reason:       view.Reason,
			Status:       view.Status,
			ValidationID: view.ValidationID,
			ApprovalID:   view.ApprovalID,
		}
	}
	return view, nil
}

func (s *AddressValidationService) CheckApprovedAddressValidation(ctx context.Context, input AddressValidationInput, id domain.AddressValidationID) (AddressValidationGateView, error) {
	input = normalizeAddressValidationInput(input)
	view := newAddressValidationGateView(input)
	if s.store == nil || id == "" || !addressValidationInputValid(input) {
		return view, storage.ErrInvalidArgument
	}
	validation, err := s.store.GetAddressValidation(ctx, id)
	if err != nil {
		return view, err
	}
	if validation.UserID != input.UserID {
		return view, storage.ErrNotFound
	}
	approval, approvalErr := s.store.GetAddressValidationApprovalByValidation(ctx, validation.ID)
	if approvalErr == nil {
		if validation.Purpose != input.Purpose || !addressValidationApprovalMatchesInput(approval, input) {
			return staleAddressValidationGateView(input, validation, approval), nil
		}
		return addressValidationGateViewFromApproval(input, validation, approval), nil
	}
	if approvalErr != nil && !errors.Is(approvalErr, storage.ErrNotFound) {
		return view, approvalErr
	}
	if validation.Purpose != input.Purpose || !addressValidationMatchesInput(validation, input) {
		return staleAddressValidationGateView(input, validation, domain.AddressValidationApproval{}), nil
	}
	return s.addressValidationGateViewFromSnapshot(ctx, input, validation)
}

func applyProviderResult(validation *domain.AddressValidation, result validationprovider.ValidationResult) {
	validation.NormalizedName = strings.TrimSpace(result.NormalizedName)
	validation.NormalizedAddress = result.NormalizedAddress
	validation.Country = normalizeValidationCountry(result.Country)
	validation.Status = result.Status
	validation.Deliverability = strings.TrimSpace(result.Deliverability)
	validation.CorrectionRequired = result.CorrectionRequired
	validation.Provider = strings.TrimSpace(result.Provider)
	validation.ProviderReferenceID = strings.TrimSpace(result.ProviderReferenceID)
	validation.ProviderRawStatus = strings.TrimSpace(result.ProviderRawStatus)
	validation.ConfidenceScore = result.ConfidenceScore
	validation.EvidenceVersion = strings.TrimSpace(result.Decision.EvidenceVersion)
	if validation.EvidenceVersion == "" {
		validation.EvidenceVersion = validationprovider.AddressValidationEvidenceVersion
	}
	validation.ProviderEvidenceJSON = providerEvidenceJSON(result.Evidence)
	validation.EvidenceHash = addressValidationEvidenceHash(validation.ProviderEvidenceJSON)
	validation.DecisionOutcome = domain.AddressValidationDecisionOutcome(result.Decision.Outcome)
	validation.CorrectionClass = domain.AddressValidationCorrectionClass(result.Decision.CorrectionClass)
	validation.DecisionReasonCodes = cloneReasonCodes(result.Decision.Reasons)

	if validation.Country == "" {
		validation.Country = "US"
	}
	if validation.ProviderRawStatus == "" {
		validation.ProviderRawStatus = string(result.Status)
	}

	switch {
	case !result.Status.Valid():
		validation.Status = domain.AddressValidationProviderUnavailable
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
		if validation.ProviderRawStatus == "" {
			validation.ProviderRawStatus = "unknown_status"
		}
	case validation.Status == domain.AddressValidationDeliverable && validation.CorrectionRequired == "":
		validation.CorrectionRequired = domain.AddressCorrectionNone
	case !validation.CorrectionRequired.Valid():
		if validation.Status == domain.AddressValidationDeliverable {
			validation.Status = domain.AddressValidationProviderUnavailable
		}
		validation.CorrectionRequired = domain.AddressCorrectionUnknown
	}
}

func providerEvidenceJSON(evidence validationprovider.AddressValidationEvidence) string {
	evidence.NormalizedName = ""
	evidence.NormalizedAddress = domain.Address{}
	b, err := json.Marshal(evidence)
	if err != nil {
		return "{}"
	}
	return string(b)
}

func applyValidationProviderSummary(view *AddressValidationGateView, validation domain.AddressValidation) {
	if view == nil {
		return
	}
	view.Provider = strings.TrimSpace(validation.Provider)
	view.ProviderMode = addressValidationProviderMode(validation)
}

func addressValidationProviderMode(validation domain.AddressValidation) string {
	raw := strings.TrimSpace(validation.ProviderEvidenceJSON)
	if raw == "" || raw == "{}" {
		return ""
	}
	var evidence validationprovider.AddressValidationEvidence
	if err := json.Unmarshal([]byte(raw), &evidence); err != nil {
		return ""
	}
	return strings.TrimSpace(evidence.ProviderMode)
}

func addressValidationEvidenceHash(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		raw = "{}"
	}
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func cloneReasonCodes(reasons []string) []string {
	if len(reasons) == 0 {
		return nil
	}
	cloned := make([]string, 0, len(reasons))
	for _, reason := range reasons {
		reason = strings.TrimSpace(reason)
		if reason != "" {
			cloned = append(cloned, reason)
		}
	}
	return cloned
}

func reasonCodesContain(reasons []string, target string) bool {
	for _, reason := range reasons {
		if strings.TrimSpace(reason) == target {
			return true
		}
	}
	return false
}

func normalizeValidationCountry(country string) string {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		return "US"
	}
	return country
}

func normalizeAddressValidationInput(input AddressValidationInput) AddressValidationInput {
	input.Name = strings.TrimSpace(input.Name)
	input.Country = normalizeValidationCountry(input.Country)
	input.StructuredAddress = input.StructuredAddress.Normalize()
	if input.StructuredAddress.ValidUS() {
		input.Address = input.StructuredAddress.MailingAddress()
		input.Country = input.StructuredAddress.Country
	}
	return input
}

func addressValidationInputValid(input AddressValidationInput) bool {
	if input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return false
	}
	if !input.StructuredAddress.Empty() && !input.StructuredAddress.ValidUS() {
		return false
	}
	return true
}

func newAddressValidationGateView(input AddressValidationInput) AddressValidationGateView {
	input = normalizeAddressValidationInput(input)
	return AddressValidationGateView{
		Purpose:         input.Purpose,
		RequiredName:    strings.TrimSpace(input.Name),
		RequiredAddress: input.Address,
		Country:         normalizeValidationCountry(input.Country),
		Reason:          AddressValidationGateMissing,
	}
}

func (s *AddressValidationService) addressValidationGateViewFromSnapshot(ctx context.Context, input AddressValidationInput, validation domain.AddressValidation) (AddressValidationGateView, error) {
	if s != nil && s.store != nil {
		if approval, err := s.store.GetAddressValidationApprovalByValidation(ctx, validation.ID); err == nil {
			if !addressValidationApprovalMatchesInput(approval, input) {
				return staleAddressValidationGateView(input, validation, approval), nil
			}
			return addressValidationGateViewFromApproval(input, validation, approval), nil
		} else if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return newAddressValidationGateView(input), err
		}
	}
	if validation.Approved {
		return staleAddressValidationGateView(input, validation, domain.AddressValidationApproval{}), nil
	}
	return addressValidationGateViewFromSnapshot(input, validation), nil
}

func addressValidationGateViewFromSnapshot(input AddressValidationInput, validation domain.AddressValidation) AddressValidationGateView {
	view := newAddressValidationGateView(input)
	view.ValidationID = validation.ID
	view.Status = validation.Status
	view.CorrectionRequired = validation.CorrectionRequired
	view.Approved = validation.Approved
	applyValidationProviderSummary(&view, validation)
	view.DecisionOutcome = validation.DecisionOutcome
	view.CorrectionClass = validation.CorrectionClass
	view.DecisionReasonCodes = cloneReasonCodes(validation.DecisionReasonCodes)
	view.NormalizedName = validation.NormalizedName
	view.NormalizedAddress = validation.NormalizedAddress
	if canonical, ok := ApprovedCanonicalAddress(validation); ok {
		view.SelectedAddressChangedFromEntered = addressValidationCanonicalChangedEntered(validation, canonical)
		view.CanonicalName = canonical.Name
		view.CanonicalAddress = canonical.Address
	}

	switch validation.Status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
		if validation.Approved {
			view.Ready = true
			view.Reason = AddressValidationGateOK
			return view
		}
		view.Reason = AddressValidationGateUnapproved
	case domain.AddressValidationUndeliverable:
		view.Reason = AddressValidationGateUndeliverable
	default:
		view.Reason = AddressValidationGateProviderUnavailable
	}
	return view
}

func staleAddressValidationGateView(input AddressValidationInput, validation domain.AddressValidation, approval domain.AddressValidationApproval) AddressValidationGateView {
	view := newAddressValidationGateView(input)
	view.ValidationID = validation.ID
	view.Status = validation.Status
	view.CorrectionRequired = validation.CorrectionRequired
	view.Approved = validation.Approved
	applyValidationProviderSummary(&view, validation)
	view.DecisionOutcome = validation.DecisionOutcome
	view.CorrectionClass = validation.CorrectionClass
	view.DecisionReasonCodes = cloneReasonCodes(validation.DecisionReasonCodes)
	view.NormalizedName = validation.NormalizedName
	view.NormalizedAddress = validation.NormalizedAddress
	if approval.ID != "" {
		view.ApprovalID = approval.ID
		view.ApprovalKind = approval.ApprovalKind
		view.DecisionOutcome = approval.DecisionOutcome
		view.CorrectionClass = approval.CorrectionClass
		view.DecisionReasonCodes = cloneReasonCodes(validation.DecisionReasonCodes)
		view.SelectedAddressFingerprint = approval.SelectedAddressFingerprint
		view.SelectedAddressSource = approval.SelectedAddressSource
		view.SelectedAddressChangedFromEntered = addressValidationApprovalChangedEntered(validation, approval)
		view.CanonicalName = approval.SelectedName
		view.CanonicalAddress = approval.SelectedAddress
	} else if canonical, ok := ApprovedCanonicalAddress(validation); ok {
		view.SelectedAddressChangedFromEntered = addressValidationCanonicalChangedEntered(validation, canonical)
		view.CanonicalName = canonical.Name
		view.CanonicalAddress = canonical.Address
	}
	view.Reason = AddressValidationGateStale
	return view
}

func addressValidationGateViewFromApproval(input AddressValidationInput, validation domain.AddressValidation, approval domain.AddressValidationApproval) AddressValidationGateView {
	view := newAddressValidationGateView(input)
	view.ValidationID = validation.ID
	view.ApprovalID = approval.ID
	view.Status = validation.Status
	view.CorrectionRequired = validation.CorrectionRequired
	view.Approved = validation.Approved
	applyValidationProviderSummary(&view, validation)
	view.DecisionOutcome = approval.DecisionOutcome
	view.CorrectionClass = approval.CorrectionClass
	view.ApprovalKind = approval.ApprovalKind
	view.DecisionReasonCodes = cloneReasonCodes(validation.DecisionReasonCodes)
	view.SelectedAddressFingerprint = approval.SelectedAddressFingerprint
	view.SelectedAddressSource = approval.SelectedAddressSource
	view.SelectedAddressChangedFromEntered = addressValidationApprovalChangedEntered(validation, approval)
	view.NormalizedName = validation.NormalizedName
	view.NormalizedAddress = validation.NormalizedAddress
	view.CanonicalName = approval.SelectedName
	view.CanonicalAddress = approval.SelectedAddress

	switch validation.Status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
		view.Ready = validation.Approved && approval.ID != ""
		if view.Ready {
			view.Reason = AddressValidationGateOK
			return view
		}
		view.Reason = AddressValidationGateUnapproved
	case domain.AddressValidationUndeliverable:
		view.Reason = AddressValidationGateUndeliverable
	default:
		view.Reason = AddressValidationGateProviderUnavailable
	}
	return view
}

func addressValidationReviewFromSnapshot(validation domain.AddressValidation) AddressValidationReview {
	name := validation.InputName
	address := validation.InputAddress
	country := validation.Country
	if canonical, ok := ApprovedCanonicalAddress(validation); ok {
		name = canonical.Name
		address = canonical.Address
		country = canonical.Country
	}
	view := addressValidationGateViewFromSnapshot(AddressValidationInput{
		UserID:  validation.UserID,
		Purpose: validation.Purpose,
		Name:    name,
		Address: address,
		Country: country,
	}, validation)
	return addressValidationReviewFromGateView(view)
}

func addressValidationReviewFromGateView(view AddressValidationGateView) AddressValidationReview {
	review := AddressValidationReview{
		Purpose:                           view.Purpose,
		InputName:                         view.RequiredName,
		InputAddress:                      view.RequiredAddress,
		Country:                           view.Country,
		ValidationID:                      view.ValidationID,
		ApprovalID:                        view.ApprovalID,
		Status:                            view.Status,
		CorrectionRequired:                view.CorrectionRequired,
		Approved:                          view.Approved,
		Ready:                             view.Ready,
		Reason:                            view.Reason,
		Provider:                          view.Provider,
		ProviderMode:                      view.ProviderMode,
		DecisionOutcome:                   view.DecisionOutcome,
		CorrectionClass:                   view.CorrectionClass,
		ApprovalKind:                      view.ApprovalKind,
		DecisionReasonCodes:               cloneReasonCodes(view.DecisionReasonCodes),
		SelectedAddressFingerprint:        view.SelectedAddressFingerprint,
		SelectedAddressSource:             view.SelectedAddressSource,
		SelectedAddressChangedFromEntered: view.SelectedAddressChangedFromEntered,
		CanUseForMail:                     view.Ready,
		SavedRecordUpdatePolicy:           savedRecordUpdatePolicyFromGateView(view),
		NormalizedName:                    view.NormalizedName,
		NormalizedAddress:                 view.NormalizedAddress,
		CanonicalName:                     view.CanonicalName,
		CanonicalAddress:                  view.CanonicalAddress,
	}

	switch view.Reason {
	case AddressValidationGateOK:
		review.State = AddressValidationReviewReady
		review.PrimaryAction = AddressValidationActionNone
		review.Message = "address approved"
	case AddressValidationGateMissing:
		review.State = AddressValidationReviewNeedsValidate
		review.PrimaryAction = AddressValidationActionValidate
		review.CanValidate = true
		review.Message = "validate address before payment"
	case AddressValidationGateStale:
		review.State = AddressValidationReviewNeedsValidate
		review.PrimaryAction = AddressValidationActionValidate
		review.CanValidate = true
		review.Message = "address changed; validate again"
	case AddressValidationGateUnapproved:
		review.State = AddressValidationReviewNeedsReview
		review.PrimaryAction = AddressValidationActionApprove
		review.CanApprove = true
		if view.Status == domain.AddressValidationNeedsCorrection {
			review.Message = "review suggested correction"
		} else {
			review.Message = "approve validated address"
		}
	case AddressValidationGateUndeliverable:
		review.State = AddressValidationReviewBlocked
		review.PrimaryAction = AddressValidationActionEdit
		review.CanEdit = true
		review.Message = "address is undeliverable; edit before payment"
	case AddressValidationGateProviderUnavailable:
		review.State = AddressValidationReviewBlocked
		review.PrimaryAction = AddressValidationActionValidate
		review.CanValidate = true
		if reasonCodesContain(view.DecisionReasonCodes, "lob_test_fixture_required") {
			review.Message = "Lob test mode cannot verify this address"
		} else {
			review.Message = "address validation unavailable; try again"
		}
	default:
		review.State = AddressValidationReviewUnknown
		review.PrimaryAction = AddressValidationActionValidate
		review.CanValidate = true
		review.Message = "validate address before payment"
	}
	return review
}

func AddressValidationSupportSummaryFromGateView(view AddressValidationGateView) AddressValidationSupportSummary {
	state := addressValidationSupportStateFromGateView(view)
	return AddressValidationSupportSummary{
		Purpose:                    view.Purpose,
		State:                      state,
		EvidenceCategory:           addressValidationEvidenceCategoryFromGateView(view, state),
		Provider:                   strings.TrimSpace(view.Provider),
		ProviderMode:               strings.TrimSpace(view.ProviderMode),
		Reason:                     view.Reason,
		Status:                     view.Status,
		DecisionOutcome:            view.DecisionOutcome,
		CorrectionClass:            view.CorrectionClass,
		ApprovalKind:               view.ApprovalKind,
		SelectedAddressSource:      view.SelectedAddressSource,
		ValidationIDPresent:        view.ValidationID != "",
		ApprovalIDPresent:          view.ApprovalID != "",
		SelectedFingerprintPresent: strings.TrimSpace(view.SelectedAddressFingerprint) != "",
		DecisionReasonCodes:        cloneReasonCodes(view.DecisionReasonCodes),
	}
}

func addressValidationSupportStateFromGateView(view AddressValidationGateView) AddressValidationSupportState {
	switch view.Reason {
	case AddressValidationGateMissing:
		return AddressValidationSupportMissing
	case AddressValidationGateStale:
		return AddressValidationSupportStaleMismatch
	case AddressValidationGateUndeliverable:
		return AddressValidationSupportUndeliverable
	case AddressValidationGateProviderUnavailable:
		return AddressValidationSupportProviderUnavailable
	case AddressValidationGateUnapproved:
		return AddressValidationSupportNeedsUserChoice
	}

	if !view.Ready {
		return AddressValidationSupportMissing
	}
	if view.DecisionOutcome == domain.AddressValidationDecisionNeedsUserChoice {
		return AddressValidationSupportUpdatedForThisLetter
	}
	if view.DecisionOutcome == domain.AddressValidationDecisionAutoContinue &&
		view.CorrectionClass == domain.AddressValidationCorrectionClassSafeStandardization &&
		view.SelectedAddressSource == domain.AddressValidationSelectedAddressProviderNormalized &&
		view.SelectedAddressChangedFromEntered {
		return AddressValidationSupportStandardizedForMail
	}
	return AddressValidationSupportChecked
}

func addressValidationEvidenceCategoryFromGateView(view AddressValidationGateView, state AddressValidationSupportState) AddressValidationEvidenceCategory {
	switch state {
	case AddressValidationSupportMissing:
		return AddressValidationEvidenceCategoryMissing
	case AddressValidationSupportStaleMismatch:
		return AddressValidationEvidenceCategoryStaleMismatch
	case AddressValidationSupportUndeliverable:
		return AddressValidationEvidenceCategoryUndeliverable
	case AddressValidationSupportProviderUnavailable:
		return AddressValidationEvidenceCategoryProviderUnavailable
	}

	switch view.CorrectionClass {
	case domain.AddressValidationCorrectionClassSafeStandardization:
		if state == AddressValidationSupportStandardizedForMail {
			return AddressValidationEvidenceCategorySafeStandardization
		}
		return AddressValidationEvidenceCategoryExactDeliverable
	case domain.AddressValidationCorrectionClassMaterialCorrection:
		return AddressValidationEvidenceCategoryMaterialCorrection
	case domain.AddressValidationCorrectionClassMaterialRisk:
		return AddressValidationEvidenceCategoryMaterialRisk
	case domain.AddressValidationCorrectionClassUndeliverable:
		return AddressValidationEvidenceCategoryUndeliverable
	case domain.AddressValidationCorrectionClassProviderUnavailable:
		return AddressValidationEvidenceCategoryProviderUnavailable
	}

	switch view.Status {
	case domain.AddressValidationDeliverable:
		return AddressValidationEvidenceCategoryExactDeliverable
	case domain.AddressValidationNeedsCorrection:
		return AddressValidationEvidenceCategoryMaterialCorrection
	case domain.AddressValidationUndeliverable:
		return AddressValidationEvidenceCategoryUndeliverable
	case domain.AddressValidationProviderUnavailable:
		return AddressValidationEvidenceCategoryProviderUnavailable
	default:
		return AddressValidationEvidenceCategoryUnknown
	}
}

func addressValidationApprovalChangedEntered(validation domain.AddressValidation, approval domain.AddressValidationApproval) bool {
	if strings.TrimSpace(approval.SelectedName) != "" &&
		strings.TrimSpace(validation.InputName) != strings.TrimSpace(approval.SelectedName) {
		return true
	}
	if !approval.SelectedAddress.Empty() && !addressLinesEqual(validation.InputAddress, approval.SelectedAddress) {
		return true
	}
	return false
}

func addressValidationCanonicalChangedEntered(validation domain.AddressValidation, canonical AddressValidationCanonicalAddress) bool {
	if strings.TrimSpace(canonical.Name) != "" &&
		strings.TrimSpace(validation.InputName) != strings.TrimSpace(canonical.Name) {
		return true
	}
	if !canonical.Address.Empty() && !addressLinesEqual(validation.InputAddress, canonical.Address) {
		return true
	}
	return false
}

func savedRecordUpdatePolicyFromGateView(view AddressValidationGateView) AddressValidationSavedRecordUpdatePolicy {
	switch view.Reason {
	case AddressValidationGateUndeliverable, AddressValidationGateProviderUnavailable:
		return AddressValidationSavedRecordUpdateBlocked
	}

	if view.DecisionOutcome == domain.AddressValidationDecisionNeedsUserChoice ||
		view.CorrectionClass == domain.AddressValidationCorrectionClassMaterialCorrection ||
		view.CorrectionClass == domain.AddressValidationCorrectionClassMaterialRisk {
		return AddressValidationSavedRecordUpdateUserChoiceRequired
	}

	if !view.Ready || view.ApprovalID == "" {
		return AddressValidationSavedRecordUpdateNone
	}

	if view.DecisionOutcome == domain.AddressValidationDecisionAutoContinue &&
		view.CorrectionClass == domain.AddressValidationCorrectionClassSafeStandardization &&
		view.ApprovalKind == domain.AddressValidationApprovalAutoStandardized &&
		view.SelectedAddressSource == domain.AddressValidationSelectedAddressProviderNormalized {
		if strings.TrimSpace(view.RequiredName) != strings.TrimSpace(view.CanonicalName) ||
			!addressLinesEqual(view.RequiredAddress, view.CanonicalAddress) {
			return AddressValidationSavedRecordUpdateSafeStandardization
		}
	}

	return AddressValidationSavedRecordUpdateMetadataOnly
}

func (s *AddressValidationService) reuseAddressValidationDecision(ctx context.Context, input AddressValidationInput) (AddressValidationReview, bool, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return AddressValidationReview{}, false, err
	}
	if view.Ready {
		return addressValidationReviewFromGateView(view), true, nil
	}

	validation, ok, err := s.currentAddressValidationSnapshot(ctx, input)
	if err != nil || !ok {
		return AddressValidationReview{}, false, err
	}
	review, err := s.reviewValidationForContinue(ctx, input, validation)
	return review, true, err
}

func (s *AddressValidationService) currentAddressValidationSnapshot(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, bool, error) {
	validations, err := s.store.ListAddressValidations(ctx, input.UserID, input.Purpose, 100)
	if err != nil {
		return domain.AddressValidation{}, false, err
	}
	for _, validation := range validations {
		if addressValidationMatchesEnteredInput(validation, input) {
			return validation, true, nil
		}
	}
	return domain.AddressValidation{}, false, nil
}

func (s *AddressValidationService) reviewValidationForContinue(ctx context.Context, input AddressValidationInput, validation domain.AddressValidation) (AddressValidationReview, error) {
	if validation.DecisionOutcome == domain.AddressValidationDecisionAutoContinue {
		validation, approval, err := ensureStoredAddressValidationApproval(ctx, s.store, validation, addressValidationApprovalSelectionAuto)
		if err != nil {
			return AddressValidationReview{}, err
		}
		return addressValidationReviewFromGateView(addressValidationGateViewFromApproval(input, validation, approval)), nil
	}
	view, err := s.addressValidationGateViewFromSnapshot(ctx, input, validation)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromGateView(view), nil
}

func (s *AddressValidationService) beginAddressValidationCall(key string) (*addressValidationInFlight, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inFlight == nil {
		s.inFlight = make(map[string]*addressValidationInFlight)
	}
	if call, ok := s.inFlight[key]; ok {
		return call, false
	}
	call := &addressValidationInFlight{done: make(chan struct{})}
	s.inFlight[key] = call
	return call, true
}

func (s *AddressValidationService) finishAddressValidationCall(key string, call *addressValidationInFlight) {
	s.mu.Lock()
	if current := s.inFlight[key]; current == call {
		delete(s.inFlight, key)
	}
	s.mu.Unlock()
	close(call.done)
}

type addressValidationApprovalSelection string

const (
	addressValidationApprovalSelectionAuto   addressValidationApprovalSelection = "auto"
	addressValidationApprovalSelectionManual addressValidationApprovalSelection = "manual"
)

func ensureStoredAddressValidationApproval(ctx context.Context, store storage.Store, validation domain.AddressValidation, selection addressValidationApprovalSelection) (domain.AddressValidation, domain.AddressValidationApproval, error) {
	if store == nil || validation.ID == "" || validation.UserID == "" {
		return domain.AddressValidation{}, domain.AddressValidationApproval{}, storage.ErrInvalidArgument
	}
	if existing, err := store.GetAddressValidationApprovalByValidation(ctx, validation.ID); err == nil {
		return validation, existing, nil
	} else if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return domain.AddressValidation{}, domain.AddressValidationApproval{}, err
	}
	if validation.Status != domain.AddressValidationDeliverable && validation.Status != domain.AddressValidationNeedsCorrection {
		return domain.AddressValidation{}, domain.AddressValidationApproval{}, storage.ErrConflict
	}
	if !validation.Approved {
		approved, err := store.ApproveAddressValidation(ctx, validation.ID)
		if err != nil {
			return domain.AddressValidation{}, domain.AddressValidationApproval{}, err
		}
		validation = approved
	}

	approval := addressValidationApprovalForSelection(validation, selection)
	created, err := store.CreateAddressValidationApproval(ctx, approval)
	if errors.Is(err, storage.ErrConflict) {
		existing, getErr := store.GetAddressValidationApprovalByValidation(ctx, validation.ID)
		if getErr == nil {
			return validation, existing, nil
		}
	}
	if err != nil {
		return domain.AddressValidation{}, domain.AddressValidationApproval{}, err
	}
	return validation, created, nil
}

func addressValidationApprovalSelectionForValidation(validation domain.AddressValidation) addressValidationApprovalSelection {
	if validationDecisionOutcome(validation) == domain.AddressValidationDecisionAutoContinue {
		return addressValidationApprovalSelectionAuto
	}
	return addressValidationApprovalSelectionManual
}

func addressValidationApprovalForSelection(validation domain.AddressValidation, selection addressValidationApprovalSelection) domain.AddressValidationApproval {
	name := strings.TrimSpace(validation.InputName)
	address := validation.NormalizedAddress
	country := normalizeValidationCountry(validation.Country)
	kind := domain.AddressValidationApprovalUserSelected
	source := domain.AddressValidationSelectedAddressProviderNormalized

	if selection == addressValidationApprovalSelectionAuto {
		kind = domain.AddressValidationApprovalAutoStandardized
	}
	if address.Empty() {
		address = validation.InputAddress
		source = domain.AddressValidationSelectedAddressEntered
	}

	approval := domain.AddressValidationApproval{
		ValidationID:          validation.ID,
		UserID:                validation.UserID,
		Purpose:               validation.Purpose,
		DecisionOutcome:       validationDecisionOutcome(validation),
		CorrectionClass:       validationCorrectionClass(validation),
		ApprovalKind:          kind,
		SelectedName:          name,
		SelectedAddress:       address,
		SelectedCountry:       country,
		SelectedAddressSource: source,
		ReasonCodes:           cloneReasonCodes(validation.DecisionReasonCodes),
		EvidenceVersion:       validation.EvidenceVersion,
		EvidenceHash:          validation.EvidenceHash,
	}
	approval.SelectedAddressFingerprint = domain.AddressValidationFingerprint(approval.UserID, approval.Purpose, approval.SelectedName, approval.SelectedAddress, approval.SelectedCountry)
	return approval
}

func addressValidationApprovalCanUpdateSavedRecord(validation domain.AddressValidation, approval domain.AddressValidationApproval, input AddressValidationInput) bool {
	if validation.ID == "" || approval.ID == "" || validation.ID != approval.ValidationID {
		return false
	}
	if !addressValidationMatchesEnteredInput(validation, input) {
		return false
	}
	if strings.TrimSpace(approval.SelectedName) == "" ||
		strings.TrimSpace(approval.SelectedName) != strings.TrimSpace(validation.InputName) ||
		approval.SelectedAddress.Empty() ||
		approval.SelectedAddressSource != domain.AddressValidationSelectedAddressProviderNormalized {
		return false
	}
	if validation.Status == domain.AddressValidationDeliverable &&
		validationDecisionOutcome(validation) == domain.AddressValidationDecisionAutoContinue &&
		validationCorrectionClass(validation) == domain.AddressValidationCorrectionClassSafeStandardization {
		return approval.DecisionOutcome == domain.AddressValidationDecisionAutoContinue &&
			approval.CorrectionClass == domain.AddressValidationCorrectionClassSafeStandardization &&
			approval.ApprovalKind == domain.AddressValidationApprovalAutoStandardized
	}
	if validation.Status == domain.AddressValidationNeedsCorrection &&
		validationDecisionOutcome(validation) == domain.AddressValidationDecisionNeedsUserChoice &&
		validationCorrectionClass(validation) == domain.AddressValidationCorrectionClassMaterialCorrection {
		return approval.DecisionOutcome == domain.AddressValidationDecisionNeedsUserChoice &&
			approval.CorrectionClass == domain.AddressValidationCorrectionClassMaterialCorrection &&
			approval.ApprovalKind == domain.AddressValidationApprovalUserSelected
	}
	return false
}

func applyAddressValidationApprovalToContact(contact *domain.Contact, validation domain.AddressValidation, approval domain.AddressValidationApproval) {
	if contact == nil {
		return
	}
	contact.Name = strings.TrimSpace(validation.InputName)
	contact.Address = approval.SelectedAddress
	if structured, ok := domain.StructuredAddressFromLegacyLines(approval.SelectedAddress, approval.SelectedCountry); ok && structured.MailingAddress().String() == approval.SelectedAddress.String() {
		contact.StructuredAddress = structured
	} else {
		contact.StructuredAddress = domain.StructuredAddress{}
	}
	checkedAt := validation.UpdatedAt
	if validation.ApprovedAt != nil {
		checkedAt = *validation.ApprovedAt
	}
	contact.ApplyRecipientAddressValidationApproval(approval.ID, validation.ID, checkedAt)
}

func validationDecisionOutcome(validation domain.AddressValidation) domain.AddressValidationDecisionOutcome {
	if validation.DecisionOutcome.Valid() {
		return validation.DecisionOutcome
	}
	switch validation.Status {
	case domain.AddressValidationDeliverable:
		return domain.AddressValidationDecisionAutoContinue
	case domain.AddressValidationNeedsCorrection:
		return domain.AddressValidationDecisionNeedsUserChoice
	case domain.AddressValidationUndeliverable:
		return domain.AddressValidationDecisionBlockUndeliverable
	default:
		return domain.AddressValidationDecisionBlockProviderUnavailable
	}
}

func validationCorrectionClass(validation domain.AddressValidation) domain.AddressValidationCorrectionClass {
	if validation.CorrectionClass.Valid() {
		return validation.CorrectionClass
	}
	switch validation.Status {
	case domain.AddressValidationDeliverable:
		return domain.AddressValidationCorrectionClassSafeStandardization
	case domain.AddressValidationNeedsCorrection:
		return domain.AddressValidationCorrectionClassMaterialCorrection
	case domain.AddressValidationUndeliverable:
		return domain.AddressValidationCorrectionClassUndeliverable
	default:
		return domain.AddressValidationCorrectionClassProviderUnavailable
	}
}

func addressValidationApprovalMatchesInput(approval domain.AddressValidationApproval, input AddressValidationInput) bool {
	input = normalizeAddressValidationInput(input)
	if approval.UserID != input.UserID || approval.Purpose != input.Purpose {
		return false
	}
	if strings.TrimSpace(approval.SelectedAddressFingerprint) == addressValidationInputFingerprint(input) {
		return true
	}
	return addressValidationSelectedAddressMatchesInput(approval.SelectedName, approval.SelectedAddress, approval.SelectedCountry, input)
}

func addressValidationInputFingerprint(input AddressValidationInput) string {
	input = normalizeAddressValidationInput(input)
	return domain.AddressValidationFingerprint(input.UserID, input.Purpose, input.Name, input.Address, normalizeValidationCountry(input.Country))
}

func addressValidationMatchesInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	input = normalizeAddressValidationInput(input)
	if validation.UserID != input.UserID || validation.Purpose != input.Purpose {
		return false
	}
	if validation.Approved {
		return addressValidationMatchesCanonicalInput(validation, input)
	}
	return addressValidationMatchesEnteredInput(validation, input)
}

func addressValidationMatchesEnteredInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	input = normalizeAddressValidationInput(input)
	if strings.TrimSpace(validation.InputName) != strings.TrimSpace(input.Name) {
		return false
	}
	if normalizeValidationCountry(validation.Country) != normalizeValidationCountry(input.Country) {
		return false
	}
	return addressLinesEqual(validation.InputAddress, input.Address)
}

func addressValidationMatchesCanonicalInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	input = normalizeAddressValidationInput(input)
	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		return false
	}
	if strings.TrimSpace(canonical.Name) != strings.TrimSpace(input.Name) {
		return false
	}
	if normalizeValidationCountry(canonical.Country) != normalizeValidationCountry(input.Country) {
		return false
	}
	return addressLinesEquivalentForValidation(canonical.Address, input.Address, canonical.Country)
}

func addressValidationSelectedAddressMatchesInput(name string, address domain.Address, country string, input AddressValidationInput) bool {
	input = normalizeAddressValidationInput(input)
	if strings.TrimSpace(name) != strings.TrimSpace(input.Name) {
		return false
	}
	if normalizeValidationCountry(country) != normalizeValidationCountry(input.Country) {
		return false
	}
	return addressLinesEquivalentForValidation(address, input.Address, country)
}

func ApprovedCanonicalAddress(validation domain.AddressValidation) (AddressValidationCanonicalAddress, bool) {
	if !validation.Approved {
		return AddressValidationCanonicalAddress{}, false
	}
	switch validation.Status {
	case domain.AddressValidationDeliverable, domain.AddressValidationNeedsCorrection:
	default:
		return AddressValidationCanonicalAddress{}, false
	}

	name := strings.TrimSpace(validation.InputName)
	address := validation.NormalizedAddress
	if address.Empty() {
		address = validation.InputAddress
	}
	if name == "" || address.Empty() {
		return AddressValidationCanonicalAddress{}, false
	}
	return AddressValidationCanonicalAddress{
		Name:         name,
		Address:      address,
		Country:      normalizeValidationCountry(validation.Country),
		ValidationID: validation.ID,
	}, true
}

func addressLinesEqual(left, right domain.Address) bool {
	leftLines := left.Lines()
	rightLines := right.Lines()
	if len(leftLines) != len(rightLines) {
		return false
	}
	for i := range leftLines {
		if strings.TrimSpace(leftLines[i]) != strings.TrimSpace(rightLines[i]) {
			return false
		}
	}
	return true
}

func addressLinesEquivalentForValidation(left, right domain.Address, country string) bool {
	if addressLinesEqual(left, right) {
		return true
	}
	leftStructured, leftOK := domain.StructuredAddressFromLegacyLines(left, country)
	rightStructured, rightOK := domain.StructuredAddressFromLegacyLines(right, country)
	if !leftOK || !rightOK {
		return false
	}
	return addressLinesEqual(leftStructured.MailingAddress(), rightStructured.MailingAddress())
}
