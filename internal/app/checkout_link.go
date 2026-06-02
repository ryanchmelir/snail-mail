package app

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/url"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const (
	defaultCheckoutTokenLength = 16
	defaultCheckoutLinkTTL     = 24 * time.Hour
	checkoutTokenAlphabet      = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"
)

var ErrCheckoutLinkUnavailable = errors.New("checkout link unavailable")

type CheckoutLinkConfig struct {
	Secret        string
	PublicBaseURL string
	TokenLength   int
	Now           func() time.Time
	GenerateNonce func() (string, error)
}

type CheckoutLinkService struct {
	store         storage.Store
	secret        []byte
	publicBaseURL string
	tokenLength   int
	now           func() time.Time
	generateNonce func() (string, error)
}

type CheckoutLinkView struct {
	Link     domain.CheckoutLink
	Token    string
	ShortURL string
}

type CheckoutLinkResolutionState string

const (
	CheckoutLinkResolutionOpen     CheckoutLinkResolutionState = "open"
	CheckoutLinkResolutionRedirect CheckoutLinkResolutionState = "redirect"
	CheckoutLinkResolutionPaid     CheckoutLinkResolutionState = "paid"
	CheckoutLinkResolutionExpired  CheckoutLinkResolutionState = "expired"
	CheckoutLinkResolutionRevoked  CheckoutLinkResolutionState = "revoked"
)

type CheckoutLinkResolution struct {
	Link        domain.CheckoutLink
	Payment     domain.PaymentIntent
	State       CheckoutLinkResolutionState
	RedirectURL string
}

type CheckoutArtifactPreview struct {
	Link     domain.CheckoutLink
	Payment  domain.PaymentIntent
	Artifact domain.RenderedArtifact
}

type CheckoutPresentation struct {
	PaymentIntentID  domain.PaymentIntentID
	Status           PaymentStatusState
	Amount           Money
	ShortCheckoutURL string
	RawProviderURL   string
	ExpiresAt        time.Time
	CanRefresh       bool
	CanRetry         bool
}

func NewCheckoutLinkService(store storage.Store, config CheckoutLinkConfig) *CheckoutLinkService {
	now := config.Now
	if now == nil {
		now = func() time.Time { return time.Now().UTC() }
	}
	tokenLength := config.TokenLength
	if tokenLength <= 0 {
		tokenLength = defaultCheckoutTokenLength
	}
	if tokenLength > 64 {
		tokenLength = 64
	}
	publicBaseURL := strings.TrimRight(strings.TrimSpace(config.PublicBaseURL), "/")
	generateNonce := config.GenerateNonce
	if generateNonce == nil {
		generateNonce = randomCheckoutNonce
	}
	return &CheckoutLinkService{
		store:         store,
		secret:        []byte(config.Secret),
		publicBaseURL: publicBaseURL,
		tokenLength:   tokenLength,
		now:           now,
		generateNonce: generateNonce,
	}
}

func (s *CheckoutLinkService) CreateOrReuseForPaymentIntent(ctx context.Context, userID domain.UserID, paymentIntentID domain.PaymentIntentID, expiresAt time.Time) (CheckoutLinkView, error) {
	if s == nil || s.store == nil || userID == "" || paymentIntentID == "" || len(s.secret) == 0 || s.publicBaseURL == "" {
		return CheckoutLinkView{}, storage.ErrInvalidArgument
	}
	intent, err := s.store.GetPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		return CheckoutLinkView{}, err
	}
	if intent.UserID != userID {
		return CheckoutLinkView{}, storage.ErrNotFound
	}
	return s.createOrReuseForIntent(ctx, intent, expiresAt)
}

func (s *CheckoutLinkService) PresentationForPaymentIntent(ctx context.Context, intent domain.PaymentIntent, expiresAt time.Time) (CheckoutPresentation, error) {
	presentation := checkoutPresentationFromIntent(intent)
	if s == nil || s.store == nil || intent.ID == "" || intent.UserID == "" || intent.CheckoutURL == "" {
		return presentation, nil
	}
	if !presentation.CanRefresh {
		return presentation, nil
	}
	view, err := s.createOrReuseForIntent(ctx, intent, expiresAt)
	if err != nil {
		return presentation, err
	}
	presentation.ShortCheckoutURL = view.ShortURL
	presentation.ExpiresAt = view.Link.ExpiresAt
	return presentation, nil
}

func (s *CheckoutLinkService) PresentationForExistingPaymentIntent(ctx context.Context, intent domain.PaymentIntent, expiresAt time.Time) (CheckoutPresentation, error) {
	presentation := checkoutPresentationFromIntent(intent)
	if s == nil || s.store == nil || intent.ID == "" || intent.UserID == "" || intent.CheckoutURL == "" {
		return presentation, nil
	}
	if !presentation.CanRefresh {
		return presentation, nil
	}
	link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
	if err != nil {
		return presentation, err
	}
	view, err := s.viewForLink(link)
	if err != nil {
		return presentation, err
	}
	presentation.ShortCheckoutURL = view.ShortURL
	presentation.ExpiresAt = link.ExpiresAt
	if !expiresAt.IsZero() {
		presentation.ExpiresAt = expiresAt
	}
	return presentation, nil
}

func (s *CheckoutLinkService) Lookup(ctx context.Context, token string) (CheckoutLinkResolution, error) {
	token = strings.TrimSpace(token)
	if s == nil || s.store == nil || token == "" || len(s.secret) == 0 {
		return CheckoutLinkResolution{}, storage.ErrInvalidArgument
	}

	link, err := s.store.GetCheckoutLinkByTokenHash(ctx, s.TokenHash(token))
	if err != nil {
		return CheckoutLinkResolution{}, err
	}
	intent, err := s.store.GetPaymentIntent(ctx, link.PaymentIntentID)
	if err != nil {
		return CheckoutLinkResolution{}, err
	}

	now := s.now()
	if intent.Status.Paid() {
		if link.Status != domain.CheckoutLinkCompleted {
			if updated, updateErr := s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkCompleted); updateErr == nil {
				link = updated
			}
		}
		return CheckoutLinkResolution{Link: link, Payment: intent, State: CheckoutLinkResolutionPaid}, nil
	}
	if link.Status == domain.CheckoutLinkRevoked {
		return CheckoutLinkResolution{Link: link, Payment: intent, State: CheckoutLinkResolutionRevoked}, nil
	}
	if link.Status == domain.CheckoutLinkExpired || !now.Before(link.ExpiresAt) {
		if link.Status != domain.CheckoutLinkExpired {
			if updated, updateErr := s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired); updateErr == nil {
				link = updated
			}
		}
		return CheckoutLinkResolution{Link: link, Payment: intent, State: CheckoutLinkResolutionExpired}, nil
	}
	if link.Status != domain.CheckoutLinkOpen {
		return CheckoutLinkResolution{Link: link, Payment: intent, State: CheckoutLinkResolutionExpired}, nil
	}
	return CheckoutLinkResolution{Link: link, Payment: intent, State: CheckoutLinkResolutionOpen}, nil
}

func (s *CheckoutLinkService) Resolve(ctx context.Context, token string) (CheckoutLinkResolution, error) {
	resolution, err := s.Lookup(ctx, token)
	if err != nil {
		return CheckoutLinkResolution{}, err
	}
	if resolution.State != CheckoutLinkResolutionOpen {
		return resolution, nil
	}
	if resolution.Payment.CheckoutURL == "" {
		return CheckoutLinkResolution{}, ErrCheckoutLinkUnavailable
	}
	redirectURL, err := url.Parse(resolution.Payment.CheckoutURL)
	if err != nil || redirectURL.Host == "" || (redirectURL.Scheme != "https" && redirectURL.Scheme != "http") {
		return CheckoutLinkResolution{}, ErrCheckoutLinkUnavailable
	}
	link, err := s.store.MarkCheckoutLinkVisited(ctx, resolution.Link.ID)
	if err != nil {
		return CheckoutLinkResolution{}, err
	}
	resolution.Link = link
	resolution.State = CheckoutLinkResolutionRedirect
	resolution.RedirectURL = resolution.Payment.CheckoutURL
	return resolution, nil
}

func (s *CheckoutLinkService) PreviewArtifact(ctx context.Context, token string) (CheckoutArtifactPreview, error) {
	resolution, err := s.Lookup(ctx, token)
	if err != nil {
		return CheckoutArtifactPreview{}, err
	}
	if !s.now().Before(resolution.Link.ExpiresAt) {
		return CheckoutArtifactPreview{}, storage.ErrNotFound
	}
	switch resolution.State {
	case CheckoutLinkResolutionOpen, CheckoutLinkResolutionPaid:
	default:
		return CheckoutArtifactPreview{}, storage.ErrNotFound
	}
	artifact, err := s.store.GetRenderedArtifact(ctx, resolution.Payment.ArtifactID)
	if err != nil {
		return CheckoutArtifactPreview{}, err
	}
	if artifact.ID != resolution.Payment.ArtifactID ||
		artifact.UserID != resolution.Payment.UserID ||
		artifact.LetterID != resolution.Payment.LetterID ||
		(resolution.Payment.ArtifactHash != "" && artifact.ContentHash != resolution.Payment.ArtifactHash) ||
		(resolution.Payment.PageCount > 0 && artifact.PageCount != resolution.Payment.PageCount) {
		return CheckoutArtifactPreview{}, storage.ErrNotFound
	}
	if artifact.Format != render.FormatPDF || len(artifact.Content) == 0 {
		return CheckoutArtifactPreview{}, ErrCheckoutLinkUnavailable
	}
	return CheckoutArtifactPreview{
		Link:     resolution.Link,
		Payment:  resolution.Payment,
		Artifact: artifact.Clone(),
	}, nil
}

func (s *CheckoutLinkService) ExpireForPaymentIntent(ctx context.Context, paymentIntentID domain.PaymentIntentID) error {
	if s == nil || s.store == nil || paymentIntentID == "" {
		return storage.ErrInvalidArgument
	}
	link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, paymentIntentID)
	if err != nil {
		return err
	}
	_, err = s.store.UpdateCheckoutLinkStatus(ctx, link.ID, domain.CheckoutLinkExpired)
	return err
}

func (s *CheckoutLinkService) TokenHash(token string) string {
	mac := hmac.New(sha256.New, s.secret)
	_, _ = mac.Write([]byte(strings.TrimSpace(token)))
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *CheckoutLinkService) createOrReuseForIntent(ctx context.Context, intent domain.PaymentIntent, expiresAt time.Time) (CheckoutLinkView, error) {
	if s == nil || s.store == nil || len(s.secret) == 0 || s.publicBaseURL == "" || intent.ID == "" || intent.UserID == "" {
		return CheckoutLinkView{}, storage.ErrInvalidArgument
	}
	if link, err := s.store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID); err == nil {
		return s.viewForLink(link)
	} else if !errors.Is(err, storage.ErrNotFound) {
		return CheckoutLinkView{}, err
	}

	nonce, err := s.generateNonce()
	if err != nil {
		return CheckoutLinkView{}, err
	}
	token, err := s.tokenFromNonce(nonce)
	if err != nil {
		return CheckoutLinkView{}, err
	}
	providerCheckoutSessionID := strings.TrimSpace(intent.ProviderCheckoutSessionID)
	if providerCheckoutSessionID == "" && !strings.HasPrefix(strings.TrimSpace(intent.ProviderIntentID), "pending_checkout_") {
		providerCheckoutSessionID = strings.TrimSpace(intent.ProviderIntentID)
	}
	if expiresAt.IsZero() {
		if intent.CreatedAt.IsZero() {
			expiresAt = s.now().Add(defaultCheckoutLinkTTL)
		} else {
			expiresAt = intent.CreatedAt.Add(defaultCheckoutLinkTTL)
		}
	}

	link := domain.NewCheckoutLink(
		intent.UserID,
		intent.ID,
		intent.Provider,
		providerCheckoutSessionID,
		s.TokenHash(token),
		nonce,
		expiresAt,
	)
	link, err = s.store.CreateCheckoutLink(ctx, link)
	if err != nil {
		if errors.Is(err, storage.ErrConflict) {
			existing, getErr := s.store.GetCheckoutLinkByPaymentIntent(ctx, intent.ID)
			if getErr == nil {
				return s.viewForLink(existing)
			}
		}
		return CheckoutLinkView{}, err
	}
	return CheckoutLinkView{Link: link, Token: token, ShortURL: s.shortURL(token)}, nil
}

func (s *CheckoutLinkService) viewForLink(link domain.CheckoutLink) (CheckoutLinkView, error) {
	token, err := s.tokenFromNonce(link.TokenNonce)
	if err != nil {
		return CheckoutLinkView{}, err
	}
	return CheckoutLinkView{Link: link, Token: token, ShortURL: s.shortURL(token)}, nil
}

func (s *CheckoutLinkService) tokenFromNonce(nonce string) (string, error) {
	nonce = strings.TrimSpace(nonce)
	if nonce == "" || len(s.secret) == 0 {
		return "", storage.ErrInvalidArgument
	}
	out := make([]byte, 0, s.tokenLength)
	for counter := byte(0); len(out) < s.tokenLength; counter++ {
		mac := hmac.New(sha256.New, s.secret)
		_, _ = mac.Write([]byte(nonce))
		_, _ = mac.Write([]byte{counter})
		sum := mac.Sum(nil)
		for _, b := range sum {
			if b >= 248 {
				continue
			}
			out = append(out, checkoutTokenAlphabet[int(b)%len(checkoutTokenAlphabet)])
			if len(out) == s.tokenLength {
				break
			}
		}
	}
	return string(out), nil
}

func (s *CheckoutLinkService) shortURL(token string) string {
	return s.publicBaseURL + "/pay/" + token
}

func randomCheckoutNonce() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(b[:]), nil
}

func checkoutPresentationFromIntent(intent domain.PaymentIntent) CheckoutPresentation {
	state := paymentStatusState(intent.Status)
	return CheckoutPresentation{
		PaymentIntentID: intent.ID,
		Status:          state,
		Amount:          Money{Currency: intent.Currency, Cents: intent.AmountCents},
		RawProviderURL:  intent.CheckoutURL,
		CanRefresh:      state == PaymentStatusWaiting || state == PaymentStatusProcessing,
		CanRetry:        state == PaymentStatusFailed || state == PaymentStatusCanceled,
	}
}
