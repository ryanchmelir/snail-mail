package app

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type paymentAttemptSyncOptions struct {
	Status                domain.PaymentAttemptStatus
	RetryOfAttemptID      domain.PaymentAttemptID
	SupersededByAttemptID domain.PaymentAttemptID
	FailureCode           string
	FailureMessage        string
	ExpiresAt             time.Time
	ContactEmail          string
	ReturnAddress         checkoutReturnAddressSnapshot
}

func syncPaymentAttemptForIntent(ctx context.Context, store storage.Store, intent domain.PaymentIntent, opts paymentAttemptSyncOptions) (domain.MailOrder, domain.PaymentAttempt, error) {
	if store == nil || intent.ID == "" {
		return domain.MailOrder{}, domain.PaymentAttempt{}, storage.ErrInvalidArgument
	}

	order, err := ensureMailOrderForPaymentIntent(ctx, store, intent, opts)
	if err != nil {
		return domain.MailOrder{}, domain.PaymentAttempt{}, err
	}
	attempt, err := ensurePaymentAttemptForIntent(ctx, store, order, intent, opts)
	if err != nil {
		return domain.MailOrder{}, domain.PaymentAttempt{}, err
	}
	attempt, err = updatePaymentAttemptProviderReferencesForIntent(ctx, store, attempt, intent, opts.ExpiresAt)
	if err != nil {
		return domain.MailOrder{}, domain.PaymentAttempt{}, err
	}

	status := opts.Status
	if !status.Valid() {
		status = paymentAttemptStatusFromPaymentIntentStatus(intent.Status)
	}
	if shouldUpdatePaymentAttemptStatus(attempt.Status, status) {
		attempt, err = store.UpdatePaymentAttemptStatus(ctx, attempt.ID, status, opts.SupersededByAttemptID, opts.FailureCode, opts.FailureMessage)
		if err != nil {
			if errors.Is(err, storage.ErrConflict) && status == domain.PaymentAttemptPaid {
				return updateMailOrderForPaymentAttempt(ctx, store, order, attempt)
			}
			return domain.MailOrder{}, domain.PaymentAttempt{}, err
		}
	}
	order, attempt, err = updateMailOrderForPaymentAttempt(ctx, store, order, attempt)
	if err != nil {
		return domain.MailOrder{}, domain.PaymentAttempt{}, err
	}
	return order, attempt, nil
}

func ensureMailOrderForPaymentIntent(ctx context.Context, store storage.Store, intent domain.PaymentIntent, opts paymentAttemptSyncOptions) (domain.MailOrder, error) {
	if store == nil || !intent.Valid() {
		return domain.MailOrder{}, storage.ErrInvalidArgument
	}
	if order, err := store.GetMailOrderByIdempotencyKey(ctx, intent.UserID, intent.IdempotencyKey); err == nil {
		if !mailOrderMatchesPaymentIntent(order, intent) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return attachMissingMailOrderReturnValidation(ctx, store, order, opts)
	} else if !errors.Is(err, storage.ErrNotFound) {
		return domain.MailOrder{}, err
	}
	if order, err := store.GetMailOrderByArtifact(ctx, intent.UserID, intent.LetterID, intent.ArtifactID); err == nil {
		if !mailOrderMatchesPaymentIntent(order, intent) {
			return domain.MailOrder{}, storage.ErrConflict
		}
		return attachMissingMailOrderReturnValidation(ctx, store, order, opts)
	} else if !errors.Is(err, storage.ErrNotFound) {
		return domain.MailOrder{}, err
	}

	order := domain.NewMailOrder(intent.UserID, intent.LetterID, intent.ArtifactID, intent.IdempotencyKey)
	order.Currency = intent.Currency
	order.AmountCents = intent.AmountCents
	order.ArtifactHash = intent.ArtifactHash
	order.PageCount = intent.PageCount
	order.ReceiptEmail = strings.TrimSpace(opts.ContactEmail)
	if letter, err := store.GetLetter(ctx, intent.LetterID); err == nil && letter.UserID == intent.UserID {
		order.ReturnName = letter.FromName
		order.RecipientAddressValidationID = letter.RecipientAddressValidationID
	}
	if opts.ReturnAddress.ValidationID != "" {
		order.ReturnName = opts.ReturnAddress.Name
		order.ReturnAddress = opts.ReturnAddress.Address
		order.ReturnAddressValidationID = opts.ReturnAddress.ValidationID
	}
	order, err := store.CreateMailOrder(ctx, order)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			if existing, getErr := store.GetMailOrderByArtifact(ctx, intent.UserID, intent.LetterID, intent.ArtifactID); getErr == nil && mailOrderMatchesPaymentIntent(existing, intent) {
				return existing, nil
			}
		}
		return domain.MailOrder{}, err
	}
	return order, nil
}

func attachMissingMailOrderReturnValidation(ctx context.Context, store storage.Store, order domain.MailOrder, opts paymentAttemptSyncOptions) (domain.MailOrder, error) {
	if order.ReturnAddressValidationID != "" || opts.ReturnAddress.ValidationID == "" {
		return order, nil
	}
	if strings.TrimSpace(order.ReturnName) != strings.TrimSpace(opts.ReturnAddress.Name) {
		return order, nil
	}
	if order.ReturnAddress.String() != opts.ReturnAddress.Address.String() {
		return order, nil
	}
	return store.UpdateMailOrderReturnAddressValidation(ctx, order.ID, opts.ReturnAddress.ValidationID)
}

func ensurePaymentAttemptForIntent(ctx context.Context, store storage.Store, order domain.MailOrder, intent domain.PaymentIntent, opts paymentAttemptSyncOptions) (domain.PaymentAttempt, error) {
	if attempt, err := store.GetPaymentAttemptByIdempotencyKey(ctx, intent.UserID, intent.IdempotencyKey); err == nil {
		if attempt.OrderID != order.ID || attempt.UserID != intent.UserID {
			return domain.PaymentAttempt{}, storage.ErrConflict
		}
		return attempt, nil
	} else if !errors.Is(err, storage.ErrNotFound) {
		return domain.PaymentAttempt{}, err
	}
	for _, reference := range []string{intent.ProviderIntentID, intent.ProviderCheckoutSessionID, intent.ProviderPaymentIntentID} {
		reference = strings.TrimSpace(reference)
		if reference == "" {
			continue
		}
		attempt, err := store.GetPaymentAttemptByProviderReference(ctx, intent.Provider, reference)
		if err == nil {
			if attempt.OrderID != order.ID || attempt.UserID != intent.UserID {
				return domain.PaymentAttempt{}, storage.ErrConflict
			}
			return attempt, nil
		}
		if !errors.Is(err, storage.ErrNotFound) {
			return domain.PaymentAttempt{}, err
		}
	}

	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	status := opts.Status
	if !status.Valid() {
		status = paymentAttemptStatusFromPaymentIntentStatus(intent.Status)
	}
	attempt := domain.NewPaymentAttempt(intent.UserID, order.ID, len(attempts)+1, intent.IdempotencyKey)
	attempt.RetryOfAttemptID = opts.RetryOfAttemptID
	attempt.Provider = intent.Provider
	attempt.ProviderIntentID = intent.ProviderIntentID
	attempt.ProviderCheckoutSessionID = intent.ProviderCheckoutSessionID
	attempt.ProviderPaymentIntentID = intent.ProviderPaymentIntentID
	attempt.CheckoutURL = intent.CheckoutURL
	attempt.Status = status
	attempt.Currency = intent.Currency
	attempt.AmountCents = intent.AmountCents
	attempt.ProviderStatus = string(intent.Status)
	attempt.ExpiresAt = opts.ExpiresAt
	attempt, err = store.CreatePaymentAttempt(ctx, attempt)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			if existing, getErr := store.GetPaymentAttemptByIdempotencyKey(ctx, intent.UserID, intent.IdempotencyKey); getErr == nil {
				return existing, nil
			}
		}
		return domain.PaymentAttempt{}, err
	}
	return attempt, nil
}

func updatePaymentAttemptProviderReferencesForIntent(ctx context.Context, store storage.Store, attempt domain.PaymentAttempt, intent domain.PaymentIntent, expiresAt time.Time) (domain.PaymentAttempt, error) {
	providerIntentID := changedString(attempt.ProviderIntentID, intent.ProviderIntentID)
	providerCheckoutSessionID := changedString(attempt.ProviderCheckoutSessionID, intent.ProviderCheckoutSessionID)
	providerPaymentIntentID := changedString(attempt.ProviderPaymentIntentID, intent.ProviderPaymentIntentID)
	checkoutURL := changedString(attempt.CheckoutURL, intent.CheckoutURL)
	if providerIntentID == "" && providerCheckoutSessionID == "" && providerPaymentIntentID == "" && checkoutURL == "" && (expiresAt.IsZero() || expiresAt.Equal(attempt.ExpiresAt)) {
		return attempt, nil
	}
	return store.UpdatePaymentAttemptProviderReferences(ctx, attempt.ID, providerIntentID, providerCheckoutSessionID, providerPaymentIntentID, checkoutURL, expiresAt)
}

func updateMailOrderForPaymentAttempt(ctx context.Context, store storage.Store, order domain.MailOrder, attempt domain.PaymentAttempt) (domain.MailOrder, domain.PaymentAttempt, error) {
	if order.ID == "" {
		var err error
		order, err = store.GetMailOrder(ctx, attempt.OrderID)
		if err != nil {
			return domain.MailOrder{}, domain.PaymentAttempt{}, err
		}
	}
	if order.PaidAttemptID != "" {
		return order, attempt, nil
	}

	status := domain.MailOrderPaymentRequired
	currentAttemptID := attempt.ID
	paidAttemptID := domain.PaymentAttemptID("")
	switch attempt.Status {
	case domain.PaymentAttemptPaid:
		status = domain.MailOrderPaid
		paidAttemptID = attempt.ID
	case domain.PaymentAttemptProcessing:
		status = domain.MailOrderPaymentProcessing
	case domain.PaymentAttemptSuperseded:
		if attempt.SupersededByAttemptID != "" {
			currentAttemptID = attempt.SupersededByAttemptID
		}
	}
	updated, err := store.UpdateMailOrderPaymentState(ctx, order.ID, status, currentAttemptID, paidAttemptID)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) && status == domain.MailOrderPaid {
			existing, getErr := store.GetMailOrder(ctx, order.ID)
			if getErr != nil {
				return domain.MailOrder{}, domain.PaymentAttempt{}, getErr
			}
			return existing, attempt, nil
		}
		return domain.MailOrder{}, domain.PaymentAttempt{}, err
	}
	return updated, attempt, nil
}

func supersedePaymentAttempt(ctx context.Context, store storage.Store, attempt domain.PaymentAttempt, supersededBy domain.PaymentAttemptID) (domain.PaymentAttempt, error) {
	if store == nil || attempt.ID == "" || supersededBy == "" || attempt.ID == supersededBy || attempt.Status == domain.PaymentAttemptPaid {
		return attempt, nil
	}
	if attempt.Status == domain.PaymentAttemptSuperseded && attempt.SupersededByAttemptID == supersededBy {
		return attempt, nil
	}
	updated, err := store.UpdatePaymentAttemptStatus(ctx, attempt.ID, domain.PaymentAttemptSuperseded, supersededBy, attempt.FailureCode, attempt.FailureMessage)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	order, err := store.GetMailOrder(ctx, updated.OrderID)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	_, updated, err = updateMailOrderForPaymentAttempt(ctx, store, order, updated)
	return updated, err
}

func expirePaymentAttemptForRetry(ctx context.Context, store storage.Store, attempt domain.PaymentAttempt) (domain.PaymentAttempt, error) {
	if store == nil || attempt.ID == "" || !attempt.Status.Active() {
		return attempt, nil
	}
	updated, err := store.UpdatePaymentAttemptStatus(ctx, attempt.ID, domain.PaymentAttemptExpired, "", attempt.FailureCode, attempt.FailureMessage)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	order, err := store.GetMailOrder(ctx, updated.OrderID)
	if err != nil {
		return domain.PaymentAttempt{}, err
	}
	_, updated, err = updateMailOrderForPaymentAttempt(ctx, store, order, updated)
	return updated, err
}

func mailOrderMatchesPaymentIntent(order domain.MailOrder, intent domain.PaymentIntent) bool {
	return order.UserID == intent.UserID &&
		order.LetterID == intent.LetterID &&
		order.ArtifactID == intent.ArtifactID &&
		order.Currency == intent.Currency &&
		order.AmountCents == intent.AmountCents &&
		order.ArtifactHash == intent.ArtifactHash &&
		order.PageCount == intent.PageCount
}

func paymentAttemptStatusFromPaymentIntentStatus(status domain.PaymentIntentStatus) domain.PaymentAttemptStatus {
	switch status {
	case domain.PaymentIntentProcessing:
		return domain.PaymentAttemptProcessing
	case domain.PaymentIntentAuthorized, domain.PaymentIntentSucceeded:
		return domain.PaymentAttemptPaid
	case domain.PaymentIntentFailed:
		return domain.PaymentAttemptFailed
	case domain.PaymentIntentCanceled:
		return domain.PaymentAttemptCanceled
	default:
		return domain.PaymentAttemptOpen
	}
}

func paymentAttemptStatusFromWebhook(event PaymentWebhookEvent) domain.PaymentAttemptStatus {
	if strings.TrimSpace(event.EventType) == "checkout.session.expired" {
		return domain.PaymentAttemptExpired
	}
	return paymentAttemptStatusFromPaymentIntentStatus(domain.PaymentIntentStatus(event.Status))
}

func shouldUpdatePaymentAttemptStatus(current, next domain.PaymentAttemptStatus) bool {
	if !next.Valid() || current == next {
		return false
	}
	switch current {
	case domain.PaymentAttemptPaid:
		return next == domain.PaymentAttemptPaid
	case domain.PaymentAttemptSuperseded:
		return next == domain.PaymentAttemptPaid
	case domain.PaymentAttemptFailed, domain.PaymentAttemptCanceled, domain.PaymentAttemptExpired:
		return next == domain.PaymentAttemptPaid || next == domain.PaymentAttemptSuperseded
	default:
		return true
	}
}

func changedString(current, next string) string {
	next = strings.TrimSpace(next)
	if next == "" || strings.TrimSpace(current) == next {
		return ""
	}
	return next
}
