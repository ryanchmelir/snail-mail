package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

var ErrIncompleteDraft = errors.New("incomplete draft")

type SendReview struct {
	Preview DraftPreview
	Quote   PriceQuote
}

type CheckoutReview struct {
	SendReview
	Letter              domain.Letter
	Artifact            domain.RenderedArtifact
	PaymentIntent       PaymentIntent
	StoredPaymentIntent domain.PaymentIntent
}

func BuildSendReview(input DraftInput, pricing PricingPolicy) SendReview {
	preview := BuildDraftPreview(input)
	return SendReview{
		Preview: preview,
		Quote:   pricing.QuoteArtifact(preview.Artifact),
	}
}

type CheckoutService struct {
	pricing  PricingPolicy
	payments PaymentProvider
	store    storage.Store
	renderer *RenderService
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

func (s *CheckoutService) BuildReview(input DraftInput) SendReview {
	return BuildSendReview(input, s.pricing)
}

func (s *CheckoutService) CreatePaymentIntent(ctx context.Context, input DraftInput) (CheckoutReview, error) {
	review := s.BuildReview(input)
	if !review.Preview.Complete() {
		return CheckoutReview{}, ErrIncompleteDraft
	}

	intent, err := s.payments.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:       review.Quote.Total,
		ArtifactHash: review.Preview.Artifact.ContentHash,
		PageCount:    review.Quote.PageCount,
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

	review := s.BuildReview(input)
	if !review.Preview.Complete() {
		return CheckoutReview{}, ErrIncompleteDraft
	}

	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = DefaultCheckoutIdempotencyKey(userID, review.Preview.Artifact.ContentHash)
	}

	existing, err := s.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
	if err == nil {
		if existing.ArtifactHash != review.Preview.Artifact.ContentHash || existing.AmountCents != review.Quote.Total.Cents {
			return CheckoutReview{}, storage.ErrConflict
		}
		return checkoutReviewFromStored(review, existing), nil
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return CheckoutReview{}, err
	}

	letter := review.Preview.Letter
	letter.UserID = userID
	letter.State = domain.StatePaymentRequired
	letter, err = s.store.SaveLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}

	artifact, err := s.renderer.RenderLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}

	providerIntent, err := s.payments.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:         review.Quote.Total,
		IdempotencyKey: idempotencyKey,
		ArtifactID:     string(artifact.ID),
		ArtifactHash:   artifact.ContentHash,
		PageCount:      artifact.PageCount,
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
	stored.PageCount = artifact.PageCount

	stored, err = s.store.CreatePaymentIntent(ctx, stored)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existing, getErr := s.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
			if getErr == nil && existing.ArtifactHash == artifact.ContentHash && existing.AmountCents == review.Quote.Total.Cents {
				return checkoutReviewFromStored(review, existing), nil
			}
		}
		return CheckoutReview{}, err
	}

	return CheckoutReview{
		SendReview:          review,
		Letter:              letter,
		Artifact:            artifact,
		PaymentIntent:       providerIntent,
		StoredPaymentIntent: stored,
	}, nil
}

func DefaultCheckoutIdempotencyKey(userID domain.UserID, artifactHash string) string {
	return "checkout:" + string(userID) + ":" + artifactHash
}

func checkoutReviewFromStored(review SendReview, stored domain.PaymentIntent) CheckoutReview {
	return CheckoutReview{
		SendReview: review,
		PaymentIntent: PaymentIntent{
			ID:                        stored.ProviderIntentID,
			Provider:                  stored.Provider,
			ProviderCheckoutSessionID: stored.ProviderCheckoutSessionID,
			ProviderPaymentIntentID:   stored.ProviderPaymentIntentID,
			CheckoutURL:               stored.CheckoutURL,
			Amount:                    Money{Currency: stored.Currency, Cents: stored.AmountCents},
			Status:                    PaymentIntentStatus(stored.Status),
			ArtifactHash:              stored.ArtifactHash,
			PageCount:                 stored.PageCount,
		},
		StoredPaymentIntent: stored,
	}
}
