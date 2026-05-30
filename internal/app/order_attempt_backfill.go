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

type OrderAttemptBackfillService struct {
	store storage.Store
	now   func() time.Time
}

type OrderAttemptBackfillOptions struct {
	Apply bool
	Limit int
}

type OrderAttemptBackfillReport struct {
	Apply                 bool
	PaymentIntentsScanned int
	GroupsScanned         int
	OrdersExisting        int
	OrdersToCreate        int
	OrdersCreated         int
	OrdersToUpdate        int
	OrdersUpdated         int
	AttemptsExisting      int
	AttemptsToCreate      int
	AttemptsCreated       int
	AttemptsToUpdate      int
	AttemptsUpdated       int
	Issues                []OrderAttemptBackfillIssue
}

type OrderAttemptBackfillIssue struct {
	Severity         string
	Code             string
	Message          string
	PaymentIntentID  domain.PaymentIntentID
	MailOrderID      domain.MailOrderID
	PaymentAttemptID domain.PaymentAttemptID
}

type backfillGroup struct {
	UserID     domain.UserID
	LetterID   domain.LetterID
	ArtifactID domain.RenderedArtifactID
	Intents    []domain.PaymentIntent
}

type expectedBackfillAttempt struct {
	Intent         domain.PaymentIntent
	AttemptNumber  int
	Status         domain.PaymentAttemptStatus
	SupersededByID domain.PaymentAttemptID
	ExpiresAt      time.Time
}

func NewOrderAttemptBackfillService(store storage.Store) *OrderAttemptBackfillService {
	return NewOrderAttemptBackfillServiceWithClock(store, func() time.Time {
		return time.Now().UTC()
	})
}

func NewOrderAttemptBackfillServiceWithClock(store storage.Store, now func() time.Time) *OrderAttemptBackfillService {
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	return &OrderAttemptBackfillService{store: store, now: now}
}

func (s *OrderAttemptBackfillService) Run(ctx context.Context, opts OrderAttemptBackfillOptions) (OrderAttemptBackfillReport, error) {
	report := OrderAttemptBackfillReport{Apply: opts.Apply}
	if s == nil || s.store == nil {
		return report, storage.ErrInvalidArgument
	}
	if opts.Apply {
		preflightOpts := opts
		preflightOpts.Apply = false
		preflight, err := s.Run(ctx, preflightOpts)
		if err != nil {
			return preflight, err
		}
		if preflight.HasErrors() {
			preflight.Apply = true
			return preflight, storage.ErrConflict
		}
	}

	intents, err := s.store.ListPaymentIntentsForBackfill(ctx)
	if err != nil {
		return report, err
	}
	groups := paymentIntentBackfillGroups(intents)
	if opts.Limit > 0 && len(groups) > opts.Limit {
		groups = groups[:opts.Limit]
	}
	report.GroupsScanned = len(groups)
	for _, group := range groups {
		report.PaymentIntentsScanned += len(group.Intents)
	}
	for _, group := range groups {
		if err := s.backfillGroup(ctx, group, opts, &report); err != nil {
			return report, err
		}
	}
	return report, nil
}

func (s *OrderAttemptBackfillService) backfillGroup(ctx context.Context, group backfillGroup, opts OrderAttemptBackfillOptions, report *OrderAttemptBackfillReport) error {
	if len(group.Intents) == 0 {
		return nil
	}
	canonical := group.Intents[0]
	if !canonical.Valid() {
		report.addIssue("error", "invalid_payment_intent", "legacy payment intent is not valid", canonical.ID, "", "")
		return nil
	}
	for _, intent := range group.Intents[1:] {
		if !intent.Valid() {
			report.addIssue("error", "invalid_payment_intent", "legacy payment intent is not valid", intent.ID, "", "")
			return nil
		}
		if !sameOrderSnapshot(canonical, intent) {
			report.addIssue("error", "order_snapshot_mismatch", "payment intents for the same letter/artifact do not share the same order snapshot", intent.ID, "", "")
			return nil
		}
	}

	expectations, targetIndex, err := s.expectedAttempts(ctx, group.Intents)
	if err != nil {
		report.addIssue("error", "ambiguous_paid_attempts", err.Error(), canonical.ID, "", "")
		return nil
	}

	order, orderExists, err := s.loadBackfillOrder(ctx, canonical)
	if err != nil {
		return err
	}
	if orderExists {
		report.OrdersExisting++
		if !mailOrderMatchesPaymentIntent(order, canonical) {
			report.addIssue("error", "mail_order_mismatch", "existing mail order does not match legacy payment intent snapshot", canonical.ID, order.ID, "")
			return nil
		}
	} else {
		report.OrdersToCreate++
		if !opts.Apply {
			report.AttemptsToCreate += len(expectations)
			report.OrdersToUpdate++
			return nil
		}
		order, err = s.createBackfillOrder(ctx, canonical)
		if err != nil {
			return err
		}
		report.OrdersCreated++
	}

	target, err := s.ensureExpectedAttempt(ctx, order, expectations[targetIndex], opts, report)
	if err != nil {
		return err
	}
	for i := range expectations {
		if i == targetIndex {
			continue
		}
		expectations[i].SupersededByID = target.ID
		if _, err := s.ensureExpectedAttempt(ctx, order, expectations[i], opts, report); err != nil {
			return err
		}
	}
	if target.ID != "" {
		if err := s.ensureOrderRollup(ctx, order, target, opts, report); err != nil {
			return err
		}
	} else if !opts.Apply {
		report.OrdersToUpdate++
	}
	return nil
}

func (s *OrderAttemptBackfillService) expectedAttempts(ctx context.Context, intents []domain.PaymentIntent) ([]expectedBackfillAttempt, int, error) {
	expectations := make([]expectedBackfillAttempt, len(intents))
	paidIndex := -1
	for i, intent := range intents {
		status, expiresAt := s.backfillAttemptStatus(ctx, intent)
		if status == domain.PaymentAttemptPaid {
			if paidIndex >= 0 {
				return nil, -1, errors.New("multiple paid legacy payment intents exist for one letter/artifact")
			}
			paidIndex = i
		}
		expectations[i] = expectedBackfillAttempt{
			Intent:        intent,
			AttemptNumber: i + 1,
			Status:        status,
			ExpiresAt:     expiresAt,
		}
	}
	targetIndex := len(expectations) - 1
	if paidIndex >= 0 {
		targetIndex = paidIndex
	}
	for i := range expectations {
		if i == targetIndex {
			continue
		}
		expectations[i].Status = domain.PaymentAttemptSuperseded
	}
	return expectations, targetIndex, nil
}

func (s *OrderAttemptBackfillService) backfillAttemptStatus(ctx context.Context, intent domain.PaymentIntent) (domain.PaymentAttemptStatus, time.Time) {
	status := paymentAttemptStatusFromPaymentIntentStatus(intent.Status)
	link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
	if err != nil {
		return status, time.Time{}
	}
	if status.Active() && (link.Status == domain.CheckoutLinkExpired || link.Status == domain.CheckoutLinkRevoked || !s.now().Before(link.ExpiresAt)) {
		status = domain.PaymentAttemptExpired
	}
	return status, link.ExpiresAt
}

func (s *OrderAttemptBackfillService) loadBackfillOrder(ctx context.Context, intent domain.PaymentIntent) (domain.MailOrder, bool, error) {
	order, err := s.store.GetMailOrderByArtifact(ctx, intent.UserID, intent.LetterID, intent.ArtifactID)
	if err == nil {
		return order, true, nil
	}
	if errors.Is(err, storage.ErrNotFound) {
		return domain.MailOrder{}, false, nil
	}
	return domain.MailOrder{}, false, err
}

func (s *OrderAttemptBackfillService) createBackfillOrder(ctx context.Context, intent domain.PaymentIntent) (domain.MailOrder, error) {
	order := domain.NewMailOrder(intent.UserID, intent.LetterID, intent.ArtifactID, intent.IdempotencyKey)
	order.Currency = intent.Currency
	order.AmountCents = intent.AmountCents
	order.ArtifactHash = intent.ArtifactHash
	order.PageCount = intent.PageCount
	if letter, err := s.store.GetLetter(ctx, intent.LetterID); err == nil && letter.UserID == intent.UserID {
		order.ReturnName = letter.FromName
	}
	return s.store.CreateMailOrder(ctx, order)
}

func (s *OrderAttemptBackfillService) ensureExpectedAttempt(ctx context.Context, order domain.MailOrder, expected expectedBackfillAttempt, opts OrderAttemptBackfillOptions, report *OrderAttemptBackfillReport) (domain.PaymentAttempt, error) {
	attempt, found, err := s.findBackfillAttempt(ctx, order, expected.Intent)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	if !found {
		report.AttemptsToCreate++
		if !opts.Apply {
			return domain.PaymentAttempt{}, nil
		}
		attempt, err = s.createBackfillAttempt(ctx, order, expected)
		if err != nil {
			return domain.PaymentAttempt{}, err
		}
		report.AttemptsCreated++
		return attempt, nil
	}

	report.AttemptsExisting++
	if attempt.AttemptNumber != expected.AttemptNumber {
		report.addIssue("warn", "attempt_number_mismatch", "existing payment attempt number differs from legacy chronological order", expected.Intent.ID, order.ID, attempt.ID)
	}
	if attempt.Currency != expected.Intent.Currency || attempt.AmountCents != expected.Intent.AmountCents || attempt.Provider != expected.Intent.Provider {
		report.addIssue("error", "payment_attempt_mismatch", "existing payment attempt does not match legacy payment intent snapshot", expected.Intent.ID, order.ID, attempt.ID)
		return attempt, nil
	}
	if providerReferenceConflict(attempt.ProviderIntentID, expected.Intent.ProviderIntentID) ||
		providerReferenceConflict(attempt.ProviderCheckoutSessionID, expected.Intent.ProviderCheckoutSessionID) ||
		providerReferenceConflict(attempt.ProviderPaymentIntentID, expected.Intent.ProviderPaymentIntentID) {
		report.addIssue("error", "provider_reference_mismatch", "existing payment attempt provider references conflict with legacy payment intent", expected.Intent.ID, order.ID, attempt.ID)
		return attempt, nil
	}

	updated := false
	if providerReferencesNeedUpdate(attempt, expected.Intent, expected.ExpiresAt) {
		report.AttemptsToUpdate++
		if opts.Apply {
			attempt, err = updatePaymentAttemptProviderReferencesForIntent(ctx, s.store, attempt, expected.Intent, expected.ExpiresAt)
			if err != nil {
				return domain.PaymentAttempt{}, err
			}
			report.AttemptsUpdated++
			updated = true
		}
	}
	if attempt.Status != expected.Status && shouldUpdatePaymentAttemptStatus(attempt.Status, expected.Status) {
		if !updated {
			report.AttemptsToUpdate++
		}
		if opts.Apply {
			attempt, err = s.store.UpdatePaymentAttemptStatus(ctx, attempt.ID, expected.Status, expected.SupersededByID, attempt.FailureCode, attempt.FailureMessage)
			if err != nil {
				return domain.PaymentAttempt{}, err
			}
			if !updated {
				report.AttemptsUpdated++
			}
		}
	} else if attempt.Status != expected.Status {
		report.addIssue("error", "attempt_status_mismatch", "existing payment attempt status cannot be safely reconciled with legacy payment intent", expected.Intent.ID, order.ID, attempt.ID)
	}
	return attempt, nil
}

func (s *OrderAttemptBackfillService) findBackfillAttempt(ctx context.Context, order domain.MailOrder, intent domain.PaymentIntent) (domain.PaymentAttempt, bool, error) {
	if attempt, err := s.store.GetPaymentAttemptByIdempotencyKey(ctx, intent.UserID, intent.IdempotencyKey); err == nil {
		if attempt.OrderID != order.ID || attempt.UserID != intent.UserID {
			return domain.PaymentAttempt{}, false, storage.ErrConflict
		}
		return attempt, true, nil
	} else if !errors.Is(err, storage.ErrNotFound) {
		return domain.PaymentAttempt{}, false, err
	}
	for _, reference := range []string{intent.ProviderIntentID, intent.ProviderCheckoutSessionID, intent.ProviderPaymentIntentID} {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			continue
		}
		attempt, err := s.store.GetPaymentAttemptByProviderReference(ctx, intent.Provider, reference)
		if err == nil {
			if attempt.OrderID != order.ID || attempt.UserID != intent.UserID {
				return domain.PaymentAttempt{}, false, storage.ErrConflict
			}
			return attempt, true, nil
		}
		if !errors.Is(err, storage.ErrNotFound) {
			return domain.PaymentAttempt{}, false, err
		}
	}
	return domain.PaymentAttempt{}, false, nil
}

func (s *OrderAttemptBackfillService) createBackfillAttempt(ctx context.Context, order domain.MailOrder, expected expectedBackfillAttempt) (domain.PaymentAttempt, error) {
	intent := expected.Intent
	attempt := domain.NewPaymentAttempt(intent.UserID, order.ID, expected.AttemptNumber, intent.IdempotencyKey)
	attempt.SupersededByAttemptID = expected.SupersededByID
	attempt.Provider = intent.Provider
	attempt.ProviderIntentID = intent.ProviderIntentID
	attempt.ProviderCheckoutSessionID = intent.ProviderCheckoutSessionID
	attempt.ProviderPaymentIntentID = intent.ProviderPaymentIntentID
	attempt.CheckoutURL = intent.CheckoutURL
	attempt.Status = expected.Status
	attempt.Currency = intent.Currency
	attempt.AmountCents = intent.AmountCents
	attempt.ProviderStatus = string(intent.Status)
	attempt.ExpiresAt = expected.ExpiresAt
	return s.store.CreatePaymentAttempt(ctx, attempt)
}

func (s *OrderAttemptBackfillService) ensureOrderRollup(ctx context.Context, order domain.MailOrder, target domain.PaymentAttempt, opts OrderAttemptBackfillOptions, report *OrderAttemptBackfillReport) error {
	expectedStatus := domain.MailOrderPaymentRequired
	expectedPaidAttemptID := domain.PaymentAttemptID("")
	switch target.Status {
	case domain.PaymentAttemptPaid:
		expectedStatus = domain.MailOrderPaid
		expectedPaidAttemptID = target.ID
	case domain.PaymentAttemptProcessing:
		expectedStatus = domain.MailOrderPaymentProcessing
	}
	if order.PaidAttemptID != "" && order.PaidAttemptID != expectedPaidAttemptID {
		report.addIssue("error", "mail_order_paid_attempt_mismatch", "existing mail order paid attempt conflicts with legacy payment intent rollup", "", order.ID, target.ID)
		return nil
	}
	needsUpdate := order.Status != expectedStatus || order.CurrentAttemptID != target.ID || (expectedPaidAttemptID != "" && order.PaidAttemptID != expectedPaidAttemptID)
	if !needsUpdate {
		return nil
	}
	report.OrdersToUpdate++
	if !opts.Apply {
		return nil
	}
	if _, _, err := updateMailOrderForPaymentAttempt(ctx, s.store, order, target); err != nil {
		return err
	}
	report.OrdersUpdated++
	return nil
}

func (r *OrderAttemptBackfillReport) HasErrors() bool {
	for _, issue := range r.Issues {
		if issue.Severity == "error" {
			return true
		}
	}
	return false
}

func (r *OrderAttemptBackfillReport) addIssue(severity string, code string, message string, paymentIntentID domain.PaymentIntentID, orderID domain.MailOrderID, attemptID domain.PaymentAttemptID) {
	r.Issues = append(r.Issues, OrderAttemptBackfillIssue{
		Severity:         severity,
		Code:             code,
		Message:          message,
		PaymentIntentID:  paymentIntentID,
		MailOrderID:      orderID,
		PaymentAttemptID: attemptID,
	})
}

func paymentIntentBackfillGroups(intents []domain.PaymentIntent) []backfillGroup {
	sort.Slice(intents, func(i, j int) bool {
		if intents[i].UserID != intents[j].UserID {
			return intents[i].UserID < intents[j].UserID
		}
		if intents[i].LetterID != intents[j].LetterID {
			return intents[i].LetterID < intents[j].LetterID
		}
		if intents[i].ArtifactID != intents[j].ArtifactID {
			return intents[i].ArtifactID < intents[j].ArtifactID
		}
		if intents[i].CreatedAt.Equal(intents[j].CreatedAt) {
			return intents[i].ID < intents[j].ID
		}
		return intents[i].CreatedAt.Before(intents[j].CreatedAt)
	})

	var groups []backfillGroup
	for _, intent := range intents {
		if len(groups) == 0 ||
			groups[len(groups)-1].UserID != intent.UserID ||
			groups[len(groups)-1].LetterID != intent.LetterID ||
			groups[len(groups)-1].ArtifactID != intent.ArtifactID {
			groups = append(groups, backfillGroup{
				UserID:     intent.UserID,
				LetterID:   intent.LetterID,
				ArtifactID: intent.ArtifactID,
			})
		}
		groups[len(groups)-1].Intents = append(groups[len(groups)-1].Intents, intent)
	}
	return groups
}

func sameOrderSnapshot(a domain.PaymentIntent, b domain.PaymentIntent) bool {
	return a.UserID == b.UserID &&
		a.LetterID == b.LetterID &&
		a.ArtifactID == b.ArtifactID &&
		a.Currency == b.Currency &&
		a.AmountCents == b.AmountCents &&
		a.ArtifactHash == b.ArtifactHash &&
		a.PageCount == b.PageCount
}

func providerReferencesNeedUpdate(attempt domain.PaymentAttempt, intent domain.PaymentIntent, expiresAt time.Time) bool {
	return changedString(attempt.ProviderIntentID, intent.ProviderIntentID) != "" ||
		changedString(attempt.ProviderCheckoutSessionID, intent.ProviderCheckoutSessionID) != "" ||
		changedString(attempt.ProviderPaymentIntentID, intent.ProviderPaymentIntentID) != "" ||
		changedString(attempt.CheckoutURL, intent.CheckoutURL) != "" ||
		(!expiresAt.IsZero() && !expiresAt.Equal(attempt.ExpiresAt))
}

func providerReferenceConflict(current string, next string) bool {
	current = strings.TrimSpace(current)
	next = strings.TrimSpace(next)
	if current == "" || next == "" || current == next {
		return false
	}
	return !strings.HasPrefix(current, "pending_checkout_")
}
