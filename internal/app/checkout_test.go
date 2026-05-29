package app

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestCheckoutServiceCreatesFakePaymentIntentFromRenderedArtifact(t *testing.T) {
	service := NewCheckoutService(DefaultPricingPolicy(), NewFakePaymentProvider())

	review, err := service.CreatePaymentIntent(context.Background(), DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     strings.Repeat("hello from the terminal ", 200),
	})
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}

	if review.PaymentIntent.ID != "pi_fake_000001" {
		t.Fatalf("payment intent id = %q", review.PaymentIntent.ID)
	}
	if review.PaymentIntent.Amount.Cents != review.Quote.Total.Cents {
		t.Fatalf("payment amount = %d, quote = %d", review.PaymentIntent.Amount.Cents, review.Quote.Total.Cents)
	}
	if review.PaymentIntent.ArtifactHash != review.Preview.Artifact.ContentHash {
		t.Fatalf("intent artifact hash = %q, preview hash = %q", review.PaymentIntent.ArtifactHash, review.Preview.Artifact.ContentHash)
	}
	if review.PaymentIntent.Status != PaymentIntentRequiresConfirmation {
		t.Fatalf("payment status = %q", review.PaymentIntent.Status)
	}
}

func TestCheckoutServiceRejectsIncompleteDraft(t *testing.T) {
	service := NewCheckoutService(DefaultPricingPolicy(), NewFakePaymentProvider())

	_, err := service.CreatePaymentIntent(context.Background(), DraftInput{})
	if !errors.Is(err, ErrIncompleteDraft) {
		t.Fatalf("error = %v, want ErrIncompleteDraft", err)
	}
}
