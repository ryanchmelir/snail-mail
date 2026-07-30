package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestAdminFulfillmentUnknownList(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "")
	pending := createAdminPendingSubmission(t, store)

	var out bytes.Buffer
	err := runAdmin(ctx, []string{"fulfillment", "unknown", "list"}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run admin list: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, string(unknown.ID)) || !strings.Contains(text, "submission_unknown") {
		t.Fatalf("list output = %q, want unknown submission", text)
	}
	if strings.Contains(text, string(pending.ID)) {
		t.Fatalf("list output included pending submission: %q", text)
	}
}

func TestAdminFulfillmentSubmissionsListAndDetail(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "")
	pending := createAdminPendingSubmission(t, store)
	failed := createAdminFailedSubmission(t, store)
	exhausted := createAdminRetryExhaustedSubmission(t, store)

	var listOut bytes.Buffer
	err := runAdmin(ctx, []string{"fulfillment", "submissions", "list"}, &listOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run submissions list: %v", err)
	}
	text := listOut.String()
	for _, id := range []domain.FulfillmentSubmissionID{unknown.ID, pending.ID, failed.ID, exhausted.ID} {
		if !strings.Contains(text, string(id)) {
			t.Fatalf("list output = %q, missing %s", text, id)
		}
	}
	if !strings.Contains(text, "NEXT_ATTEMPT") || !strings.Contains(text, "LEASE") {
		t.Fatalf("list output = %q, want operational columns", text)
	}

	var detailOut bytes.Buffer
	err = runAdmin(ctx, []string{
		"fulfillment", "submissions", "detail",
		"--submission-id", string(unknown.ID),
	}, &detailOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run submissions detail: %v", err)
	}
	detail := detailOut.String()
	if !strings.Contains(detail, "operator_note: inspect provider by metadata") ||
		!strings.Contains(detail, "idempotency_key:") ||
		!strings.Contains(detail, "failure_message: provider outcome unknown") {
		t.Fatalf("detail output = %q", detail)
	}
}

func TestAdminFulfillmentSubmissionsInspectProvider(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "ltr_fake_reconciled")
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "inspect-provider",
		"--submission-id", string(unknown.ID),
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run inspect provider: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "provider_inspection_supported: true") ||
		!strings.Contains(text, "provider_inspection_found: true") ||
		!strings.Contains(text, "provider_inspection_lookup_mode: fake_local") {
		t.Fatalf("inspect output = %q", text)
	}
}

func TestAdminFulfillmentLobVerifyTestSubmit(t *testing.T) {
	ctx := context.Background()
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
		if got := r.Header.Get("Idempotency-Key"); got != "admin-lob-test" {
			t.Fatalf("idempotency key = %q", got)
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("to[name]"); got != "Lob Test Recipient" {
			t.Fatalf("to name = %q", got)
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
		if files := r.MultipartForm.File["file"]; len(files) != 1 || files[0].Filename != "letter.pdf" {
			t.Fatalf("file uploads = %#v", files)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_admin_test","status":"rendered"}`))
	}))
	defer server.Close()
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", server.URL)
	t.Setenv("SNAILMAIL_RETURN_NAME", "Snail Mail")
	t.Setenv("SNAILMAIL_RETURN_ADDRESS", "1 Return Way\nNew York, NY 10001")
	t.Setenv("SNAILMAIL_FULFILLMENT_LIVE_SENDS", "true")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"fulfillment", "lob", "verify-test-submit",
		"--confirm-lob-test-mode",
		"--idempotency-key", "admin-lob-test",
	}, &out, ioDiscard(), testStoreOpener(memory.NewStore()))
	if err != nil {
		t.Fatalf("run Lob verify test submit: %v", err)
	}
	if !sawRequest {
		t.Fatal("test server did not see request")
	}
	text := out.String()
	for _, want := range []string{
		"lob_test_submission_verified=true",
		"provider_submission_id: ltr_lob_admin_test",
		"raw_status: rendered",
		"status: accepted",
		"key_mode: test",
		"live_sends_allowed: false",
		"response_shape_valid: true",
		"mailpiece_renderer: deterministic_app_pdf",
		"address_placement: top_first_page",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output = %q, missing %q", text, want)
		}
	}
}

func TestAdminFulfillmentLobVerifyTestSubmitRejectsUnknownStatus(t *testing.T) {
	ctx := context.Background()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_admin_unknown","status":"unexpected_new_status"}`))
	}))
	defer server.Close()
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", server.URL)
	t.Setenv("SNAILMAIL_RETURN_NAME", "Snail Mail")
	t.Setenv("SNAILMAIL_RETURN_ADDRESS", "1 Return Way\nNew York, NY 10001")

	err := runAdmin(ctx, []string{
		"fulfillment", "lob", "verify-test-submit",
		"--confirm-lob-test-mode",
		"--idempotency-key", "admin-lob-unknown-status",
	}, ioDiscard(), ioDiscard(), testStoreOpener(memory.NewStore()))
	if err == nil || !strings.Contains(err.Error(), "unexpected_new_status") {
		t.Fatalf("error = %v, want unknown raw status error", err)
	}
}

func TestAdminFulfillmentLobVerifyTestSubmitRequiresConfirmAndTestKey(t *testing.T) {
	ctx := context.Background()
	t.Setenv("LOB_API_KEY", "test_lob_key")

	err := runAdmin(ctx, []string{
		"fulfillment", "lob", "verify-test-submit",
	}, ioDiscard(), ioDiscard(), testStoreOpener(memory.NewStore()))
	if err == nil || !strings.Contains(err.Error(), "--confirm-lob-test-mode") {
		t.Fatalf("error = %v, want missing confirmation error", err)
	}

	t.Setenv("LOB_API_KEY", "live_lob_key")
	err = runAdmin(ctx, []string{
		"fulfillment", "lob", "verify-test-submit",
		"--confirm-lob-test-mode",
	}, ioDiscard(), ioDiscard(), testStoreOpener(memory.NewStore()))
	if !errors.Is(err, app.ErrLiveFulfillmentDisabled) {
		t.Fatalf("error = %v, want ErrLiveFulfillmentDisabled", err)
	}
}

func TestAdminFulfillmentAlertWebhookSmoke(t *testing.T) {
	ctx := context.Background()
	t.Setenv("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL", "https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink")
	t.Setenv("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN", "route-secret")
	t.Setenv("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS", "7")

	var (
		gotConfig app.FulfillmentWebhookAlertSinkConfig
		gotAlert  app.FulfillmentAlertRecord
	)
	factory := func(config app.FulfillmentWebhookAlertSinkConfig) (app.FulfillmentAlertSink, error) {
		gotConfig = config
		return app.FulfillmentAlertSinkFunc(func(_ context.Context, alert app.FulfillmentAlertRecord) error {
			gotAlert = alert
			return nil
		}), nil
	}

	var out bytes.Buffer
	err := runFulfillmentAlertWebhookSmoke(ctx, []string{"--confirm-alert-smoke"}, &out, ioDiscard(), factory)
	if err != nil {
		t.Fatalf("run alert smoke: %v", err)
	}
	if gotConfig.URL != "https://snailmail-staging.fly.dev/internal/fulfillment-alerts/staging-sink" ||
		gotConfig.BearerToken != "route-secret" ||
		gotConfig.Timeout.Seconds() != 7 {
		t.Fatalf("config = %#v", gotConfig)
	}
	if gotAlert.Code != "fulfillment_alert_webhook_smoke" ||
		gotAlert.Source != "admin_smoke" ||
		gotAlert.Owner != "platform-staging-smoke" ||
		gotAlert.Message == "" {
		t.Fatalf("alert = %#v", gotAlert)
	}
	text := out.String()
	for _, want := range []string{
		"fulfillment_alert_webhook_smoke=true",
		"sink: webhook",
		"url_host: snailmail-staging.fly.dev",
		"token_configured: true",
		"timeout_seconds: 7",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("output = %q, missing %q", text, want)
		}
	}
	if strings.Contains(text, "route-secret") || strings.Contains(text, "/internal/fulfillment-alerts") {
		t.Fatalf("output leaked secret or full webhook path: %q", text)
	}
}

func TestAdminFulfillmentAlertWebhookSmokeRequiresConfirm(t *testing.T) {
	ctx := context.Background()
	t.Setenv("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL", "https://alerts.example.test/sink")

	err := runFulfillmentAlertWebhookSmoke(ctx, nil, ioDiscard(), ioDiscard(), func(config app.FulfillmentWebhookAlertSinkConfig) (app.FulfillmentAlertSink, error) {
		return app.FulfillmentAlertSinkFunc(func(context.Context, app.FulfillmentAlertRecord) error {
			return nil
		}), nil
	})
	if err == nil || !strings.Contains(err.Error(), "--confirm-alert-smoke") {
		t.Fatalf("error = %v, want missing confirmation", err)
	}
}

func TestAdminAddressValidationUsageReportsCountsWithoutAddresses(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	createAdminAddressUsageSnapshot(t, store, user.ID, "lob", domain.AddressValidationPurposeRecipient, domain.AddressValidationDeliverable, "deliverable", domain.AddressCorrectionNone, "deliverable", true)
	createAdminAddressUsageSnapshot(t, store, user.ID, "lob", domain.AddressValidationPurposeReturn, domain.AddressValidationProviderUnavailable, "unknown", domain.AddressCorrectionUnknown, "provider_error", false)
	createAdminAddressUsageSnapshot(t, store, user.ID, "fake", domain.AddressValidationPurposeRecipient, domain.AddressValidationUndeliverable, "undeliverable", domain.AddressCorrectionUnknown, "undeliverable", false)

	var out bytes.Buffer
	err = runAdmin(ctx, []string{
		"address", "validations", "usage",
		"--provider", "lob",
		"--lob-unit-cost-cents", "3",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run address validation usage: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"address_validation_usage=true",
		"provider_filter: lob",
		"total_requests: 2",
		"approved_requests: 1",
		"lob_requests: 2",
		"lob_estimated_cost_usd: 0.0600",
		"PROVIDER",
		"provider_unavailable",
		"provider_error",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("usage output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{"123 Sensitive", "Arlington", "VA 22201"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("usage output leaked address text %q: %q", leaked, text)
		}
	}
	if strings.Contains(text, "undeliverable") || strings.Contains(text, "fake") {
		t.Fatalf("usage output included filtered fake bucket: %q", text)
	}
}

func TestAdminAddressValidationLobTestFixturesReportsRedactedOutcomes(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		seen = append(seen, payload["primary_line"])
		deliverability := "undeliverable"
		switch payload["primary_line"] {
		case "deliverable":
			deliverability = "deliverable"
		case "missing unit":
			deliverability = "deliverable_missing_unit"
		case "incorrect unit":
			deliverability = "deliverable_incorrect_unit"
		case "undeliverable block match", "4218 Kings Ct.":
			deliverability = "undeliverable"
		default:
			t.Fatalf("unexpected payload = %#v", payload)
		}
		if payload["zip_code"] == "" {
			t.Fatalf("payload missing zip_code: %#v", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_admin_fixture",
			"recipient":"LOB FIXTURE",
			"primary_line":"LOB FIXTURE",
			"last_line":"TEST FL 11111",
			"valid_address":true,
			"deliverability":` + strconvQuote(deliverability) + `,
			"components":{},
			"deliverability_analysis":{},
			"lob_confidence_score":{},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()
	t.Setenv("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", server.URL)

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"address", "validations", "lob-test-fixtures",
		"--confirm-lob-test-mode",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run lob test fixtures: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"lob_address_validation_test_fixtures=true",
		"address_provider: lob",
		"lob_api_key_mode: test",
		"lob_api_base_url: set",
		"case_count: 5",
		"passed: true",
		"deliverable",
		"missing_unit",
		"incorrect_unit",
		"undeliverable_block_match",
		"arbitrary_real_looking",
		"needs_correction",
		"provider_unavailable",
		"lob_test_fixture_required",
		"test_mode_cannot_verify_arbitrary_address",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("lob fixture output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{"4218", "Kings", "Jacksonville", "Test, FL", "11111"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("lob fixture output leaked address text %q: %q", leaked, text)
		}
	}
	if strings.Join(seen, ",") != "deliverable,missing unit,incorrect unit,undeliverable block match,4218 Kings Ct." {
		t.Fatalf("seen primary lines = %v", seen)
	}
}

func TestAdminStructuredLobProofUsesStructuredInputsAndReuse(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	var seen []map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]string
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Fatalf("decode payload: %v", err)
		}
		seen = append(seen, payload)
		deliverability := "deliverable"
		switch payload["primary_line"] {
		case "deliverable":
			deliverability = "deliverable"
		case "missing unit":
			deliverability = "deliverable_missing_unit"
		default:
			t.Fatalf("unexpected payload = %#v", payload)
		}
		if payload["zip_code"] != "11111" || payload["city"] != "" || payload["state"] != "" || payload["address"] != "" {
			t.Fatalf("structured fixture payload = %#v, want fixture primary_line plus zip only", payload)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"id":"us_ver_lob_structured_proof",
			"recipient":"LOB STRUCTURED",
			"primary_line":"LOB STRUCTURED",
			"last_line":"TEST FL 11111",
			"valid_address":true,
			"deliverability":` + strconvQuote(deliverability) + `,
			"components":{},
			"deliverability_analysis":{},
			"lob_confidence_score":{},
			"object":"us_verification"
		}`))
	}))
	defer server.Close()
	t.Setenv("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", server.URL)

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"address", "validations", "structured-lob-proof",
		"--confirm-lob-test-mode",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run structured lob proof: %v", err)
	}
	if len(seen) != 2 {
		t.Fatalf("Lob request count = %d, want exactly 2", len(seen))
	}
	text := out.String()
	for _, want := range []string{
		"structured_lob_validation_proof=true",
		"address_provider: lob",
		"lob_api_key_mode: test",
		"usage_delta_lob_requests: 2",
		"usage_delta_recipient_requests: 1",
		"usage_delta_return_requests: 1",
		"case=structured_recipient",
		"purpose=recipient",
		"input=structured",
		"provider=lob",
		"provider_mode=test",
		"provider_fixture=true",
		"status=deliverable",
		"decision=auto_continue",
		"case=structured_return_address",
		"purpose=return",
		"status=needs_correction",
		"decision=needs_user_choice",
		"reuse_created_snapshots=0",
		"passed: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("structured lob proof output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{"11111", "Test, FL", "Structured Recipient", "Structured Sender"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("structured lob proof leaked address/name text %q: %q", leaked, text)
		}
	}
}

func TestAdminFulfillmentSubmissionsReleaseRetryExhausted(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	exhausted := createAdminRetryExhaustedSubmission(t, store)

	err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "release-retry",
		"--submission-id", string(exhausted.ID),
	}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "--confirm-operator-reviewed") {
		t.Fatalf("error = %v, want missing confirmation error", err)
	}

	var out bytes.Buffer
	err = runAdmin(ctx, []string{
		"fulfillment", "submissions", "release-retry",
		"--submission-id", string(exhausted.ID),
		"--confirm-operator-reviewed",
		"--message", "fixed provider outage",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run release retry exhausted: %v", err)
	}
	got, getErr := store.GetFulfillmentSubmission(ctx, exhausted.ID)
	if getErr != nil {
		t.Fatalf("get submission: %v", getErr)
	}
	if got.Status != domain.FulfillmentStatusPending || got.FailureCode != "" || got.FailureMessage != "" {
		t.Fatalf("released submission = %#v", got)
	}
	if !strings.Contains(out.String(), "action=release_retry") || !strings.Contains(out.String(), "status=pending") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestAdminPaymentsOrderAttemptsBackfillDryRunAndApply(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	submission := createAdminFulfillmentSubmission(t, store, "order-attempt-backfill")

	var dryRunOut bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "order-attempts", "backfill", "--dry-run",
	}, &dryRunOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payment backfill dry-run: %v", err)
	}
	dryRunText := dryRunOut.String()
	for _, want := range []string{
		"mode: dry-run",
		"payment_intents_scanned: 1",
		"orders_to_create: 1",
		"attempts_to_create: 1",
	} {
		if !strings.Contains(dryRunText, want) {
			t.Fatalf("dry-run output = %q, missing %q", dryRunText, want)
		}
	}
	if _, err := store.GetMailOrderByArtifact(ctx, submission.UserID, submission.LetterID, submission.ArtifactID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("dry-run created order or returned unexpected error: %v", err)
	}

	var applyOut bytes.Buffer
	err = runAdmin(ctx, []string{
		"payments", "order-attempts", "backfill", "--apply",
	}, &applyOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payment backfill apply: %v", err)
	}
	applyText := applyOut.String()
	for _, want := range []string{
		"mode: apply",
		"orders_created: 1",
		"attempts_created: 1",
	} {
		if !strings.Contains(applyText, want) {
			t.Fatalf("apply output = %q, missing %q", applyText, want)
		}
	}
	order, err := store.GetMailOrderByArtifact(ctx, submission.UserID, submission.LetterID, submission.ArtifactID)
	if err != nil {
		t.Fatalf("get backfilled order: %v", err)
	}
	if order.Status != domain.MailOrderPaid || order.PaidAttemptID == "" {
		t.Fatalf("backfilled order = %#v", order)
	}
}

func TestAdminPaymentsOrdersDetailBySubmissionID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminPaidOrderFulfillmentFixture(t, store, "paid-detail-submission")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "detail",
		"--submission-id", string(fixture.submission.ID),
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payments orders detail: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"payment_order_detail=true",
		"lookup: submission_id",
		"mail_order_id: " + string(fixture.order.ID),
		"letter_id: " + string(fixture.letter.ID),
		"mail_order_status: paid",
		"paid_attempt_id: " + string(fixture.attempt.ID),
		"payment_attempt_status: paid",
		"payment_provider: stripe",
		"provider_intent_present: true",
		"provider_checkout_session_present: true",
		"provider_payment_intent_present: true",
		"payment_intent_status: succeeded",
		"payment_intent_artifact_match: true",
		"rendered_artifact_id: " + string(fixture.artifact.ID),
		"rendered_artifact_hash: " + fixture.artifact.ContentHash,
		"artifact_matches_order: true",
		"artifact_matches_submission: true",
		"fulfillment_submission_id: " + string(fixture.submission.ID),
		"fulfillment_submission_status: pending",
		"fulfillment_submission_provider: fake",
		"fulfillment_provider_submission_id_present: false",
		"fulfillment_attempt_count: 0",
		"order_recipient_validation_id: " + string(fixture.recipientValidation.ID),
		"return_validation_id: " + string(fixture.returnValidation.ID),
		"ready_for_fake_paid_preflight: true",
		"preflight_issue_count: 0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("detail output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"123 Private",
		"456 Return",
		"pi_secret_paid_detail",
		"cs_secret_paid_detail",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("detail output leaked %q: %q", leaked, text)
		}
	}
}

func TestAdminPaymentsOrdersDetailByOrderID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminPaidOrderFulfillmentFixture(t, store, "paid-detail-order")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "detail",
		"--order-id", string(fixture.order.ID),
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payments orders detail by order id: %v", err)
	}
	text := out.String()
	if !strings.Contains(text, "lookup: order_id") ||
		!strings.Contains(text, "mail_order_id: "+string(fixture.order.ID)) ||
		!strings.Contains(text, "fulfillment_submission_id: "+string(fixture.submission.ID)) ||
		!strings.Contains(text, "ready_for_fake_paid_preflight: true") {
		t.Fatalf("detail output = %q", text)
	}
}

func TestAdminPaymentsOrdersDetailByOrderIDWithoutSubmissionReportsQueueReadiness(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixture(t, store, "paid-detail-no-submission")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "detail",
		"--order-id", string(fixture.order.ID),
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payments orders detail by order id without submission: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"lookup: order_id",
		"mail_order_id: " + string(fixture.order.ID),
		"payment_intent_id: " + string(fixture.intent.ID),
		"payment_intent_status: succeeded",
		"artifact_matches_order: true",
		"artifact_matches_submission: false",
		"fulfillment_submission_id: -",
		"recipient_address_summary_state: standardized_for_mailing",
		"recipient_address_summary_evidence_category: safe_standardization",
		"recipient_address_summary_provider: fake",
		"return_address_summary_state: standardized_for_mailing",
		"return_address_summary_evidence_category: safe_standardization",
		"return_address_summary_provider: fake",
		"ready_to_queue_lob_test_submission: true",
		"ready_for_lob_test_paid_preflight: false",
		"preflight_issue_count: 1",
		"preflight_issue: fulfillment_submission_missing",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("detail output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"123 Private",
		"456 Return",
		"pi_secret_lob",
		"cs_secret_lob",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("detail output leaked %q: %q", leaked, text)
		}
	}
}

func TestAdminPaymentsOrdersAttachReturnProfileSnapshotRepairsHistoricalPaidOrder(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderMissingReturnSnapshotFixture(t, store, "return-profile-snapshot")

	var dryRunOut bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "attach-return-profile-snapshot",
		"--order-id", string(fixture.order.ID),
		"--dry-run",
	}, &dryRunOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run attach return profile snapshot dry-run: %v", err)
	}
	dryRunText := dryRunOut.String()
	for _, want := range []string{
		"payment_order_attach_return_profile_snapshot=true",
		"mode: dry-run",
		"mail_order_id: " + string(fixture.order.ID),
		"mail_order_status: paid",
		"order_return_address_present_before: false",
		"sender_profile_present: true",
		"sender_profile_return_validation_present: false",
		"return_validation_ready: true",
		"fulfillment_submission_present: false",
		"snapshot_ready: true",
		"order_return_validation_id_present_before: false",
		"order_return_validation_id_present_after: true",
		"applied: false",
		"issue_count: 0",
	} {
		if !strings.Contains(dryRunText, want) {
			t.Fatalf("dry-run output = %q, missing %q", dryRunText, want)
		}
	}
	assertAdminRecoveryOutputNoLeaks(t, dryRunText)
	before, err := store.GetMailOrder(ctx, fixture.order.ID)
	if err != nil {
		t.Fatalf("get order before apply: %v", err)
	}
	if before.ReturnAddressValidationID != "" || strings.TrimSpace(before.ReturnName) != "" || !before.ReturnAddress.Empty() {
		t.Fatalf("dry-run mutated order: %#v", before)
	}

	var applyOut bytes.Buffer
	err = runAdmin(ctx, []string{
		"payments", "orders", "attach-return-profile-snapshot",
		"--order-id", string(fixture.order.ID),
		"--apply",
		"--confirm-current-sender-profile-snapshot",
	}, &applyOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run attach return profile snapshot apply: %v", err)
	}
	applyText := applyOut.String()
	for _, want := range []string{
		"mode: apply",
		"sender_profile_present: true",
		"snapshot_ready: true",
		"order_return_validation_id_present_after: true",
		"order_return_address_present_after: true",
		"applied: true",
		"issue_count: 0",
	} {
		if !strings.Contains(applyText, want) {
			t.Fatalf("apply output = %q, missing %q", applyText, want)
		}
	}
	assertAdminRecoveryOutputNoLeaks(t, applyText)
	updated, err := store.GetMailOrder(ctx, fixture.order.ID)
	if err != nil {
		t.Fatalf("get order after apply: %v", err)
	}
	if updated.ReturnName != "Sensitive Sender" ||
		updated.ReturnAddress.String() != "456 RETURN ROAD\nARLINGTON, VA 22201" ||
		updated.ReturnAddressValidationID != fixture.returnValidation.ID {
		t.Fatalf("updated order return snapshot = %#v", updated)
	}
}

func TestAdminPaymentsOrdersAttachReturnProfileSnapshotBlocksUnsafeStates(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixture(t, store, "return-profile-snapshot-existing")

	var existingOut bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "attach-return-profile-snapshot",
		"--order-id", string(fixture.order.ID),
		"--dry-run",
	}, &existingOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run existing snapshot dry-run: %v", err)
	}
	if !strings.Contains(existingOut.String(), "issue: order_return_validation_already_present") ||
		!strings.Contains(existingOut.String(), "applied: false") {
		t.Fatalf("existing snapshot output = %q", existingOut.String())
	}

	missingSnapshot := createAdminLobPaidOrderMissingReturnSnapshotFixture(t, store, "return-profile-snapshot-submission")
	submission := domain.NewFulfillmentSubmission(missingSnapshot.order.UserID, missingSnapshot.letter.ID, missingSnapshot.artifact.ID, missingSnapshot.intent.ID, "existing-submission")
	submission.Provider = app.FulfillmentProviderLob
	if _, err := store.CreateFulfillmentSubmission(ctx, submission); err != nil {
		t.Fatalf("create existing fulfillment submission: %v", err)
	}
	var submissionOut bytes.Buffer
	err = runAdmin(ctx, []string{
		"payments", "orders", "attach-return-profile-snapshot",
		"--order-id", string(missingSnapshot.order.ID),
		"--dry-run",
	}, &submissionOut, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run submission snapshot dry-run: %v", err)
	}
	if !strings.Contains(submissionOut.String(), "fulfillment_submission_present: true") ||
		!strings.Contains(submissionOut.String(), "issue: fulfillment_submission_already_exists") {
		t.Fatalf("submission output = %q", submissionOut.String())
	}
	assertAdminRecoveryOutputNoLeaks(t, submissionOut.String())
}

func TestAdminPaymentsOrdersDetailRequiresSingleSelector(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminPaidOrderFulfillmentFixture(t, store, "paid-detail-selector")

	err := runAdmin(ctx, []string{"payments", "orders", "detail"}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("error = %v, want selector error", err)
	}

	err = runAdmin(ctx, []string{
		"payments", "orders", "detail",
		"--order-id", string(fixture.order.ID),
		"--submission-id", string(fixture.submission.ID),
	}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "exactly one") {
		t.Fatalf("error = %v, want selector error", err)
	}
}

func TestAdminFulfillmentQueuePaidOrderCreatesOneLobPendingSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixture(t, store, "lob-queue")
	setLobTestModeAdminEnv(t, "")

	var dryRunOut bytes.Buffer
	if err := runAdmin(ctx, []string{
		"fulfillment", "queue", "paid-order",
		"--order-id", string(fixture.order.ID),
	}, &dryRunOut, ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("dry-run queue paid order: %v", err)
	}
	dryRunText := dryRunOut.String()
	for _, want := range []string{
		"fulfillment_queue_paid_order=true",
		"mode: dry-run",
		"provider: lob",
		"lob_test_key: true",
		"live_sends_enabled: false",
		"worker_loop_enabled: false",
		"ready_to_queue_lob_test_submission: true",
		"ready_for_lob_test_paid_preflight: false",
		"queue_issue_count: 0",
	} {
		if !strings.Contains(dryRunText, want) {
			t.Fatalf("dry-run output = %q, missing %q", dryRunText, want)
		}
	}
	if _, err := store.GetFulfillmentSubmissionByLetter(ctx, fixture.letter.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("dry-run created submission err = %v", err)
	}

	var applyOut bytes.Buffer
	if err := runAdmin(ctx, []string{
		"fulfillment", "queue", "paid-order",
		"--order-id", string(fixture.order.ID),
		"--confirm-lob-test-mode",
		"--confirm-queue-one",
	}, &applyOut, ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("apply queue paid order: %v", err)
	}
	applyText := applyOut.String()
	for _, want := range []string{
		"mode: apply",
		"created: true",
		"fulfillment_submission_provider: lob",
		"fulfillment_provider_submission_id_present: false",
		"ready_for_lob_test_paid_preflight: true",
		"queue_issue_count: 0",
	} {
		if !strings.Contains(applyText, want) {
			t.Fatalf("apply output = %q, missing %q", applyText, want)
		}
	}
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"123 Private",
		"456 Return",
		"pi_secret_lob",
		"cs_secret_lob",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(applyText, leaked) || strings.Contains(dryRunText, leaked) {
			t.Fatalf("queue output leaked %q\ndry-run=%q\napply=%q", leaked, dryRunText, applyText)
		}
	}
	submission, err := store.GetFulfillmentSubmissionByLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get queued submission: %v", err)
	}
	if submission.Provider != app.FulfillmentProviderLob || submission.Status != domain.FulfillmentStatusPending || submission.ProviderSubmissionID != "" {
		t.Fatalf("submission = %#v", submission)
	}
}

func TestAdminFulfillmentCancelBeforeSubmissionDryRunReportsMissingSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixture(t, store, "cancel-missing")

	var out bytes.Buffer
	if err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "cancel-before-submission",
		"--order-id", string(fixture.order.ID),
	}, &out, ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("dry-run cancel before submission: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"fulfillment_cancel_before_submission=true",
		"mode: dry-run",
		"lookup: order_id",
		"applied: false",
		"mail_order_status: paid",
		"fulfillment_provider_submission_id_present: false",
		"ready_for_pre_submission_cancel: false",
		"cancel_issue: fulfillment_submission_missing",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("dry-run output = %q, missing %q", text, want)
		}
	}
	assertNoSupportCancelOutputLeaks(t, text)
}

func TestAdminFulfillmentCancelBeforeSubmissionApplyCancelsPendingSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminPaidOrderFulfillmentFixture(t, store, "cancel-pending")

	err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "cancel-before-submission",
		"--submission-id", string(fixture.submission.ID),
		"--apply",
	}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "--confirm-pre-provider-cancel") {
		t.Fatalf("apply error = %v, want confirmation requirement", err)
	}

	var out bytes.Buffer
	if err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "cancel-before-submission",
		"--submission-id", string(fixture.submission.ID),
		"--apply",
		"--confirm-pre-provider-cancel",
	}, &out, ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("apply cancel before submission: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"fulfillment_cancel_before_submission=true",
		"mode: apply",
		"lookup: submission_id",
		"applied: true",
		"already_cancelled: false",
		"letter_state: cancelled",
		"fulfillment_submission_status: cancelled",
		"fulfillment_provider_submission_id_present: false",
		"fulfillment_failure_code: support_pre_submission_cancelled",
		"ready_for_pre_submission_cancel: true",
		"cancel_issue_count: 0",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("apply output = %q, missing %q", text, want)
		}
	}
	assertNoSupportCancelOutputLeaks(t, text)

	submission, err := store.GetFulfillmentSubmission(ctx, fixture.submission.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if submission.Status != domain.FulfillmentStatusCancelled || submission.ProviderSubmissionID != "" {
		t.Fatalf("submission = %#v, want cancelled without provider id", submission)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateCancelled {
		t.Fatalf("letter state = %s, want cancelled", letter.State)
	}
}

func TestAdminFulfillmentCancelBeforeSubmissionRedactsSubmittedProviderRow(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminPaidOrderFulfillmentFixture(t, store, "cancel-submitted")
	if _, err := store.UpdateFulfillmentSubmissionStatus(ctx, fixture.submission.ID, domain.FulfillmentStatusSubmitted, "ltr_secret_support_cancel_123456", "", ""); err != nil {
		t.Fatalf("mark submitted: %v", err)
	}

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"fulfillment", "submissions", "cancel-before-submission",
		"--order-id", string(fixture.order.ID),
		"--apply",
		"--confirm-pre-provider-cancel",
	}, &out, ioDiscard(), testStoreOpener(store))
	if !errors.Is(err, app.ErrFulfillmentPreSubmissionCancelBlocked) {
		t.Fatalf("apply error = %v, want ErrFulfillmentPreSubmissionCancelBlocked", err)
	}
	text := out.String()
	for _, want := range []string{
		"fulfillment_provider_submission_id_present: true",
		"cancel_issue: fulfillment_provider_submission_present",
		"cancel_issue: fulfillment_submission_already_submitted",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("submitted output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{"ltr_secret_support_cancel_123456"} {
		if strings.Contains(text, leaked) {
			t.Fatalf("submitted output leaked %q: %q", leaked, text)
		}
	}
	assertNoSupportCancelOutputLeaks(t, text)
}

func TestAdminFulfillmentSubmitLobTestTargetsOneSubmissionAndRedactsProviderID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixture(t, store, "lob-submit")
	lobServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/letters" || r.Method != http.MethodPost {
			t.Fatalf("unexpected Lob request %s %s", r.Method, r.URL.Path)
		}
		user, password, ok := r.BasicAuth()
		if !ok || user != "test_lob_key" || password != "" {
			t.Fatalf("bad basic auth user=%q password=%q ok=%t", user, password, ok)
		}
		if r.Header.Get("Idempotency-Key") == "" {
			t.Fatalf("missing idempotency key")
		}
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("address_placement"); got != "top_first_page" {
			t.Fatalf("address placement = %q", got)
		}
		if got := r.FormValue("from[name]"); got != "Sensitive Sender" {
			t.Fatalf("from name = %q", got)
		}
		if got := r.FormValue("to[name]"); got != "Sensitive Recipient" {
			t.Fatalf("to name = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_secret_dashboard_123456","status":"rendered"}`))
	}))
	defer lobServer.Close()
	setLobTestModeAdminEnv(t, lobServer.URL)

	provider := app.NewLobFulfillmentProvider(app.LobConfig{
		APIKey:         "test_lob_key",
		BaseURL:        lobServer.URL,
		AllowLiveSends: false,
	})
	queued, err := app.NewFulfillmentService(store, provider).
		WithAddressValidationService(app.NewAddressValidationService(store, nil)).
		QueuePaidOrder(ctx, app.FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}

	var out bytes.Buffer
	err = runAdmin(ctx, []string{
		"fulfillment", "submissions", "submit-lob-test",
		"--submission-id", string(queued.Submission.ID),
		"--confirm-lob-test-mode",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("submit lob test: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"lob_test_submission_submit=true",
		"provider: lob",
		"lob_test_key: true",
		"live_sends_enabled: false",
		"worker_loop_enabled: false",
		"before_status: pending",
		"after_status: accepted",
		"provider_submission_id_present: true",
		"provider_submission_id_redacted: ltr_...3456",
		"mailpiece_renderer: deterministic_app_pdf",
		"address_placement: top_first_page",
		"rendered_artifact_id: " + string(fixture.artifact.ID),
		"rendered_artifact_hash: " + fixture.artifact.ContentHash,
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("submit output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{
		"ltr_secret_dashboard_123456",
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"123 Private",
		"456 Return",
		"pi_secret_lob",
		"cs_secret_lob",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("submit output leaked %q: %q", leaked, text)
		}
	}
	updated, err := store.GetFulfillmentSubmission(ctx, queued.Submission.ID)
	if err != nil {
		t.Fatalf("get submitted row: %v", err)
	}
	if updated.ProviderSubmissionID != "ltr_secret_dashboard_123456" || updated.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("updated submission = %#v", updated)
	}
}

func TestAdminFulfillmentSubmitLobTestReportsPreRequestAddressFailure(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createAdminLobPaidOrderFixtureWithReturnAddress(t, store, "lob-submit-address-failure", domain.NewAddress("456 Return Road\nParser Cannot Split"))
	validationService := app.NewAddressValidationService(store, nil)

	var sawRequest bool
	lobServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		http.Error(w, "should not be called", http.StatusInternalServerError)
	}))
	defer lobServer.Close()
	setLobTestModeAdminEnv(t, lobServer.URL)

	provider := app.NewLobFulfillmentProvider(app.LobConfig{
		APIKey:         "test_lob_key",
		BaseURL:        lobServer.URL,
		AllowLiveSends: false,
	})
	queued, err := app.NewFulfillmentService(store, provider).
		WithAddressValidationService(validationService).
		QueuePaidOrder(ctx, app.FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if !queued.Ready() || queued.Submission.ID == "" {
		t.Fatalf("queued result = %#v", queued)
	}

	var out bytes.Buffer
	err = runAdmin(ctx, []string{
		"fulfillment", "submissions", "submit-lob-test",
		"--submission-id", string(queued.Submission.ID),
		"--confirm-lob-test-mode",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "lob return address invalid") {
		t.Fatalf("error = %v, want return address parse context", err)
	}
	if sawRequest {
		t.Fatal("Lob test server saw request for pre-request address failure")
	}
	text := out.String()
	for _, want := range []string{
		"lob_test_submission_submit=false",
		"provider: lob",
		"lob_test_key: true",
		"live_sends_enabled: false",
		"worker_loop_enabled: false",
		"before_status: pending",
		"after_status: pending",
		"provider_submission_id_present: false",
		"fulfillment_attempt_count: 0",
		"fulfillment_next_attempt_at: -",
		"lob_request_attempted: false",
		"failure_phase: pre_lob_request",
		"failure_code: lob_address_invalid",
		"lob return address invalid",
		"last line",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("submit failure output = %q, missing %q", text, want)
		}
	}
	for _, leaked := range []string{
		"Parser Cannot Split",
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"123 Private",
		"456 Return",
		"pi_secret_lob",
		"cs_secret_lob",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("submit failure output leaked %q: %q", leaked, text)
		}
	}
	updated, err := store.GetFulfillmentSubmission(ctx, queued.Submission.ID)
	if err != nil {
		t.Fatalf("get submitted row: %v", err)
	}
	if updated.Status != domain.FulfillmentStatusPending || updated.AttemptCount != 0 || updated.NextAttemptAt != nil || updated.ProviderSubmissionID != "" {
		t.Fatalf("updated submission = %#v", updated)
	}
}

func TestClassifyLobTestSubmitFailureRedactsLobAPIMessage(t *testing.T) {
	failure := classifyLobTestSubmitFailure(app.LobAPIError{
		StatusCode: http.StatusUnprocessableEntity,
		Message:    "bad address 123 Private Lane pi_secret_lob",
	})
	if failure.RequestAttempted != "true" || failure.Phase != "lob_response" || failure.Code != "lob_api_error_422" {
		t.Fatalf("failure = %#v", failure)
	}
	for _, leaked := range []string{"123 Private", "pi_secret_lob", "bad address"} {
		if strings.Contains(failure.Message, leaked) {
			t.Fatalf("failure message leaked %q: %#v", leaked, failure)
		}
	}
}

func TestAdminPaymentsOrderAttemptsParity(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	createAdminFulfillmentSubmission(t, store, "order-attempt-parity")

	if err := runAdmin(ctx, []string{
		"payments", "order-attempts", "backfill", "--apply",
	}, ioDiscard(), ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("run payment backfill apply: %v", err)
	}

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "order-attempts", "parity", "--limit", "10",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run payment parity: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"payment_read_shadow_audit=true",
		"mode: read-only",
		"legacy_read_model: legacy",
		"shadow_read_model: order_attempt",
		"payment_intents_scanned: 1",
		"payment_views_compared: 1",
		"latest_open_compared: 1",
		"mismatches: 0",
		"does not change SNAILMAIL_PAYMENT_READ_MODEL",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("parity output = %q, missing %q", text, want)
		}
	}
}

func TestAdminUnknownReleaseRetryRequiresNoProviderMailConfirmation(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "")

	err := runAdmin(ctx, []string{"fulfillment", "unknown", "release-retry", "--submission-id", string(unknown.ID)}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "--confirm-no-provider-mail") {
		t.Fatalf("error = %v, want missing confirmation error", err)
	}
	got, getErr := store.GetFulfillmentSubmission(ctx, unknown.ID)
	if getErr != nil {
		t.Fatalf("get submission: %v", getErr)
	}
	if got.Status != domain.FulfillmentStatusSubmissionUnknown {
		t.Fatalf("status = %s, want submission_unknown", got.Status)
	}
}

func TestAdminUnknownReleaseRetryUsesRecoveryBoundary(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"fulfillment", "unknown", "release-retry",
		"--submission-id", string(unknown.ID),
		"--confirm-no-provider-mail",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run release-retry: %v", err)
	}
	got, getErr := store.GetFulfillmentSubmission(ctx, unknown.ID)
	if getErr != nil {
		t.Fatalf("get submission: %v", getErr)
	}
	if got.Status != domain.FulfillmentStatusPending || got.FailureCode != "" || got.FailureMessage != "" {
		t.Fatalf("recovered submission = %#v", got)
	}
	if !strings.Contains(out.String(), "action=retry") || !strings.Contains(out.String(), "status=pending") {
		t.Fatalf("output = %q", out.String())
	}
}

func TestAdminUnknownReleaseRetryRejectsKnownProviderSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "ltr_fake_reached_provider")

	err := runAdmin(ctx, []string{
		"fulfillment", "unknown", "release-retry",
		"--submission-id", string(unknown.ID),
		"--confirm-no-provider-mail",
	}, ioDiscard(), ioDiscard(), testStoreOpener(store))
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
	got, getErr := store.GetFulfillmentSubmission(ctx, unknown.ID)
	if getErr != nil {
		t.Fatalf("get submission: %v", getErr)
	}
	if got.Status != domain.FulfillmentStatusSubmissionUnknown {
		t.Fatalf("status = %s, want submission_unknown", got.Status)
	}
}

func TestAdminUnknownMarkFailedUsesRecoveryBoundary(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	unknown := createAdminUnknownSubmission(t, store, "ltr_fake_reconciled")

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"fulfillment", "unknown", "mark-failed",
		"--submission-id", string(unknown.ID),
		"--message", "provider reconciliation found no safe retry",
		"--confirm-reconciled",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run mark-failed: %v", err)
	}
	got, getErr := store.GetFulfillmentSubmission(ctx, unknown.ID)
	if getErr != nil {
		t.Fatalf("get submission: %v", getErr)
	}
	if got.Status != domain.FulfillmentStatusFailed || got.FailureCode != "submission_unknown_reconciled" {
		t.Fatalf("recovered submission = %#v", got)
	}
	letter, getErr := store.GetLetter(ctx, got.LetterID)
	if getErr != nil {
		t.Fatalf("get letter: %v", getErr)
	}
	if letter.State != domain.StateFailed {
		t.Fatalf("letter state = %s, want failed", letter.State)
	}
	if !strings.Contains(out.String(), "action=mark_failed") || !strings.Contains(out.String(), "status=failed") {
		t.Fatalf("output = %q", out.String())
	}
}

func testStoreOpener(store storage.Store) storeOpener {
	return func(context.Context) (runtimecfg.StoreHandle, error) {
		return runtimecfg.StoreHandle{
			Store: store,
			Name:  "memory",
			Close: func() error { return nil },
		}, nil
	}
}

func ioDiscard() *bytes.Buffer {
	return &bytes.Buffer{}
}

func strconvQuote(value string) string {
	b, _ := json.Marshal(value)
	return string(b)
}

func createAdminAddressUsageSnapshot(t *testing.T, store storage.Store, userID domain.UserID, provider string, purpose domain.AddressValidationPurpose, status domain.AddressValidationStatus, deliverability string, correction domain.AddressValidationCorrection, rawStatus string, approved bool) domain.AddressValidation {
	t.Helper()
	validation := domain.NewAddressValidation(userID, purpose, "Usage Recipient", domain.NewAddress("123 Sensitive Lane\nArlington, VA 22201"))
	validation.NormalizedName = "Usage Recipient"
	validation.NormalizedAddress = domain.NewAddress("123 SENSITIVE LANE\nARLINGTON, VA 22201")
	validation.Country = "US"
	validation.Provider = provider
	validation.Status = status
	validation.Deliverability = deliverability
	validation.CorrectionRequired = correction
	validation.ProviderRawStatus = rawStatus
	created, err := store.CreateAddressValidation(context.Background(), validation)
	if err != nil {
		t.Fatalf("create address usage snapshot: %v", err)
	}
	if approved {
		created, err = store.ApproveAddressValidation(context.Background(), created.ID)
		if err != nil {
			t.Fatalf("approve address usage snapshot: %v", err)
		}
	}
	return created
}

func createAdminUnknownSubmission(t *testing.T, store storage.Store, providerSubmissionID string) domain.FulfillmentSubmission {
	t.Helper()
	submission := createAdminFulfillmentSubmission(t, store, "fulfill-unknown-"+providerSubmissionID)
	submission.ProviderSubmissionID = providerSubmissionID
	submission.Status = domain.FulfillmentStatusSubmissionUnknown
	submission.FailureCode = "submission_unknown"
	submission.FailureMessage = "provider outcome unknown"
	created, err := store.CreateFulfillmentSubmission(context.Background(), submission)
	if err != nil {
		t.Fatalf("create unknown fulfillment submission: %v", err)
	}
	return created
}

func createAdminPendingSubmission(t *testing.T, store storage.Store) domain.FulfillmentSubmission {
	t.Helper()
	submission := createAdminFulfillmentSubmission(t, store, "fulfill-pending")
	created, err := store.CreateFulfillmentSubmission(context.Background(), submission)
	if err != nil {
		t.Fatalf("create pending fulfillment submission: %v", err)
	}
	return created
}

func createAdminFailedSubmission(t *testing.T, store storage.Store) domain.FulfillmentSubmission {
	t.Helper()
	submission := createAdminFulfillmentSubmission(t, store, "fulfill-failed")
	submission.Status = domain.FulfillmentStatusFailed
	submission.FailureCode = "provider_error"
	submission.FailureMessage = "provider rejected letter"
	created, err := store.CreateFulfillmentSubmission(context.Background(), submission)
	if err != nil {
		t.Fatalf("create failed fulfillment submission: %v", err)
	}
	return created
}

func createAdminRetryExhaustedSubmission(t *testing.T, store storage.Store) domain.FulfillmentSubmission {
	t.Helper()
	submission := createAdminFulfillmentSubmission(t, store, "fulfill-retry-exhausted")
	submission.Status = domain.FulfillmentStatusRetryExhausted
	submission.FailureCode = app.FulfillmentFailureRetryExhausted
	submission.FailureMessage = "retry attempts exhausted"
	submission.AttemptCount = 6
	created, err := store.CreateFulfillmentSubmission(context.Background(), submission)
	if err != nil {
		t.Fatalf("create retry exhausted fulfillment submission: %v", err)
	}
	return created
}

type adminPaidOrderFulfillmentFixture struct {
	letter              domain.Letter
	artifact            domain.RenderedArtifact
	intent              domain.PaymentIntent
	order               domain.MailOrder
	attempt             domain.PaymentAttempt
	submission          domain.FulfillmentSubmission
	recipientValidation domain.AddressValidation
	returnValidation    domain.AddressValidation
}

func createAdminPaidOrderFulfillmentFixture(t *testing.T, store storage.Store, idempotencyKey string) adminPaidOrderFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	recipientValidation := createAdminAddressUsageSnapshot(t, store, user.ID, "fake", domain.AddressValidationPurposeRecipient, domain.AddressValidationDeliverable, "deliverable", domain.AddressCorrectionNone, "deliverable", true)
	returnValidation := createAdminAddressUsageSnapshot(t, store, user.ID, "fake", domain.AddressValidationPurposeReturn, domain.AddressValidationDeliverable, "deliverable", domain.AddressCorrectionNone, "deliverable", true)
	returnAddress := domain.NewReturnAddress(user.ID, "Sensitive Sender", domain.NewAddress("456 Return Road\nArlington, VA 22201"), "US")
	returnAddress.AddressValidationID = returnValidation.ID
	if _, err := store.SaveReturnAddress(ctx, returnAddress); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	letter := domain.NewLetterDraft("Sensitive Sender", "Sensitive Recipient", domain.NewAddress("123 Private Lane\nArlington, VA 22201"), "Secret body that must not appear in admin output.")
	letter.UserID = user.ID
	letter.State = domain.StateQueued
	letter.RecipientAddressValidationID = recipientValidation.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedArtifact(
		letter,
		"application/pdf",
		"admin-paid-artifact-hash-"+idempotencyKey,
		2,
		[]byte("%PDF-1.4 paid admin detail"),
		[]string{"Secret preview that must not appear"},
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "payment-"+idempotencyKey)
	intent.Provider = "stripe"
	intent.ProviderIntentID = "pi_secret_paid_detail_" + idempotencyKey
	intent.ProviderCheckoutSessionID = "cs_secret_paid_detail_" + idempotencyKey
	intent.ProviderPaymentIntentID = "pi_secret_paid_detail_final_" + idempotencyKey
	intent.CheckoutURL = "https://checkout.example.test/private/" + idempotencyKey
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.PageCount
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	order := domain.NewMailOrder(user.ID, letter.ID, artifact.ID, "order-"+idempotencyKey)
	order.Currency = "USD"
	order.AmountCents = 299
	order.ArtifactHash = artifact.ContentHash
	order.PageCount = artifact.PageCount
	order.ReturnName = "Sensitive Sender"
	order.ReturnAddress = domain.NewAddress("456 Return Road\nArlington, VA 22201")
	order.RecipientAddressValidationID = recipientValidation.ID
	order.ReturnAddressValidationID = returnValidation.ID
	order, err = store.CreateMailOrder(ctx, order)
	if err != nil {
		t.Fatalf("create mail order: %v", err)
	}
	attempt := domain.NewPaymentAttempt(user.ID, order.ID, 1, "attempt-"+idempotencyKey)
	attempt.Provider = "stripe"
	attempt.ProviderIntentID = "pi_secret_paid_detail_" + idempotencyKey
	attempt.ProviderCheckoutSessionID = "cs_secret_paid_detail_" + idempotencyKey
	attempt.ProviderPaymentIntentID = "pi_secret_paid_detail_final_" + idempotencyKey
	attempt.CheckoutURL = "https://checkout.example.test/private/" + idempotencyKey
	attempt.Status = domain.PaymentAttemptPaid
	attempt.Currency = "USD"
	attempt.AmountCents = 299
	attempt, err = store.CreatePaymentAttempt(ctx, attempt)
	if err != nil {
		t.Fatalf("create payment attempt: %v", err)
	}
	order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, domain.MailOrderPaid, attempt.ID, attempt.ID)
	if err != nil {
		t.Fatalf("mark order paid: %v", err)
	}
	submission := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfillment-"+idempotencyKey)
	submission.Provider = app.FulfillmentProviderFake
	submission, err = store.CreateFulfillmentSubmission(ctx, submission)
	if err != nil {
		t.Fatalf("create fulfillment submission: %v", err)
	}
	return adminPaidOrderFulfillmentFixture{
		letter:              letter,
		artifact:            artifact,
		intent:              intent,
		order:               order,
		attempt:             attempt,
		submission:          submission,
		recipientValidation: recipientValidation,
		returnValidation:    returnValidation,
	}
}

func createAdminLobPaidOrderFixture(t *testing.T, store storage.Store, idempotencyKey string) adminPaidOrderFulfillmentFixture {
	return createAdminLobPaidOrderFixtureWithReturnAddress(t, store, idempotencyKey, domain.NewAddress("456 Return Road\nArlington, VA 22201"))
}

func createAdminLobPaidOrderFixtureWithReturnAddress(t *testing.T, store storage.Store, idempotencyKey string, returnAddressValue domain.Address) adminPaidOrderFulfillmentFixture {
	return createAdminLobPaidOrderFixtureWithReturnSnapshot(t, store, idempotencyKey, returnAddressValue, true, true)
}

func createAdminLobPaidOrderMissingReturnSnapshotFixture(t *testing.T, store storage.Store, idempotencyKey string) adminPaidOrderFulfillmentFixture {
	return createAdminLobPaidOrderFixtureWithReturnSnapshot(t, store, idempotencyKey, domain.NewAddress("456 Return Road\nArlington, VA 22201"), false, false)
}

func createAdminLobPaidOrderFixtureWithReturnSnapshot(t *testing.T, store storage.Store, idempotencyKey string, returnAddressValue domain.Address, includeReturnSnapshot bool, attachProfileValidation bool) adminPaidOrderFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validationService := app.NewAddressValidationService(store, nil)
	recipientAddress := domain.NewAddress("123 Private Lane\nArlington, VA 22201")
	recipientValidation := createAdminApprovedAddressValidation(t, validationService, user.ID, domain.AddressValidationPurposeRecipient, "Sensitive Recipient", recipientAddress)
	returnValidation := createAdminApprovedAddressValidation(t, validationService, user.ID, domain.AddressValidationPurposeReturn, "Sensitive Sender", returnAddressValue)
	recipientCanonical, ok := app.ApprovedCanonicalAddress(recipientValidation)
	if !ok {
		t.Fatalf("recipient validation missing canonical address")
	}
	returnCanonical, ok := app.ApprovedCanonicalAddress(returnValidation)
	if !ok {
		t.Fatalf("return validation missing canonical address")
	}
	returnApproval, err := store.GetAddressValidationApprovalByValidation(ctx, returnValidation.ID)
	if err != nil {
		t.Fatalf("get return validation approval: %v", err)
	}
	returnAddress := domain.NewReturnAddress(user.ID, returnCanonical.Name, returnCanonical.Address, returnCanonical.Country)
	if attachProfileValidation {
		returnAddress.ApplyReturnAddressValidationApproval(returnApproval.ID, returnValidation.ID)
	}
	if _, err := store.SaveReturnAddress(ctx, returnAddress); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	letter := domain.NewLetterDraft(returnCanonical.Name, recipientCanonical.Name, recipientCanonical.Address, "Secret body that must not appear in admin output.")
	letter.UserID = user.ID
	letter.State = domain.StatePaymentAuthorized
	letter.RecipientAddressValidationID = recipientValidation.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedMailpieceArtifact(
		letter,
		pdf.Format,
		pdf.ContentHash,
		pdf.PageCount,
		pdf.WrittenPageCount,
		pdf.Content,
		render.PreviewLines(pdf, 6),
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "payment-lob-"+idempotencyKey)
	intent.Provider = "stripe"
	intent.ProviderIntentID = "cs_secret_lob_" + idempotencyKey
	intent.ProviderCheckoutSessionID = "cs_secret_lob_" + idempotencyKey
	intent.ProviderPaymentIntentID = "pi_secret_lob_" + idempotencyKey
	intent.CheckoutURL = "https://checkout.example.test/private/" + idempotencyKey
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.CustomerPageCount()
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	order := domain.NewMailOrder(user.ID, letter.ID, artifact.ID, "order-lob-"+idempotencyKey)
	order.Currency = "USD"
	order.AmountCents = 299
	order.ArtifactHash = artifact.ContentHash
	order.PageCount = artifact.CustomerPageCount()
	order.RecipientAddressValidationID = recipientValidation.ID
	if includeReturnSnapshot {
		order.ReturnName = returnCanonical.Name
		order.ReturnAddress = returnCanonical.Address
		order.ReturnAddressValidationID = returnValidation.ID
	}
	order, err = store.CreateMailOrder(ctx, order)
	if err != nil {
		t.Fatalf("create mail order: %v", err)
	}
	attempt := domain.NewPaymentAttempt(user.ID, order.ID, 1, "attempt-lob-"+idempotencyKey)
	attempt.Provider = "stripe"
	attempt.ProviderIntentID = intent.ProviderIntentID
	attempt.ProviderCheckoutSessionID = intent.ProviderCheckoutSessionID
	attempt.ProviderPaymentIntentID = intent.ProviderPaymentIntentID
	attempt.CheckoutURL = intent.CheckoutURL
	attempt.Status = domain.PaymentAttemptPaid
	attempt.Currency = "USD"
	attempt.AmountCents = 299
	attempt, err = store.CreatePaymentAttempt(ctx, attempt)
	if err != nil {
		t.Fatalf("create payment attempt: %v", err)
	}
	order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, domain.MailOrderPaid, attempt.ID, attempt.ID)
	if err != nil {
		t.Fatalf("mark order paid: %v", err)
	}
	return adminPaidOrderFulfillmentFixture{
		letter:              letter,
		artifact:            artifact,
		intent:              intent,
		order:               order,
		attempt:             attempt,
		recipientValidation: recipientValidation,
		returnValidation:    returnValidation,
	}
}

func createAdminApprovedAddressValidation(t *testing.T, service *app.AddressValidationService, userID domain.UserID, purpose domain.AddressValidationPurpose, name string, address domain.Address) domain.AddressValidation {
	t.Helper()
	validation, err := service.ValidateAddress(context.Background(), app.AddressValidationInput{
		UserID:  userID,
		Purpose: purpose,
		Name:    name,
		Address: address,
		Country: "US",
	})
	if err != nil {
		t.Fatalf("validate %s address: %v", purpose, err)
	}
	validation, err = service.ApproveAddressValidation(context.Background(), userID, validation.ID)
	if err != nil {
		t.Fatalf("approve %s address: %v", purpose, err)
	}
	return validation
}

func setLobTestModeAdminEnv(t *testing.T, baseURL string) {
	t.Helper()
	t.Setenv("SNAILMAIL_FULFILLMENT_ENABLED", "false")
	t.Setenv("SNAILMAIL_FULFILLMENT_LIVE_SENDS", "false")
	t.Setenv("SNAILMAIL_FULFILLMENT_WORKER_LOOP", "false")
	t.Setenv("SNAILMAIL_FULFILLMENT_PROVIDER", "lob")
	t.Setenv("LOB_API_KEY", "test_lob_key")
	t.Setenv("LOB_API_BASE_URL", baseURL)
}

func assertNoSupportCancelOutputLeaks(t *testing.T, text string) {
	t.Helper()
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"Secret preview",
		"123 Private",
		"456 Return",
		"pi_secret",
		"cs_secret",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("support cancel output leaked %q: %q", leaked, text)
		}
	}
}

func assertAdminRecoveryOutputNoLeaks(t *testing.T, text string) {
	t.Helper()
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"Secret preview",
		"123 Private",
		"456 Return",
		"pi_secret",
		"cs_secret",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("admin recovery output leaked %q: %q", leaked, text)
		}
	}
}

func createAdminFulfillmentSubmission(t *testing.T, store storage.Store, idempotencyKey string) domain.FulfillmentSubmission {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), "Hello from admin recovery.")
	letter.UserID = user.ID
	letter.State = domain.StateQueued
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedArtifact(
		letter,
		"application/pdf",
		"admin-artifact-hash-"+idempotencyKey,
		1,
		[]byte("%PDF-1.4 admin test"),
		[]string{"admin test"},
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "payment-"+idempotencyKey)
	intent.Provider = "fake"
	intent.ProviderIntentID = "pi_" + idempotencyKey
	intent.ProviderPaymentIntentID = intent.ProviderIntentID
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.PageCount
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	submission := domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, idempotencyKey)
	submission.Provider = app.FulfillmentProviderFake
	return submission
}
