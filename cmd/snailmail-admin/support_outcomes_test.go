package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestAdminSupportOutcomeRecordRefundByMailRefDryRunApplyAndIdempotent(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 3, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "refund-outcome",
		contentHash:   "support-refund-outcome-hash",
		receiptEmail:  "refund-support@example.test",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StateQueued,
	})

	dryRun := runSupportOutcomeCommand(t, ctx, store,
		"record-refund",
		"--mail-ref", fixture.mailReference,
		"--receipt-email", "refund-support@example.test",
		"--around", now.Format(time.RFC3339),
		"--window", "2h",
		"--outcome", "refunded",
		"--reason-code", "duplicate_charge",
	)
	for _, want := range []string{
		"support_outcome_record=true",
		"mode: dry-run",
		"kind: refund",
		"outcome: refunded",
		"reason_code: duplicate_charge",
		"lookup: mail_reference",
		"result: found",
		"ready_to_record: true",
		"applied: false",
		"duplicate: false",
		"mail_order_id: " + string(fixture.order.ID),
		"support_outcome_count: 0",
	} {
		if !strings.Contains(dryRun, want) {
			t.Fatalf("dry-run output = %q, missing %q", dryRun, want)
		}
	}
	assertSupportOutcomeRedacted(t, dryRun)
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 0)

	applied := runSupportOutcomeCommand(t, ctx, store,
		"record-refund",
		"--mail-ref", fixture.mailReference,
		"--receipt-email", "refund-support@example.test",
		"--outcome", "refunded",
		"--reason-code", "duplicate_charge",
		"--apply",
		"--confirm-record-outcome",
	)
	for _, want := range []string{
		"mode: apply",
		"applied: true",
		"duplicate: false",
		"support_outcome_count: 1",
		"latest_support_outcome_kind: refund",
		"latest_support_outcome: refunded",
		"latest_support_outcome_reason_code: duplicate_charge",
	} {
		if !strings.Contains(applied, want) {
			t.Fatalf("apply output = %q, missing %q", applied, want)
		}
	}
	assertSupportOutcomeRedacted(t, applied)
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 1)

	duplicate := runSupportOutcomeCommand(t, ctx, store,
		"record-refund",
		"--mail-ref", fixture.mailReference,
		"--receipt-email", "refund-support@example.test",
		"--outcome", "refunded",
		"--reason-code", "duplicate_charge",
		"--apply",
		"--confirm-record-outcome",
	)
	for _, want := range []string{
		"mode: apply",
		"applied: false",
		"duplicate: true",
		"support_outcome_count: 1",
	} {
		if !strings.Contains(duplicate, want) {
			t.Fatalf("duplicate output = %q, missing %q", duplicate, want)
		}
	}
	assertSupportOutcomeRedacted(t, duplicate)
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 1)

	lookup := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"support_outcome_count: 1",
		"latest_support_outcome_kind: refund",
		"latest_support_outcome: refunded",
		"latest_support_outcome_reason_code: duplicate_charge",
	} {
		if !strings.Contains(lookup, want) {
			t.Fatalf("support lookup output = %q, missing %q", lookup, want)
		}
	}
	assertSupportOutcomeRedacted(t, lookup)
}

func TestAdminSupportOutcomeRecordCancellationBySubmissionRedacted(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:              "cancel-reconcile",
		contentHash:      "support-cancel-reconcile-hash",
		intentStatus:     domain.PaymentIntentSucceeded,
		orderStatus:      domain.MailOrderPaid,
		attemptStatus:    domain.PaymentAttemptPaid,
		letterState:      domain.StateSubmittedToProvider,
		submissionStatus: domain.FulfillmentStatusSubmitted,
	})

	text := runSupportOutcomeCommand(t, ctx, store,
		"record-cancellation",
		"--submission-id", string(fixture.submission.ID),
		"--outcome", "provider_cannot_cancel",
		"--reason-code", "provider_already_accepted",
		"--apply",
		"--confirm-record-outcome",
	)
	for _, want := range []string{
		"kind: cancellation_provider_reconciliation",
		"outcome: provider_cannot_cancel",
		"reason_code: provider_already_accepted",
		"lookup: submission_id",
		"result: found",
		"applied: true",
		"fulfillment_submission_id: " + string(fixture.submission.ID),
		"fulfillment_submission_status: submitted",
		"fulfillment_provider_submission_id_present: true",
		"support_outcome_count: 1",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("cancellation output = %q, missing %q", text, want)
		}
	}
	assertSupportOutcomeRedacted(t, text)
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 1)
}

func TestAdminSupportOutcomeRecordManualReviewByOrder(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "manual-review",
		contentHash:   "support-manual-review-hash",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StateQueued,
	})

	text := runSupportOutcomeCommand(t, ctx, store,
		"record-manual-review",
		"--order-id", string(fixture.order.ID),
		"--outcome", "blocked",
		"--reason-code", "policy_review",
		"--apply",
		"--confirm-record-outcome",
	)
	for _, want := range []string{
		"kind: manual_review",
		"outcome: blocked",
		"reason_code: policy_review",
		"lookup: order_id",
		"applied: true",
		"mail_order_id: " + string(fixture.order.ID),
		"latest_support_outcome_kind: manual_review",
		"latest_support_outcome: blocked",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("manual-review output = %q, missing %q", text, want)
		}
	}
	assertSupportOutcomeRedacted(t, text)
}

func TestAdminSupportOutcomeMailRefAmbiguousAndNoResult(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	first := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "ambiguous-one",
		contentHash:   "shared-support-outcome-hash",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StateQueued,
	})
	createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "ambiguous-two",
		contentHash:   "shared-support-outcome-hash",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StateQueued,
	})

	ambiguous := runSupportOutcomeCommand(t, ctx, store,
		"record-refund",
		"--mail-ref", first.mailReference,
		"--outcome", "refund_pending",
		"--reason-code", "support_review",
	)
	for _, want := range []string{
		"result: ambiguous",
		"ready_to_record: false",
		"applied: false",
		"candidate_count: 2",
		"candidate_1_mail_order_id:",
		"candidate_2_mail_order_id:",
	} {
		if !strings.Contains(ambiguous, want) {
			t.Fatalf("ambiguous output = %q, missing %q", ambiguous, want)
		}
	}
	assertSupportOutcomeRedacted(t, ambiguous)

	noResult := runSupportOutcomeCommand(t, ctx, store,
		"record-manual-review",
		"--mail-ref", "mail_NOPE",
		"--outcome", "manual_review",
		"--reason-code", "missing_ref",
	)
	for _, want := range []string{
		"result: no_result",
		"ready_to_record: false",
		"applied: false",
		"candidate_count: 0",
		"issue: lookup_no_result",
	} {
		if !strings.Contains(noResult, want) {
			t.Fatalf("no-result output = %q, missing %q", noResult, want)
		}
	}
	assertSupportOutcomeRedacted(t, noResult)
}

func TestAdminSupportOutcomeApplyRequiresConfirmationAndRejectsRawProviderishKeys(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "confirm",
		contentHash:   "support-confirm-hash",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StateQueued,
	})

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"support", "outcomes", "record-refund",
		"--order-id", string(fixture.order.ID),
		"--outcome", "refunded",
		"--reason-code", "duplicate_charge",
		"--apply",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "--confirm-record-outcome") {
		t.Fatalf("apply without confirmation err = %v, output = %q", err, out.String())
	}
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 0)

	out.Reset()
	err = runAdmin(ctx, []string{
		"support", "outcomes", "record-refund",
		"--order-id", string(fixture.order.ID),
		"--outcome", "refunded",
		"--reason-code", "pi_secret_should_not_be_recorded",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "must not contain secrets") {
		t.Fatalf("providerish reason err = %v, output = %q", err, out.String())
	}
	assertSupportOutcomeEventCount(t, ctx, store, fixture.letter.ID, 0)
}

func runSupportOutcomeCommand(t *testing.T, ctx context.Context, store *memory.Store, args ...string) string {
	t.Helper()
	var out bytes.Buffer
	fullArgs := append([]string{"support", "outcomes"}, args...)
	if err := runAdmin(ctx, fullArgs, &out, ioDiscard(), testStoreOpener(store)); err != nil {
		t.Fatalf("run support outcome %v: %v\noutput:\n%s", args, err, out.String())
	}
	return out.String()
}

func assertSupportOutcomeEventCount(t *testing.T, ctx context.Context, store *memory.Store, letterID domain.LetterID, want int) {
	t.Helper()
	events, err := store.ListMailEvents(ctx, letterID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	got := 0
	for _, event := range events {
		if event.Type == domain.MailEventSupportOutcome {
			got++
		}
	}
	if got != want {
		t.Fatalf("support outcome event count = %d, want %d; events = %#v", got, want, events)
	}
}

func assertSupportOutcomeRedacted(t *testing.T, text string) {
	t.Helper()
	assertSupportLookupRedacted(t, text)
	for _, leaked := range []string{
		"refund-support@example.test",
		"pi_secret",
		"cs_secret",
		"lob_secret",
		"ltr_secret",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("support outcome output leaked %q: %q", leaked, text)
		}
	}
}
