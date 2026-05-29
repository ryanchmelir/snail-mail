package app

import (
	"context"
	"errors"
)

var ErrIncompleteDraft = errors.New("incomplete draft")

type SendReview struct {
	Preview DraftPreview
	Quote   PriceQuote
}

type CheckoutReview struct {
	SendReview
	PaymentIntent PaymentIntent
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
