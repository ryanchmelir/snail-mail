package api

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

const defaultMaxWebhookBodyBytes int64 = 1 << 20

type Options struct {
	StripeWebhookSecret string
	StripeNow           func() time.Time
	MaxWebhookBodyBytes int64
}

func NewHandler(store storage.Store, opts Options) http.Handler {
	server := &server{
		store: store,
		opts:  opts,
	}
	if server.opts.MaxWebhookBodyBytes == 0 {
		server.opts.MaxWebhookBodyBytes = defaultMaxWebhookBodyBytes
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", server.healthz)
	mux.HandleFunc("GET /payments/stripe/success", server.stripePaymentSuccess)
	mux.HandleFunc("GET /payments/stripe/cancel", server.stripePaymentCancel)
	mux.HandleFunc("POST /webhooks/stripe", server.stripeWebhook)
	return mux
}

type server struct {
	store storage.Store
	opts  Options
}

func (s *server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("ok\n"))
}

func (s *server) stripePaymentSuccess(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Payment received. You can return to the terminal.\n"))
}

func (s *server) stripePaymentCancel(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	_, _ = w.Write([]byte("Payment canceled. You can return to the terminal.\n"))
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
	result, err := app.NewPaymentWebhookService(s.store).IngestPayload(r.Context(), body, r.Header.Get("Stripe-Signature"), decoder)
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

func readLimitedBody(w http.ResponseWriter, r *http.Request, maxBytes int64) ([]byte, error) {
	defer r.Body.Close()
	return io.ReadAll(http.MaxBytesReader(w, r.Body, maxBytes))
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

type stripeWebhookResponse struct {
	Received        bool   `json:"received"`
	Duplicate       bool   `json:"duplicate"`
	Ignored         bool   `json:"ignored,omitempty"`
	IgnoreReason    string `json:"ignore_reason,omitempty"`
	PaymentIntentID string `json:"payment_intent_id"`
	LetterID        string `json:"letter_id"`
	Status          string `json:"status"`
}

type errorResponse struct {
	Error string `json:"error"`
}
