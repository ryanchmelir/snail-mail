package app

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type PaymentReadParityAuditService struct {
	store storage.Store
	links *CheckoutLinkService
}

type PaymentReadParityAuditOptions struct {
	Limit int
}

type PaymentReadParityAuditReport struct {
	PaymentIntentsScanned int
	UsersScanned          int
	PaymentViewsCompared  int
	LatestOpenCompared    int
	Mismatches            []PaymentReadParityMismatch
}

type PaymentReadParityMismatch struct {
	Severity         string
	Code             string
	Scope            string
	Field            string
	Message          string
	UserID           domain.UserID
	PaymentIntentID  domain.PaymentIntentID
	MailOrderID      domain.MailOrderID
	PaymentAttemptID domain.PaymentAttemptID
	Legacy           string
	OrderAttempt     string
}

func NewPaymentReadParityAuditService(store storage.Store, links *CheckoutLinkService) *PaymentReadParityAuditService {
	return &PaymentReadParityAuditService{store: store, links: links}
}

func (s *PaymentReadParityAuditService) Run(ctx context.Context, opts PaymentReadParityAuditOptions) (PaymentReadParityAuditReport, error) {
	var report PaymentReadParityAuditReport
	if s == nil || s.store == nil {
		return report, storage.ErrInvalidArgument
	}
	if opts.Limit < 0 {
		return report, storage.ErrInvalidArgument
	}

	intents, err := s.store.ListPaymentIntentsForBackfill(ctx)
	if err != nil {
		return report, err
	}
	if opts.Limit > 0 && len(intents) > opts.Limit {
		intents = intents[:opts.Limit]
	}
	report.PaymentIntentsScanned = len(intents)

	legacy := NewPaymentStatusServiceWithCheckoutLinks(s.store, s.links).
		WithReadModel(PaymentReadModelLegacy).
		WithExpiredCheckoutLinkUpdates(false).
		WithMissingCheckoutLinkCreation(false)
	orderAttempt := NewPaymentStatusServiceWithCheckoutLinks(s.store, s.links).
		WithReadModel(PaymentReadModelOrderAttempt).
		WithExpiredCheckoutLinkUpdates(false).
		WithMissingCheckoutLinkCreation(false)

	userIDs := make(map[domain.UserID]struct{})
	for _, intent := range intents {
		userIDs[intent.UserID] = struct{}{}
		legacyView, legacyErr := legacy.GetPayment(ctx, intent.ID)
		orderView, orderErr := orderAttempt.GetPayment(ctx, intent.ID)
		if legacyErr != nil {
			report.addMismatch("error", "legacy_read_error", "payment_view", "read", "legacy payment read failed", intent.UserID, intent.ID, "", "", errString(legacyErr), "")
		}
		if orderErr != nil {
			report.addMismatch("error", "order_attempt_read_error", "payment_view", "read", "order/attempt payment read failed", intent.UserID, intent.ID, "", "", "", errString(orderErr))
		}
		if legacyErr != nil || orderErr != nil {
			continue
		}
		report.PaymentViewsCompared++
		report.comparePaymentStatusView("payment_view", legacyView, orderView)
	}

	users := make([]domain.UserID, 0, len(userIDs))
	for userID := range userIDs {
		users = append(users, userID)
	}
	sort.Slice(users, func(i, j int) bool { return users[i] < users[j] })
	report.UsersScanned = len(users)
	for _, userID := range users {
		legacyOpen, legacyErr := legacy.GetLatestOpenPayment(ctx, userID)
		orderOpen, orderErr := orderAttempt.GetLatestOpenPayment(ctx, userID)
		report.LatestOpenCompared++
		if errors.Is(legacyErr, storage.ErrNotFound) && errors.Is(orderErr, storage.ErrNotFound) {
			continue
		}
		if legacyErr != nil {
			report.addMismatch("error", "latest_open_legacy_read_error", "latest_open", "read", "legacy latest-open read failed", userID, "", "", "", errString(legacyErr), "")
		}
		if orderErr != nil {
			report.addMismatch("error", "latest_open_order_attempt_read_error", "latest_open", "read", "order/attempt latest-open read failed", userID, "", "", "", "", errString(orderErr))
		}
		if legacyErr != nil || orderErr != nil {
			continue
		}
		report.comparePaymentStatusView("latest_open", legacyOpen, orderOpen)
	}

	return report, nil
}

func (r *PaymentReadParityAuditReport) HasMismatches() bool {
	return len(r.Mismatches) > 0
}

func (r *PaymentReadParityAuditReport) comparePaymentStatusView(scope string, legacy PaymentStatusView, orderAttempt PaymentStatusView) {
	if orderAttempt.OrderID == "" {
		r.addMismatch("error", "order_identity_missing", scope, "order_id", "order/attempt read did not expose an order id", legacy.PaymentIntent.UserID, legacy.PaymentIntent.ID, "", orderAttempt.AttemptID, "-", "")
	}
	if orderAttempt.AttemptID == "" {
		r.addMismatch("error", "attempt_identity_missing", scope, "attempt_id", "order/attempt read did not expose an attempt id", legacy.PaymentIntent.UserID, legacy.PaymentIntent.ID, orderAttempt.OrderID, "", "-", "")
	}

	r.compare(scope, "payment_intent_id", legacy.PaymentIntent.ID, orderAttempt.PaymentIntent.ID, legacy, orderAttempt)
	r.compare(scope, "payment_intent_status", legacy.PaymentIntent.Status, orderAttempt.PaymentIntent.Status, legacy, orderAttempt)
	r.compare(scope, "letter_id", legacy.Letter.ID, orderAttempt.Letter.ID, legacy, orderAttempt)
	r.compare(scope, "state", legacy.State, orderAttempt.State, legacy, orderAttempt)
	r.compare(scope, "paid", legacy.Paid, orderAttempt.Paid, legacy, orderAttempt)
	r.compare(scope, "retryable", legacy.Retryable, orderAttempt.Retryable, legacy, orderAttempt)
	r.compare(scope, "refreshable", legacy.Refreshable, orderAttempt.Refreshable, legacy, orderAttempt)
	r.compare(scope, "short_checkout_url_present", present(legacy.ShortCheckoutURL), present(orderAttempt.ShortCheckoutURL), legacy, orderAttempt)
	r.compare(scope, "raw_provider_url_present", present(legacy.RawProviderURL), present(orderAttempt.RawProviderURL), legacy, orderAttempt)
	r.compare(scope, "expires_at", formatParityTime(legacy.ExpiresAt), formatParityTime(orderAttempt.ExpiresAt), legacy, orderAttempt)

	r.comparePresentation(scope+".presentation", legacy.Presentation, orderAttempt.Presentation, legacy, orderAttempt)
	r.compareAttempt(scope+".attempt", legacy.Attempt, orderAttempt.Attempt, legacy, orderAttempt)
	r.compareHistory(scope+".history", legacy.AttemptHistory, orderAttempt.AttemptHistory, legacy, orderAttempt)
}

func (r *PaymentReadParityAuditReport) comparePresentation(scope string, legacy CheckoutPresentation, orderAttempt CheckoutPresentation, legacyView PaymentStatusView, orderView PaymentStatusView) {
	r.compare(scope, "payment_intent_id", legacy.PaymentIntentID, orderAttempt.PaymentIntentID, legacyView, orderView)
	r.compare(scope, "status", legacy.Status, orderAttempt.Status, legacyView, orderView)
	r.compare(scope, "amount", moneyString(legacy.Amount), moneyString(orderAttempt.Amount), legacyView, orderView)
	r.compare(scope, "short_checkout_url_present", present(legacy.ShortCheckoutURL), present(orderAttempt.ShortCheckoutURL), legacyView, orderView)
	r.compare(scope, "raw_provider_url_present", present(legacy.RawProviderURL), present(orderAttempt.RawProviderURL), legacyView, orderView)
	r.compare(scope, "expires_at", formatParityTime(legacy.ExpiresAt), formatParityTime(orderAttempt.ExpiresAt), legacyView, orderView)
	r.compare(scope, "can_refresh", legacy.CanRefresh, orderAttempt.CanRefresh, legacyView, orderView)
	r.compare(scope, "can_retry", legacy.CanRetry, orderAttempt.CanRetry, legacyView, orderView)
}

func (r *PaymentReadParityAuditReport) compareHistory(scope string, legacy CheckoutAttemptHistory, orderAttempt CheckoutAttemptHistory, legacyView PaymentStatusView, orderView PaymentStatusView) {
	r.compare(scope, "letter_id", legacy.LetterID, orderAttempt.LetterID, legacyView, orderView)
	r.compare(scope, "artifact_id", legacy.ArtifactID, orderAttempt.ArtifactID, legacyView, orderView)
	r.compare(scope, "attempt_count", legacy.AttemptCount, orderAttempt.AttemptCount, legacyView, orderView)
	r.compare(scope, "paid", legacy.Paid, orderAttempt.Paid, legacyView, orderView)
	r.compare(scope, "paid_attempt_id", legacy.PaidAttemptID, orderAttempt.PaidAttemptID, legacyView, orderView)
	r.compare(scope, "active_attempt_id", legacy.ActiveAttemptID, orderAttempt.ActiveAttemptID, legacyView, orderView)
	r.compare(scope, "retryable_attempt_id", legacy.RetryableAttemptID, orderAttempt.RetryableAttemptID, legacyView, orderView)
	r.compareAttempt(scope+".current", legacy.Current, orderAttempt.Current, legacyView, orderView)
	r.compareAttempt(scope+".latest", legacy.Latest, orderAttempt.Latest, legacyView, orderView)
	r.compare(scope, "attempts_len", len(legacy.Attempts), len(orderAttempt.Attempts), legacyView, orderView)
	if len(legacy.Attempts) != len(orderAttempt.Attempts) {
		return
	}
	for i := range legacy.Attempts {
		r.compareAttempt(fmt.Sprintf("%s.attempt[%d]", scope, i+1), legacy.Attempts[i], orderAttempt.Attempts[i], legacyView, orderView)
	}
}

func (r *PaymentReadParityAuditReport) compareAttempt(scope string, legacy CheckoutAttemptView, orderAttempt CheckoutAttemptView, legacyView PaymentStatusView, orderView PaymentStatusView) {
	r.compare(scope, "payment_intent_id", legacy.PaymentIntentID, orderAttempt.PaymentIntentID, legacyView, orderView)
	r.compare(scope, "letter_id", legacy.LetterID, orderAttempt.LetterID, legacyView, orderView)
	r.compare(scope, "artifact_id", legacy.ArtifactID, orderAttempt.ArtifactID, legacyView, orderView)
	r.compare(scope, "attempt_number", legacy.AttemptNumber, orderAttempt.AttemptNumber, legacyView, orderView)
	r.compare(scope, "attempt_count", legacy.AttemptCount, orderAttempt.AttemptCount, legacyView, orderView)
	r.compare(scope, "state", legacy.State, orderAttempt.State, legacyView, orderView)
	r.compare(scope, "payment_status", legacy.PaymentStatus, orderAttempt.PaymentStatus, legacyView, orderView)
	r.compare(scope, "provider_status", legacy.ProviderStatus, orderAttempt.ProviderStatus, legacyView, orderView)
	r.compare(scope, "amount", moneyString(legacy.Amount), moneyString(orderAttempt.Amount), legacyView, orderView)
	r.compare(scope, "short_checkout_url_present", present(legacy.ShortCheckoutURL), present(orderAttempt.ShortCheckoutURL), legacyView, orderView)
	r.compare(scope, "raw_provider_url_present", present(legacy.RawProviderURL), present(orderAttempt.RawProviderURL), legacyView, orderView)
	r.compare(scope, "expires_at", formatParityTime(legacy.ExpiresAt), formatParityTime(orderAttempt.ExpiresAt), legacyView, orderView)
	r.compare(scope, "checkout_link_id", legacy.CheckoutLinkID, orderAttempt.CheckoutLinkID, legacyView, orderView)
	r.compare(scope, "checkout_link_status", legacy.CheckoutLinkStatus, orderAttempt.CheckoutLinkStatus, legacyView, orderView)
	r.compare(scope, "is_current", legacy.IsCurrent, orderAttempt.IsCurrent, legacyView, orderView)
	r.compare(scope, "is_latest", legacy.IsLatest, orderAttempt.IsLatest, legacyView, orderView)
	r.compare(scope, "superseded_by", legacy.SupersededBy, orderAttempt.SupersededBy, legacyView, orderView)
	r.compare(scope, "can_refresh", legacy.CanRefresh, orderAttempt.CanRefresh, legacyView, orderView)
	r.compare(scope, "can_retry", legacy.CanRetry, orderAttempt.CanRetry, legacyView, orderView)
	r.compare(scope, "paid", legacy.Paid, orderAttempt.Paid, legacyView, orderView)
}

func (r *PaymentReadParityAuditReport) compare(scope string, field string, legacy any, orderAttempt any, legacyView PaymentStatusView, orderView PaymentStatusView) {
	legacyString := parityString(legacy)
	orderString := parityString(orderAttempt)
	if legacyString == orderString {
		return
	}
	r.addMismatch("error", "field_mismatch", scope, field, "legacy and order/attempt read fields differ", legacyView.PaymentIntent.UserID, legacyView.PaymentIntent.ID, orderView.OrderID, orderView.AttemptID, legacyString, orderString)
}

func (r *PaymentReadParityAuditReport) addMismatch(severity string, code string, scope string, field string, message string, userID domain.UserID, paymentIntentID domain.PaymentIntentID, orderID domain.MailOrderID, attemptID domain.PaymentAttemptID, legacy string, orderAttempt string) {
	r.Mismatches = append(r.Mismatches, PaymentReadParityMismatch{
		Severity:         severity,
		Code:             code,
		Scope:            scope,
		Field:            field,
		Message:          message,
		UserID:           userID,
		PaymentIntentID:  paymentIntentID,
		MailOrderID:      orderID,
		PaymentAttemptID: attemptID,
		Legacy:           legacy,
		OrderAttempt:     orderAttempt,
	})
}

func parityString(value any) string {
	switch v := value.(type) {
	case string:
		return v
	case fmt.Stringer:
		return v.String()
	default:
		return strings.TrimSpace(fmt.Sprint(v))
	}
}

func moneyString(money Money) string {
	return fmt.Sprintf("%s:%d", money.Currency, money.Cents)
}

func present(value string) string {
	if strings.TrimSpace(value) == "" {
		return "false"
	}
	return "true"
}

func formatParityTime(value time.Time) string {
	if value.IsZero() {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}

func errString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}
