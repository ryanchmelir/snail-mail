package app

import (
	"context"
	"errors"
	"sort"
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
	PaymentStatusSuperseded PaymentStatusState = "superseded"
)

type CheckoutAttemptState string

const (
	CheckoutAttemptOpen       CheckoutAttemptState = "open"
	CheckoutAttemptProcessing CheckoutAttemptState = "processing"
	CheckoutAttemptPaid       CheckoutAttemptState = "paid"
	CheckoutAttemptFailed     CheckoutAttemptState = "failed"
	CheckoutAttemptCanceled   CheckoutAttemptState = "canceled"
	CheckoutAttemptExpired    CheckoutAttemptState = "expired"
	CheckoutAttemptSuperseded CheckoutAttemptState = "superseded"
)

type PaymentStatusView struct {
	PaymentIntent    domain.PaymentIntent
	Letter           domain.Letter
	Attempt          CheckoutAttemptView
	AttemptHistory   CheckoutAttemptHistory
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

type CheckoutAttemptView struct {
	PaymentIntentID    domain.PaymentIntentID
	LetterID           domain.LetterID
	ArtifactID         domain.RenderedArtifactID
	AttemptNumber      int
	AttemptCount       int
	State              CheckoutAttemptState
	PaymentStatus      PaymentStatusState
	ProviderStatus     domain.PaymentIntentStatus
	Amount             Money
	ShortCheckoutURL   string
	RawProviderURL     string
	ExpiresAt          time.Time
	CreatedAt          time.Time
	UpdatedAt          time.Time
	CheckoutLinkID     domain.CheckoutLinkID
	CheckoutLinkStatus domain.CheckoutLinkStatus
	IsCurrent          bool
	IsLatest           bool
	SupersededBy       domain.PaymentIntentID
	CanRefresh         bool
	CanRetry           bool
	Paid               bool
}

type CheckoutAttemptHistory struct {
	LetterID           domain.LetterID
	ArtifactID         domain.RenderedArtifactID
	Current            CheckoutAttemptView
	Latest             CheckoutAttemptView
	Attempts           []CheckoutAttemptView
	AttemptCount       int
	Paid               bool
	PaidAttemptID      domain.PaymentIntentID
	ActiveAttemptID    domain.PaymentIntentID
	RetryableAttemptID domain.PaymentIntentID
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
	s.attachCheckoutAttemptReadModel(ctx, &view)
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
		s.attachCheckoutAttemptReadModel(ctx, &view)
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

func (s *PaymentStatusService) GetCheckoutAttemptHistory(ctx context.Context, paymentIntentID domain.PaymentIntentID) (CheckoutAttemptHistory, error) {
	if s == nil || s.store == nil || paymentIntentID == "" {
		return CheckoutAttemptHistory{}, storage.ErrInvalidArgument
	}
	current, err := s.store.GetPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	intents, err := s.store.ListPaymentIntents(ctx, current.UserID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}

	attemptIntents := make([]domain.PaymentIntent, 0, len(intents))
	for _, intent := range intents {
		if intent.LetterID == current.LetterID && intent.ArtifactID == current.ArtifactID {
			attemptIntents = append(attemptIntents, intent)
		}
	}
	sort.Slice(attemptIntents, func(i, j int) bool {
		if attemptIntents[i].CreatedAt.Equal(attemptIntents[j].CreatedAt) {
			return attemptIntents[i].ID < attemptIntents[j].ID
		}
		return attemptIntents[i].CreatedAt.Before(attemptIntents[j].CreatedAt)
	})

	history := CheckoutAttemptHistory{
		LetterID:        current.LetterID,
		ArtifactID:      current.ArtifactID,
		AttemptCount:    len(attemptIntents),
		Attempts:        make([]CheckoutAttemptView, 0, len(attemptIntents)),
		ActiveAttemptID: "",
	}
	for i, intent := range attemptIntents {
		attempt := s.checkoutAttemptView(ctx, intent, i+1, len(attemptIntents))
		attempt.IsCurrent = intent.ID == current.ID
		history.Attempts = append(history.Attempts, attempt)
	}
	if len(history.Attempts) == 0 {
		return CheckoutAttemptHistory{}, storage.ErrNotFound
	}

	latestIndex := len(history.Attempts) - 1
	latestID := history.Attempts[latestIndex].PaymentIntentID
	paidAttemptID := domain.PaymentIntentID("")
	for _, attempt := range history.Attempts {
		if attempt.State == CheckoutAttemptPaid {
			paidAttemptID = attempt.PaymentIntentID
		}
	}
	for i := range history.Attempts {
		history.Attempts[i].AttemptCount = len(history.Attempts)
		history.Attempts[i].IsLatest = i == latestIndex
		supersededBy := domain.PaymentIntentID("")
		if paidAttemptID != "" && history.Attempts[i].State != CheckoutAttemptPaid {
			supersededBy = paidAttemptID
		} else if i < latestIndex && history.Attempts[i].State != CheckoutAttemptPaid {
			supersededBy = latestID
		}
		if supersededBy != "" {
			history.Attempts[i].SupersededBy = supersededBy
			history.Attempts[i].State = CheckoutAttemptSuperseded
			history.Attempts[i].PaymentStatus = PaymentStatusSuperseded
			history.Attempts[i].CanRefresh = false
			history.Attempts[i].CanRetry = false
			history.Attempts[i].ShortCheckoutURL = ""
			history.Attempts[i].RawProviderURL = ""
		}
		switch history.Attempts[i].State {
		case CheckoutAttemptPaid:
			history.Paid = true
			history.PaidAttemptID = history.Attempts[i].PaymentIntentID
		case CheckoutAttemptOpen, CheckoutAttemptProcessing:
			if paidAttemptID == "" {
				history.ActiveAttemptID = history.Attempts[i].PaymentIntentID
			}
		case CheckoutAttemptFailed, CheckoutAttemptCanceled, CheckoutAttemptExpired:
			if history.Attempts[i].IsLatest && paidAttemptID == "" {
				history.RetryableAttemptID = history.Attempts[i].PaymentIntentID
			}
		}
		if history.Attempts[i].IsCurrent {
			history.Current = history.Attempts[i]
		}
		if history.Attempts[i].IsLatest {
			history.Latest = history.Attempts[i]
		}
	}
	return history, nil
}

func (s *PaymentStatusService) attachCheckoutAttemptReadModel(ctx context.Context, view *PaymentStatusView) {
	if view == nil || view.PaymentIntent.ID == "" {
		return
	}
	history, err := s.GetCheckoutAttemptHistory(ctx, view.PaymentIntent.ID)
	if err != nil {
		s.attachCheckoutPresentation(ctx, view)
		return
	}
	view.AttemptHistory = history
	view.Attempt = history.Current
	applyAttemptToPaymentStatus(view, history.Current)
}

func (s *PaymentStatusService) checkoutAttemptView(ctx context.Context, intent domain.PaymentIntent, attemptNumber int, attemptCount int) CheckoutAttemptView {
	state := paymentStatusState(intent.Status)
	attempt := CheckoutAttemptView{
		PaymentIntentID: intent.ID,
		LetterID:        intent.LetterID,
		ArtifactID:      intent.ArtifactID,
		AttemptNumber:   attemptNumber,
		AttemptCount:    attemptCount,
		State:           checkoutAttemptState(state),
		PaymentStatus:   state,
		ProviderStatus:  intent.Status,
		Amount:          Money{Currency: intent.Currency, Cents: intent.AmountCents},
		RawProviderURL:  intent.CheckoutURL,
		CreatedAt:       intent.CreatedAt,
		UpdatedAt:       intent.UpdatedAt,
		CanRefresh:      state == PaymentStatusWaiting || state == PaymentStatusProcessing,
		CanRetry:        state == PaymentStatusFailed || state == PaymentStatusCanceled,
		Paid:            state == PaymentStatusPaid,
	}

	link, linkFound := s.checkoutLinkForAttempt(ctx, intent.ID)
	if linkFound {
		attempt.CheckoutLinkID = link.ID
		attempt.CheckoutLinkStatus = link.Status
		attempt.ExpiresAt = link.ExpiresAt
	}
	if linkFound && link.Status == domain.CheckoutLinkRevoked && attempt.CanRefresh {
		attempt.State = CheckoutAttemptExpired
		attempt.PaymentStatus = PaymentStatusExpired
		attempt.CanRefresh = false
		attempt.CanRetry = true
		attempt.RawProviderURL = ""
		return attempt
	}
	if linkFound && (link.Status == domain.CheckoutLinkExpired || !time.Now().UTC().Before(link.ExpiresAt)) && attempt.CanRefresh {
		if link.Status != domain.CheckoutLinkExpired {
			if updated, updateErr := s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired); updateErr == nil {
				link = updated
				attempt.CheckoutLinkStatus = updated.Status
			}
		}
		attempt.State = CheckoutAttemptExpired
		attempt.PaymentStatus = PaymentStatusExpired
		attempt.CanRefresh = false
		attempt.CanRetry = true
		attempt.RawProviderURL = ""
		return attempt
	}

	if s != nil && s.links != nil && attempt.CanRefresh && intent.CheckoutURL != "" {
		if linked, err := s.links.PresentationForPaymentIntent(ctx, intent, time.Time{}); err == nil {
			attempt.ShortCheckoutURL = linked.ShortCheckoutURL
			attempt.RawProviderURL = linked.RawProviderURL
			attempt.ExpiresAt = linked.ExpiresAt
			if !linked.ExpiresAt.IsZero() && !time.Now().UTC().Before(linked.ExpiresAt) {
				attempt.State = CheckoutAttemptExpired
				attempt.PaymentStatus = PaymentStatusExpired
				attempt.CanRefresh = false
				attempt.CanRetry = true
				attempt.ShortCheckoutURL = ""
				attempt.RawProviderURL = ""
			}
		}
	}
	if attempt.State != CheckoutAttemptOpen && attempt.State != CheckoutAttemptProcessing {
		attempt.ShortCheckoutURL = ""
		attempt.RawProviderURL = ""
	}
	attempt.Paid = attempt.State == CheckoutAttemptPaid
	return attempt
}

func (s *PaymentStatusService) checkoutLinkForAttempt(ctx context.Context, paymentIntentID domain.PaymentIntentID) (domain.CheckoutLink, bool) {
	if s == nil || s.store == nil || paymentIntentID == "" {
		return domain.CheckoutLink{}, false
	}
	link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return domain.CheckoutLink{}, false
		}
		return domain.CheckoutLink{}, false
	}
	return link, true
}

func applyAttemptToPaymentStatus(view *PaymentStatusView, attempt CheckoutAttemptView) {
	view.State = attempt.PaymentStatus
	view.CheckoutURL = attempt.RawProviderURL
	view.ShortCheckoutURL = attempt.ShortCheckoutURL
	view.RawProviderURL = attempt.RawProviderURL
	view.ExpiresAt = attempt.ExpiresAt
	view.Paid = attempt.Paid
	view.Retryable = attempt.CanRetry
	view.Refreshable = attempt.CanRefresh
	view.Presentation.PaymentIntentID = attempt.PaymentIntentID
	view.Presentation.Status = attempt.PaymentStatus
	view.Presentation.Amount = attempt.Amount
	view.Presentation.ShortCheckoutURL = attempt.ShortCheckoutURL
	view.Presentation.RawProviderURL = attempt.RawProviderURL
	view.Presentation.ExpiresAt = attempt.ExpiresAt
	view.Presentation.CanRefresh = attempt.CanRefresh
	view.Presentation.CanRetry = attempt.CanRetry
}

func checkoutAttemptState(state PaymentStatusState) CheckoutAttemptState {
	switch state {
	case PaymentStatusPaid:
		return CheckoutAttemptPaid
	case PaymentStatusProcessing:
		return CheckoutAttemptProcessing
	case PaymentStatusFailed:
		return CheckoutAttemptFailed
	case PaymentStatusCanceled:
		return CheckoutAttemptCanceled
	case PaymentStatusExpired:
		return CheckoutAttemptExpired
	case PaymentStatusSuperseded:
		return CheckoutAttemptSuperseded
	default:
		return CheckoutAttemptOpen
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
