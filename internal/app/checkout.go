package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

var ErrIncompleteDraft = errors.New("incomplete draft")
var ErrPaymentRetryUnavailable = errors.New("payment retry unavailable")

type SendReview struct {
	Preview      DraftPreview
	Quote        PriceQuote
	ContactEmail string
}

type CheckoutReview struct {
	SendReview
	Letter                     domain.Letter
	Artifact                   domain.RenderedArtifact
	PaymentIntent              PaymentIntent
	StoredPaymentIntent        domain.PaymentIntent
	Presentation               CheckoutPresentation
	RecipientAddressValidation AddressValidationGateView
	ReturnAddressValidation    AddressValidationGateView
}

type checkoutReturnAddressSnapshot struct {
	Name         string
	Address      domain.Address
	Country      string
	ValidationID domain.AddressValidationID
	Gate         AddressValidationGateView
}

func BuildSendReview(input DraftInput, pricing PricingPolicy) SendReview {
	preview := BuildDraftPreview(input)
	return SendReview{
		Preview:      preview,
		Quote:        pricing.QuoteArtifact(preview.Artifact),
		ContactEmail: strings.TrimSpace(input.ContactEmail),
	}
}

type CheckoutService struct {
	pricing           PricingPolicy
	payments          PaymentProvider
	store             storage.Store
	renderer          *RenderService
	links             *CheckoutLinkService
	coordinator       *CheckoutCoordinator
	addressValidation *AddressValidationService
}

func NewCheckoutService(pricing PricingPolicy, payments PaymentProvider) *CheckoutService {
	if pricing.Currency == "" {
		pricing = DefaultPricingPolicy()
	}
	if payments == nil {
		payments = NewFakePaymentProvider()
	}
	return &CheckoutService{
		pricing:  pricing,
		payments: payments,
	}
}

func NewPersistentCheckoutService(store storage.Store, pricing PricingPolicy, payments PaymentProvider) *CheckoutService {
	service := NewCheckoutService(pricing, payments)
	service.store = store
	if store != nil {
		service.renderer = NewRenderService(store)
	}
	return service
}

func (s *CheckoutService) WithCheckoutLinkService(links *CheckoutLinkService) *CheckoutService {
	s.links = links
	return s
}

func (s *CheckoutService) WithCheckoutCoordinator(coordinator *CheckoutCoordinator) *CheckoutService {
	s.coordinator = coordinator
	if s.coordinator != nil && s.addressValidation != nil {
		s.coordinator.WithAddressValidationService(s.addressValidation)
	}
	return s
}

func (s *CheckoutService) WithAddressValidationService(validation *AddressValidationService) *CheckoutService {
	s.addressValidation = validation
	if s.coordinator != nil {
		s.coordinator.WithAddressValidationService(validation)
	}
	return s
}

func (s *CheckoutService) BuildReview(input DraftInput) SendReview {
	return BuildSendReview(input, s.pricing)
}

func (s *CheckoutService) CreatePaymentIntent(ctx context.Context, input DraftInput) (CheckoutReview, error) {
	review := s.BuildReview(input)
	if !review.Preview.Complete() {
		return CheckoutReview{}, ErrIncompleteDraft
	}

	intent, err := s.payments.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:        review.Quote.Total,
		CustomerEmail: review.ContactEmail,
		ArtifactHash:  review.Preview.Artifact.ContentHash,
		PageCount:     review.Quote.PageCount,
	})
	if err != nil {
		return CheckoutReview{}, err
	}

	return CheckoutReview{
		SendReview:    review,
		PaymentIntent: intent,
	}, nil
}

func (s *CheckoutService) CreatePaymentIntentForUser(ctx context.Context, userID domain.UserID, idempotencyKey string, input DraftInput) (CheckoutReview, error) {
	if userID == "" || s.store == nil || s.renderer == nil {
		return s.CreatePaymentIntent(ctx, input)
	}
	if s.coordinator != nil {
		return s.coordinator.StartCheckout(ctx, userID, idempotencyKey, input)
	}

	review := s.BuildReview(input)
	if !review.Preview.Complete() {
		return CheckoutReview{}, ErrIncompleteDraft
	}
	recipientValidation, err := s.requireRecipientAddressValidation(ctx, userID, review.Preview.Letter)
	if err != nil {
		return CheckoutReview{}, err
	}
	returnValidation, err := requireCheckoutReturnAddressValidation(ctx, s.store, s.addressValidation, userID)
	if err != nil {
		return CheckoutReview{}, err
	}

	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = DefaultCheckoutIdempotencyKey(userID, review.Preview.Artifact.ContentHash)
	}

	existing, err := s.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
	if err == nil {
		matches, matchErr := checkoutDraftMatchesStoredPayment(ctx, s.store, review, existing)
		if matchErr != nil {
			return CheckoutReview{}, matchErr
		}
		if !matches || existing.AmountCents != review.Quote.Total.Cents {
			return CheckoutReview{}, storage.ErrConflict
		}
		review, err = sendReviewForStoredPayment(ctx, s.store, review, existing)
		if err != nil {
			return CheckoutReview{}, err
		}
		if _, _, err := syncPaymentAttemptForIntent(ctx, s.store, existing, paymentAttemptSyncOptions{}); err != nil {
			return CheckoutReview{}, err
		}
		checkoutReview := checkoutReviewFromStored(review, existing)
		checkoutReview.RecipientAddressValidation = recipientValidation
		checkoutReview.ReturnAddressValidation = returnValidation.Gate
		s.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
		return checkoutReview, nil
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return CheckoutReview{}, err
	}

	letter := review.Preview.Letter
	letter.UserID = userID
	letter.State = domain.StatePaymentRequired
	letter.RecipientAddressValidationID = recipientValidation.ValidationID
	letter, err = s.store.SaveLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}

	artifact, err := s.renderer.RenderLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}
	review = sendReviewWithRenderedArtifact(review, letter, artifact)

	providerIntent, err := s.payments.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:         review.Quote.Total,
		CustomerEmail:  review.ContactEmail,
		IdempotencyKey: idempotencyKey,
		ArtifactID:     string(artifact.ID),
		ArtifactHash:   artifact.ContentHash,
		PageCount:      review.Quote.PageCount,
	})
	if err != nil {
		return CheckoutReview{}, err
	}

	stored := domain.NewPaymentIntent(userID, letter.ID, artifact.ID, idempotencyKey)
	stored.Provider = providerIntent.Provider
	stored.ProviderIntentID = providerIntent.ID
	stored.ProviderCheckoutSessionID = providerIntent.ProviderCheckoutSessionID
	stored.ProviderPaymentIntentID = providerIntent.ProviderPaymentIntentID
	stored.CheckoutURL = providerIntent.CheckoutURL
	stored.Status = domain.PaymentIntentStatus(providerIntent.Status)
	stored.Currency = providerIntent.Amount.Currency
	stored.AmountCents = providerIntent.Amount.Cents
	stored.ArtifactHash = artifact.ContentHash
	stored.PageCount = review.Quote.PageCount

	stored, err = s.store.CreatePaymentIntent(ctx, stored)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existing, getErr := s.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
			if getErr == nil && existing.ArtifactHash == artifact.ContentHash && existing.AmountCents == review.Quote.Total.Cents {
				review, err = sendReviewForStoredPayment(ctx, s.store, review, existing)
				if err != nil {
					return CheckoutReview{}, err
				}
				if _, _, err := syncPaymentAttemptForIntent(ctx, s.store, existing, paymentAttemptSyncOptions{}); err != nil {
					return CheckoutReview{}, err
				}
				checkoutReview := checkoutReviewFromStored(review, existing)
				checkoutReview.RecipientAddressValidation = recipientValidation
				checkoutReview.ReturnAddressValidation = returnValidation.Gate
				s.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
				return checkoutReview, nil
			}
		}
		return CheckoutReview{}, err
	}
	if _, _, err := syncPaymentAttemptForIntent(ctx, s.store, stored, paymentAttemptSyncOptions{ExpiresAt: providerIntent.CheckoutExpiresAt, ContactEmail: review.ContactEmail, ReturnAddress: returnValidation}); err != nil {
		return CheckoutReview{}, err
	}

	checkoutReview := CheckoutReview{
		SendReview:                 review,
		Letter:                     letter,
		Artifact:                   artifact,
		PaymentIntent:              providerIntent,
		StoredPaymentIntent:        stored,
		RecipientAddressValidation: recipientValidation,
		ReturnAddressValidation:    returnValidation.Gate,
	}
	s.attachCheckoutPresentation(ctx, &checkoutReview, stored, providerIntent.CheckoutExpiresAt)
	return checkoutReview, nil
}

func (s *CheckoutService) RetryPaymentIntentForUser(ctx context.Context, userID domain.UserID, paymentIntentID domain.PaymentIntentID) (CheckoutReview, error) {
	if userID == "" || paymentIntentID == "" || s.store == nil {
		return CheckoutReview{}, storage.ErrInvalidArgument
	}
	if s.coordinator == nil {
		return CheckoutReview{}, ErrPaymentRetryUnavailable
	}
	return s.coordinator.RetryCheckout(ctx, userID, paymentIntentID)
}

func DefaultCheckoutIdempotencyKey(userID domain.UserID, artifactHash string) string {
	return "checkout:" + string(userID) + ":" + artifactHash
}

func DefaultPaymentRetryIdempotencyKey(userID domain.UserID, paymentIntentID domain.PaymentIntentID) string {
	return "checkout-retry:" + string(userID) + ":" + string(paymentIntentID)
}

func checkoutReviewFromStored(review SendReview, stored domain.PaymentIntent) CheckoutReview {
	return CheckoutReview{
		SendReview:          review,
		PaymentIntent:       PaymentIntentFromDomain(stored),
		StoredPaymentIntent: stored,
		Presentation:        checkoutPresentationFromIntent(stored),
	}
}

func (s *CheckoutService) attachCheckoutPresentation(ctx context.Context, review *CheckoutReview, stored domain.PaymentIntent, expiresAt time.Time) {
	if review == nil || stored.ID == "" {
		return
	}
	presentation := checkoutPresentationFromIntent(stored)
	if s.links != nil {
		if linked, err := s.links.PresentationForPaymentIntent(ctx, stored, expiresAt); err == nil {
			presentation = linked
			review.PaymentIntent.ShortCheckoutURL = linked.ShortCheckoutURL
		}
	}
	review.Presentation = presentation
}

func (s *CheckoutService) requireRecipientAddressValidation(ctx context.Context, userID domain.UserID, letter domain.Letter) (AddressValidationGateView, error) {
	if s.addressValidation == nil {
		return AddressValidationGateView{}, nil
	}
	input := AddressValidationInput{
		UserID:  userID,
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

func requireCheckoutReturnAddressValidation(ctx context.Context, store storage.Store, validation *AddressValidationService, userID domain.UserID) (checkoutReturnAddressSnapshot, error) {
	if validation == nil {
		return checkoutReturnAddressSnapshot{}, nil
	}
	if store == nil || userID == "" {
		return checkoutReturnAddressSnapshot{}, storage.ErrInvalidArgument
	}
	returnAddress, err := store.GetReturnAddress(ctx, userID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return checkoutReturnAddressSnapshot{}, AddressValidationGateError{
				Purpose: domain.AddressValidationPurposeReturn,
				Reason:  AddressValidationGateMissing,
			}
		}
		return checkoutReturnAddressSnapshot{}, err
	}
	name := strings.TrimSpace(returnAddress.Name)
	address := returnAddress.MailingAddress()
	country := returnAddress.Country
	input := AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    name,
		Address: address,
		Country: country,
	}
	var gate AddressValidationGateView
	if returnAddress.AddressValidationID != "" {
		gate, err = validation.CheckAndRequireApprovedAddressValidation(ctx, input, returnAddress.AddressValidationID)
	} else {
		gate, err = validation.CheckAndRequireApprovedAddress(ctx, input)
	}
	if err != nil {
		return checkoutReturnAddressSnapshot{}, err
	}
	if gate.ValidationID == "" {
		return checkoutReturnAddressSnapshot{}, AddressValidationGateError{
			Purpose: domain.AddressValidationPurposeReturn,
			Reason:  AddressValidationGateMissing,
		}
	}
	return checkoutReturnAddressSnapshot{
		Name:         name,
		Address:      address,
		Country:      normalizeValidationCountry(country),
		ValidationID: gate.ValidationID,
		Gate:         gate,
	}, nil
}
