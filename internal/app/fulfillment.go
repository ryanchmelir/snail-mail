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
	FulfillmentFailureRetryExhausted = "retry_exhausted"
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
	validationID domain.AddressValidationID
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
	returnAddress, err := s.requireReturnAddressValidation(ctx, letter.UserID)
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

	intent, err := s.store.GetPaymentIntent(ctx, submission.PaymentIntentID)
	if err != nil {
		return domain.FulfillmentSubmission{}, err
	}
	if !intent.Status.Paid() || intent.UserID != submission.UserID || intent.LetterID != submission.LetterID || intent.ArtifactID != submission.ArtifactID {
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

func (s *FulfillmentService) returnAddressForUser(ctx context.Context, userID domain.UserID) (fulfillmentReturnAddress, error) {
	if s.store != nil && userID != "" {
		address, err := s.store.GetReturnAddress(ctx, userID)
		if err == nil {
			return fulfillmentReturnAddress{
				name:         address.Name,
				address:      address.Address,
				country:      address.Country,
				validationID: address.AddressValidationID,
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
