package app

import (
	"context"
	"time"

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
	PaymentStatusExpired    PaymentStatusState = "expired"
)

type PaymentStatusView struct {
	PaymentIntent    domain.PaymentIntent
	Letter           domain.Letter
	State            PaymentStatusState
	CheckoutURL      string
	ShortCheckoutURL string
	RawProviderURL   string
	ExpiresAt        time.Time
	Presentation     CheckoutPresentation
	Paid             bool
	Retryable        bool
	Refreshable      bool
}

type PaymentStatusService struct {
	store storage.Store
	links *CheckoutLinkService
}

func NewPaymentStatusService(store storage.Store) *PaymentStatusService {
	return &PaymentStatusService{store: store}
}

func NewPaymentStatusServiceWithCheckoutLinks(store storage.Store, links *CheckoutLinkService) *PaymentStatusService {
	return &PaymentStatusService{store: store, links: links}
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
	view := BuildPaymentStatusView(intent, letter)
	s.attachCheckoutPresentation(ctx, &view)
	return view, nil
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
		view := BuildPaymentStatusView(intent, letter)
		s.attachCheckoutPresentation(ctx, &view)
		views = append(views, view)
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
		PaymentIntent:  intent,
		Letter:         letter,
		State:          state,
		CheckoutURL:    intent.CheckoutURL,
		RawProviderURL: intent.CheckoutURL,
		Presentation:   checkoutPresentationFromIntent(intent),
		Paid:           state == PaymentStatusPaid,
		Retryable:      state == PaymentStatusFailed || state == PaymentStatusCanceled,
		Refreshable:    state == PaymentStatusWaiting || state == PaymentStatusProcessing,
	}
}

func (s *PaymentStatusService) attachCheckoutPresentation(ctx context.Context, view *PaymentStatusView) {
	if s == nil || s.links == nil || view == nil {
		return
	}
	if view.Refreshable {
		if link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, view.PaymentIntent.ID); err == nil {
			if link.Status == domain.CheckoutLinkExpired || !time.Now().UTC().Before(link.ExpiresAt) {
				if link.Status != domain.CheckoutLinkExpired {
					if updated, updateErr := s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired); updateErr == nil {
						link = updated
					}
				}
				view.State = PaymentStatusExpired
				view.Retryable = true
				view.Refreshable = false
				view.CheckoutURL = ""
				view.ShortCheckoutURL = ""
				view.RawProviderURL = ""
				view.ExpiresAt = link.ExpiresAt
				view.Presentation.CanRefresh = false
				view.Presentation.CanRetry = true
				view.Presentation.ShortCheckoutURL = ""
				view.Presentation.RawProviderURL = ""
				view.Presentation.ExpiresAt = link.ExpiresAt
				return
			}
		}
	}
	if !view.Refreshable || view.PaymentIntent.CheckoutURL == "" {
		return
	}
	presentation, err := s.links.PresentationForPaymentIntent(ctx, view.PaymentIntent, time.Time{})
	if err != nil {
		return
	}
	view.Presentation = presentation
	view.ShortCheckoutURL = presentation.ShortCheckoutURL
	view.RawProviderURL = presentation.RawProviderURL
	view.ExpiresAt = presentation.ExpiresAt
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
