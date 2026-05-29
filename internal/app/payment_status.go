package app

import (
	"context"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type PaymentStatusState string

const (
	PaymentStatusWaiting    PaymentStatusState = "waiting_for_payment"
	PaymentStatusProcessing PaymentStatusState = "processing"
	PaymentStatusPaid       PaymentStatusState = "paid"
	PaymentStatusFailed     PaymentStatusState = "failed"
	PaymentStatusCanceled   PaymentStatusState = "canceled"
)

type PaymentStatusView struct {
	PaymentIntent domain.PaymentIntent
	Letter        domain.Letter
	State         PaymentStatusState
	CheckoutURL   string
	Paid          bool
	Retryable     bool
	Refreshable   bool
}

type PaymentStatusService struct {
	store storage.Store
}

func NewPaymentStatusService(store storage.Store) *PaymentStatusService {
	return &PaymentStatusService{store: store}
}

func (s *PaymentStatusService) GetPayment(ctx context.Context, id domain.PaymentIntentID) (PaymentStatusView, error) {
	if s.store == nil || id == "" {
		return PaymentStatusView{}, storage.ErrInvalidArgument
	}
	intent, err := s.store.GetPaymentIntent(ctx, id)
	if err != nil {
		return PaymentStatusView{}, err
	}
	letter, err := s.store.GetLetter(ctx, intent.LetterID)
	if err != nil {
		return PaymentStatusView{}, err
	}
	return BuildPaymentStatusView(intent, letter), nil
}

func (s *PaymentStatusService) ListPayments(ctx context.Context, userID domain.UserID) ([]PaymentStatusView, error) {
	if s.store == nil || userID == "" {
		return nil, storage.ErrInvalidArgument
	}
	intents, err := s.store.ListPaymentIntents(ctx, userID)
	if err != nil {
		return nil, err
	}

	views := make([]PaymentStatusView, 0, len(intents))
	for _, intent := range intents {
		letter, err := s.store.GetLetter(ctx, intent.LetterID)
		if err != nil {
			return nil, err
		}
		views = append(views, BuildPaymentStatusView(intent, letter))
	}
	return views, nil
}

func (s *PaymentStatusService) GetLatestOpenPayment(ctx context.Context, userID domain.UserID) (PaymentStatusView, error) {
	views, err := s.ListPayments(ctx, userID)
	if err != nil {
		return PaymentStatusView{}, err
	}
	for _, view := range views {
		if view.Refreshable && view.CheckoutURL != "" {
			return view, nil
		}
	}
	return PaymentStatusView{}, storage.ErrNotFound
}

func BuildPaymentStatusView(intent domain.PaymentIntent, letter domain.Letter) PaymentStatusView {
	state := paymentStatusState(intent.Status)
	return PaymentStatusView{
		PaymentIntent: intent,
		Letter:        letter,
		State:         state,
		CheckoutURL:   intent.CheckoutURL,
		Paid:          state == PaymentStatusPaid,
		Retryable:     state == PaymentStatusFailed || state == PaymentStatusCanceled,
		Refreshable:   state == PaymentStatusWaiting || state == PaymentStatusProcessing,
	}
}

func paymentStatusState(status domain.PaymentIntentStatus) PaymentStatusState {
	switch status {
	case domain.PaymentIntentAuthorized, domain.PaymentIntentSucceeded:
		return PaymentStatusPaid
	case domain.PaymentIntentProcessing:
		return PaymentStatusProcessing
	case domain.PaymentIntentFailed:
		return PaymentStatusFailed
	case domain.PaymentIntentCanceled:
		return PaymentStatusCanceled
	default:
		return PaymentStatusWaiting
	}
}
