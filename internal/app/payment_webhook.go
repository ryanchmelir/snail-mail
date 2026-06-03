package app

import (
	"context"
	"errors"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type PaymentWebhookEvent struct {
	Provider                  string
	ProviderEventID           string
	ProviderIntentID          string
	ProviderCheckoutSessionID string
	ProviderPaymentIntentID   string
	EventType                 string
	Status                    PaymentIntentStatus
}

type PaymentWebhookResult struct {
	Event         domain.PaymentEvent
	PaymentIntent domain.PaymentIntent
	Letter        domain.Letter
	Fulfillment   FulfillmentQueuePaidOrderResult
	Duplicate     bool
}

type PaymentWebhookService struct {
	store       storage.Store
	fulfillment *FulfillmentService
}

func NewPaymentWebhookService(store storage.Store) *PaymentWebhookService {
	return &PaymentWebhookService{store: store}
}

func (s *PaymentWebhookService) WithFulfillmentService(fulfillment *FulfillmentService) *PaymentWebhookService {
	if s == nil {
		return s
	}
	s.fulfillment = fulfillment
	return s
}

type PaymentWebhookDecoder interface {
	Decode(payload []byte, signatureHeader string) (PaymentWebhookEvent, error)
}

func (s *PaymentWebhookService) IngestPayload(ctx context.Context, payload []byte, signatureHeader string, decoder PaymentWebhookDecoder) (PaymentWebhookResult, error) {
	if decoder == nil {
		return PaymentWebhookResult{}, storage.ErrInvalidArgument
	}
	event, err := decoder.Decode(payload, signatureHeader)
	if err != nil {
		return PaymentWebhookResult{}, err
	}
	return s.Ingest(ctx, event)
}

func (s *PaymentWebhookService) Ingest(ctx context.Context, event PaymentWebhookEvent) (PaymentWebhookResult, error) {
	event.Provider = strings.TrimSpace(event.Provider)
	event.ProviderEventID = strings.TrimSpace(event.ProviderEventID)
	event.ProviderIntentID = strings.TrimSpace(event.ProviderIntentID)
	event.ProviderCheckoutSessionID = strings.TrimSpace(event.ProviderCheckoutSessionID)
	event.ProviderPaymentIntentID = strings.TrimSpace(event.ProviderPaymentIntentID)
	event.EventType = strings.TrimSpace(event.EventType)
	status := domain.PaymentIntentStatus(event.Status)
	if event.Provider == "" || event.ProviderEventID == "" || event.ProviderIntentID == "" || event.EventType == "" || !status.Valid() {
		return PaymentWebhookResult{}, storage.ErrInvalidArgument
	}

	existingEvent, err := s.store.GetPaymentEventByProviderEventID(ctx, event.Provider, event.ProviderEventID)
	if err == nil {
		return s.replayPaymentEvent(ctx, existingEvent, event)
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return PaymentWebhookResult{}, err
	}

	intent, err := s.store.GetPaymentIntentByProviderReference(ctx, event.Provider, event.ProviderIntentID)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	intent, err = s.store.UpdatePaymentIntentProviderReferences(ctx, intent.ID, event.ProviderCheckoutSessionID, event.ProviderPaymentIntentID)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	paymentEvent := domain.NewPaymentEvent(intent, event.ProviderEventID, event.EventType, status)
	paymentEvent.ProviderIntentID = event.ProviderIntentID
	paymentEvent, err = s.store.CreatePaymentEvent(ctx, paymentEvent)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existingEvent, getErr := s.store.GetPaymentEventByProviderEventID(ctx, event.Provider, event.ProviderEventID)
			if getErr == nil {
				return s.replayPaymentEvent(ctx, existingEvent, event)
			}
		}
		return PaymentWebhookResult{}, err
	}

	intent, err = s.updatePaymentIntentStatus(ctx, intent, status)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	order, _, err := syncPaymentAttemptForIntent(ctx, s.store, intent, paymentAttemptSyncOptions{
		Status: paymentAttemptStatusFromWebhook(event),
	})
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	letter, err := s.advanceLetterAfterPayment(ctx, intent)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	return s.queueFulfillmentAfterPaid(ctx, PaymentWebhookResult{
		Event:         paymentEvent,
		PaymentIntent: intent,
		Letter:        letter,
	}, order)
}

func (s *PaymentWebhookService) replayPaymentEvent(ctx context.Context, existingEvent domain.PaymentEvent, incoming PaymentWebhookEvent) (PaymentWebhookResult, error) {
	intent, err := s.store.GetPaymentIntent(ctx, existingEvent.PaymentIntentID)
	if err != nil {
		return PaymentWebhookResult{}, err
	}
	if incoming.ProviderCheckoutSessionID != "" || incoming.ProviderPaymentIntentID != "" {
		intent, err = s.store.UpdatePaymentIntentProviderReferences(ctx, intent.ID, incoming.ProviderCheckoutSessionID, incoming.ProviderPaymentIntentID)
		if err != nil {
			return PaymentWebhookResult{}, err
		}
	}
	intent, err = s.updatePaymentIntentStatus(ctx, intent, existingEvent.Status)
	if err != nil {
		return PaymentWebhookResult{}, err
	}
	order, _, err := syncPaymentAttemptForIntent(ctx, s.store, intent, paymentAttemptSyncOptions{
		Status: paymentAttemptStatusFromWebhook(PaymentWebhookEvent{
			EventType: existingEvent.EventType,
			Status:    PaymentIntentStatus(existingEvent.Status),
		}),
	})
	if err != nil {
		return PaymentWebhookResult{}, err
	}
	letter, err := s.advanceLetterAfterPayment(ctx, intent)
	if err != nil {
		return PaymentWebhookResult{}, err
	}
	return s.queueFulfillmentAfterPaid(ctx, PaymentWebhookResult{
		Event:         existingEvent,
		PaymentIntent: intent,
		Letter:        letter,
		Duplicate:     true,
	}, order)
}

func (s *PaymentWebhookService) queueFulfillmentAfterPaid(ctx context.Context, result PaymentWebhookResult, order domain.MailOrder) (PaymentWebhookResult, error) {
	if s.fulfillment == nil || !result.PaymentIntent.Status.Paid() || order.ID == "" {
		return result, nil
	}
	queued, err := s.fulfillment.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: order.ID})
	result.Fulfillment = queued
	if err != nil {
		return result, err
	}
	if queued.Letter.ID != "" {
		if letter, getErr := s.store.GetLetter(ctx, queued.Letter.ID); getErr == nil {
			queued.Letter = letter
		}
		result.Letter = queued.Letter
		result.Fulfillment = queued
	}
	return result, nil
}

func (s *PaymentWebhookService) updatePaymentIntentStatus(ctx context.Context, intent domain.PaymentIntent, status domain.PaymentIntentStatus) (domain.PaymentIntent, error) {
	if intent.Status == status {
		return intent, nil
	}
	if intent.Status.Paid() && !status.Paid() {
		return intent, nil
	}
	return s.store.UpdatePaymentIntentStatus(ctx, intent.ID, status)
}

func (s *PaymentWebhookService) advanceLetterAfterPayment(ctx context.Context, intent domain.PaymentIntent) (domain.Letter, error) {
	letter, err := s.store.GetLetter(ctx, intent.LetterID)
	if err != nil {
		return domain.Letter{}, err
	}
	if !intent.Status.Paid() || letter.State == domain.StatePaymentAuthorized {
		return letter, nil
	}
	from := letter.State
	if !letter.CanTransitionTo(domain.StatePaymentAuthorized) {
		return letter, nil
	}
	if err := letter.TransitionTo(domain.StatePaymentAuthorized); err != nil {
		return domain.Letter{}, err
	}
	letter, err = s.store.SaveLetter(ctx, letter)
	if err != nil {
		return domain.Letter{}, err
	}
	_, err = s.store.AppendMailEvent(ctx, domain.NewLetterStateEvent(letter, from, letter.State, "payment authorized"))
	if err != nil {
		return domain.Letter{}, err
	}
	return letter, nil
}
