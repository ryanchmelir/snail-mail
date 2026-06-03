package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/web"
)

const defaultMaxWebhookBodyBytes int64 = 1 << 20
const defaultCheckoutRateLimit = 60

type Options struct {
	StripeWebhookSecret          string
	StripeNow                    func() time.Time
	LobWebhookSecret             string
	LobNow                       func() time.Time
	MaxWebhookBodyBytes          int64
	PublicBaseURL                string
	CheckoutLinkSecret           string
	CheckoutLinks                *app.CheckoutLinkService
	PaymentReadModel             app.PaymentReadModel
	CheckoutRateLimit            int
	CheckoutRateWindow           time.Duration
	FulfillmentProvider          app.FulfillmentProvider
	FulfillmentService           *app.FulfillmentService
	FulfillmentAlertWebhookToken string
}

func NewHandler(store storage.Store, opts Options) http.Handler {
	checkoutLinks := opts.CheckoutLinks
	if checkoutLinks == nil && store != nil && opts.CheckoutLinkSecret != "" && opts.PublicBaseURL != "" {
		checkoutLinks = app.NewCheckoutLinkService(store, app.CheckoutLinkConfig{
			Secret:        opts.CheckoutLinkSecret,
			PublicBaseURL: opts.PublicBaseURL,
		})
	}
	fulfillmentService := opts.FulfillmentService
	if fulfillmentService == nil && store != nil && opts.FulfillmentProvider != nil {
		fulfillmentService = app.NewFulfillmentService(store, opts.FulfillmentProvider)
	}
	server := &server{
		store:              store,
		opts:               opts,
		checkoutLinks:      checkoutLinks,
		fulfillmentService: fulfillmentService,
	}
	if server.opts.MaxWebhookBodyBytes == 0 {
		server.opts.MaxWebhookBodyBytes = defaultMaxWebhookBodyBytes
	}
	if server.opts.CheckoutRateLimit == 0 {
		server.opts.CheckoutRateLimit = defaultCheckoutRateLimit
	}
	if server.opts.CheckoutRateWindow == 0 {
		server.opts.CheckoutRateWindow = time.Minute
	}
	server.checkoutRate = newCheckoutRateLimiter(server.opts.CheckoutRateLimit, server.opts.CheckoutRateWindow)

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.healthz)
	mux.HandleFunc("GET /pay/{token}", server.checkoutRedirect)
	mux.HandleFunc("GET /pay/{token}/preview", server.checkoutPreview)
	mux.HandleFunc("GET /pay/{token}/success", server.checkoutSuccess)
	mux.HandleFunc("GET /pay/{token}/cancel", server.checkoutCancel)
	mux.HandleFunc("GET /payments/stripe/success", server.stripePaymentSuccess)
	mux.HandleFunc("GET /payments/stripe/cancel", server.stripePaymentCancel)
	mux.HandleFunc("POST /webhooks/stripe", server.stripeWebhook)
	mux.HandleFunc("POST /webhooks/lob", server.lobWebhook)
	mux.HandleFunc("POST /internal/fulfillment-alerts/staging-sink", server.fulfillmentAlertStagingSink)
	web.RegisterPublicRoutes(mux)
	return mux
}

type server struct {
	store              storage.Store
	opts               Options
	checkoutLinks      *app.CheckoutLinkService
	fulfillmentService *app.FulfillmentService
	checkoutRate       *checkoutRateLimiter
}

type checkoutPageContext int

const (
	checkoutPageRedirect checkoutPageContext = iota
	checkoutPageSuccess
	checkoutPageCancel
)

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *server) stripePaymentSuccess(w http.ResponseWriter, _ *http.Request) {
	setCheckoutNoStore(w)
	writeCheckoutPage(w, http.StatusOK, "Payment Received", "Your payment was received. You can return to the terminal.")
}

func (s *server) stripePaymentCancel(w http.ResponseWriter, _ *http.Request) {
	setCheckoutNoStore(w)
	writeCheckoutPage(w, http.StatusOK, "Payment Canceled", "Your letter was not sent. You can return to the terminal.")
}

func (s *server) checkoutRedirect(w http.ResponseWriter, r *http.Request) {
	setCheckoutNoStore(w)
	token := strings.TrimSpace(r.PathValue("token"))
	if !s.allowCheckoutRequest(r, token) {
		writeCheckoutPage(w, http.StatusTooManyRequests, "Try Again Soon", "This checkout link is receiving too many requests. Wait a moment and try again.")
		return
	}
	if s.checkoutLinks == nil {
		writeCheckoutPage(w, http.StatusServiceUnavailable, "Checkout Unavailable", "Checkout links are temporarily unavailable. Return to the terminal to continue.")
		return
	}

	resolution, err := s.checkoutLinks.Lookup(r.Context(), token)
	if err != nil {
		s.writeCheckoutResolutionError(w, err)
		return
	}
	if s.writeCheckoutResolutionPage(r.Context(), w, resolution, checkoutPageRedirect) {
		return
	}

	resolution, err = s.checkoutLinks.Resolve(r.Context(), token)
	if err != nil {
		s.writeCheckoutResolutionError(w, err)
		return
	}
	switch resolution.State {
	case app.CheckoutLinkResolutionRedirect:
		w.Header().Set("Location", resolution.RedirectURL)
		w.WriteHeader(http.StatusSeeOther)
	case app.CheckoutLinkResolutionPaid:
		writeCheckoutPage(w, http.StatusOK, "Payment Received", "This checkout is already paid. You can return to the terminal.")
	case app.CheckoutLinkResolutionRevoked, app.CheckoutLinkResolutionExpired:
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Expired", "This checkout link is expired or unavailable. Return to the terminal to continue.")
	default:
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Unavailable", "This checkout link is expired or unavailable. Return to the terminal to continue.")
	}
}

func (s *server) checkoutSuccess(w http.ResponseWriter, r *http.Request) {
	setCheckoutNoStore(w)
	resolution, err := s.lookupCheckoutReturn(r)
	if err != nil {
		s.writeCheckoutResolutionError(w, err)
		return
	}
	if s.writeCheckoutResolutionPage(r.Context(), w, resolution, checkoutPageSuccess) {
		return
	}
	writeCheckoutPage(w, http.StatusOK, "Checking Payment", "Payment is being verified. Return to the terminal and press r to refresh.")
}

func (s *server) checkoutCancel(w http.ResponseWriter, r *http.Request) {
	setCheckoutNoStore(w)
	resolution, err := s.lookupCheckoutReturn(r)
	if err != nil {
		s.writeCheckoutResolutionError(w, err)
		return
	}
	if s.writeCheckoutResolutionPage(r.Context(), w, resolution, checkoutPageCancel) {
		return
	}
	writeCheckoutPage(w, http.StatusOK, "Payment Canceled", "Your letter was not sent. Return to the terminal to continue.")
}

func (s *server) checkoutPreview(w http.ResponseWriter, r *http.Request) {
	setCheckoutNoStore(w)
	token := strings.TrimSpace(r.PathValue("token"))
	if !s.allowCheckoutRequest(r, token) {
		writeCheckoutPage(w, http.StatusTooManyRequests, "Try Again Soon", "This preview link is receiving too many requests. Wait a moment and try again.")
		return
	}
	if s.checkoutLinks == nil {
		writeCheckoutPage(w, http.StatusServiceUnavailable, "Preview Unavailable", "PDF previews are temporarily unavailable. Return to the terminal to continue.")
		return
	}
	preview, err := s.checkoutLinks.PreviewArtifact(r.Context(), token)
	if err != nil {
		writeCheckoutPage(w, http.StatusGone, "PDF Preview Unavailable", "This preview link is expired or unavailable. Return to the terminal to continue.")
		return
	}
	writeCheckoutPDFPreview(w, preview.Artifact.Content)
}

func (s *server) lookupCheckoutReturn(r *http.Request) (app.CheckoutLinkResolution, error) {
	if s.checkoutLinks == nil {
		return app.CheckoutLinkResolution{}, storage.ErrInvalidArgument
	}
	return s.checkoutLinks.Lookup(r.Context(), r.PathValue("token"))
}

func (s *server) writeCheckoutResolutionPage(ctx context.Context, w http.ResponseWriter, resolution app.CheckoutLinkResolution, pageContext checkoutPageContext) bool {
	if view, ok := s.checkoutStatusView(ctx, resolution); ok {
		if writeCheckoutStatusPage(w, view, pageContext) {
			return true
		}
	}

	switch resolution.State {
	case app.CheckoutLinkResolutionPaid:
		writeCheckoutPage(w, http.StatusOK, "Payment Received", "This checkout is already paid. You can return to the terminal.")
		return true
	case app.CheckoutLinkResolutionRevoked, app.CheckoutLinkResolutionExpired:
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Expired", "This checkout link is expired or unavailable. Return to the terminal to continue.")
		return true
	default:
		return false
	}
}

func (s *server) checkoutStatusView(ctx context.Context, resolution app.CheckoutLinkResolution) (app.PaymentStatusView, bool) {
	if s.store == nil || resolution.Payment.ID == "" {
		return app.PaymentStatusView{}, false
	}
	view, err := app.NewPaymentStatusServiceWithCheckoutLinks(s.store, s.checkoutLinks).
		WithReadModel(s.opts.PaymentReadModel).
		GetPayment(ctx, resolution.Payment.ID)
	if err != nil {
		return app.PaymentStatusView{}, false
	}
	return view, true
}

func writeCheckoutStatusPage(w http.ResponseWriter, view app.PaymentStatusView, pageContext checkoutPageContext) bool {
	if view.Paid || view.AttemptHistory.Paid {
		writeCheckoutPage(w, http.StatusOK, "Payment Received", "Your payment was received. You can return to the terminal.")
		return true
	}

	state := view.Attempt.State
	if state == "" {
		state = checkoutAttemptStateFromPayment(view.State)
	}
	switch state {
	case app.CheckoutAttemptOpen:
		switch pageContext {
		case checkoutPageSuccess:
			writeCheckoutPage(w, http.StatusOK, "Checking Payment", "Payment is being verified. Return to the terminal and press r to refresh.")
			return true
		case checkoutPageCancel:
			writeCheckoutPage(w, http.StatusOK, "Payment Canceled", "Your letter was not sent. Return to the terminal to continue.")
			return true
		default:
			return false
		}
	case app.CheckoutAttemptProcessing:
		writeCheckoutPage(w, http.StatusOK, "Payment Processing", "Payment is still processing. Return to the terminal and press r to refresh.")
		return true
	case app.CheckoutAttemptFailed:
		writeCheckoutPage(w, http.StatusOK, "Payment Failed", "The provider could not complete this payment. Return to the terminal to retry.")
		return true
	case app.CheckoutAttemptCanceled:
		writeCheckoutPage(w, http.StatusOK, "Payment Canceled", "This checkout was canceled. Return to the terminal to retry.")
		return true
	case app.CheckoutAttemptExpired:
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Expired", "This checkout link is expired or unavailable. Return to the terminal to continue.")
		return true
	case app.CheckoutAttemptSuperseded:
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Superseded", "A newer checkout link exists for this letter. Return to the terminal to continue.")
		return true
	default:
		return false
	}
}

func checkoutAttemptStateFromPayment(state app.PaymentStatusState) app.CheckoutAttemptState {
	switch state {
	case app.PaymentStatusPaid:
		return app.CheckoutAttemptPaid
	case app.PaymentStatusProcessing:
		return app.CheckoutAttemptProcessing
	case app.PaymentStatusFailed:
		return app.CheckoutAttemptFailed
	case app.PaymentStatusCanceled:
		return app.CheckoutAttemptCanceled
	case app.PaymentStatusExpired:
		return app.CheckoutAttemptExpired
	case app.PaymentStatusSuperseded:
		return app.CheckoutAttemptSuperseded
	default:
		return app.CheckoutAttemptOpen
	}
}

func (s *server) writeCheckoutResolutionError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, storage.ErrInvalidArgument), errors.Is(err, storage.ErrNotFound):
		writeCheckoutPage(w, http.StatusGone, "Checkout Link Expired", "This checkout link is expired or unavailable. Return to the terminal to continue.")
	case errors.Is(err, app.ErrCheckoutLinkUnavailable):
		writeCheckoutPage(w, http.StatusBadGateway, "Checkout Unavailable", "Checkout is temporarily unavailable. Return to the terminal to continue.")
	default:
		writeCheckoutPage(w, http.StatusInternalServerError, "Checkout Unavailable", "Checkout is temporarily unavailable. Return to the terminal to continue.")
	}
}

func (s *server) allowCheckoutRequest(r *http.Request, token string) bool {
	if s.checkoutRate == nil {
		return true
	}
	return s.checkoutRate.allow(checkoutRateKey(r, token))
}

func (s *server) stripeWebhook(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeError(w, http.StatusInternalServerError, "storage unavailable")
		return
	}
	if s.opts.StripeWebhookSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "stripe webhook secret not configured")
		return
	}

	body, err := readLimitedBody(w, r, s.opts.MaxWebhookBodyBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook body")
		return
	}

	decoder := app.StripeWebhookDecoder{
		Verifier: app.StripeWebhookVerifier{
			Secret: s.opts.StripeWebhookSecret,
			Now:    s.opts.StripeNow,
		},
	}
	result, err := app.NewPaymentWebhookService(s.store).
		WithFulfillmentService(s.fulfillmentService).
		IngestPayload(r.Context(), body, r.Header.Get("Stripe-Signature"), decoder)
	if err != nil {
		if errors.Is(err, app.ErrWebhookEventUnsupported) {
			writeJSON(w, http.StatusOK, stripeWebhookResponse{
				Received:     true,
				Ignored:      true,
				IgnoreReason: "unsupported_event",
			})
			return
		}
		writeError(w, webhookStatus(err), err.Error())
		return
	}

	writeJSON(w, http.StatusOK, stripeWebhookResponse{
		Received:        true,
		Duplicate:       result.Duplicate,
		PaymentIntentID: string(result.PaymentIntent.ID),
		LetterID:        string(result.PaymentIntent.LetterID),
		Status:          string(result.PaymentIntent.Status),
	})
}

func (s *server) lobWebhook(w http.ResponseWriter, r *http.Request) {
	if s.store == nil {
		writeError(w, http.StatusInternalServerError, "storage unavailable")
		return
	}
	if s.opts.LobWebhookSecret == "" {
		writeError(w, http.StatusServiceUnavailable, "lob webhook secret not configured")
		return
	}

	body, err := readLimitedBody(w, r, s.opts.MaxWebhookBodyBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook body")
		return
	}

	provider := app.NewLobFulfillmentProvider(app.LobConfig{
		WebhookSecret: s.opts.LobWebhookSecret,
		Now:           s.opts.LobNow,
	})
	event, err := provider.ParseWebhook(r.Context(), body, r.Header)
	if err != nil {
		if errors.Is(err, app.ErrWebhookEventUnsupported) {
			writeJSON(w, http.StatusOK, fulfillmentWebhookResponse{
				Received:     true,
				Ignored:      true,
				IgnoreReason: "unsupported_event",
			})
			return
		}
		writeError(w, webhookStatus(err), err.Error())
		return
	}

	result, err := app.NewFulfillmentService(s.store, provider).IngestProviderEvent(r.Context(), event)
	if err != nil {
		writeError(w, webhookStatus(err), err.Error())
		return
	}
	writeJSON(w, http.StatusOK, fulfillmentWebhookResponse{
		Received:             true,
		Duplicate:            result.Duplicate,
		SubmissionID:         string(result.Submission.ID),
		LetterID:             string(result.Submission.LetterID),
		ProviderSubmissionID: result.Submission.ProviderSubmissionID,
		Status:               string(result.Submission.Status),
	})
}

func (s *server) fulfillmentAlertStagingSink(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(s.opts.FulfillmentAlertWebhookToken)
	if token == "" {
		writeError(w, http.StatusServiceUnavailable, "fulfillment alert webhook token not configured")
		return
	}
	if !bearerTokenMatches(r.Header.Get("Authorization"), token) {
		w.Header().Set("WWW-Authenticate", "Bearer")
		writeError(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	body, err := readLimitedBody(w, r, s.opts.MaxWebhookBodyBytes)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook body")
		return
	}
	var payload fulfillmentAlertStagingSinkPayload
	if err := json.Unmarshal(body, &payload); err != nil {
		writeError(w, http.StatusBadRequest, "invalid webhook json")
		return
	}
	if strings.TrimSpace(payload.Code) == "" || strings.TrimSpace(payload.Severity) == "" {
		writeError(w, http.StatusBadRequest, "invalid fulfillment alert payload")
		return
	}

	log.Printf(
		"fulfillment alert webhook received owner=%s source=%s code=%s severity=%s count=%d consecutive_runs=%d started_at=%s finished_at=%s",
		safeAlertLogValue(payload.Owner),
		safeAlertLogValue(payload.Source),
		safeAlertLogValue(payload.Code),
		safeAlertLogValue(payload.Severity),
		payload.Count,
		payload.ConsecutiveRuns,
		safeAlertLogValue(payload.StartedAt),
		safeAlertLogValue(payload.FinishedAt),
	)
	writeJSON(w, http.StatusAccepted, fulfillmentAlertStagingSinkResponse{
		Received: true,
		Code:     payload.Code,
		Severity: payload.Severity,
	})
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
}

func bearerTokenMatches(header string, token string) bool {
	header = strings.TrimSpace(header)
	token = strings.TrimSpace(token)
	if header == "" || token == "" {
		return false
	}
	return subtle.ConstantTimeCompare([]byte(header), []byte("Bearer "+token)) == 1
}

func safeAlertLogValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	value = strings.Join(strings.Fields(value), "_")
	runes := []rune(value)
	if len(runes) > 120 {
		value = string(runes[:120]) + "..."
	}
	return value
}

func webhookStatus(err error) int {
	switch {
	case errors.Is(err, app.ErrWebhookSignatureInvalid), errors.Is(err, storage.ErrInvalidArgument):
		return http.StatusBadRequest
	case errors.Is(err, storage.ErrNotFound):
		return http.StatusNotFound
	case errors.Is(err, storage.ErrConflict):
		return http.StatusConflict
	default:
		return http.StatusInternalServerError
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, message string) {
	writeJSON(w, status, errorResponse{Error: message})
}

func setCheckoutNoStore(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Robots-Tag", "noindex, nofollow, noarchive")
	w.Header().Set("Referrer-Policy", "no-referrer")
	w.Header().Set("X-Content-Type-Options", "nosniff")
}

func writeCheckoutPDFPreview(w http.ResponseWriter, content []byte) {
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `inline; filename="stamps-letter-preview.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(content)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(content)
}

func writeCheckoutPage(w http.ResponseWriter, status int, title string, message string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	escapedTitle := html.EscapeString(title)
	escapedMessage := html.EscapeString(message)
	_, _ = w.Write([]byte(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <meta name="viewport" content="width=device-width, initial-scale=1">
  <meta name="color-scheme" content="dark">
  <meta name="theme-color" content="#050505">
  <link rel="icon" href="/favicon.ico" sizes="any">
  <link rel="icon" href="/favicon.svg" type="image/svg+xml">
  <link rel="apple-touch-icon" href="/apple-touch-icon.png">
  <link rel="manifest" href="/site.webmanifest">
  <title>` + escapedTitle + ` - stamps.sh</title>
  <style>
    :root {
      color-scheme: dark;
      --bg: #050505;
      --fg: #f7f2e8;
      --muted: #9c9488;
      --line: #24211d;
      --accent: #e5483e;
      --accent-dark: #b7352d;
    }

    * {
      box-sizing: border-box;
    }

    html {
      background: var(--bg);
    }

    body {
      margin: 0;
      min-height: 100vh;
      display: grid;
      place-items: center;
      background: var(--bg);
      color: var(--fg);
      font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, "Liberation Mono", monospace;
      line-height: 1.55;
      letter-spacing: 0;
    }

    main {
      width: min(100%, 38rem);
      padding: clamp(1.25rem, 5vw, 2rem);
    }

    .command {
      color: var(--fg);
      display: inline-flex;
      align-items: baseline;
      gap: 0.12ch;
      font-size: clamp(1.25rem, 5vw, 2.15rem);
      font-weight: 700;
      line-height: 1;
      margin-bottom: clamp(2.5rem, 12vh, 5.5rem);
      overflow-wrap: anywhere;
    }

    .cursor {
      width: 0.64ch;
      height: 0.92em;
      background: var(--accent);
      display: inline-block;
      transform: translateY(0.1em);
    }

    .label {
      color: var(--accent);
      font-size: 0.85rem;
      margin: 0 0 0.7rem;
    }

    h1 {
      margin: 0 0 0.85rem;
      font-size: clamp(1.55rem, 5vw, 2rem);
      line-height: 1.15;
      font-weight: 700;
    }

    p {
      max-width: 34rem;
      margin: 0;
      color: var(--muted);
      font-size: 1rem;
    }

    .panel {
      border-top: 1px solid var(--line);
      padding-top: 1.35rem;
    }

    .status {
      color: var(--fg);
    }
  </style>
</head>
<body>
  <main>
    <div class="command" aria-label="ssh stamps.sh"><span>$ ssh stamps.sh</span><span class="cursor" aria-hidden="true"></span></div>
    <div class="panel">
      <p class="label">checkout return</p>
      <h1><span class="status">` + escapedTitle + `</span></h1>
      <p>` + escapedMessage + `</p>
    </div>
  </main>
</body>
</html>
`))
}

type checkoutRateLimiter struct {
	mu     sync.Mutex
	now    func() time.Time
	limit  int
	window time.Duration
	hits   map[string]checkoutRateBucket
}

type checkoutRateBucket struct {
	ResetAt time.Time
	Count   int
}

func newCheckoutRateLimiter(limit int, window time.Duration) *checkoutRateLimiter {
	if window <= 0 {
		window = time.Minute
	}
	return &checkoutRateLimiter{
		now:    func() time.Time { return time.Now().UTC() },
		limit:  limit,
		window: window,
		hits:   make(map[string]checkoutRateBucket),
	}
}

func (l *checkoutRateLimiter) allow(key string) bool {
	if l == nil || l.limit <= 0 {
		return true
	}
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()

	bucket, ok := l.hits[key]
	if !ok || !now.Before(bucket.ResetAt) {
		l.hits[key] = checkoutRateBucket{ResetAt: now.Add(l.window), Count: 1}
		return true
	}
	if bucket.Count >= l.limit {
		return false
	}
	bucket.Count++
	l.hits[key] = bucket
	return true
}

func checkoutRateKey(r *http.Request, token string) string {
	host := strings.TrimSpace(r.RemoteAddr)
	if parsedHost, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		host = parsedHost
	}
	prefix := strings.TrimSpace(token)
	if len(prefix) > 8 {
		prefix = prefix[:8]
	}
	return host + "\x00" + prefix
}

type stripeWebhookResponse struct {
	Received        bool   `json:"received"`
	Duplicate       bool   `json:"duplicate"`
	Ignored         bool   `json:"ignored,omitempty"`
	IgnoreReason    string `json:"ignore_reason,omitempty"`
	PaymentIntentID string `json:"payment_intent_id"`
	LetterID        string `json:"letter_id"`
	Status          string `json:"status"`
}

type fulfillmentWebhookResponse struct {
	Received             bool   `json:"received"`
	Duplicate            bool   `json:"duplicate"`
	Ignored              bool   `json:"ignored,omitempty"`
	IgnoreReason         string `json:"ignore_reason,omitempty"`
	SubmissionID         string `json:"submission_id"`
	LetterID             string `json:"letter_id"`
	ProviderSubmissionID string `json:"provider_submission_id"`
	Status               string `json:"status"`
}

type fulfillmentAlertStagingSinkPayload struct {
	Owner           string `json:"owner"`
	Source          string `json:"source"`
	Code            string `json:"code"`
	Severity        string `json:"severity"`
	Count           int    `json:"count"`
	ConsecutiveRuns int    `json:"consecutive_runs"`
	Message         string `json:"message"`
	StartedAt       string `json:"started_at"`
	FinishedAt      string `json:"finished_at"`
}

type fulfillmentAlertStagingSinkResponse struct {
	Received bool   `json:"received"`
	Code     string `json:"code"`
	Severity string `json:"severity"`
}

type errorResponse struct {
	Error string `json:"error"`
}
