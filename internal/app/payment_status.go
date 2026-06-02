package app

import (
	"context"
	"errors"
	"sort"
	"strings"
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

type PaymentReadModel string

const (
	PaymentReadModelLegacy       PaymentReadModel = "legacy"
	PaymentReadModelOrderAttempt PaymentReadModel = "order_attempt"
)

type PaymentStatusView struct {
	PaymentIntent    domain.PaymentIntent
	OrderID          domain.MailOrderID
	AttemptID        domain.PaymentAttemptID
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
	OrderID            domain.MailOrderID
	AttemptID          domain.PaymentAttemptID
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
	store                     storage.Store
	links                     *CheckoutLinkService
	readModel                 PaymentReadModel
	updateExpiredCheckoutLink bool
	createMissingCheckoutLink bool
}

func NewPaymentStatusService(store storage.Store) *PaymentStatusService {
	return &PaymentStatusService{store: store, readModel: PaymentReadModelLegacy, updateExpiredCheckoutLink: true, createMissingCheckoutLink: true}
}

func NewPaymentStatusServiceWithCheckoutLinks(store storage.Store, links *CheckoutLinkService) *PaymentStatusService {
	return &PaymentStatusService{store: store, links: links, readModel: PaymentReadModelLegacy, updateExpiredCheckoutLink: true, createMissingCheckoutLink: true}
}

func (s *PaymentStatusService) WithReadModel(readModel PaymentReadModel) *PaymentStatusService {
	if s == nil {
		return s
	}
	if readModel.Valid() {
		s.readModel = readModel
	}
	return s
}

func (s *PaymentStatusService) WithExpiredCheckoutLinkUpdates(enabled bool) *PaymentStatusService {
	if s == nil {
		return s
	}
	s.updateExpiredCheckoutLink = enabled
	return s
}

func (s *PaymentStatusService) WithMissingCheckoutLinkCreation(enabled bool) *PaymentStatusService {
	if s == nil {
		return s
	}
	s.createMissingCheckoutLink = enabled
	return s
}

func (m PaymentReadModel) Valid() bool {
	return m == PaymentReadModelLegacy || m == PaymentReadModelOrderAttempt
}

func NormalizePaymentReadModel(raw string) PaymentReadModel {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", "legacy", "payment_intents", "payment_intent":
		return PaymentReadModelLegacy
	case "order_attempt", "order_attempts", "mail_order", "mail_orders":
		return PaymentReadModelOrderAttempt
	default:
		return PaymentReadModel("")
	}
}

func (s *PaymentStatusService) GetPayment(ctx context.Context, id domain.PaymentIntentID) (PaymentStatusView, error) {
	if s.store == nil || id == "" {
		return PaymentStatusView{}, storage.ErrInvalidArgument
	}
	if s.activeReadModel() == PaymentReadModelOrderAttempt {
		return s.getPaymentFromOrderAttempt(ctx, id)
	}
	return s.getPaymentFromLegacy(ctx, id)
}

func (s *PaymentStatusService) getPaymentFromLegacy(ctx context.Context, id domain.PaymentIntentID) (PaymentStatusView, error) {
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
	if s.activeReadModel() == PaymentReadModelOrderAttempt {
		return s.listPaymentsFromOrderAttempts(ctx, userID)
	}
	return s.listPaymentsFromLegacy(ctx, userID)
}

func (s *PaymentStatusService) listPaymentsFromLegacy(ctx context.Context, userID domain.UserID) ([]PaymentStatusView, error) {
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
			if checkoutLinkExpired(link, time.Now().UTC()) {
				if link.Status != domain.CheckoutLinkExpired && s.updateExpiredCheckoutLink {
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
	presentation, err := s.checkoutPresentation(ctx, view.PaymentIntent, time.Time{})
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
	if s.activeReadModel() == PaymentReadModelOrderAttempt {
		return s.getCheckoutAttemptHistoryFromOrderAttempts(ctx, paymentIntentID)
	}
	return s.getCheckoutAttemptHistoryFromLegacy(ctx, paymentIntentID)
}

func (s *PaymentStatusService) getCheckoutAttemptHistoryFromLegacy(ctx context.Context, paymentIntentID domain.PaymentIntentID) (CheckoutAttemptHistory, error) {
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
	if linkFound && attempt.State == CheckoutAttemptCanceled && checkoutLinkExpired(link, time.Now().UTC()) {
		attempt.State = CheckoutAttemptExpired
		attempt.PaymentStatus = PaymentStatusExpired
		attempt.CanRefresh = false
		attempt.CanRetry = true
		attempt.RawProviderURL = ""
		return attempt
	}
	if linkFound && link.Status == domain.CheckoutLinkRevoked && attempt.CanRefresh {
		attempt.State = CheckoutAttemptExpired
		attempt.PaymentStatus = PaymentStatusExpired
		attempt.CanRefresh = false
		attempt.CanRetry = true
		attempt.RawProviderURL = ""
		return attempt
	}
	if linkFound && checkoutLinkExpired(link, time.Now().UTC()) && attempt.CanRefresh {
		if link.Status != domain.CheckoutLinkExpired && s.updateExpiredCheckoutLink {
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
		if linked, err := s.checkoutPresentation(ctx, intent, time.Time{}); err == nil {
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

func (s *PaymentStatusService) getPaymentFromOrderAttempt(ctx context.Context, id domain.PaymentIntentID) (PaymentStatusView, error) {
	intent, err := s.store.GetPaymentIntent(ctx, id)
	if err != nil {
		return PaymentStatusView{}, err
	}
	attempt, err := s.store.GetPaymentAttemptByIdempotencyKey(ctx, intent.UserID, intent.IdempotencyKey)
	if err != nil {
		return PaymentStatusView{}, err
	}
	order, err := s.store.GetMailOrder(ctx, attempt.OrderID)
	if err != nil {
		return PaymentStatusView{}, err
	}
	if order.UserID != intent.UserID || order.LetterID != intent.LetterID || order.ArtifactID != intent.ArtifactID {
		return PaymentStatusView{}, storage.ErrConflict
	}
	letter, err := s.store.GetLetter(ctx, order.LetterID)
	if err != nil {
		return PaymentStatusView{}, err
	}

	return s.buildPaymentStatusViewFromOrderAttempt(ctx, order, attempt, intent, letter)
}

func (s *PaymentStatusService) listPaymentsFromOrderAttempts(ctx context.Context, userID domain.UserID) ([]PaymentStatusView, error) {
	intents, err := s.store.ListPaymentIntents(ctx, userID)
	if err != nil {
		return nil, err
	}

	views := make([]PaymentStatusView, 0, len(intents))
	for _, intent := range intents {
		view, err := s.getPaymentFromOrderAttempt(ctx, intent.ID)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (s *PaymentStatusService) buildPaymentStatusViewFromOrderAttempt(ctx context.Context, order domain.MailOrder, attempt domain.PaymentAttempt, intent domain.PaymentIntent, letter domain.Letter) (PaymentStatusView, error) {
	state := paymentStatusStateFromOrderAttempt(order, attempt)
	compatIntent := paymentIntentForAttemptPresentation(intent, attempt)
	compatIntent.Status = paymentIntentStatusFromPaymentStatus(state)

	view := PaymentStatusView{
		PaymentIntent:  compatIntent,
		OrderID:        order.ID,
		AttemptID:      attempt.ID,
		Letter:         letter,
		State:          state,
		CheckoutURL:    attempt.CheckoutURL,
		RawProviderURL: attempt.CheckoutURL,
		Presentation:   checkoutPresentationFromIntent(compatIntent),
		Paid:           state == PaymentStatusPaid,
		Retryable:      state == PaymentStatusFailed || state == PaymentStatusCanceled || state == PaymentStatusExpired,
		Refreshable:    state == PaymentStatusWaiting || state == PaymentStatusProcessing,
	}
	history, err := s.getCheckoutAttemptHistoryFromOrderAttempts(ctx, intent.ID)
	if err != nil {
		return PaymentStatusView{}, err
	}
	view.AttemptHistory = history
	view.Attempt = history.Current
	applyAttemptToPaymentStatus(&view, history.Current)
	return view, nil
}

func (s *PaymentStatusService) getCheckoutAttemptHistoryFromOrderAttempts(ctx context.Context, paymentIntentID domain.PaymentIntentID) (CheckoutAttemptHistory, error) {
	currentIntent, err := s.store.GetPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	currentAttempt, err := s.store.GetPaymentAttemptByIdempotencyKey(ctx, currentIntent.UserID, currentIntent.IdempotencyKey)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	order, err := s.store.GetMailOrder(ctx, currentAttempt.OrderID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	if order.UserID != currentIntent.UserID || order.LetterID != currentIntent.LetterID || order.ArtifactID != currentIntent.ArtifactID {
		return CheckoutAttemptHistory{}, storage.ErrConflict
	}
	attempts, err := s.store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	if len(attempts) == 0 {
		return CheckoutAttemptHistory{}, storage.ErrNotFound
	}
	intents, err := s.store.ListPaymentIntents(ctx, currentIntent.UserID)
	if err != nil {
		return CheckoutAttemptHistory{}, err
	}
	intentsByKey := make(map[string]domain.PaymentIntent, len(intents))
	for _, intent := range intents {
		intentsByKey[intent.IdempotencyKey] = intent
	}

	history := CheckoutAttemptHistory{
		LetterID:        order.LetterID,
		ArtifactID:      order.ArtifactID,
		AttemptCount:    len(attempts),
		Attempts:        make([]CheckoutAttemptView, 0, len(attempts)),
		ActiveAttemptID: "",
	}
	attemptIDToPaymentIntentID := make(map[domain.PaymentAttemptID]domain.PaymentIntentID, len(attempts))
	for _, attempt := range attempts {
		intent, ok := intentsByKey[attempt.IdempotencyKey]
		if !ok {
			return CheckoutAttemptHistory{}, storage.ErrNotFound
		}
		attemptIDToPaymentIntentID[attempt.ID] = intent.ID
	}

	latestIndex := len(attempts) - 1
	for i, attempt := range attempts {
		intent := intentsByKey[attempt.IdempotencyKey]
		view := s.checkoutAttemptViewFromOrderAttempt(ctx, order, attempt, intent, i+1, len(attempts))
		view.IsCurrent = attempt.ID == currentAttempt.ID
		view.IsLatest = i == latestIndex
		history.Attempts = append(history.Attempts, view)
	}

	latestPaymentIntentID := history.Attempts[latestIndex].PaymentIntentID
	paidPaymentIntentID := domain.PaymentIntentID("")
	if order.PaidAttemptID != "" {
		var ok bool
		paidPaymentIntentID, ok = attemptIDToPaymentIntentID[order.PaidAttemptID]
		if !ok {
			return CheckoutAttemptHistory{}, storage.ErrConflict
		}
	}
	for i := range history.Attempts {
		attempt := attempts[i]
		history.Attempts[i].AttemptCount = len(history.Attempts)
		supersededBy := domain.PaymentIntentID("")
		if attempt.SupersededByAttemptID != "" {
			var ok bool
			supersededBy, ok = attemptIDToPaymentIntentID[attempt.SupersededByAttemptID]
			if !ok {
				return CheckoutAttemptHistory{}, storage.ErrConflict
			}
		} else if paidPaymentIntentID != "" && history.Attempts[i].State != CheckoutAttemptPaid {
			supersededBy = paidPaymentIntentID
		} else if i < latestIndex && history.Attempts[i].State != CheckoutAttemptPaid {
			supersededBy = latestPaymentIntentID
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
			if paidPaymentIntentID == "" {
				history.ActiveAttemptID = history.Attempts[i].PaymentIntentID
			}
		case CheckoutAttemptFailed, CheckoutAttemptCanceled, CheckoutAttemptExpired:
			if history.Attempts[i].IsLatest && paidPaymentIntentID == "" {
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

func (s *PaymentStatusService) checkoutAttemptViewFromOrderAttempt(ctx context.Context, order domain.MailOrder, attempt domain.PaymentAttempt, intent domain.PaymentIntent, attemptNumber int, attemptCount int) CheckoutAttemptView {
	state := paymentStatusStateFromOrderAttempt(order, attempt)
	providerStatus := domain.PaymentIntentStatus(attempt.ProviderStatus)
	if intent.Status.Valid() {
		providerStatus = intent.Status
	}
	view := CheckoutAttemptView{
		OrderID:         order.ID,
		AttemptID:       attempt.ID,
		PaymentIntentID: intent.ID,
		LetterID:        order.LetterID,
		ArtifactID:      order.ArtifactID,
		AttemptNumber:   attemptNumber,
		AttemptCount:    attemptCount,
		State:           checkoutAttemptState(state),
		PaymentStatus:   state,
		ProviderStatus:  providerStatus,
		Amount:          Money{Currency: attempt.Currency, Cents: attempt.AmountCents},
		RawProviderURL:  attempt.CheckoutURL,
		ExpiresAt:       attempt.ExpiresAt,
		CreatedAt:       attempt.CreatedAt,
		UpdatedAt:       attempt.UpdatedAt,
		CanRefresh:      state == PaymentStatusWaiting || state == PaymentStatusProcessing,
		CanRetry:        state == PaymentStatusFailed || state == PaymentStatusCanceled || state == PaymentStatusExpired,
		Paid:            state == PaymentStatusPaid,
	}

	link, linkFound := s.checkoutLinkForAttempt(ctx, intent.ID)
	if linkFound {
		view.CheckoutLinkID = link.ID
		view.CheckoutLinkStatus = link.Status
		view.ExpiresAt = link.ExpiresAt
	}
	if linkFound && link.Status == domain.CheckoutLinkRevoked && view.CanRefresh {
		view.State = CheckoutAttemptExpired
		view.PaymentStatus = PaymentStatusExpired
		view.CanRefresh = false
		view.CanRetry = true
		view.RawProviderURL = ""
		return view
	}
	if linkFound && checkoutLinkExpired(link, time.Now().UTC()) && view.CanRefresh {
		if link.Status != domain.CheckoutLinkExpired && s.updateExpiredCheckoutLink {
			if updated, updateErr := s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired); updateErr == nil {
				link = updated
				view.CheckoutLinkStatus = updated.Status
			}
		}
		view.State = CheckoutAttemptExpired
		view.PaymentStatus = PaymentStatusExpired
		view.CanRefresh = false
		view.CanRetry = true
		view.RawProviderURL = ""
		return view
	}

	if s != nil && s.links != nil && view.CanRefresh && attempt.CheckoutURL != "" {
		presentationIntent := paymentIntentForAttemptPresentation(intent, attempt)
		presentationIntent.Status = paymentIntentStatusFromPaymentStatus(state)
		if linked, err := s.checkoutPresentation(ctx, presentationIntent, attempt.ExpiresAt); err == nil {
			view.ShortCheckoutURL = linked.ShortCheckoutURL
			view.RawProviderURL = linked.RawProviderURL
			view.ExpiresAt = linked.ExpiresAt
			if !linked.ExpiresAt.IsZero() && !time.Now().UTC().Before(linked.ExpiresAt) {
				view.State = CheckoutAttemptExpired
				view.PaymentStatus = PaymentStatusExpired
				view.CanRefresh = false
				view.CanRetry = true
				view.ShortCheckoutURL = ""
				view.RawProviderURL = ""
			}
		}
	}
	if view.State != CheckoutAttemptOpen && view.State != CheckoutAttemptProcessing {
		view.ShortCheckoutURL = ""
		view.RawProviderURL = ""
	}
	view.Paid = view.State == CheckoutAttemptPaid
	return view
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

func (s *PaymentStatusService) checkoutPresentation(ctx context.Context, intent domain.PaymentIntent, expiresAt time.Time) (CheckoutPresentation, error) {
	if s == nil || s.links == nil {
		return checkoutPresentationFromIntent(intent), nil
	}
	if s.createMissingCheckoutLink {
		return s.links.PresentationForPaymentIntent(ctx, intent, expiresAt)
	}
	return s.links.PresentationForExistingPaymentIntent(ctx, intent, expiresAt)
}

func applyAttemptToPaymentStatus(view *PaymentStatusView, attempt CheckoutAttemptView) {
	view.OrderID = attempt.OrderID
	view.AttemptID = attempt.AttemptID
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
	if attempt.PaymentStatus == PaymentStatusExpired {
		view.PaymentIntent.Status = domain.PaymentIntentRequiresAction
	}
}

func checkoutLinkExpired(link domain.CheckoutLink, now time.Time) bool {
	return link.Status == domain.CheckoutLinkExpired || (!link.ExpiresAt.IsZero() && !now.Before(link.ExpiresAt))
}

func (s *PaymentStatusService) activeReadModel() PaymentReadModel {
	if s == nil || !s.readModel.Valid() {
		return PaymentReadModelLegacy
	}
	return s.readModel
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

func paymentStatusStateFromOrderAttempt(order domain.MailOrder, attempt domain.PaymentAttempt) PaymentStatusState {
	switch attempt.Status {
	case domain.PaymentAttemptPaid:
		return PaymentStatusPaid
	case domain.PaymentAttemptProcessing:
		return PaymentStatusProcessing
	case domain.PaymentAttemptFailed:
		return PaymentStatusFailed
	case domain.PaymentAttemptCanceled:
		return PaymentStatusCanceled
	case domain.PaymentAttemptExpired:
		return PaymentStatusExpired
	case domain.PaymentAttemptSuperseded:
		return PaymentStatusSuperseded
	}
	switch order.Status {
	case domain.MailOrderPaid:
		return PaymentStatusPaid
	case domain.MailOrderPaymentProcessing:
		return PaymentStatusProcessing
	case domain.MailOrderCancelled:
		return PaymentStatusCanceled
	default:
		return PaymentStatusWaiting
	}
}

func paymentIntentStatusFromPaymentStatus(status PaymentStatusState) domain.PaymentIntentStatus {
	switch status {
	case PaymentStatusPaid:
		return domain.PaymentIntentSucceeded
	case PaymentStatusProcessing:
		return domain.PaymentIntentProcessing
	case PaymentStatusFailed:
		return domain.PaymentIntentFailed
	case PaymentStatusCanceled, PaymentStatusSuperseded:
		return domain.PaymentIntentCanceled
	default:
		return domain.PaymentIntentRequiresAction
	}
}

func paymentIntentForAttemptPresentation(intent domain.PaymentIntent, attempt domain.PaymentAttempt) domain.PaymentIntent {
	intent.Provider = attempt.Provider
	intent.ProviderIntentID = attempt.ProviderIntentID
	intent.ProviderCheckoutSessionID = attempt.ProviderCheckoutSessionID
	intent.ProviderPaymentIntentID = attempt.ProviderPaymentIntentID
	intent.CheckoutURL = attempt.CheckoutURL
	intent.Currency = attempt.Currency
	intent.AmountCents = attempt.AmountCents
	return intent
}
