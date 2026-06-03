package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
)

type PaymentIntentStatus string

const (
	PaymentIntentRequiresPaymentMethod PaymentIntentStatus = "requires_payment_method"
	PaymentIntentRequiresConfirmation  PaymentIntentStatus = "requires_confirmation"
	PaymentIntentRequiresAction        PaymentIntentStatus = "requires_action"
	PaymentIntentAuthorized            PaymentIntentStatus = "authorized"
	PaymentIntentProcessing            PaymentIntentStatus = "processing"
	PaymentIntentSucceeded             PaymentIntentStatus = "succeeded"
	PaymentIntentFailed                PaymentIntentStatus = "failed"
	PaymentIntentCanceled              PaymentIntentStatus = "canceled"
)

type PaymentIntentRequest struct {
	Amount         Money
	CustomerEmail  string
	IdempotencyKey string
	ArtifactID     string
	ArtifactHash   string
	PageCount      int
	SuccessURL     string
	CancelURL      string
	PreviewURL     string
}

type PaymentIntent struct {
	ID                        string
	Provider                  string
	ProviderCheckoutSessionID string
	ProviderPaymentIntentID   string
	CheckoutURL               string
	ShortCheckoutURL          string
	CheckoutExpiresAt         time.Time
	Amount                    Money
	Status                    PaymentIntentStatus
	ArtifactHash              string
	PageCount                 int
}

type PaymentProvider interface {
	CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error)
}

type NamedPaymentProvider interface {
	PaymentProviderName() string
}

func PaymentProviderName(provider PaymentProvider) string {
	if named, ok := provider.(NamedPaymentProvider); ok {
		return named.PaymentProviderName()
	}
	return ""
}

func PaymentIntentFromDomain(intent domain.PaymentIntent) PaymentIntent {
	return PaymentIntent{
		ID:                        intent.ProviderIntentID,
		Provider:                  intent.Provider,
		ProviderCheckoutSessionID: intent.ProviderCheckoutSessionID,
		ProviderPaymentIntentID:   intent.ProviderPaymentIntentID,
		CheckoutURL:               intent.CheckoutURL,
		Amount:                    Money{Currency: intent.Currency, Cents: intent.AmountCents},
		Status:                    PaymentIntentStatus(intent.Status),
		ArtifactHash:              intent.ArtifactHash,
		PageCount:                 intent.PageCount,
	}
}

type FakePaymentProvider struct {
	mu       sync.Mutex
	next     int
	provider string
	idPrefix string
}

func NewFakePaymentProvider() *FakePaymentProvider {
	return NewFakePaymentProviderFor("fake", "pi_fake")
}

func NewFakePaymentProviderFor(provider, idPrefix string) *FakePaymentProvider {
	if provider == "" {
		provider = "fake"
	}
	if idPrefix == "" {
		idPrefix = "pi_fake"
	}
	return &FakePaymentProvider{
		provider: provider,
		idPrefix: idPrefix,
	}
}

func (p *FakePaymentProvider) CreatePaymentIntent(ctx context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	if err := ctx.Err(); err != nil {
		return PaymentIntent{}, err
	}

	p.mu.Lock()
	defer p.mu.Unlock()

	p.next++
	id := fmt.Sprintf("%s_%06d", p.idPrefix, p.next)
	return PaymentIntent{
		ID:                      id,
		Provider:                p.provider,
		ProviderPaymentIntentID: id,
		Amount:                  request.Amount,
		Status:                  PaymentIntentRequiresConfirmation,
		ArtifactHash:            request.ArtifactHash,
		PageCount:               request.PageCount,
	}, nil
}

func (p *FakePaymentProvider) PaymentProviderName() string {
	return p.provider
}
