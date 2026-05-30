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
	Duplicate     bool
}

type PaymentWebhookService struct {
	store storage.Store
}

func NewPaymentWebhookService(store storage.Store) *PaymentWebhookService {
	return &PaymentWebhookService{store: store}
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
		intent, getErr := s.store.GetPaymentIntent(ctx, existingEvent.PaymentIntentID)
		if getErr != nil {
			return PaymentWebhookResult{}, getErr
		}
		if _, _, syncErr := syncPaymentAttemptForIntent(ctx, s.store, intent, paymentAttemptSyncOptions{
			Status: paymentAttemptStatusFromWebhook(PaymentWebhookEvent{
				EventType: existingEvent.EventType,
				Status:    PaymentIntentStatus(existingEvent.Status),
			}),
		}); syncErr != nil {
			return PaymentWebhookResult{}, syncErr
		}
		letter, _ := s.store.GetLetter(ctx, intent.LetterID)
		return PaymentWebhookResult{
			Event:         existingEvent,
			PaymentIntent: intent,
			Letter:        letter,
			Duplicate:     true,
		}, nil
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
				intent, getIntentErr := s.store.GetPaymentIntent(ctx, existingEvent.PaymentIntentID)
				if getIntentErr != nil {
					return PaymentWebhookResult{}, getIntentErr
				}
				if _, _, syncErr := syncPaymentAttemptForIntent(ctx, s.store, intent, paymentAttemptSyncOptions{
					Status: paymentAttemptStatusFromWebhook(PaymentWebhookEvent{
						EventType: existingEvent.EventType,
						Status:    PaymentIntentStatus(existingEvent.Status),
					}),
				}); syncErr != nil {
					return PaymentWebhookResult{}, syncErr
				}
				letter, _ := s.store.GetLetter(ctx, intent.LetterID)
				return PaymentWebhookResult{Event: existingEvent, PaymentIntent: intent, Letter: letter, Duplicate: true}, nil
			}
		}
		return PaymentWebhookResult{}, err
	}

	intent, err = s.store.UpdatePaymentIntentStatus(ctx, intent.ID, status)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	if _, _, err := syncPaymentAttemptForIntent(ctx, s.store, intent, paymentAttemptSyncOptions{
		Status: paymentAttemptStatusFromWebhook(event),
	}); err != nil {
		return PaymentWebhookResult{}, err
	}

	letter, err := s.advanceLetterAfterPayment(ctx, intent)
	if err != nil {
		return PaymentWebhookResult{}, err
	}

	return PaymentWebhookResult{
		Event:         paymentEvent,
		PaymentIntent: intent,
		Letter:        letter,
	}, nil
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
