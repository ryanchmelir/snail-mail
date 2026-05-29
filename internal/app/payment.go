package app

import (
	"context"
	"fmt"
	"sync"
)

type PaymentIntentStatus string

const (
	PaymentIntentRequiresConfirmation PaymentIntentStatus = "requires_confirmation"
	PaymentIntentRequiresAction       PaymentIntentStatus = "requires_action"
	PaymentIntentAuthorized           PaymentIntentStatus = "authorized"
	PaymentIntentSucceeded            PaymentIntentStatus = "succeeded"
	PaymentIntentFailed               PaymentIntentStatus = "failed"
	PaymentIntentCanceled             PaymentIntentStatus = "canceled"
)

type PaymentIntentRequest struct {
	Amount         Money
	IdempotencyKey string
	ArtifactID     string
	ArtifactHash   string
	PageCount      int
}

type PaymentIntent struct {
	ID           string
	Provider     string
	Amount       Money
	Status       PaymentIntentStatus
	ArtifactHash string
	PageCount    int
}

type PaymentProvider interface {
	CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error)
}

type FakePaymentProvider struct {
	mu   sync.Mutex
	next int
}

func NewFakePaymentProvider() *FakePaymentProvider {
	return &FakePaymentProvider{}
}

func (p *FakePaymentProvider) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return PaymentIntent{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.next++
	return PaymentIntent{
		ID:           fmt.Sprintf("pi_fake_%06d", p.next),
		Provider:     "fake",
		Amount:       request.Amount,
		Status:       PaymentIntentRequiresConfirmation,
		ArtifactHash: request.ArtifactHash,
		PageCount:    request.PageCount,
	}, nil
}
