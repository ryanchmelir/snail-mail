package app

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const FulfillmentProviderFake = "fake"

var ErrFulfillmentConfigurationInvalid = errors.New("fulfillment configuration invalid")
var ErrFulfillmentQueueBlocked = errors.New("fulfillment queue paid order blocked")
var ErrFulfillmentPreSubmissionCancelBlocked = errors.New("fulfillment pre-submission cancel blocked")

type FulfillmentRequest struct {
	IdempotencyKey string
	LetterID       domain.LetterID
	UserID         domain.UserID
	FromName       string
	FromAddress    domain.Address
	ToName         string
	ToAddress      domain.Address
	Artifact       domain.RenderedArtifact
}

type FulfillmentProviderSubmission struct {
	ProviderSubmissionID string
	Status               domain.FulfillmentSubmissionStatus
}

type FulfillmentProviderEvent struct {
	Provider             string
	ProviderEventID      string
	ProviderSubmissionID string
	EventType            string
	Status               domain.FulfillmentSubmissionStatus
	Message              string
	RawPayloadRedacted   string
}

type FulfillmentProvider interface {
	ProviderName() string
	SubmitLetter(ctx context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error)
	ParseWebhook(ctx context.Context, payload []byte, headers Header) (FulfillmentProviderEvent, error)
}

type FulfillmentProviderInspector interface {
	InspectFulfillmentSubmission(ctx context.Context, query FulfillmentProviderInspectionQuery) (FulfillmentProviderInspection, error)
}

type FulfillmentSubmitConfigValidator interface {
	ValidateSubmitConfig() error
}

type FulfillmentReturnAddressProvider interface {
	ReturnAddressForValidation() (name string, address domain.Address, country string, ok bool)
}

type Header interface {
	Get(key string) string
}

type FulfillmentWebhookResult struct {
	Event      domain.FulfillmentEvent
	Submission domain.FulfillmentSubmission
	Letter     domain.Letter
	Duplicate  bool
}

type FulfillmentStatusView struct {
	LetterID             domain.LetterID
	LetterState          domain.LetterState
	SubmissionID         domain.FulfillmentSubmissionID
	Provider             string
	ProviderSubmissionID string
	Status               domain.FulfillmentSubmissionStatus
	FailureCode          string
	FailureMessage       string
	UpdatedAt            string
}

type FulfillmentUnknownRecoveryAction string

const (
	FulfillmentUnknownRecoveryRetry      FulfillmentUnknownRecoveryAction = "retry"
	FulfillmentUnknownRecoveryMarkFailed FulfillmentUnknownRecoveryAction = "mark_failed"
)

const (
	FulfillmentFailureRetryExhausted                = "retry_exhausted"
	FulfillmentFailureSupportPreSubmissionCancelled = "support_pre_submission_cancelled"
)

type FulfillmentUnknownRecoveryRequest struct {
	SubmissionID domain.FulfillmentSubmissionID
	Action       FulfillmentUnknownRecoveryAction
	Message      string
}

type FulfillmentRetryExhaustedRecoveryRequest struct {
	SubmissionID domain.FulfillmentSubmissionID
	Message      string
}

type FulfillmentPreSubmissionCancelRequest struct {
	OrderID      domain.MailOrderID
	SubmissionID domain.FulfillmentSubmissionID
	DryRun       bool
}

type FulfillmentProviderInspectionQuery struct {
	Submission domain.FulfillmentSubmission
}

type FulfillmentProviderInspection struct {
	Provider             string
	Supported            bool
	LookupMode           string
	Found                bool
	MatchCount           int
	ProviderSubmissionID string
	RawStatus            string
	Status               domain.FulfillmentSubmissionStatus
	Message              string
	CheckedAt            string
}

type FulfillmentQueuePaidOrderRequest struct {
	OrderID domain.MailOrderID
	DryRun  bool
}

type FulfillmentQueuePaidOrderResult struct {
	DryRun  bool
	Created bool

	Provider      string
	Order         domain.MailOrder
	Letter        domain.Letter
	Artifact      domain.RenderedArtifact
	Attempt       domain.PaymentAttempt
	AttemptFound  bool
	PaymentIntent domain.PaymentIntent
	Submission    domain.FulfillmentSubmission

	Issues []string
}

func (r FulfillmentQueuePaidOrderResult) Ready() bool {
	return len(r.Issues) == 0 &&
		r.Order.ID != "" &&
		r.Letter.ID != "" &&
		r.Artifact.ID != "" &&
		r.Attempt.ID != "" &&
		r.PaymentIntent.ID != ""
}

type FulfillmentPreSubmissionCancelResult struct {
	DryRun           bool
	Applied          bool
	AlreadyCancelled bool
	Lookup           string

	Order         domain.MailOrder
	Letter        domain.Letter
	Artifact      domain.RenderedArtifact
	Attempt       domain.PaymentAttempt
	AttemptFound  bool
	PaymentIntent domain.PaymentIntent
	Submission    domain.FulfillmentSubmission
	MailEvents    []domain.MailEvent

	Issues []string
}

func (r FulfillmentPreSubmissionCancelResult) Ready() bool {
	return len(r.Issues) == 0 &&
		r.Order.ID != "" &&
		r.Letter.ID != "" &&
		r.Artifact.ID != "" &&
		r.PaymentIntent.ID != "" &&
		r.Submission.ID != ""
}

type FulfillmentService struct {
	store             storage.Store
	provider          FulfillmentProvider
	addressValidation *AddressValidationService
	returnAddress     fulfillmentReturnAddress
}

type fulfillmentReturnAddress struct {
	name         string
	address      domain.Address
	country      string
	approvalID   domain.AddressValidationApprovalID
	validationID domain.AddressValidationID
	fingerprint  string
}

func NewFulfillmentService(store storage.Store, provider FulfillmentProvider) *FulfillmentService {
	if provider == nil {
		provider = NewFakeFulfillmentProvider()
	}
	service := &FulfillmentService{store: store, provider: provider}
	if source, ok := provider.(FulfillmentReturnAddressProvider); ok {
		if name, address, country, sourceOK := source.ReturnAddressForValidation(); sourceOK {
			service.WithReturnAddressForValidation(name, address, country)
		}
	}
	return service
}

func (s *FulfillmentService) WithAddressValidationService(validation *AddressValidationService) *FulfillmentService {
	s.addressValidation = validation
	return s
}

func (s *FulfillmentService) WithReturnAddressForValidation(name string, address domain.Address, country string) *FulfillmentService {
	s.returnAddress = fulfillmentReturnAddress{
		name:    strings.TrimSpace(name),
		address: address,
		country: normalizeValidationCountry(country),
	}
	return s
}

func (s *FulfillmentService) QueuePaidOrder(ctx context.Context, request FulfillmentQueuePaidOrderRequest) (FulfillmentQueuePaidOrderResult, error) {
	result := FulfillmentQueuePaidOrderResult{DryRun: request.DryRun}
	if s.store == nil || request.OrderID == "" || s.provider == nil {
		return result, storage.ErrInvalidArgument
	}
	result.Provider = strings.TrimSpace(s.provider.ProviderName())
	switch result.Provider {
	case FulfillmentProviderFake, FulfillmentProviderLob:
	default:
		result.Issues = append(result.Issues, "fulfillment_provider_not_supported")
	}

	var err error
	result.Order, err = s.store.GetMailOrder(ctx, request.OrderID)
	if err != nil {
		return result, err
	}
	result.Letter, err = s.store.GetLetter(ctx, result.Order.LetterID)
	if err != nil {
		return result, err
	}
	result.Artifact, err = s.store.GetRenderedArtifact(ctx, result.Order.ArtifactID)
	if err != nil {
		return result, err
	}
	if result.Order.PaidAttemptID != "" {
		result.Attempt, err = s.store.GetPaymentAttempt(ctx, result.Order.PaidAttemptID)
		if err != nil {
			return result, err
		}
		result.AttemptFound = true
		result.PaymentIntent, err = s.paymentIntentForPaidAttempt(ctx, result.Attempt)
		if err != nil && !errors.Is(err, storage.ErrNotFound) && !errors.Is(err, storage.ErrConflict) {
			return result, err
		}
		if errors.Is(err, storage.ErrConflict) {
			result.Issues = append(result.Issues, "payment_intent_reference_conflict")
		}
	}

	result.Issues = append(result.Issues, s.queuePaidOrderIssues(ctx, result)...)
	if result.PaymentIntent.ID != "" {
		idempotencyKey := DefaultFulfillmentIdempotencyKey(result.Order.UserID, result.Order.LetterID, result.Order.ArtifactID, result.PaymentIntent.ID)
		existing, getErr := s.store.GetFulfillmentSubmissionByIdempotencyKey(ctx, result.Order.UserID, idempotencyKey)
		if getErr == nil {
			result.Submission = existing
			result.Issues = append(result.Issues, queuePaidOrderExistingSubmissionIssues(result, existing, idempotencyKey)...)
		} else if !errors.Is(getErr, storage.ErrNotFound) {
			return result, getErr
		}
	}
	existingByLetter, getErr := s.store.GetFulfillmentSubmissionByLetter(ctx, result.Order.LetterID)
	if getErr == nil {
		if result.Submission.ID == "" {
			result.Submission = existingByLetter
		}
		if result.PaymentIntent.ID == "" || existingByLetter.PaymentIntentID != result.PaymentIntent.ID || existingByLetter.ArtifactID != result.Order.ArtifactID || existingByLetter.Provider != result.Provider {
			result.Issues = append(result.Issues, "active_fulfillment_submission_exists")
		}
	} else if !errors.Is(getErr, storage.ErrNotFound) {
		return result, getErr
	}

	if !result.Ready() {
		if request.DryRun {
			return result, nil
		}
		return result, ErrFulfillmentQueueBlocked
	}
	if result.Submission.ID != "" {
		return result, nil
	}
	if result.Letter.State != domain.StatePaymentAuthorized {
		result.Issues = append(result.Issues, "letter_not_ready_for_new_submission")
		if request.DryRun {
			return result, nil
		}
		return result, ErrFulfillmentQueueBlocked
	}
	if request.DryRun {
		return result, nil
	}

	idempotencyKey := DefaultFulfillmentIdempotencyKey(result.Order.UserID, result.Order.LetterID, result.Order.ArtifactID, result.PaymentIntent.ID)
	submission := domain.NewFulfillmentSubmission(result.Order.UserID, result.Order.LetterID, result.Order.ArtifactID, result.PaymentIntent.ID, idempotencyKey)
	submission.Provider = result.Provider
	submission, err = s.store.CreateFulfillmentSubmission(ctx, submission)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			if existing, getErr := s.store.GetFulfillmentSubmissionByIdempotencyKey(ctx, result.Order.UserID, idempotencyKey); getErr == nil {
				result.Submission = existing
				return result, nil
			}
		}
		return result, err
	}
	result.Submission = submission
	result.Created = true
	if _, err := s.advanceLetter(ctx, result.Letter, domain.StateQueued, "fulfillment queued"); err != nil {
		return result, err
	}
	return result, nil
}

func (s *FulfillmentService) CancelBeforeProviderSubmission(ctx context.Context, request FulfillmentPreSubmissionCancelRequest) (FulfillmentPreSubmissionCancelResult, error) {
	result := FulfillmentPreSubmissionCancelResult{DryRun: request.DryRun}
	if s.store == nil {
		return result, storage.ErrInvalidArgument
	}
	if (request.OrderID == "" && request.SubmissionID == "") || (request.OrderID != "" && request.SubmissionID != "") {
		return result, storage.ErrInvalidArgument
	}

	var err error
	if request.OrderID != "" {
		result.Lookup = "order_id"
		err = s.loadPreSubmissionCancelByOrder(ctx, request.OrderID, &result)
	} else {
		result.Lookup = "submission_id"
		err = s.loadPreSubmissionCancelBySubmission(ctx, request.SubmissionID, &result)
	}
	if err != nil {
		return result, err
	}
	result.Issues = preSubmissionCancelIssues(result)
	if result.Submission.Status == domain.FulfillmentStatusCancelled &&
		result.Submission.ProviderSubmissionID == "" &&
		result.Submission.FailureCode == FulfillmentFailureSupportPreSubmissionCancelled {
		result.AlreadyCancelled = true
	}
	if result.Letter.ID != "" {
		result.MailEvents, _ = s.store.ListMailEvents(ctx, result.Letter.ID)
	}

	if !result.Ready() {
		if request.DryRun {
			return result, nil
		}
		return result, ErrFulfillmentPreSubmissionCancelBlocked
	}
	if result.AlreadyCancelled {
		return result, nil
	}
	if request.DryRun {
		return result, nil
	}

	message := "support cancelled before provider submission; no provider submission id recorded"
	updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, result.Submission.ID, domain.FulfillmentStatusCancelled, "", FulfillmentFailureSupportPreSubmissionCancelled, message)
	if err != nil {
		return result, err
	}
	result.Submission = updated
	letter, err := s.advanceLetter(ctx, result.Letter, domain.StateCancelled, message)
	if err != nil {
		return result, err
	}
	result.Letter = letter
	result.MailEvents, _ = s.store.ListMailEvents(ctx, result.Letter.ID)
	result.Applied = true
	return result, nil
}

func (s *FulfillmentService) QueuePaidLetter(ctx context.Context, letterID domain.LetterID) (domain.FulfillmentSubmission, error) {
	if s.store == nil || letterID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	letter, err := s.store.GetLetter(ctx, letterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if letter.State != domain.StatePaymentAuthorized && letter.State != domain.StateQueued {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	recipientValidation, err := s.requireRecipientAddressValidation(ctx, letter)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}

	intent, err := s.latestPaidPaymentIntent(ctx, letter)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	artifact, err := s.store.GetRenderedArtifact(ctx, intent.ArtifactID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if artifact.UserID != letter.UserID || artifact.LetterID != letter.ID || artifact.ContentHash != intent.ArtifactHash {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	if !renderedArtifactMatchesLetter(letter, artifact) {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	letter, err = s.persistLetterRecipientAddressValidation(ctx, letter, recipientValidation)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}

	idempotencyKey := DefaultFulfillmentIdempotencyKey(letter.UserID, letter.ID, artifact.ID, intent.ID)
	existing, err := s.store.GetFulfillmentSubmissionByIdempotencyKey(ctx, letter.UserID, idempotencyKey)
	if err == nil {
		if letter.State == domain.StatePaymentAuthorized {
			if _, advanceErr := s.advanceLetter(ctx, letter, domain.StateQueued, "fulfillment queued"); advanceErr != nil {
				return domain.FulfillmentSubmission{}, advanceErr
			}
		}
		return existing, nil
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return domain.FulfillmentSubmission{}, err
	}
	if letter.State != domain.StatePaymentAuthorized {
		existingByLetter, getErr := s.store.GetFulfillmentSubmissionByLetter(ctx, letter.ID)
		if getErr == nil {
			return existingByLetter, nil
		}
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	submission := domain.NewFulfillmentSubmission(letter.UserID, letter.ID, artifact.ID, intent.ID, idempotencyKey)
	submission.Provider = s.provider.ProviderName()
	submission, err = s.store.CreateFulfillmentSubmission(ctx, submission)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			if existing, getErr := s.store.GetFulfillmentSubmissionByIdempotencyKey(ctx, letter.UserID, idempotencyKey); getErr == nil {
				return existing, nil
			}
			if existing, getErr := s.store.GetFulfillmentSubmissionByLetter(ctx, letter.ID); getErr == nil {
				return existing, nil
			}
		}
		return domain.FulfillmentSubmission{}, err
	}
	if _, err := s.advanceLetter(ctx, letter, domain.StateQueued, "fulfillment queued"); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	return submission, nil
}

func (s *FulfillmentService) queuePaidOrderIssues(ctx context.Context, result FulfillmentQueuePaidOrderResult) []string {
	var issues []string
	add := func(issue string) {
		for _, existing := range issues {
			if existing == issue {
				return
			}
		}
		issues = append(issues, issue)
	}
	if result.Order.Status != domain.MailOrderPaid {
		add("mail_order_not_paid")
	}
	if result.Order.PaidAttemptID == "" {
		add("paid_attempt_missing")
	}
	if !result.AttemptFound {
		add("payment_attempt_missing")
	} else {
		if result.Attempt.ID != result.Order.PaidAttemptID {
			add("selected_attempt_is_not_paid_attempt")
		}
		if result.Attempt.OrderID != result.Order.ID || result.Attempt.UserID != result.Order.UserID {
			add("payment_attempt_order_mismatch")
		}
		if result.Attempt.Status != domain.PaymentAttemptPaid {
			add("payment_attempt_not_paid")
		}
		if strings.TrimSpace(result.Attempt.Provider) == "" {
			add("payment_provider_missing")
		}
		if result.Attempt.ProviderIntentID == "" && result.Attempt.ProviderCheckoutSessionID == "" && result.Attempt.ProviderPaymentIntentID == "" {
			add("payment_attempt_provider_reference_missing")
		}
	}
	if result.PaymentIntent.ID == "" {
		add("payment_intent_missing")
	} else {
		if !result.PaymentIntent.Status.Paid() {
			add("payment_intent_not_paid")
		}
		if result.PaymentIntent.UserID != result.Order.UserID || result.PaymentIntent.LetterID != result.Order.LetterID || result.PaymentIntent.ArtifactID != result.Order.ArtifactID {
			add("payment_intent_order_mismatch")
		}
		if result.PaymentIntent.ArtifactHash != result.Artifact.ContentHash || result.PaymentIntent.PageCount != result.Artifact.CustomerPageCount() {
			add("payment_intent_artifact_mismatch")
		}
		if result.PaymentIntent.Currency != result.Order.Currency || result.PaymentIntent.AmountCents != result.Order.AmountCents {
			add("payment_intent_amount_mismatch")
		}
	}
	if result.Artifact.ID != result.Order.ArtifactID || result.Artifact.LetterID != result.Order.LetterID || result.Artifact.UserID != result.Order.UserID {
		add("artifact_order_mismatch")
	}
	if result.Order.ArtifactHash == "" || result.Artifact.ContentHash != result.Order.ArtifactHash {
		add("artifact_hash_mismatch")
	}
	if result.Order.PageCount <= 0 || result.Artifact.CustomerPageCount() != result.Order.PageCount {
		add("artifact_page_count_mismatch")
	}
	if !renderedArtifactMatchesLetter(result.Letter, result.Artifact) {
		add("artifact_letter_render_mismatch")
	}
	if result.Letter.State != domain.StatePaymentAuthorized && result.Letter.State != domain.StateQueued {
		add("letter_not_queueable")
	}
	if result.Order.RecipientAddressValidationID == "" {
		add("recipient_validation_missing")
	}
	if result.Letter.RecipientAddressValidationID == "" {
		add("letter_recipient_validation_missing")
	}
	if result.Order.RecipientAddressValidationID != "" && result.Letter.RecipientAddressValidationID != "" && result.Order.RecipientAddressValidationID != result.Letter.RecipientAddressValidationID {
		add("recipient_validation_mismatch")
	}

	validation := s.addressValidation
	if validation == nil {
		validation = NewAddressValidationService(s.store, nil)
	}
	if result.Order.RecipientAddressValidationID != "" {
		input := AddressValidationInput{
			UserID:  result.Order.UserID,
			Purpose: domain.AddressValidationPurposeRecipient,
			Name:    result.Letter.ToName,
			Address: result.Letter.ToAddress,
			Country: "US",
		}
		view, err := validation.CheckApprovedAddressValidation(ctx, input, result.Order.RecipientAddressValidationID)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				add("recipient_validation_not_found")
			} else {
				add("recipient_validation_error")
			}
		} else if !view.Ready {
			add("recipient_validation_" + string(view.Reason))
		}
	}

	returnAddress := fulfillmentReturnAddressForOrder(result.Order)
	if strings.TrimSpace(returnAddress.name) == "" || returnAddress.address.Empty() {
		add("return_address_missing")
	} else if returnAddress.validationID == "" {
		add("return_validation_missing")
	} else {
		input := AddressValidationInput{
			UserID:  result.Order.UserID,
			Purpose: domain.AddressValidationPurposeReturn,
			Name:    returnAddress.name,
			Address: returnAddress.address,
			Country: returnAddress.country,
		}
		view, err := validation.CheckApprovedAddressValidation(ctx, input, returnAddress.validationID)
		if err != nil {
			if errors.Is(err, storage.ErrNotFound) {
				add("return_validation_not_found")
			} else {
				add("return_validation_error")
			}
		} else if !view.Ready {
			add("return_validation_" + string(view.Reason))
		}
	}
	return issues
}

func (s *FulfillmentService) loadPreSubmissionCancelByOrder(ctx context.Context, orderID domain.MailOrderID, result *FulfillmentPreSubmissionCancelResult) error {
	var err error
	result.Order, err = s.store.GetMailOrder(ctx, orderID)
	if err != nil {
		return err
	}
	result.Letter, err = s.store.GetLetter(ctx, result.Order.LetterID)
	if err != nil {
		return err
	}
	result.Artifact, err = s.store.GetRenderedArtifact(ctx, result.Order.ArtifactID)
	if err != nil {
		return err
	}
	if result.Order.PaidAttemptID != "" {
		result.Attempt, err = s.store.GetPaymentAttempt(ctx, result.Order.PaidAttemptID)
		if err != nil {
			return err
		}
		result.AttemptFound = true
		result.PaymentIntent, err = s.paymentIntentForPaidAttempt(ctx, result.Attempt)
		if err != nil && !errors.Is(err, storage.ErrNotFound) && !errors.Is(err, storage.ErrConflict) {
			return err
		}
	}
	if result.PaymentIntent.ID != "" {
		idempotencyKey := DefaultFulfillmentIdempotencyKey(result.Order.UserID, result.Order.LetterID, result.Order.ArtifactID, result.PaymentIntent.ID)
		submission, err := s.store.GetFulfillmentSubmissionByIdempotencyKey(ctx, result.Order.UserID, idempotencyKey)
		if err == nil {
			result.Submission = submission
			return nil
		}
		if !errors.Is(err, storage.ErrNotFound) {
			return err
		}
	}
	submission, err := s.store.GetFulfillmentSubmissionByLetter(ctx, result.Order.LetterID)
	if err == nil {
		result.Submission = submission
		return nil
	}
	if errors.Is(err, storage.ErrNotFound) {
		return nil
	}
	return err
}

func (s *FulfillmentService) loadPreSubmissionCancelBySubmission(ctx context.Context, submissionID domain.FulfillmentSubmissionID, result *FulfillmentPreSubmissionCancelResult) error {
	var err error
	result.Submission, err = s.store.GetFulfillmentSubmission(ctx, submissionID)
	if err != nil {
		return err
	}
	result.Letter, err = s.store.GetLetter(ctx, result.Submission.LetterID)
	if err != nil {
		return err
	}
	result.Artifact, err = s.store.GetRenderedArtifact(ctx, result.Submission.ArtifactID)
	if err != nil {
		return err
	}
	result.PaymentIntent, err = s.store.GetPaymentIntent(ctx, result.Submission.PaymentIntentID)
	if err != nil {
		return err
	}
	result.Order, err = s.store.GetMailOrderByArtifact(ctx, result.Submission.UserID, result.Submission.LetterID, result.Submission.ArtifactID)
	if err != nil {
		return err
	}
	if result.Order.PaidAttemptID != "" {
		result.Attempt, err = s.store.GetPaymentAttempt(ctx, result.Order.PaidAttemptID)
		if err != nil {
			return err
		}
		result.AttemptFound = true
	}
	return nil
}

func preSubmissionCancelIssues(result FulfillmentPreSubmissionCancelResult) []string {
	var issues []string
	add := func(issue string) {
		for _, existing := range issues {
			if existing == issue {
				return
			}
		}
		issues = append(issues, issue)
	}
	if result.Order.ID == "" {
		add("mail_order_missing")
	} else if result.Order.Status != domain.MailOrderPaid {
		add("mail_order_not_paid")
	}
	if result.Letter.ID == "" {
		add("letter_missing")
	}
	if result.Artifact.ID == "" {
		add("rendered_artifact_missing")
	}
	if !result.AttemptFound {
		add("payment_attempt_missing")
	} else if result.Attempt.Status != domain.PaymentAttemptPaid {
		add("payment_attempt_not_paid")
	}
	if result.PaymentIntent.ID == "" {
		add("payment_intent_missing")
	} else if !result.PaymentIntent.Status.Paid() {
		add("payment_intent_not_paid")
	}
	if result.Submission.ID == "" {
		add("fulfillment_submission_missing")
		return issues
	}
	if result.Order.ID != "" {
		if result.Submission.UserID != result.Order.UserID || result.Submission.LetterID != result.Order.LetterID || result.Submission.ArtifactID != result.Order.ArtifactID {
			add("fulfillment_submission_order_mismatch")
		}
	}
	if result.PaymentIntent.ID != "" && result.Submission.PaymentIntentID != result.PaymentIntent.ID {
		add("fulfillment_submission_payment_mismatch")
	}
	if result.Submission.ProviderSubmissionID != "" {
		add("fulfillment_provider_submission_present")
	}
	switch result.Submission.Status {
	case domain.FulfillmentStatusPending:
	case domain.FulfillmentStatusCancelled:
		if result.Submission.ProviderSubmissionID == "" && result.Submission.FailureCode == FulfillmentFailureSupportPreSubmissionCancelled {
			return issues
		}
		add("fulfillment_submission_already_cancelled")
	case domain.FulfillmentStatusSubmissionUnknown:
		add("fulfillment_submission_unknown_requires_reconciliation")
	case domain.FulfillmentStatusSubmitted:
		add("fulfillment_submission_already_submitted")
	case domain.FulfillmentStatusAccepted:
		add("fulfillment_submission_already_accepted")
	case domain.FulfillmentStatusMailed:
		add("fulfillment_submission_already_mailed")
	case domain.FulfillmentStatusFailed:
		add("fulfillment_submission_failed")
	case domain.FulfillmentStatusRetryExhausted:
		add("fulfillment_submission_retry_exhausted")
	default:
		add("fulfillment_submission_not_pending")
	}
	if result.Submission.LeaseOwner != "" {
		add("fulfillment_submission_leased")
	}
	return issues
}

func queuePaidOrderExistingSubmissionIssues(result FulfillmentQueuePaidOrderResult, existing domain.FulfillmentSubmission, idempotencyKey string) []string {
	var issues []string
	if existing.UserID != result.Order.UserID || existing.LetterID != result.Order.LetterID || existing.ArtifactID != result.Order.ArtifactID || existing.PaymentIntentID != result.PaymentIntent.ID {
		issues = append(issues, "fulfillment_submission_order_mismatch")
	}
	if existing.IdempotencyKey != idempotencyKey {
		issues = append(issues, "fulfillment_submission_idempotency_mismatch")
	}
	if existing.Provider != result.Provider {
		issues = append(issues, "fulfillment_provider_mismatch")
	}
	if existing.Status != domain.FulfillmentStatusPending {
		issues = append(issues, "fulfillment_submission_not_pending")
	}
	if existing.ProviderSubmissionID != "" {
		issues = append(issues, "fulfillment_provider_submission_present")
	}
	if existing.AttemptCount != 0 {
		issues = append(issues, "fulfillment_attempt_count_nonzero")
	}
	if existing.NextAttemptAt != nil {
		issues = append(issues, "fulfillment_next_attempt_scheduled")
	}
	if existing.LeaseOwner != "" {
		issues = append(issues, "fulfillment_submission_leased")
	}
	return issues
}

func (s *FulfillmentService) SubmitQueuedLetter(ctx context.Context, submissionID domain.FulfillmentSubmissionID) (domain.FulfillmentSubmission, error) {
	if s.store == nil || submissionID == "" || s.provider == nil {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	submission, err := s.store.GetFulfillmentSubmission(ctx, submissionID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if submission.Status != domain.FulfillmentStatusPending {
		return submission, nil
	}
	if submission.Provider != s.provider.ProviderName() {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	letter, err := s.store.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	recipientValidation, err := s.requireRecipientAddressValidation(ctx, letter)
	if err != nil {
		return submission, err
	}
	intent, err := s.store.GetPaymentIntent(ctx, submission.PaymentIntentID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if !intent.Status.Paid() || intent.UserID != submission.UserID || intent.LetterID != submission.LetterID || intent.ArtifactID != submission.ArtifactID {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	order, err := s.store.GetMailOrderByArtifact(ctx, submission.UserID, submission.LetterID, submission.ArtifactID)
	var returnAddress fulfillmentReturnAddress
	if err == nil {
		returnAddress, err = s.requireOrderReturnAddressValidation(ctx, order)
	} else if errors.Is(err, storage.ErrNotFound) {
		returnAddress, err = s.requireReturnAddressValidation(ctx, letter.UserID)
	} else {
		return domain.FulfillmentSubmission{}, err
	}
	if err != nil {
		return submission, err
	}
	letter, err = s.persistLetterRecipientAddressValidation(ctx, letter, recipientValidation)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if validator, ok := s.provider.(FulfillmentSubmitConfigValidator); ok {
		if err := validator.ValidateSubmitConfig(); err != nil {
			return submission, err
		}
	}
	if letter.State == domain.StatePaymentAuthorized {
		letter, err = s.advanceLetter(ctx, letter, domain.StateQueued, "fulfillment queued")
		if err != nil {
			return domain.FulfillmentSubmission{}, err
		}
	}
	if letter.State != domain.StateQueued {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	artifact, err := s.store.GetRenderedArtifact(ctx, submission.ArtifactID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if artifact.ContentHash != intent.ArtifactHash {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	if !renderedArtifactMatchesLetter(letter, artifact) {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}

	providerSubmission, err := s.provider.SubmitLetter(ctx, FulfillmentRequest{
		IdempotencyKey: submission.IdempotencyKey,
		LetterID:       letter.ID,
		UserID:         letter.UserID,
		FromName:       returnAddress.name,
		FromAddress:    returnAddress.address,
		ToName:         letter.ToName,
		ToAddress:      letter.ToAddress,
		Artifact:       artifact,
	})
	if err != nil {
		if fulfillmentPreflightError(err) {
			return submission, err
		}
		status, code := fulfillmentErrorStatus(err)
		updated, updateErr := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, status, "", code, err.Error())
		if updateErr != nil {
			return domain.FulfillmentSubmission{}, updateErr
		}
		if status == domain.FulfillmentStatusFailed {
			_, _ = s.advanceLetter(ctx, letter, domain.StateFailed, "fulfillment submission failed")
		}
		return updated, err
	}
	if providerSubmission.ProviderSubmissionID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	if !providerSubmission.Status.Valid() {
		providerSubmission.Status = domain.FulfillmentStatusSubmitted
	}

	updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, providerSubmission.Status, providerSubmission.ProviderSubmissionID, "", "")
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if _, err := s.recordFulfillmentEvent(ctx, submission, updated, "", "provider.submit", "submitted to fulfillment provider", ""); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	targetState, _ := updated.Status.LetterState()
	if _, err := s.advanceLetter(ctx, letter, targetState, fulfillmentMessage(updated.Status)); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	return updated, nil
}

func (s *FulfillmentService) IngestProviderEvent(ctx context.Context, providerEvent FulfillmentProviderEvent) (FulfillmentWebhookResult, error) {
	if s.store == nil {
		return FulfillmentWebhookResult{}, storage.ErrInvalidArgument
	}
	providerEvent.Provider = strings.TrimSpace(providerEvent.Provider)
	providerEvent.ProviderEventID = strings.TrimSpace(providerEvent.ProviderEventID)
	providerEvent.ProviderSubmissionID = strings.TrimSpace(providerEvent.ProviderSubmissionID)
	providerEvent.EventType = strings.TrimSpace(providerEvent.EventType)
	providerEvent.Message = strings.TrimSpace(providerEvent.Message)
	if providerEvent.Provider == "" || providerEvent.ProviderSubmissionID == "" || providerEvent.EventType == "" || !providerEvent.Status.Valid() {
		return FulfillmentWebhookResult{}, storage.ErrInvalidArgument
	}

	if providerEvent.ProviderEventID != "" {
		existingEvent, err := s.store.GetFulfillmentEventByProviderEventID(ctx, providerEvent.Provider, providerEvent.ProviderEventID)
		if err == nil {
			submission, getErr := s.store.GetFulfillmentSubmission(ctx, existingEvent.SubmissionID)
			if getErr != nil {
				return FulfillmentWebhookResult{}, getErr
			}
			letter, _ := s.store.GetLetter(ctx, submission.LetterID)
			return FulfillmentWebhookResult{Event: existingEvent, Submission: submission, Letter: letter, Duplicate: true}, nil
		}
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return FulfillmentWebhookResult{}, err
		}
	}

	submission, err := s.store.GetFulfillmentSubmissionByProviderID(ctx, providerEvent.Provider, providerEvent.ProviderSubmissionID)
	if err != nil {
		return FulfillmentWebhookResult{}, err
	}
	letter, err := s.store.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return FulfillmentWebhookResult{}, err
	}

	updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, providerEvent.Status, providerEvent.ProviderSubmissionID, "", "")
	if err != nil {
		return FulfillmentWebhookResult{}, err
	}
	event, err := s.recordFulfillmentEvent(ctx, submission, updated, providerEvent.ProviderEventID, providerEvent.EventType, providerEvent.Message, providerEvent.RawPayloadRedacted)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) && providerEvent.ProviderEventID != "" {
			existingEvent, getErr := s.store.GetFulfillmentEventByProviderEventID(ctx, providerEvent.Provider, providerEvent.ProviderEventID)
			if getErr == nil {
				return FulfillmentWebhookResult{Event: existingEvent, Submission: updated, Letter: letter, Duplicate: true}, nil
			}
		}
		return FulfillmentWebhookResult{}, err
	}

	targetState, _ := updated.Status.LetterState()
	letter, err = s.advanceLetter(ctx, letter, targetState, fulfillmentMessage(updated.Status))
	if err != nil {
		return FulfillmentWebhookResult{}, err
	}
	return FulfillmentWebhookResult{Event: event, Submission: updated, Letter: letter}, nil
}

func (s *FulfillmentService) GetFulfillmentStatus(ctx context.Context, letterID domain.LetterID) (FulfillmentStatusView, error) {
	if s.store == nil || letterID == "" {
		return FulfillmentStatusView{}, storage.ErrInvalidArgument
	}
	letter, err := s.store.GetLetter(ctx, letterID)
	if err != nil {
		return FulfillmentStatusView{}, err
	}
	view := FulfillmentStatusView{
		LetterID:    letter.ID,
		LetterState: letter.State,
	}
	submission, err := s.store.GetFulfillmentSubmissionByLetter(ctx, letterID)
	if errors.Is(err, storage.ErrNotFound) {
		return view, nil
	}
	if err != nil {
		return FulfillmentStatusView{}, err
	}
	view.SubmissionID = submission.ID
	view.Provider = submission.Provider
	view.ProviderSubmissionID = submission.ProviderSubmissionID
	view.Status = submission.Status
	view.FailureCode = submission.FailureCode
	view.FailureMessage = submission.FailureMessage
	view.UpdatedAt = submission.UpdatedAt.Format("2006-01-02T15:04:05Z07:00")
	return view, nil
}

func (s *FulfillmentService) RecoverUnknownSubmission(ctx context.Context, request FulfillmentUnknownRecoveryRequest) (domain.FulfillmentSubmission, error) {
	if s.store == nil || request.SubmissionID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	submission, err := s.store.GetFulfillmentSubmission(ctx, request.SubmissionID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if submission.Status != domain.FulfillmentStatusSubmissionUnknown {
		return submission, storage.ErrConflict
	}
	letter, err := s.store.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}

	switch request.Action {
	case FulfillmentUnknownRecoveryRetry:
		if submission.ProviderSubmissionID != "" {
			return submission, storage.ErrConflict
		}
		updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusPending, "", "", "")
		if err != nil {
			return domain.FulfillmentSubmission{}, err
		}
		if _, err := s.advanceLetter(ctx, letter, domain.StateQueued, "fulfillment unknown released for retry"); err != nil {
			return domain.FulfillmentSubmission{}, err
		}
		return updated, nil
	case FulfillmentUnknownRecoveryMarkFailed:
		message := strings.TrimSpace(request.Message)
		if message == "" {
			message = "provider reconciliation marked submission failed"
		}
		updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusFailed, submission.ProviderSubmissionID, "submission_unknown_reconciled", message)
		if err != nil {
			return domain.FulfillmentSubmission{}, err
		}
		if _, err := s.advanceLetter(ctx, letter, domain.StateFailed, message); err != nil {
			return domain.FulfillmentSubmission{}, err
		}
		return updated, nil
	default:
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
}

func (s *FulfillmentService) ReleaseRetryExhaustedSubmission(ctx context.Context, request FulfillmentRetryExhaustedRecoveryRequest) (domain.FulfillmentSubmission, error) {
	if s.store == nil || request.SubmissionID == "" {
		return domain.FulfillmentSubmission{}, storage.ErrInvalidArgument
	}
	submission, err := s.store.GetFulfillmentSubmission(ctx, request.SubmissionID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if submission.Status != domain.FulfillmentStatusRetryExhausted {
		return submission, storage.ErrConflict
	}
	if submission.ProviderSubmissionID != "" {
		return submission, storage.ErrConflict
	}
	letter, err := s.store.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	updated, err := s.store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, domain.FulfillmentStatusPending, "", "", "")
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	message := strings.TrimSpace(request.Message)
	if message == "" {
		message = "fulfillment retry exhausted released after operator review"
	}
	if _, err := s.advanceLetter(ctx, letter, domain.StateQueued, message); err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	return updated, nil
}

func (s *FulfillmentService) InspectProviderSubmission(ctx context.Context, submissionID domain.FulfillmentSubmissionID) (FulfillmentProviderInspection, error) {
	if s.store == nil || s.provider == nil || submissionID == "" {
		return FulfillmentProviderInspection{}, storage.ErrInvalidArgument
	}
	submission, err := s.store.GetFulfillmentSubmission(ctx, submissionID)
	if err != nil {
		return FulfillmentProviderInspection{}, err
	}
	if submission.Provider != s.provider.ProviderName() {
		return FulfillmentProviderInspection{}, storage.ErrInvalidArgument
	}
	inspector, ok := s.provider.(FulfillmentProviderInspector)
	if !ok {
		return FulfillmentProviderInspection{
			Provider:  submission.Provider,
			Supported: false,
			Message:   "provider does not support fulfillment inspection",
			CheckedAt: fulfillmentInspectionTime(nil),
		}, nil
	}
	inspection, err := inspector.InspectFulfillmentSubmission(ctx, FulfillmentProviderInspectionQuery{Submission: submission})
	if err != nil {
		return FulfillmentProviderInspection{}, err
	}
	inspection.Provider = strings.TrimSpace(inspection.Provider)
	if inspection.Provider == "" {
		inspection.Provider = submission.Provider
	}
	if inspection.CheckedAt == "" {
		inspection.CheckedAt = fulfillmentInspectionTime(nil)
	}
	return inspection, nil
}

func (s *FulfillmentService) requireRecipientAddressValidation(ctx context.Context, letter domain.Letter) (AddressValidationGateView, error) {
	if s.addressValidation == nil {
		return AddressValidationGateView{}, nil
	}
	input := AddressValidationInput{
		UserID:  letter.UserID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    letter.ToName,
		Address: letter.ToAddress,
		Country: "US",
	}
	if letter.RecipientAddressValidationID != "" {
		return s.addressValidation.CheckAndRequireApprovedAddressValidation(ctx, input, letter.RecipientAddressValidationID)
	}
	return s.addressValidation.CheckAndRequireApprovedAddress(ctx, input)
}

func (s *FulfillmentService) requireReturnAddressValidation(ctx context.Context, userID domain.UserID) (fulfillmentReturnAddress, error) {
	if s.addressValidation == nil {
		return fulfillmentReturnAddress{}, nil
	}
	if userID == "" {
		return fulfillmentReturnAddress{}, storage.ErrInvalidArgument
	}
	returnAddress, err := s.returnAddressForUser(ctx, userID)
	if err != nil {
		return fulfillmentReturnAddress{}, err
	}
	if strings.TrimSpace(returnAddress.name) == "" || returnAddress.address.Empty() {
		view := AddressValidationGateView{
			Purpose: domain.AddressValidationPurposeReturn,
			Country: normalizeValidationCountry(returnAddress.country),
			Reason:  AddressValidationGateMissing,
		}
		return fulfillmentReturnAddress{}, AddressValidationGateError{
			Purpose: view.Purpose,
			Reason:  view.Reason,
		}
	}
	input := AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    returnAddress.name,
		Address: returnAddress.address,
		Country: returnAddress.country,
	}
	if returnAddress.validationID != "" {
		if returnAddress.approvalID == "" {
			return fulfillmentReturnAddress{}, AddressValidationGateError{
				Purpose:      domain.AddressValidationPurposeReturn,
				Reason:       AddressValidationGateStale,
				ValidationID: returnAddress.validationID,
				ApprovalID:   returnAddress.approvalID,
			}
		}
		if _, err := s.addressValidation.CheckAndRequireApprovedAddressValidation(ctx, input, returnAddress.validationID); err != nil {
			return fulfillmentReturnAddress{}, err
		}
		return returnAddress, nil
	}
	if _, err := s.addressValidation.CheckAndRequireApprovedAddress(ctx, input); err != nil {
		return fulfillmentReturnAddress{}, err
	}
	return returnAddress, nil
}

func (s *FulfillmentService) requireOrderReturnAddressValidation(ctx context.Context, order domain.MailOrder) (fulfillmentReturnAddress, error) {
	returnAddress := fulfillmentReturnAddressForOrder(order)
	if s.addressValidation == nil {
		return returnAddress, nil
	}
	if order.UserID == "" {
		return fulfillmentReturnAddress{}, storage.ErrInvalidArgument
	}
	if strings.TrimSpace(returnAddress.name) == "" || returnAddress.address.Empty() || returnAddress.validationID == "" {
		return fulfillmentReturnAddress{}, AddressValidationGateError{
			Purpose:      domain.AddressValidationPurposeReturn,
			Reason:       AddressValidationGateMissing,
			ValidationID: returnAddress.validationID,
		}
	}
	input := AddressValidationInput{
		UserID:  order.UserID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    returnAddress.name,
		Address: returnAddress.address,
		Country: returnAddress.country,
	}
	if _, err := s.addressValidation.CheckAndRequireApprovedAddressValidation(ctx, input, returnAddress.validationID); err != nil {
		return fulfillmentReturnAddress{}, err
	}
	return returnAddress, nil
}

func fulfillmentReturnAddressForOrder(order domain.MailOrder) fulfillmentReturnAddress {
	return fulfillmentReturnAddress{
		name:         strings.TrimSpace(order.ReturnName),
		address:      order.ReturnAddress,
		country:      "US",
		validationID: order.ReturnAddressValidationID,
	}
}

func (s *FulfillmentService) returnAddressForUser(ctx context.Context, userID domain.UserID) (fulfillmentReturnAddress, error) {
	if s.store != nil && userID != "" {
		address, err := s.store.GetReturnAddress(ctx, userID)
		if err == nil {
			return fulfillmentReturnAddress{
				name:         address.Name,
				address:      address.MailingAddress(),
				country:      address.Country,
				approvalID:   address.AddressValidationApprovalID,
				validationID: address.AddressValidationID,
				fingerprint:  address.AddressValidationFingerprint,
			}, nil
		}
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return fulfillmentReturnAddress{}, err
		}
	}
	return s.returnAddress, nil
}

func (s *FulfillmentService) persistLetterRecipientAddressValidation(ctx context.Context, letter domain.Letter, view AddressValidationGateView) (domain.Letter, error) {
	if view.ValidationID == "" || letter.RecipientAddressValidationID == view.ValidationID {
		return letter, nil
	}
	letter.RecipientAddressValidationID = view.ValidationID
	return s.store.SaveLetter(ctx, letter)
}

func renderedArtifactMatchesLetter(letter domain.Letter, artifact domain.RenderedArtifact) bool {
	if artifact.ID == "" || artifact.LetterID != letter.ID || artifact.UserID != letter.UserID {
		return false
	}
	rendered := render.RenderPDFLetter(letter, render.PDFOptions{})
	return artifact.ContentHash == rendered.ContentHash &&
		artifact.PageCount == rendered.PageCount &&
		artifact.CustomerPageCount() == rendered.WrittenPageCount &&
		artifact.Format == rendered.Format
}

func (s *FulfillmentService) latestPaidPaymentIntent(ctx context.Context, letter domain.Letter) (domain.PaymentIntent, error) {
	intents, err := s.store.ListPaymentIntents(ctx, letter.UserID)
	if err != nil {
		return domain.PaymentIntent{}, err
	}
	var (
		found  bool
		latest domain.PaymentIntent
	)
	for _, intent := range intents {
		if intent.LetterID != letter.ID || !intent.Status.Paid() {
			continue
		}
		if !found || intent.CreatedAt.After(latest.CreatedAt) {
			latest = intent
			found = true
		}
	}
	if !found {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return latest, nil
}

func (s *FulfillmentService) paymentIntentForPaidAttempt(ctx context.Context, attempt domain.PaymentAttempt) (domain.PaymentIntent, error) {
	if s.store == nil || strings.TrimSpace(attempt.Provider) == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	refs := uniquePaymentAttemptProviderReferences(attempt)
	if len(refs) == 0 {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	var (
		found bool
		match domain.PaymentIntent
	)
	for _, ref := range refs {
		intent, err := s.store.GetPaymentIntentByProviderReference(ctx, attempt.Provider, ref)
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return domain.PaymentIntent{}, err
		}
		if found && intent.ID != match.ID {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		match = intent
		found = true
	}
	if !found {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return match, nil
}

func uniquePaymentAttemptProviderReferences(attempt domain.PaymentAttempt) []string {
	seen := make(map[string]struct{}, 3)
	var refs []string
	for _, ref := range []string{
		attempt.ProviderIntentID,
		attempt.ProviderCheckoutSessionID,
		attempt.ProviderPaymentIntentID,
	} {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	return refs
}

func fulfillmentInspectionTime(now func() time.Time) string {
	if now == nil {
		now = time.Now
	}
	return now().UTC().Format(time.RFC3339)
}

func (s *FulfillmentService) recordFulfillmentEvent(ctx context.Context, from domain.FulfillmentSubmission, to domain.FulfillmentSubmission, providerEventID, eventType, message, rawPayloadRedacted string) (domain.FulfillmentEvent, error) {
	event := domain.NewFulfillmentEvent(from, providerEventID, eventType, to.Status)
	event.ProviderSubmissionID = to.ProviderSubmissionID
	event.Message = message
	event.RawPayloadRedacted = rawPayloadRedacted
	return s.store.CreateFulfillmentEvent(ctx, event)
}

func (s *FulfillmentService) advanceLetter(ctx context.Context, letter domain.Letter, target domain.LetterState, message string) (domain.Letter, error) {
	if letter.State == target || letter.State.Terminal() {
		return letter, nil
	}
	if currentRank, ok := fulfillmentLetterRank(letter.State); ok {
		if targetRank, targetOK := fulfillmentLetterRank(target); targetOK && targetRank <= currentRank {
			return letter, nil
		}
	}
	path := fulfillmentTransitionPath(letter.State, target)
	if len(path) == 0 {
		return domain.Letter{}, storage.ErrInvalidArgument
	}
	for _, next := range path {
		from := letter.State
		if err := letter.TransitionTo(next); err != nil {
			return domain.Letter{}, err
		}
		updated, err := s.store.SaveLetter(ctx, letter)
		if err != nil {
			return domain.Letter{}, err
		}
		letter = updated
		if _, err := s.store.AppendMailEvent(ctx, domain.NewLetterStateEvent(letter, from, letter.State, message)); err != nil {
			return domain.Letter{}, err
		}
	}
	return letter, nil
}

func DefaultFulfillmentIdempotencyKey(userID domain.UserID, letterID domain.LetterID, artifactID domain.RenderedArtifactID, paymentIntentID domain.PaymentIntentID) string {
	return "fulfillment:" + string(userID) + ":" + string(letterID) + ":" + string(artifactID) + ":" + string(paymentIntentID)
}

func fulfillmentMessage(status domain.FulfillmentSubmissionStatus) string {
	switch status {
	case domain.FulfillmentStatusPending:
		return "fulfillment queued"
	case domain.FulfillmentStatusSubmissionUnknown:
		return "fulfillment submission outcome unknown"
	case domain.FulfillmentStatusRetryExhausted:
		return "fulfillment retry attempts exhausted"
	case domain.FulfillmentStatusSubmitted:
		return "submitted to fulfillment provider"
	case domain.FulfillmentStatusAccepted:
		return "accepted by fulfillment provider"
	case domain.FulfillmentStatusMailed:
		return "mailpiece mailed"
	case domain.FulfillmentStatusFailed:
		return "fulfillment failed"
	case domain.FulfillmentStatusCancelled:
		return "fulfillment cancelled"
	default:
		return "fulfillment updated"
	}
}

func fulfillmentPreflightError(err error) bool {
	return errors.Is(err, storage.ErrInvalidArgument) ||
		errors.Is(err, ErrLiveFulfillmentDisabled) ||
		errors.Is(err, ErrFulfillmentConfigurationInvalid)
}

func fulfillmentErrorStatus(err error) (domain.FulfillmentSubmissionStatus, string) {
	if fulfillmentAmbiguousError(err) {
		return domain.FulfillmentStatusSubmissionUnknown, "submission_unknown"
	}
	return domain.FulfillmentStatusFailed, "provider_error"
}

func fulfillmentAmbiguousError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) {
		return true
	}
	var netErr net.Error
	if errors.As(err, &netErr) {
		return true
	}
	var lobErr LobAPIError
	if errors.As(err, &lobErr) {
		return lobErr.StatusCode == httpStatusTooManyRequests || lobErr.StatusCode >= httpStatusInternalServerError
	}
	return true
}

const (
	httpStatusTooManyRequests     = 429
	httpStatusInternalServerError = 500
)

func fulfillmentLetterRank(state domain.LetterState) (int, bool) {
	switch state {
	case domain.StatePaymentAuthorized:
		return 0, true
	case domain.StateQueued:
		return 1, true
	case domain.StateSubmittedToProvider:
		return 2, true
	case domain.StateAcceptedByProvider:
		return 3, true
	case domain.StateMailed:
		return 4, true
	default:
		return 0, false
	}
}

func fulfillmentTransitionPath(from, target domain.LetterState) []domain.LetterState {
	switch target {
	case domain.StateQueued:
		if from == domain.StatePaymentAuthorized {
			return []domain.LetterState{domain.StateQueued}
		}
	case domain.StateSubmittedToProvider:
		switch from {
		case domain.StatePaymentAuthorized:
			return []domain.LetterState{domain.StateQueued, domain.StateSubmittedToProvider}
		case domain.StateQueued:
			return []domain.LetterState{domain.StateSubmittedToProvider}
		}
	case domain.StateAcceptedByProvider:
		switch from {
		case domain.StatePaymentAuthorized:
			return []domain.LetterState{domain.StateQueued, domain.StateSubmittedToProvider, domain.StateAcceptedByProvider}
		case domain.StateQueued:
			return []domain.LetterState{domain.StateSubmittedToProvider, domain.StateAcceptedByProvider}
		case domain.StateSubmittedToProvider:
			return []domain.LetterState{domain.StateAcceptedByProvider}
		}
	case domain.StateMailed:
		switch from {
		case domain.StatePaymentAuthorized:
			return []domain.LetterState{domain.StateQueued, domain.StateSubmittedToProvider, domain.StateAcceptedByProvider, domain.StateMailed}
		case domain.StateQueued:
			return []domain.LetterState{domain.StateSubmittedToProvider, domain.StateAcceptedByProvider, domain.StateMailed}
		case domain.StateSubmittedToProvider:
			return []domain.LetterState{domain.StateAcceptedByProvider, domain.StateMailed}
		case domain.StateAcceptedByProvider:
			return []domain.LetterState{domain.StateMailed}
		}
	case domain.StateFailed:
		switch from {
		case domain.StatePaymentAuthorized:
			return []domain.LetterState{domain.StateQueued, domain.StateFailed}
		case domain.StateQueued, domain.StateSubmittedToProvider, domain.StateAcceptedByProvider:
			return []domain.LetterState{domain.StateFailed}
		}
	case domain.StateCancelled:
		switch from {
		case domain.StatePaymentAuthorized:
			return []domain.LetterState{domain.StateQueued, domain.StateCancelled}
		case domain.StateQueued:
			return []domain.LetterState{domain.StateCancelled}
		}
	}
	return nil
}
