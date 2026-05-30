package app

import (
	"context"
	"errors"
	"fmt"
	"strings"

	validationprovider "github.com/ryanchmelir/snail-mail/internal/address"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type AddressValidationInput struct {
	UserID  domain.UserID
	Purpose domain.AddressValidationPurpose
	Name    string
	Address domain.Address
	Country string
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
	Purpose            domain.AddressValidationPurpose
	RequiredName       string
	RequiredAddress    domain.Address
	Country            string
	ValidationID       domain.AddressValidationID
	Status             domain.AddressValidationStatus
	CorrectionRequired domain.AddressValidationCorrection
	Approved           bool
	Ready              bool
	Reason             AddressValidationGateReason
	NormalizedName     string
	NormalizedAddress  domain.Address
	CanonicalName      string
	CanonicalAddress   domain.Address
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

type AddressValidationReview struct {
	Purpose            domain.AddressValidationPurpose
	InputName          string
	InputAddress       domain.Address
	Country            string
	ValidationID       domain.AddressValidationID
	Status             domain.AddressValidationStatus
	CorrectionRequired domain.AddressValidationCorrection
	Approved           bool
	Ready              bool
	Reason             AddressValidationGateReason
	State              AddressValidationReviewState
	PrimaryAction      AddressValidationReviewAction
	CanValidate        bool
	CanApprove         bool
	CanEdit            bool
	CanUseForMail      bool
	Message            string
	NormalizedName     string
	NormalizedAddress  domain.Address
	CanonicalName      string
	CanonicalAddress   domain.Address
}

type AddressValidationCanonicalAddress struct {
	Name         string
	Address      domain.Address
	Country      string
	ValidationID domain.AddressValidationID
}

type AddressValidationService struct {
	store    storage.Store
	provider validationprovider.AddressValidationProvider
}

func NewAddressValidationService(store storage.Store, provider validationprovider.AddressValidationProvider) *AddressValidationService {
	if provider == nil {
		provider = validationprovider.NewFakeProvider()
	}
	return &AddressValidationService{store: store, provider: provider}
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

func (s *AddressValidationService) ValidateReturnAddress(ctx context.Context, userID domain.UserID, name string, address domain.Address, country string) (domain.AddressValidation, error) {
	return s.ValidateAddress(ctx, AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    name,
		Address: address,
		Country: country,
	})
}

func (s *AddressValidationService) ValidateAddress(ctx context.Context, input AddressValidationInput) (domain.AddressValidation, error) {
	if s.store == nil || s.provider == nil || input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return domain.AddressValidation{}, storage.ErrInvalidArgument
	}
	if err := ctx.Err(); err != nil {
		return domain.AddressValidation{}, err
	}

	request := validationprovider.ValidationRequest{
		UserID:  input.UserID,
		Purpose: input.Purpose,
		Name:    strings.TrimSpace(input.Name),
		Address: input.Address,
		Country: input.Country,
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
	return s.store.ApproveAddressValidation(ctx, id)
}

func (s *AddressValidationService) ReviewAddressValidation(ctx context.Context, input AddressValidationInput) (AddressValidationReview, error) {
	view, err := s.CheckApprovedAddress(ctx, input)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromGateView(view), nil
}

func (s *AddressValidationService) ValidateAddressForReview(ctx context.Context, input AddressValidationInput) (AddressValidationReview, error) {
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
	return addressValidationReviewFromSnapshot(validation), nil
}

func (s *AddressValidationService) ReviewSavedRecipientValidation(ctx context.Context, contact domain.Contact) (AddressValidationReview, error) {
	if s == nil || s.store == nil || contact.UserID == "" || strings.TrimSpace(contact.Name) == "" || contact.Address.Empty() {
		return AddressValidationReview{}, storage.ErrInvalidArgument
	}
	input := AddressValidationInput{
		UserID:  contact.UserID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    contact.Name,
		Address: contact.Address,
		Country: "US",
	}
	if contact.AddressValidationID == "" {
		return addressValidationReviewFromGateView(newAddressValidationGateView(input)), nil
	}
	if !contact.HasReusableRecipientAddressValidation() {
		view := newAddressValidationGateView(input)
		view.ValidationID = contact.AddressValidationID
		view.Reason = AddressValidationGateStale
		return addressValidationReviewFromGateView(view), nil
	}
	view, err := s.CheckApprovedAddressValidation(ctx, input, contact.AddressValidationID)
	if err != nil {
		return AddressValidationReview{}, err
	}
	return addressValidationReviewFromGateView(view), nil
}

func (s *AddressValidationService) CheckApprovedAddress(ctx context.Context, input AddressValidationInput) (AddressValidationGateView, error) {
	view := newAddressValidationGateView(input)
	if s.store == nil || input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return view, storage.ErrInvalidArgument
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
		return addressValidationGateViewFromSnapshot(input, validation), nil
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
		}
	}
	return view, nil
}

func (s *AddressValidationService) CheckApprovedAddressValidation(ctx context.Context, input AddressValidationInput, id domain.AddressValidationID) (AddressValidationGateView, error) {
	view := newAddressValidationGateView(input)
	if s.store == nil || id == "" || input.UserID == "" || !input.Purpose.Valid() || strings.TrimSpace(input.Name) == "" || input.Address.Empty() {
		return view, storage.ErrInvalidArgument
	}
	validation, err := s.store.GetAddressValidation(ctx, id)
	if err != nil {
		return view, err
	}
	if validation.UserID != input.UserID {
		return view, storage.ErrNotFound
	}
	if validation.Purpose != input.Purpose || !addressValidationMatchesInput(validation, input) {
		view.ValidationID = validation.ID
		view.Status = validation.Status
		view.CorrectionRequired = validation.CorrectionRequired
		view.Approved = validation.Approved
		view.NormalizedName = validation.NormalizedName
		view.NormalizedAddress = validation.NormalizedAddress
		if canonical, ok := ApprovedCanonicalAddress(validation); ok {
			view.CanonicalName = canonical.Name
			view.CanonicalAddress = canonical.Address
		}
		view.Reason = AddressValidationGateStale
		return view, nil
	}
	return addressValidationGateViewFromSnapshot(input, validation), nil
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

func normalizeValidationCountry(country string) string {
	country = strings.ToUpper(strings.TrimSpace(country))
	if country == "" {
		return "US"
	}
	return country
}

func newAddressValidationGateView(input AddressValidationInput) AddressValidationGateView {
	return AddressValidationGateView{
		Purpose:         input.Purpose,
		RequiredName:    strings.TrimSpace(input.Name),
		RequiredAddress: input.Address,
		Country:         normalizeValidationCountry(input.Country),
		Reason:          AddressValidationGateMissing,
	}
}

func addressValidationGateViewFromSnapshot(input AddressValidationInput, validation domain.AddressValidation) AddressValidationGateView {
	view := newAddressValidationGateView(input)
	view.ValidationID = validation.ID
	view.Status = validation.Status
	view.CorrectionRequired = validation.CorrectionRequired
	view.Approved = validation.Approved
	view.NormalizedName = validation.NormalizedName
	view.NormalizedAddress = validation.NormalizedAddress
	if canonical, ok := ApprovedCanonicalAddress(validation); ok {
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
		Purpose:            view.Purpose,
		InputName:          view.RequiredName,
		InputAddress:       view.RequiredAddress,
		Country:            view.Country,
		ValidationID:       view.ValidationID,
		Status:             view.Status,
		CorrectionRequired: view.CorrectionRequired,
		Approved:           view.Approved,
		Ready:              view.Ready,
		Reason:             view.Reason,
		CanUseForMail:      view.Ready,
		NormalizedName:     view.NormalizedName,
		NormalizedAddress:  view.NormalizedAddress,
		CanonicalName:      view.CanonicalName,
		CanonicalAddress:   view.CanonicalAddress,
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
		review.Message = "address validation unavailable; try again"
	default:
		review.State = AddressValidationReviewUnknown
		review.PrimaryAction = AddressValidationActionValidate
		review.CanValidate = true
		review.Message = "validate address before payment"
	}
	return review
}

func addressValidationMatchesInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	if validation.UserID != input.UserID || validation.Purpose != input.Purpose {
		return false
	}
	if validation.Approved {
		return addressValidationMatchesCanonicalInput(validation, input)
	}
	return addressValidationMatchesEnteredInput(validation, input)
}

func addressValidationMatchesEnteredInput(validation domain.AddressValidation, input AddressValidationInput) bool {
	if strings.TrimSpace(validation.InputName) != strings.TrimSpace(input.Name) {
		return false
	}
	if normalizeValidationCountry(validation.Country) != normalizeValidationCountry(input.Country) {
		return false
	}
	return addressLinesEqual(validation.InputAddress, input.Address)
}

func addressValidationMatchesCanonicalInput(validation domain.AddressValidation, input AddressValidationInput) bool {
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
	return addressLinesEqual(canonical.Address, input.Address)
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

	name := strings.TrimSpace(validation.NormalizedName)
	if name == "" {
		name = strings.TrimSpace(validation.InputName)
	}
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
