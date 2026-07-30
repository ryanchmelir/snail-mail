package app

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	letterrender "github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type CheckoutCoordinator struct {
	pricing           PricingPolicy
	payments          PaymentProvider
	store             storage.Store
	renderer          *RenderService
	links             *CheckoutLinkService
	provider          string
	addressValidation *AddressValidationService
}

func NewCheckoutCoordinator(store storage.Store, pricing PricingPolicy, payments PaymentProvider, links *CheckoutLinkService, provider string) *CheckoutCoordinator {
	if pricing.Currency == "" {
		pricing = DefaultPricingPolicy()
	}
	if payments == nil {
		payments = NewFakePaymentProvider()
	}
	if provider == "" {
		provider = PaymentProviderName(payments)
	}
	var renderer *RenderService
	if store != nil {
		renderer = NewRenderService(store)
	}
	return &CheckoutCoordinator{
		pricing:  pricing,
		payments: payments,
		store:    store,
		renderer: renderer,
		links:    links,
		provider: strings.TrimSpace(provider),
	}
}

func (c *CheckoutCoordinator) WithAddressValidationService(validation *AddressValidationService) *CheckoutCoordinator {
	c.addressValidation = validation
	return c
}

func (c *CheckoutCoordinator) StartCheckout(ctx context.Context, userID domain.UserID, idempotencyKey string, input DraftInput) (CheckoutReview, error) {
	if c == nil || c.store == nil || c.renderer == nil || c.links == nil || c.provider == "" || userID == "" {
		return CheckoutReview{}, storage.ErrInvalidArgument
	}

	review := BuildSendReview(input, c.pricing)
	if !review.Preview.Complete() {
		return CheckoutReview{}, ErrIncompleteDraft
	}
	recipientValidation, err := c.requireRecipientAddressValidation(ctx, userID, review.Preview.Letter)
	if err != nil {
		return CheckoutReview{}, err
	}
	returnValidation, err := requireCheckoutReturnAddressValidation(ctx, c.store, c.addressValidation, userID)
	if err != nil {
		return CheckoutReview{}, err
	}

	idempotencyKey = strings.TrimSpace(idempotencyKey)
	if idempotencyKey == "" {
		idempotencyKey = DefaultCheckoutIdempotencyKey(userID, review.Preview.Artifact.ContentHash)
	}

	existing, err := c.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
	if err == nil {
		matches, matchErr := checkoutDraftMatchesStoredPayment(ctx, c.store, review, existing)
		if matchErr != nil {
			return CheckoutReview{}, matchErr
		}
		if !matches || existing.AmountCents != review.Quote.Total.Cents {
			return CheckoutReview{}, storage.ErrConflict
		}
		review, err = sendReviewForStoredPayment(ctx, c.store, review, existing)
		if err != nil {
			return CheckoutReview{}, err
		}
		if existing.CheckoutURL == "" {
			checkoutReview, err := c.completeProviderCheckout(ctx, review, existing, returnValidation)
			checkoutReview.RecipientAddressValidation = recipientValidation
			checkoutReview.ReturnAddressValidation = returnValidation.Gate
			return checkoutReview, err
		}
		if _, _, err := syncPaymentAttemptForIntent(ctx, c.store, existing, paymentAttemptSyncOptions{}); err != nil {
			return CheckoutReview{}, err
		}
		checkoutReview := checkoutReviewFromStored(review, existing)
		checkoutReview.RecipientAddressValidation = recipientValidation
		checkoutReview.ReturnAddressValidation = returnValidation.Gate
		c.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
		return checkoutReview, nil
	}
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return CheckoutReview{}, err
	}

	letter := review.Preview.Letter
	letter.UserID = userID
	letter.State = domain.StatePaymentRequired
	letter.RecipientAddressValidationID = recipientValidation.ValidationID
	letter, err = c.store.SaveLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}

	artifact, err := c.renderer.RenderLetter(ctx, letter)
	if err != nil {
		return CheckoutReview{}, err
	}
	review = sendReviewWithRenderedArtifact(review, letter, artifact)

	stored := domain.NewPaymentIntent(userID, letter.ID, artifact.ID, idempotencyKey)
	stored.Provider = c.provider
	stored.ProviderIntentID = pendingCheckoutProviderIntentID(c.provider, userID, idempotencyKey)
	stored.Status = domain.PaymentIntentRequiresAction
	stored.Currency = review.Quote.Total.Currency
	stored.AmountCents = review.Quote.Total.Cents
	stored.ArtifactHash = artifact.ContentHash
	stored.PageCount = review.Quote.PageCount

	stored, err = c.store.CreatePaymentIntent(ctx, stored)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existing, getErr := c.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
			if getErr == nil && existing.ArtifactHash == artifact.ContentHash && existing.AmountCents == review.Quote.Total.Cents {
				review, err = sendReviewForStoredPayment(ctx, c.store, review, existing)
				if err != nil {
					return CheckoutReview{}, err
				}
				if existing.CheckoutURL == "" {
					checkoutReview, err := c.completeProviderCheckout(ctx, review, existing, returnValidation)
					checkoutReview.RecipientAddressValidation = recipientValidation
					checkoutReview.ReturnAddressValidation = returnValidation.Gate
					return checkoutReview, err
				}
				if _, _, err := syncPaymentAttemptForIntent(ctx, c.store, existing, paymentAttemptSyncOptions{}); err != nil {
					return CheckoutReview{}, err
				}
				checkoutReview := checkoutReviewFromStored(review, existing)
				checkoutReview.RecipientAddressValidation = recipientValidation
				checkoutReview.ReturnAddressValidation = returnValidation.Gate
				c.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
				return checkoutReview, nil
			}
		}
		return CheckoutReview{}, err
	}

	checkoutReview, err := c.completeProviderCheckout(ctx, review, stored, returnValidation)
	if err != nil {
		return CheckoutReview{}, err
	}
	checkoutReview.Letter = letter
	checkoutReview.Artifact = artifact
	checkoutReview.RecipientAddressValidation = recipientValidation
	checkoutReview.ReturnAddressValidation = returnValidation.Gate
	return checkoutReview, nil
}

func (c *CheckoutCoordinator) RetryCheckout(ctx context.Context, userID domain.UserID, paymentIntentID domain.PaymentIntentID) (CheckoutReview, error) {
	if c == nil || c.store == nil || c.links == nil || c.provider == "" || userID == "" || paymentIntentID == "" {
		return CheckoutReview{}, storage.ErrInvalidArgument
	}

	previous, err := c.store.GetPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		return CheckoutReview{}, err
	}
	if previous.UserID != userID {
		return CheckoutReview{}, storage.ErrNotFound
	}
	retryable, err := c.retryableAttempt(ctx, previous)
	if err != nil {
		return CheckoutReview{}, err
	}
	if !retryable {
		return CheckoutReview{}, ErrPaymentRetryUnavailable
	}

	letter, err := c.store.GetLetter(ctx, previous.LetterID)
	if err != nil {
		return CheckoutReview{}, err
	}
	artifact, err := c.store.GetRenderedArtifact(ctx, previous.ArtifactID)
	if err != nil {
		return CheckoutReview{}, err
	}
	if letter.UserID != userID || artifact.UserID != userID || artifact.LetterID != letter.ID {
		return CheckoutReview{}, storage.ErrNotFound
	}
	recipientValidation, err := c.requireRecipientAddressValidation(ctx, userID, letter)
	if err != nil {
		return CheckoutReview{}, err
	}
	returnValidation, err := requireCheckoutReturnAddressValidation(ctx, c.store, c.addressValidation, userID)
	if err != nil {
		return CheckoutReview{}, err
	}

	order, previousAttempt, err := syncPaymentAttemptForIntent(ctx, c.store, previous, paymentAttemptSyncOptions{ReturnAddress: returnValidation})
	if err != nil {
		return CheckoutReview{}, err
	}
	if err := c.expireCheckoutLink(ctx, previous.ID); err != nil {
		return CheckoutReview{}, err
	}
	previousAttempt, err = expirePaymentAttemptForRetry(ctx, c.store, previousAttempt)
	if err != nil {
		return CheckoutReview{}, err
	}

	idempotencyKey := DefaultPaymentRetryIdempotencyKey(userID, previous.ID)
	review := retrySendReview(letter, artifact, previous, order.ReceiptEmail)
	if existing, err := c.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey); err == nil {
		if existing.LetterID != previous.LetterID || existing.ArtifactID != previous.ArtifactID || existing.ArtifactHash != previous.ArtifactHash || existing.AmountCents != previous.AmountCents {
			return CheckoutReview{}, storage.ErrConflict
		}
		_, retryAttempt, err := syncPaymentAttemptForIntent(ctx, c.store, existing, paymentAttemptSyncOptions{RetryOfAttemptID: previousAttempt.ID})
		if err != nil {
			return CheckoutReview{}, err
		}
		if _, err := supersedePaymentAttempt(ctx, c.store, previousAttempt, retryAttempt.ID); err != nil {
			return CheckoutReview{}, err
		}
		if existing.CheckoutURL == "" {
			checkoutReview, err := c.completeProviderCheckout(ctx, review, existing, returnValidation)
			checkoutReview.RecipientAddressValidation = recipientValidation
			checkoutReview.ReturnAddressValidation = returnValidation.Gate
			return checkoutReview, err
		}
		checkoutReview := checkoutReviewFromStored(review, existing)
		checkoutReview.Letter = letter
		checkoutReview.Artifact = artifact
		checkoutReview.RecipientAddressValidation = recipientValidation
		checkoutReview.ReturnAddressValidation = returnValidation.Gate
		c.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
		return checkoutReview, nil
	} else if !errors.Is(err, storage.ErrNotFound) {
		return CheckoutReview{}, err
	}

	stored := domain.NewPaymentIntent(userID, previous.LetterID, previous.ArtifactID, idempotencyKey)
	stored.Provider = c.provider
	stored.ProviderIntentID = pendingCheckoutProviderIntentID(c.provider, userID, idempotencyKey)
	stored.Status = domain.PaymentIntentRequiresAction
	stored.Currency = previous.Currency
	stored.AmountCents = previous.AmountCents
	stored.ArtifactHash = previous.ArtifactHash
	stored.PageCount = previous.PageCount

	stored, err = c.store.CreatePaymentIntent(ctx, stored)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existing, getErr := c.store.GetPaymentIntentByIdempotencyKey(ctx, userID, idempotencyKey)
			if getErr == nil && existing.LetterID == previous.LetterID && existing.ArtifactID == previous.ArtifactID && existing.ArtifactHash == previous.ArtifactHash && existing.AmountCents == previous.AmountCents {
				_, retryAttempt, err := syncPaymentAttemptForIntent(ctx, c.store, existing, paymentAttemptSyncOptions{RetryOfAttemptID: previousAttempt.ID})
				if err != nil {
					return CheckoutReview{}, err
				}
				if _, err := supersedePaymentAttempt(ctx, c.store, previousAttempt, retryAttempt.ID); err != nil {
					return CheckoutReview{}, err
				}
				if existing.CheckoutURL == "" {
					checkoutReview, err := c.completeProviderCheckout(ctx, review, existing, returnValidation)
					checkoutReview.RecipientAddressValidation = recipientValidation
					checkoutReview.ReturnAddressValidation = returnValidation.Gate
					return checkoutReview, err
				}
				checkoutReview := checkoutReviewFromStored(review, existing)
				checkoutReview.Letter = letter
				checkoutReview.Artifact = artifact
				checkoutReview.RecipientAddressValidation = recipientValidation
				checkoutReview.ReturnAddressValidation = returnValidation.Gate
				c.attachCheckoutPresentation(ctx, &checkoutReview, existing, time.Time{})
				return checkoutReview, nil
			}
		}
		return CheckoutReview{}, err
	}

	_, retryAttempt, err := syncPaymentAttemptForIntent(ctx, c.store, stored, paymentAttemptSyncOptions{RetryOfAttemptID: previousAttempt.ID})
	if err != nil {
		return CheckoutReview{}, err
	}
	if _, err := supersedePaymentAttempt(ctx, c.store, previousAttempt, retryAttempt.ID); err != nil {
		return CheckoutReview{}, err
	}

	checkoutReview, err := c.completeProviderCheckout(ctx, review, stored, returnValidation)
	if err != nil {
		return CheckoutReview{}, err
	}
	checkoutReview.Letter = letter
	checkoutReview.Artifact = artifact
	checkoutReview.RecipientAddressValidation = recipientValidation
	checkoutReview.ReturnAddressValidation = returnValidation.Gate
	return checkoutReview, nil
}

func (c *CheckoutCoordinator) completeProviderCheckout(ctx context.Context, review SendReview, stored domain.PaymentIntent, returnValidation checkoutReturnAddressSnapshot) (CheckoutReview, error) {
	if _, _, err := syncPaymentAttemptForIntent(ctx, c.store, stored, paymentAttemptSyncOptions{ContactEmail: review.ContactEmail, ReturnAddress: returnValidation}); err != nil {
		return CheckoutReview{}, err
	}
	linkView, err := c.links.CreateOrReuseForPaymentIntent(ctx, stored.UserID, stored.ID, time.Time{})
	if err != nil {
		return CheckoutReview{}, err
	}

	providerIntent, err := c.payments.CreatePaymentIntent(ctx, PaymentIntentRequest{
		Amount:         review.Quote.Total,
		CustomerEmail:  review.ContactEmail,
		IdempotencyKey: stored.IdempotencyKey,
		ArtifactID:     string(stored.ArtifactID),
		ArtifactHash:   stored.ArtifactHash,
		PageCount:      stored.PageCount,
		SuccessURL:     linkView.ShortURL + "/success",
		CancelURL:      linkView.ShortURL + "/cancel",
		PreviewURL:     linkView.ShortURL + "/preview",
	})
	if err != nil {
		return CheckoutReview{}, err
	}
	if providerIntent.Provider != "" && providerIntent.Provider != stored.Provider {
		return CheckoutReview{}, storage.ErrConflict
	}
	providerCheckoutSessionID := strings.TrimSpace(providerIntent.ProviderCheckoutSessionID)
	if providerCheckoutSessionID == "" {
		providerCheckoutSessionID = strings.TrimSpace(providerIntent.ID)
	}

	stored, err = c.store.UpdatePaymentIntentCheckout(
		ctx,
		stored.ID,
		providerIntent.ID,
		providerCheckoutSessionID,
		providerIntent.ProviderPaymentIntentID,
		providerIntent.CheckoutURL,
		domain.PaymentIntentStatus(providerIntent.Status),
		providerIntent.Amount.Currency,
		providerIntent.Amount.Cents,
	)
	if err != nil {
		return CheckoutReview{}, err
	}
	if _, _, err := syncPaymentAttemptForIntent(ctx, c.store, stored, paymentAttemptSyncOptions{ExpiresAt: providerIntent.CheckoutExpiresAt}); err != nil {
		return CheckoutReview{}, err
	}
	if providerCheckoutSessionID != "" {
		if _, err := c.store.UpdateCheckoutLinkProviderSession(ctx, linkView.Link.ID, providerCheckoutSessionID, providerIntent.CheckoutExpiresAt); err != nil {
			return CheckoutReview{}, err
		}
	}

	checkoutReview := checkoutReviewFromStored(review, stored)
	c.attachCheckoutPresentation(ctx, &checkoutReview, stored, providerIntent.CheckoutExpiresAt)
	return checkoutReview, nil
}

func (c *CheckoutCoordinator) attachCheckoutPresentation(ctx context.Context, review *CheckoutReview, stored domain.PaymentIntent, expiresAt time.Time) {
	if review == nil || stored.ID == "" {
		return
	}
	presentation := checkoutPresentationFromIntent(stored)
	if linked, err := c.links.PresentationForPaymentIntent(ctx, stored, expiresAt); err == nil {
		presentation = linked
		review.PaymentIntent.ShortCheckoutURL = linked.ShortCheckoutURL
	}
	review.Presentation = presentation
}

func (c *CheckoutCoordinator) requireRecipientAddressValidation(ctx context.Context, userID domain.UserID, letter domain.Letter) (AddressValidationGateView, error) {
	if c.addressValidation == nil {
		return AddressValidationGateView{}, nil
	}
	input := AddressValidationInput{
		UserID:  userID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    letter.ToName,
		Address: letter.ToAddress,
		Country: "US",
	}
	if letter.RecipientAddressValidationID != "" {
		return c.addressValidation.CheckAndRequireApprovedAddressValidation(ctx, input, letter.RecipientAddressValidationID)
	}
	return c.addressValidation.CheckAndRequireApprovedAddress(ctx, input)
}

func pendingCheckoutProviderIntentID(provider string, userID domain.UserID, idempotencyKey string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(provider) + "\x00" + string(userID) + "\x00" + strings.TrimSpace(idempotencyKey)))
	return "pending_checkout_" + hex.EncodeToString(sum[:16])
}

func (c *CheckoutCoordinator) retryableAttempt(ctx context.Context, intent domain.PaymentIntent) (bool, error) {
	switch intent.Status {
	case domain.PaymentIntentFailed, domain.PaymentIntentCanceled:
		return true, nil
	case domain.PaymentIntentAuthorized, domain.PaymentIntentSucceeded, domain.PaymentIntentProcessing:
		return false, nil
	}

	link, err := c.store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return false, nil
		}
		return false, err
	}
	if link.Status == domain.CheckoutLinkExpired || !time.Now().UTC().Before(link.ExpiresAt) {
		if link.Status != domain.CheckoutLinkExpired {
			if _, updateErr := c.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired); updateErr != nil {
				return false, updateErr
			}
		}
		return true, nil
	}
	return false, nil
}

func (c *CheckoutCoordinator) expireCheckoutLink(ctx context.Context, paymentIntentID domain.PaymentIntentID) error {
	link, err := c.store.GetCheckoutLinkByPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil
		}
		return err
	}
	if link.Status == domain.CheckoutLinkExpired {
		return nil
	}
	_, err = c.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired)
	return err
}

func retrySendReview(letter domain.Letter, artifact domain.RenderedArtifact, previous domain.PaymentIntent, contactEmail string) SendReview {
	rendered := letterrender.Artifact{
		Format:           artifact.Format,
		ContentHash:      artifact.ContentHash,
		PageCount:        artifact.PageCount,
		WrittenPageCount: artifact.CustomerPageCount(),
		ByteCount:        artifact.ByteCount,
		Content:          append([]byte(nil), artifact.Content...),
	}
	return SendReview{
		Preview: DraftPreview{
			Letter:   letter,
			Artifact: rendered,
		},
		Quote: PriceQuote{
			Currency:  previous.Currency,
			PageCount: previous.PageCount,
			Total: Money{
				Currency: previous.Currency,
				Cents:    previous.AmountCents,
			},
		},
		ContactEmail: strings.TrimSpace(contactEmail),
	}
}
