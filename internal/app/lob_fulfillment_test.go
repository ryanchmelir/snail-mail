package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

func TestLobFulfillmentProviderSubmitsLetterWithIdempotencyAndAuth(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodPost || r.URL.Path != "/v1/letters" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "test_lob_key" || password != "" {
			t.Fatalf("basic auth = %q/%q/%v", username, password, ok)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "fulfill-key" {
			t.Fatalf("idempotency key = %q", got)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("to[name]"); got != "Grace Hopper" {
			t.Fatalf("to name = %q", got)
		}
		if got := r.FormValue("to[address_city]"); got != "Arlington" {
			t.Fatalf("to city = %q", got)
		}
		if got := r.FormValue("from[name]"); got != "Ada Lovelace" {
			t.Fatalf("from name = %q", got)
		}
		if got := r.FormValue("from[address_zip]"); got != "10009" {
			t.Fatalf("from zip = %q", got)
		}
		if got := r.FormValue("address_placement"); got != "top_first_page" {
			t.Fatalf("address placement = %q", got)
		}
		if got := r.FormValue("metadata[rendered_artifact_id]"); got != "artifact_1" {
			t.Fatalf("artifact metadata = %q", got)
		}
		if got := r.FormValue("metadata[mailpiece_page_count]"); got != "2" {
			t.Fatalf("mailpiece page count metadata = %q", got)
		}
		if got := r.FormValue("metadata[written_page_count]"); got != "1" {
			t.Fatalf("written page count metadata = %q", got)
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 1 || files[0].Filename != "letter.pdf" {
			t.Fatalf("file uploads = %#v", files)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_123","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:        "test_lob_key",
		BaseURL:       server.URL,
		ReturnName:    "Snail Mail",
		ReturnAddress: domain.NewAddress("1 Return Way\nNew York, NY 10001"),
	})
	submission, err := provider.SubmitLetter(context.Background(), lobFulfillmentRequest())
	if err != nil {
		t.Fatalf("submit letter: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if submission.ProviderSubmissionID != "ltr_lob_123" || submission.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("submission = %#v", submission)
	}
}

func TestLobFulfillmentProviderAcceptsCanonicalLastLineWithoutComma(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("to[address_city]"); got != "New York" {
			t.Fatalf("to city = %q", got)
		}
		if got := r.FormValue("to[address_state]"); got != "NY" {
			t.Fatalf("to state = %q", got)
		}
		if got := r.FormValue("from[address_city]"); got != "San Francisco" {
			t.Fatalf("from city = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_canonical","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	request := lobFulfillmentRequest()
	request.ToAddress = domain.NewAddress("123 Main St\nNew York NY 10001")
	request.FromAddress = domain.NewAddress("9 Request Way\nSan Francisco CA 94105")
	submission, err := provider.SubmitLetter(context.Background(), request)
	if err != nil {
		t.Fatalf("submit letter: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if submission.ProviderSubmissionID != "ltr_lob_canonical" || submission.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("submission = %#v", submission)
	}
}

func TestLobFulfillmentProviderAcceptsOneLineCommaSeparatedUSAddress(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("from[address_line1]"); got != "987 Return Rd" {
			t.Fatalf("from line1 = %q", got)
		}
		if got := r.FormValue("from[address_city]"); got != "Arlington" {
			t.Fatalf("from city = %q", got)
		}
		if got := r.FormValue("from[address_state]"); got != "VA" {
			t.Fatalf("from state = %q", got)
		}
		if got := r.FormValue("from[address_zip]"); got != "22201" {
			t.Fatalf("from zip = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_one_line","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	request := lobFulfillmentRequest()
	request.FromAddress = domain.NewAddress("987 Return Rd, Arlington, VA 22201")
	submission, err := provider.SubmitLetter(context.Background(), request)
	if err != nil {
		t.Fatalf("submit letter: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if submission.ProviderSubmissionID != "ltr_lob_one_line" || submission.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("submission = %#v", submission)
	}
}

func TestLobFulfillmentProviderReportsRecipientAddressParseBeforeRequest(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	request := lobFulfillmentRequest()
	request.ToAddress = domain.NewAddress("123 Main St\nAddress Parser Cannot Split This")
	_, err := provider.SubmitLetter(context.Background(), request)
	if !errors.Is(err, ErrLobAddressInvalid) || !errors.Is(err, storage.ErrInvalidArgument) {
		t.Fatalf("error = %v, want ErrLobAddressInvalid and ErrInvalidArgument", err)
	}
	if !strings.Contains(err.Error(), "lob recipient address invalid") ||
		!strings.Contains(err.Error(), "last line") {
		t.Fatalf("error = %v, want recipient address parse context", err)
	}
	if sawRequest {
		t.Fatal("test server saw request for pre-request parse failure")
	}
}

func TestVerifyLobTestSubmissionUsesTestKeyAndSyntheticLetter(t *testing.T) {
	now := time.Date(2026, 5, 29, 15, 4, 5, 0, time.UTC)
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodPost || r.URL.Path != "/v1/letters" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "test_lob_key" || password != "" {
			t.Fatalf("basic auth = %q/%q/%v", username, password, ok)
		}
		if got := r.Header.Get("Idempotency-Key"); got != "lob-test-verify" {
			t.Fatalf("idempotency key = %q", got)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("to[name]"); got != "Lob Test Recipient" {
			t.Fatalf("to name = %q", got)
		}
		if got := r.FormValue("to[address_city]"); got != "San Francisco" {
			t.Fatalf("to city = %q", got)
		}
		if got := r.FormValue("from[name]"); got != "Snail Mail Verification" {
			t.Fatalf("from name = %q", got)
		}
		if got := r.FormValue("address_placement"); got != "top_first_page" {
			t.Fatalf("address placement = %q", got)
		}
		if got := r.FormValue("metadata[user_id]"); got != "user_lob_verify" {
			t.Fatalf("metadata user id = %q", got)
		}
		if got := r.FormValue("metadata[letter_id]"); got != "letter_lob_verify_20260529T150405Z" {
			t.Fatalf("metadata letter id = %q", got)
		}
		if got := r.FormValue("metadata[rendered_artifact_id]"); got != "artifact_lob_verify_20260529T150405Z" {
			t.Fatalf("metadata artifact id = %q", got)
		}
		files := r.MultipartForm.File["file"]
		if len(files) != 1 || files[0].Filename != "letter.pdf" {
			t.Fatalf("file uploads = %#v", files)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_verify","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:        "test_lob_key",
		BaseURL:       server.URL,
		ReturnName:    "Snail Mail",
		ReturnAddress: domain.NewAddress("1 Return Way\nNew York, NY 10001"),
	})
	result, err := VerifyLobTestSubmission(context.Background(), provider, LobTestSubmissionVerificationOptions{
		IdempotencyKey: "lob-test-verify",
		Now:            func() time.Time { return now },
	})
	if err != nil {
		t.Fatalf("verify Lob test submission: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if result.ProviderSubmissionID != "ltr_lob_verify" ||
		result.RawStatus != "rendered" ||
		result.Status != domain.FulfillmentStatusAccepted ||
		!result.RawStatusValidated ||
		result.MailpieceRenderer != "deterministic_app_pdf" ||
		result.AddressPlacement != "top_first_page" ||
		result.KeyMode != "test" ||
		result.LiveSendsAllowed {
		t.Fatalf("result = %#v", result)
	}
	if result.IdempotencyKey != "lob-test-verify" || result.PageCount != 2 || result.WrittenPageCount != 1 || result.ArtifactHash == "" {
		t.Fatalf("result metadata = %#v", result)
	}
}

func TestVerifyLobTestSubmissionRejectsUnknownRawStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_unknown","status":"unexpected_new_status"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:        "test_lob_key",
		BaseURL:       server.URL,
		ReturnName:    "Snail Mail",
		ReturnAddress: domain.NewAddress("1 Return Way\nNew York, NY 10001"),
	})
	_, err := VerifyLobTestSubmission(context.Background(), provider, LobTestSubmissionVerificationOptions{
		IdempotencyKey: "lob-test-unknown-status",
	})
	if err == nil || !strings.Contains(err.Error(), "unexpected_new_status") {
		t.Fatalf("error = %v, want unknown raw status error", err)
	}
}

func TestVerifyLobTestSubmissionRejectsLiveKey(t *testing.T) {
	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:        "live_lob_key",
		ReturnName:    "Snail Mail",
		ReturnAddress: domain.NewAddress("1 Return Way\nNew York, NY 10001"),
	})

	_, err := VerifyLobTestSubmission(context.Background(), provider, LobTestSubmissionVerificationOptions{})
	if !errors.Is(err, ErrLiveFulfillmentDisabled) {
		t.Fatalf("error = %v, want ErrLiveFulfillmentDisabled", err)
	}
}

func TestLobFulfillmentProviderBlocksLiveSendsWithoutGuard(t *testing.T) {
	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:        "live_lob_key",
		ReturnAddress: domain.NewAddress("1 Return Way\nNew York, NY 10001"),
	})

	_, err := provider.SubmitLetter(context.Background(), lobFulfillmentRequest())
	if !errors.Is(err, ErrLiveFulfillmentDisabled) {
		t.Fatalf("error = %v, want ErrLiveFulfillmentDisabled", err)
	}
}

func TestLobFulfillmentProviderRequiresReturnAddressForSubmission(t *testing.T) {
	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey: "test_lob_key",
	})
	request := lobFulfillmentRequest()
	request.FromName = ""
	request.FromAddress = domain.Address{}

	if _, err := provider.SubmitLetter(context.Background(), request); !errors.Is(err, ErrFulfillmentConfigurationInvalid) {
		t.Fatalf("error = %v, want ErrFulfillmentConfigurationInvalid", err)
	}
}

func TestLobFulfillmentProviderInspectsLetterByProviderID(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodGet || r.URL.Path != "/v1/letters/ltr_lob_123" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "test_lob_key" || password != "" {
			t.Fatalf("basic auth = %q/%q/%v", username, password, ok)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_123","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
		Now:     func() time.Time { return now },
	})
	inspection, err := provider.InspectFulfillmentSubmission(context.Background(), FulfillmentProviderInspectionQuery{
		Submission: lobInspectionSubmission("ltr_lob_123"),
	})
	if err != nil {
		t.Fatalf("inspect fulfillment submission: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if !inspection.Supported || !inspection.Found || inspection.LookupMode != "provider_submission_id" {
		t.Fatalf("inspection = %#v", inspection)
	}
	if inspection.ProviderSubmissionID != "ltr_lob_123" || inspection.RawStatus != "rendered" || inspection.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("inspection = %#v", inspection)
	}
	if inspection.CheckedAt != "2023-11-14T22:13:20Z" {
		t.Fatalf("checked at = %q", inspection.CheckedAt)
	}
}

func TestLobFulfillmentProviderInspectsLetterByMetadata(t *testing.T) {
	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if r.Method != http.MethodGet || r.URL.Path != "/v1/letters" {
			t.Fatalf("request = %s %s", r.Method, r.URL.Path)
		}
		query := r.URL.Query()
		if got := query.Get("metadata[letter_id]"); got != "letter_1" {
			t.Fatalf("metadata letter id = %q", got)
		}
		if got := query.Get("metadata[user_id]"); got != "user_1" {
			t.Fatalf("metadata user id = %q", got)
		}
		if got := query.Get("metadata[rendered_artifact_id]"); got != "artifact_1" {
			t.Fatalf("metadata artifact id = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":[{"id":"ltr_lob_meta","status":"processed"}]}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	inspection, err := provider.InspectFulfillmentSubmission(context.Background(), FulfillmentProviderInspectionQuery{
		Submission: lobInspectionSubmission(""),
	})
	if err != nil {
		t.Fatalf("inspect fulfillment submission: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	if !inspection.Found || inspection.LookupMode != "metadata" || inspection.MatchCount != 1 {
		t.Fatalf("inspection = %#v", inspection)
	}
	if inspection.ProviderSubmissionID != "ltr_lob_meta" || inspection.Status != domain.FulfillmentStatusSubmitted {
		t.Fatalf("inspection = %#v", inspection)
	}
}

func TestLobFulfillmentProviderInspectNotFound(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.NotFound(w, r)
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:  "test_lob_key",
		BaseURL: server.URL,
	})
	inspection, err := provider.InspectFulfillmentSubmission(context.Background(), FulfillmentProviderInspectionQuery{
		Submission: lobInspectionSubmission("ltr_lob_missing"),
	})
	if err != nil {
		t.Fatalf("inspect fulfillment submission: %v", err)
	}
	if !inspection.Supported || inspection.Found || inspection.ProviderSubmissionID != "ltr_lob_missing" {
		t.Fatalf("inspection = %#v", inspection)
	}
}

func TestLobFulfillmentProviderParsesSignedWebhook(t *testing.T) {
	secret := "lob_whsec"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_1","event_type":{"id":"letter.rendered_pdf"},"reference_id":"ltr_lob_123","object":"event","body":{"id":"ltr_lob_123","status":"rendered"}}`)
	headers := http.Header{}
	headers.Set("Lob-Signature-Timestamp", "1700000000")
	headers.Set("Lob-Signature", NewLobSignature(secret, now, payload))

	provider := NewLobFulfillmentProvider(LobConfig{
		WebhookSecret: secret,
		Now:           func() time.Time { return now },
	})
	event, err := provider.ParseWebhook(context.Background(), payload, headers)
	if err != nil {
		t.Fatalf("parse webhook: %v", err)
	}
	if event.Provider != FulfillmentProviderLob || event.ProviderEventID != "evt_lob_1" || event.ProviderSubmissionID != "ltr_lob_123" {
		t.Fatalf("event ids = %#v", event)
	}
	if event.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("status = %s, want accepted", event.Status)
	}
	if strings.Contains(event.RawPayloadRedacted, "Grace") {
		t.Fatal("redacted payload should not include PII")
	}
}

func TestLobFulfillmentProviderRejectsInvalidSignature(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_1","event_type":{"id":"letter.rendered_pdf"},"reference_id":"ltr_lob_123","body":{"id":"ltr_lob_123"}}`)
	headers := http.Header{}
	headers.Set("Lob-Signature-Timestamp", "1700000000")
	headers.Set("Lob-Signature", "bad")

	provider := NewLobFulfillmentProvider(LobConfig{
		WebhookSecret: "lob_whsec",
		Now:           func() time.Time { return now },
	})
	_, err := provider.ParseWebhook(context.Background(), payload, headers)
	if !errors.Is(err, ErrWebhookSignatureInvalid) {
		t.Fatalf("error = %v, want ErrWebhookSignatureInvalid", err)
	}
}

func TestLobFulfillmentProviderIgnoresUnsupportedSignedWebhook(t *testing.T) {
	secret := "lob_whsec"
	now := time.Unix(1_700_000_000, 0)
	payload := []byte(`{"id":"evt_lob_1","event_type":{"id":"bank_account.verified"},"reference_id":"bank_123","body":{"id":"bank_123"}}`)
	headers := http.Header{}
	headers.Set("Lob-Signature-Timestamp", "1700000000")
	headers.Set("Lob-Signature", NewLobSignature(secret, now, payload))

	provider := NewLobFulfillmentProvider(LobConfig{
		WebhookSecret: secret,
		Now:           func() time.Time { return now },
	})
	_, err := provider.ParseWebhook(context.Background(), payload, headers)
	if !errors.Is(err, ErrWebhookEventUnsupported) {
		t.Fatalf("error = %v, want ErrWebhookEventUnsupported", err)
	}
}

func lobInspectionSubmission(providerSubmissionID string) domain.FulfillmentSubmission {
	submission := domain.NewFulfillmentSubmission("user_1", "letter_1", "artifact_1", "pay_1", "fulfill-key")
	submission.Provider = FulfillmentProviderLob
	submission.ProviderSubmissionID = providerSubmissionID
	return submission
}

func lobFulfillmentRequest() FulfillmentRequest {
	letter := domain.Letter{
		ID:        "letter_1",
		UserID:    "user_1",
		FromName:  "Ada Lovelace",
		ToName:    "Grace Hopper",
		ToAddress: domain.NewAddress("123 Main St\nArlington, VA 22201"),
		Body:      "Hello from Lob.",
	}
	pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
	return FulfillmentRequest{
		IdempotencyKey: "fulfill-key",
		LetterID:       letter.ID,
		UserID:         letter.UserID,
		FromName:       letter.FromName,
		FromAddress:    domain.NewAddress("9 Request Way\nNew York, NY 10009"),
		ToName:         letter.ToName,
		ToAddress:      letter.ToAddress,
		Artifact: domain.RenderedArtifact{
			ID:               "artifact_1",
			LetterID:         letter.ID,
			UserID:           letter.UserID,
			Format:           pdf.Format,
			ContentHash:      pdf.ContentHash,
			PageCount:        pdf.PageCount,
			WrittenPageCount: pdf.WrittenPageCount,
			ByteCount:        len(pdf.Content),
			Content:          pdf.Content,
			PreviewLines:     render.PreviewLines(pdf, 6),
		},
	}
}
