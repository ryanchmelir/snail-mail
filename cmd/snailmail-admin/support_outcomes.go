package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type supportOutcomeKind string

const (
	supportOutcomeRefund       supportOutcomeKind = "refund"
	supportOutcomeCancellation supportOutcomeKind = "cancellation_provider_reconciliation"
	supportOutcomeManualReview supportOutcomeKind = "manual_review"
)

type supportOutcomeOptions struct {
	Kind        supportOutcomeKind
	MailRef     string
	Receipt     string
	Around      time.Time
	Window      time.Duration
	OrderID     domain.MailOrderID
	Submission  domain.FulfillmentSubmissionID
	Outcome     string
	ReasonCode  string
	Idempotency string
	Apply       bool
}

type supportOutcomeTarget struct {
	Lookup string

	MailReference string
	Order         domain.MailOrder
	Letter        domain.Letter
	Artifact      domain.RenderedArtifact
	Attempt       domain.PaymentAttempt
	AttemptFound  bool
	PaymentIntent domain.PaymentIntent
	Submission    domain.FulfillmentSubmission
	MailEvents    []domain.MailEvent
}

type supportOutcomeRecord struct {
	EventID     domain.MailEventID
	Kind        supportOutcomeKind
	Outcome     string
	ReasonCode  string
	Idempotency string
	OrderID     domain.MailOrderID
	Submission  domain.FulfillmentSubmissionID
	CreatedAt   time.Time
}

type supportOutcomeReport struct {
	Mode    string
	Kind    supportOutcomeKind
	Outcome string
	Reason  string

	Lookup                    string
	Result                    string
	ReceiptEmailFilterPresent bool
	AroundFilterPresent       bool
	Around                    time.Time
	Window                    time.Duration
	PaymentIntentsScanned     int
	Candidates                []paymentOrderSupportCandidate
	Target                    supportOutcomeTarget

	Idempotency string
	Ready       bool
	Applied     bool
	Duplicate   bool
	Event       domain.MailEvent
	Records     []supportOutcomeRecord
	Issues      []string
}

func runSupportAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeSupportUsage(stdout)
		return nil
	}
	switch args[0] {
	case "outcomes":
		return runSupportOutcomesAdmin(ctx, args[1:], stdout, stderr, openStore)
	default:
		writeSupportUsage(stderr)
		return fmt.Errorf("unknown support command %q", args[0])
	}
}

func runSupportOutcomesAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeSupportOutcomesUsage(stdout)
		return nil
	}
	switch args[0] {
	case "record-refund":
		return runSupportOutcomeRecord(ctx, args[1:], stdout, stderr, openStore, supportOutcomeRefund)
	case "record-cancellation":
		return runSupportOutcomeRecord(ctx, args[1:], stdout, stderr, openStore, supportOutcomeCancellation)
	case "record-manual-review":
		return runSupportOutcomeRecord(ctx, args[1:], stdout, stderr, openStore, supportOutcomeManualReview)
	default:
		writeSupportOutcomesUsage(stderr)
		return fmt.Errorf("unknown support outcomes command %q", args[0])
	}
}

func runSupportOutcomeRecord(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener, kind supportOutcomeKind) error {
	fs := flag.NewFlagSet("snailmail-admin support outcomes "+supportOutcomeCommandName(kind), flag.ContinueOnError)
	fs.SetOutput(stderr)
	mailRefRaw := fs.String("mail-ref", "", "customer-visible mail reference")
	receiptRaw := fs.String("receipt-email", "", "optional receipt email used only to disambiguate mail reference lookup")
	aroundRaw := fs.String("around", "", "optional approximate order time as RFC3339")
	window := fs.Duration("window", 24*time.Hour, "time window around --around")
	orderIDRaw := fs.String("order-id", "", "internal mail order id")
	submissionIDRaw := fs.String("submission-id", "", "internal fulfillment submission id")
	outcomeRaw := fs.String("outcome", "", "support outcome code")
	reasonRaw := fs.String("reason-code", "", "redacted reason code; do not include customer/provider data")
	idempotencyRaw := fs.String("idempotency-key", "", "optional support-safe idempotency key")
	dryRun := fs.Bool("dry-run", false, "report what would be recorded without changing state")
	apply := fs.Bool("apply", false, "append the redacted support outcome")
	confirm := fs.Bool("confirm-record-outcome", false, "confirm support intends to record this redacted outcome")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *dryRun && *apply {
		return errors.New("--dry-run cannot be combined with --apply")
	}
	if *confirm && !*apply {
		return errors.New("--confirm-record-outcome requires --apply")
	}
	if *apply && !*confirm {
		return errors.New("record outcome apply requires --confirm-record-outcome")
	}

	var around time.Time
	if strings.TrimSpace(*aroundRaw) != "" {
		parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(*aroundRaw))
		if err != nil {
			return fmt.Errorf("parse --around: %w", err)
		}
		around = parsed
	}
	if *window <= 0 {
		return errors.New("--window must be positive")
	}

	outcome, err := normalizeSupportOutcome(kind, *outcomeRaw)
	if err != nil {
		return err
	}
	reason, err := normalizeSupportOutcomeCode(*reasonRaw, "--reason-code")
	if err != nil {
		return err
	}
	idempotency, err := normalizeSupportOutcomeOptionalCode(*idempotencyRaw, "--idempotency-key")
	if err != nil {
		return err
	}

	opts := supportOutcomeOptions{
		Kind:        kind,
		MailRef:     *mailRefRaw,
		Receipt:     *receiptRaw,
		Around:      around,
		Window:      *window,
		OrderID:     domain.MailOrderID(strings.TrimSpace(*orderIDRaw)),
		Submission:  domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionIDRaw)),
		Outcome:     outcome,
		ReasonCode:  reason,
		Idempotency: idempotency,
		Apply:       *apply,
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	report, err := recordSupportOutcome(ctx, handle.Store, opts)
	writeSupportOutcomeReport(stdout, report)
	if err != nil {
		return err
	}
	return nil
}

func recordSupportOutcome(ctx context.Context, store storage.Store, opts supportOutcomeOptions) (supportOutcomeReport, error) {
	report := supportOutcomeReport{
		Mode:    "dry-run",
		Kind:    opts.Kind,
		Outcome: opts.Outcome,
		Reason:  opts.ReasonCode,
		Result:  "not_ready",
	}
	if opts.Apply {
		report.Mode = "apply"
	}
	if store == nil {
		return report, storage.ErrInvalidArgument
	}
	if !opts.Kind.valid() || opts.Outcome == "" || opts.ReasonCode == "" {
		return report, storage.ErrInvalidArgument
	}

	target, candidates, scanned, result, err := resolveSupportOutcomeTarget(ctx, store, opts)
	report.Target = target
	report.Candidates = candidates
	report.PaymentIntentsScanned = scanned
	report.Result = result
	report.Lookup = target.Lookup
	report.ReceiptEmailFilterPresent = normalizeSupportEmail(opts.Receipt) != ""
	report.AroundFilterPresent = !opts.Around.IsZero()
	report.Around = opts.Around
	report.Window = opts.Window
	if err != nil {
		return report, err
	}
	switch result {
	case "found":
	default:
		report.Issues = append(report.Issues, "lookup_"+result)
		return report, nil
	}

	report.Records = supportOutcomeRecordsFromEvents(target.MailEvents)
	report.Idempotency = opts.Idempotency
	if report.Idempotency == "" {
		report.Idempotency = defaultSupportOutcomeIdempotency(opts, target)
	}
	if err := rejectSupportOutcomeSensitiveCode(report.Idempotency, "--idempotency-key"); err != nil {
		return report, err
	}
	if existing, ok := findSupportOutcomeByIdempotency(report.Records, report.Idempotency); ok {
		report.Duplicate = true
		report.Event = domain.MailEvent{
			ID:        existing.EventID,
			LetterID:  target.Letter.ID,
			UserID:    target.Letter.UserID,
			Type:      domain.MailEventSupportOutcome,
			Message:   supportOutcomeMessage(existing.Kind, existing.Outcome, existing.ReasonCode, existing.Idempotency, existing.OrderID, existing.Submission),
			CreatedAt: existing.CreatedAt,
		}
		report.Ready = true
		report.Result = "found"
		return report, nil
	}

	report.Ready = true
	if !opts.Apply {
		return report, nil
	}

	message := supportOutcomeMessage(opts.Kind, opts.Outcome, opts.ReasonCode, report.Idempotency, target.Order.ID, target.Submission.ID)
	event, err := store.AppendMailEvent(ctx, domain.NewSupportOutcomeEvent(target.Letter, message))
	if err != nil {
		return report, err
	}
	report.Applied = true
	report.Event = event
	events, listErr := store.ListMailEvents(ctx, target.Letter.ID)
	if listErr == nil {
		report.Records = supportOutcomeRecordsFromEvents(events)
	}
	return report, nil
}

func resolveSupportOutcomeTarget(ctx context.Context, store storage.Store, opts supportOutcomeOptions) (supportOutcomeTarget, []paymentOrderSupportCandidate, int, string, error) {
	lookupCount := 0
	if strings.TrimSpace(opts.MailRef) != "" {
		lookupCount++
	}
	if opts.OrderID != "" {
		lookupCount++
	}
	if opts.Submission != "" {
		lookupCount++
	}
	if lookupCount != 1 {
		return supportOutcomeTarget{}, nil, 0, "not_ready", errors.New("provide exactly one of --mail-ref, --order-id, or --submission-id")
	}

	if strings.TrimSpace(opts.MailRef) != "" {
		mailRef, err := normalizeSupportMailReference(opts.MailRef)
		if err != nil {
			return supportOutcomeTarget{}, nil, 0, "not_ready", err
		}
		lookup, err := loadPaymentOrderSupportLookup(ctx, store, paymentOrderSupportLookupOptions{
			MailReference: mailRef,
			ReceiptEmail:  opts.Receipt,
			Around:        opts.Around,
			Window:        opts.Window,
		})
		if err != nil {
			return supportOutcomeTarget{}, nil, 0, "not_ready", err
		}
		if lookup.Result != "found" {
			return supportOutcomeTarget{Lookup: "mail_reference", MailReference: mailRef}, lookup.Candidates, lookup.PaymentIntentsScanned, lookup.Result, nil
		}
		target := supportOutcomeTargetFromCandidate(lookup.Candidates[0])
		target.Lookup = "mail_reference"
		target.MailReference = mailRef
		target.MailEvents, _ = store.ListMailEvents(ctx, target.Letter.ID)
		return target, lookup.Candidates, lookup.PaymentIntentsScanned, "found", nil
	}

	view, err := loadPaymentOrderDetailView(ctx, store, opts.OrderID, opts.Submission)
	if err != nil {
		return supportOutcomeTarget{}, nil, 0, "not_ready", err
	}
	target := supportOutcomeTargetFromDetail(view)
	if opts.OrderID != "" {
		target.Lookup = "order_id"
	} else {
		target.Lookup = "submission_id"
	}
	target.MailEvents, _ = store.ListMailEvents(ctx, target.Letter.ID)
	return target, nil, 0, "found", nil
}

func supportOutcomeTargetFromCandidate(candidate paymentOrderSupportCandidate) supportOutcomeTarget {
	return supportOutcomeTarget{
		Order:         candidate.Order,
		Letter:        candidate.Letter,
		Artifact:      candidate.Artifact,
		Attempt:       candidate.Attempt,
		AttemptFound:  candidate.AttemptFound,
		PaymentIntent: candidate.PaymentIntent,
		Submission:    candidate.Submission,
	}
}

func supportOutcomeTargetFromDetail(view paymentOrderDetailView) supportOutcomeTarget {
	return supportOutcomeTarget{
		Order:         view.Order,
		Letter:        view.Letter,
		Artifact:      view.Artifact,
		Attempt:       view.Attempt,
		AttemptFound:  view.AttemptFound,
		PaymentIntent: view.PaymentIntent,
		Submission:    view.Submission,
		MailEvents:    view.MailEvents,
	}
}

func writeSupportOutcomeReport(w io.Writer, report supportOutcomeReport) {
	fmt.Fprintln(w, "support_outcome_record=true")
	fmt.Fprintf(w, "mode: %s\n", emptyDash(report.Mode))
	fmt.Fprintf(w, "kind: %s\n", emptyDash(string(report.Kind)))
	fmt.Fprintf(w, "outcome: %s\n", emptyDash(report.Outcome))
	fmt.Fprintf(w, "reason_code: %s\n", emptyDash(report.Reason))
	fmt.Fprintf(w, "lookup: %s\n", emptyDash(report.Lookup))
	fmt.Fprintf(w, "result: %s\n", emptyDash(report.Result))
	fmt.Fprintf(w, "ready_to_record: %t\n", report.Ready)
	fmt.Fprintf(w, "applied: %t\n", report.Applied)
	fmt.Fprintf(w, "duplicate: %t\n", report.Duplicate)
	fmt.Fprintf(w, "idempotency_key: %s\n", emptyDash(report.Idempotency))
	fmt.Fprintf(w, "support_event_id: %s\n", emptyDash(string(report.Event.ID)))
	fmt.Fprintf(w, "support_event_count: %d\n", len(report.Records))
	fmt.Fprintf(w, "receipt_email_filter_present: %t\n", report.ReceiptEmailFilterPresent)
	fmt.Fprintf(w, "around_filter_present: %t\n", report.AroundFilterPresent)
	if report.AroundFilterPresent {
		fmt.Fprintf(w, "around: %s\n", formatAdminTime(report.Around))
		fmt.Fprintf(w, "window: %s\n", report.Window)
	}
	if report.PaymentIntentsScanned > 0 {
		fmt.Fprintf(w, "payment_intents_scanned: %d\n", report.PaymentIntentsScanned)
	}
	fmt.Fprintf(w, "candidate_count: %d\n", len(report.Candidates))
	switch report.Result {
	case "found":
		writeSupportOutcomeTarget(w, report.Target)
		writeSupportOutcomeLatest(w, "", report.Records)
	case "ambiguous":
		for i, candidate := range report.Candidates {
			writePaymentOrderSupportCandidateSummary(w, candidate, fmt.Sprintf("candidate_%d_", i+1))
		}
	case "no_result":
	}
	fmt.Fprintf(w, "issue_count: %d\n", len(report.Issues))
	for _, issue := range report.Issues {
		fmt.Fprintf(w, "issue: %s\n", issue)
	}
	switch {
	case report.Duplicate:
		fmt.Fprintln(w, "operator_note: matching support outcome was already recorded; no duplicate event was appended")
	case report.Applied:
		fmt.Fprintln(w, "operator_note: redacted support outcome recorded; this command does not call Stripe or Lob")
	case report.Ready:
		fmt.Fprintln(w, "operator_note: dry-run passed; apply once with --apply --confirm-record-outcome after provider/payment action is approved")
	case report.Result == "ambiguous":
		fmt.Fprintln(w, "operator_note: multiple redacted candidates matched; ask for receipt email or approximate time before recording")
	case report.Result == "no_result":
		fmt.Fprintln(w, "operator_note: no matching order found; verify the mail reference, receipt email, approximate time, or internal id")
	default:
		fmt.Fprintln(w, "operator_note: not ready to record; inspect issues before any support action")
	}
}

func writeSupportOutcomeTarget(w io.Writer, target supportOutcomeTarget) {
	fmt.Fprintf(w, "mail_order_id: %s\n", emptyDash(string(target.Order.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(target.Letter.ID)))
	fmt.Fprintf(w, "letter_state: %s\n", emptyDash(string(target.Letter.State)))
	fmt.Fprintf(w, "mail_order_status: %s\n", emptyDash(string(target.Order.Status)))
	fmt.Fprintf(w, "mail_order_paid_at: %s\n", formatAdminTime(target.Order.PaidAt))
	fmt.Fprintf(w, "mail_order_refunded_at: %s\n", formatAdminTime(target.Order.RefundedAt))
	fmt.Fprintf(w, "payment_attempt_id: %s\n", emptyDash(string(target.Attempt.ID)))
	fmt.Fprintf(w, "payment_attempt_status: %s\n", emptyDash(string(target.Attempt.Status)))
	fmt.Fprintf(w, "payment_provider: %s\n", emptyDash(target.Attempt.Provider))
	fmt.Fprintf(w, "payment_provider_references_present: %t\n", target.Attempt.ProviderIntentID != "" || target.Attempt.ProviderCheckoutSessionID != "" || target.Attempt.ProviderPaymentIntentID != "")
	fmt.Fprintf(w, "payment_intent_status: %s\n", emptyDash(string(target.PaymentIntent.Status)))
	fmt.Fprintf(w, "checkout_url_present: %t\n", target.Attempt.CheckoutURL != "" || target.PaymentIntent.CheckoutURL != "")
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", emptyDash(string(target.Artifact.ID)))
	fmt.Fprintf(w, "customer_letter_page_count: %d\n", target.Order.PageCount)
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", target.Artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", target.Artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", target.Artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", target.Artifact.ByteCount)
	fmt.Fprintf(w, "rendered_artifact_hash_present: %t\n", strings.TrimSpace(target.Artifact.ContentHash) != "")
	fmt.Fprintf(w, "fulfillment_submission_id: %s\n", emptyDash(string(target.Submission.ID)))
	fmt.Fprintf(w, "fulfillment_submission_status: %s\n", emptyDash(string(target.Submission.Status)))
	fmt.Fprintf(w, "fulfillment_submission_provider: %s\n", emptyDash(target.Submission.Provider))
	fmt.Fprintf(w, "fulfillment_provider_submission_id_present: %t\n", target.Submission.ProviderSubmissionID != "")
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", target.Submission.AttemptCount)
	fmt.Fprintf(w, "fulfillment_failure_code: %s\n", emptyDash(target.Submission.FailureCode))
	fmt.Fprintf(w, "fulfillment_failure_message_present: %t\n", target.Submission.FailureMessage != "")
}

func writeSupportOutcomeLatest(w io.Writer, prefix string, records []supportOutcomeRecord) {
	fmt.Fprintf(w, "%ssupport_outcome_count: %d\n", prefix, len(records))
	if len(records) == 0 {
		fmt.Fprintf(w, "%slatest_support_outcome_kind: -\n", prefix)
		fmt.Fprintf(w, "%slatest_support_outcome: -\n", prefix)
		fmt.Fprintf(w, "%slatest_support_outcome_reason_code: -\n", prefix)
		fmt.Fprintf(w, "%slatest_support_outcome_created_at: -\n", prefix)
		return
	}
	latest := records[len(records)-1]
	fmt.Fprintf(w, "%slatest_support_outcome_kind: %s\n", prefix, latest.Kind)
	fmt.Fprintf(w, "%slatest_support_outcome: %s\n", prefix, latest.Outcome)
	fmt.Fprintf(w, "%slatest_support_outcome_reason_code: %s\n", prefix, latest.ReasonCode)
	fmt.Fprintf(w, "%slatest_support_outcome_created_at: %s\n", prefix, formatAdminTime(latest.CreatedAt))
}

func supportOutcomeRecordsFromEvents(events []domain.MailEvent) []supportOutcomeRecord {
	var records []supportOutcomeRecord
	for _, event := range events {
		record, ok := supportOutcomeRecordFromEvent(event)
		if ok {
			records = append(records, record)
		}
	}
	sort.Slice(records, func(i, j int) bool {
		if !records[i].CreatedAt.Equal(records[j].CreatedAt) {
			return records[i].CreatedAt.Before(records[j].CreatedAt)
		}
		return string(records[i].EventID) < string(records[j].EventID)
	})
	return records
}

func supportOutcomeRecordFromEvent(event domain.MailEvent) (supportOutcomeRecord, bool) {
	if event.Type != domain.MailEventSupportOutcome {
		return supportOutcomeRecord{}, false
	}
	fields := supportOutcomeMessageFields(event.Message)
	kind := supportOutcomeKind(fields["kind"])
	if !kind.valid() || fields["outcome"] == "" || fields["reason"] == "" || fields["idempotency_key"] == "" {
		return supportOutcomeRecord{}, false
	}
	return supportOutcomeRecord{
		EventID:     event.ID,
		Kind:        kind,
		Outcome:     fields["outcome"],
		ReasonCode:  fields["reason"],
		Idempotency: fields["idempotency_key"],
		OrderID:     domain.MailOrderID(emptyDashToEmpty(fields["order_id"])),
		Submission:  domain.FulfillmentSubmissionID(emptyDashToEmpty(fields["submission_id"])),
		CreatedAt:   event.CreatedAt,
	}, true
}

func supportOutcomeMessageFields(message string) map[string]string {
	fields := make(map[string]string)
	parts := strings.Fields(strings.TrimSpace(message))
	if len(parts) == 0 || parts[0] != "support_outcome" {
		return fields
	}
	for _, part := range parts[1:] {
		key, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		fields[key] = value
	}
	return fields
}

func findSupportOutcomeByIdempotency(records []supportOutcomeRecord, idempotency string) (supportOutcomeRecord, bool) {
	for _, record := range records {
		if record.Idempotency == idempotency {
			return record, true
		}
	}
	return supportOutcomeRecord{}, false
}

func supportOutcomeMessage(kind supportOutcomeKind, outcome, reason, idempotency string, orderID domain.MailOrderID, submissionID domain.FulfillmentSubmissionID) string {
	return fmt.Sprintf("support_outcome kind=%s outcome=%s reason=%s idempotency_key=%s order_id=%s submission_id=%s",
		kind,
		outcome,
		reason,
		idempotency,
		emptyDash(string(orderID)),
		emptyDash(string(submissionID)),
	)
}

func defaultSupportOutcomeIdempotency(opts supportOutcomeOptions, target supportOutcomeTarget) string {
	parts := []string{
		"support_outcome",
		string(opts.Kind),
		string(target.Order.ID),
		emptyDash(string(target.Submission.ID)),
		opts.Outcome,
		opts.ReasonCode,
	}
	return strings.Join(parts, ":")
}

func supportOutcomeCommandName(kind supportOutcomeKind) string {
	switch kind {
	case supportOutcomeRefund:
		return "record-refund"
	case supportOutcomeCancellation:
		return "record-cancellation"
	case supportOutcomeManualReview:
		return "record-manual-review"
	default:
		return "record"
	}
}

func (k supportOutcomeKind) valid() bool {
	switch k {
	case supportOutcomeRefund, supportOutcomeCancellation, supportOutcomeManualReview:
		return true
	default:
		return false
	}
}

func normalizeSupportOutcome(kind supportOutcomeKind, raw string) (string, error) {
	outcome, err := normalizeSupportOutcomeCode(raw, "--outcome")
	if err != nil {
		return "", err
	}
	if !supportOutcomeAllowed(kind, outcome) {
		return "", fmt.Errorf("--outcome %q is not valid for %s", outcome, supportOutcomeCommandName(kind))
	}
	return outcome, nil
}

func supportOutcomeAllowed(kind supportOutcomeKind, outcome string) bool {
	allowed := map[supportOutcomeKind]map[string]struct{}{
		supportOutcomeRefund: {
			"refunded":            {},
			"refund_pending":      {},
			"refund_denied":       {},
			"refund_not_required": {},
		},
		supportOutcomeCancellation: {
			"cancelled_before_provider": {},
			"provider_cancelled":        {},
			"provider_cannot_cancel":    {},
			"no_provider_mailpiece":     {},
			"provider_mailpiece_exists": {},
			"reconciled_failed":         {},
		},
		supportOutcomeManualReview: {
			"blocked":       {},
			"manual_review": {},
			"released":      {},
			"escalated":     {},
		},
	}
	_, ok := allowed[kind][outcome]
	return ok
}

func normalizeSupportOutcomeCode(raw string, flagName string) (string, error) {
	value := strings.ToLower(strings.TrimSpace(raw))
	if value == "" {
		return "", fmt.Errorf("%s is required", flagName)
	}
	if len(value) > 96 {
		return "", fmt.Errorf("%s is too long", flagName)
	}
	for _, r := range value {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '_' || r == '-' || r == '.' || r == ':' {
			continue
		}
		return "", fmt.Errorf("%s may contain only lowercase letters, digits, _, -, ., or :", flagName)
	}
	if err := rejectSupportOutcomeSensitiveCode(value, flagName); err != nil {
		return "", err
	}
	return value, nil
}

func normalizeSupportOutcomeOptionalCode(raw string, flagName string) (string, error) {
	if strings.TrimSpace(raw) == "" {
		return "", nil
	}
	return normalizeSupportOutcomeCode(raw, flagName)
}

func rejectSupportOutcomeSensitiveCode(value string, flagName string) error {
	lower := strings.ToLower(strings.TrimSpace(value))
	if lower == "" {
		return nil
	}
	for _, forbidden := range []string{
		"http://",
		"https://",
		"secret",
		"sk_",
		"rk_",
		"whsec_",
		"cs_",
		"pi_",
		"ch_",
		"re_",
		"rf_",
		"ltr_",
	} {
		if strings.Contains(lower, forbidden) {
			return fmt.Errorf("%s must not contain secrets, provider ids, URLs, or raw payment references", flagName)
		}
	}
	return nil
}

func emptyDashToEmpty(value string) string {
	if value == "-" {
		return ""
	}
	return value
}
