package main

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

type supportLookupFixtureOptions struct {
	key              string
	contentHash      string
	receiptEmail     string
	intentStatus     domain.PaymentIntentStatus
	orderStatus      domain.MailOrderStatus
	attemptStatus    domain.PaymentAttemptStatus
	letterState      domain.LetterState
	checkoutStatus   domain.CheckoutLinkStatus
	checkoutExpires  time.Time
	submissionStatus domain.FulfillmentSubmissionStatus
}

type supportLookupFixture struct {
	mailReference string
	letter        domain.Letter
	artifact      domain.RenderedArtifact
	intent        domain.PaymentIntent
	order         domain.MailOrder
	attempt       domain.PaymentAttempt
	submission    domain.FulfillmentSubmission
}

func TestAdminPaymentsOrdersSupportLookupPaid(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 15, 30, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "paid",
		contentHash:   "support-paid-hash",
		receiptEmail:  "receipt-paid@example.test",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StatePaymentAuthorized,
	})

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "support-lookup",
		"--mail-ref", fixture.mailReference,
		"--receipt-email", "receipt-paid@example.test",
		"--around", now.Format(time.RFC3339),
		"--window", "2h",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run support lookup: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"payment_order_support_lookup=true",
		"result: found",
		"candidate_count: 1",
		"receipt_email_filter_present: true",
		"around_filter_present: true",
		"mail_order_id: " + string(fixture.order.ID),
		"payment_state: paid",
		"payment_intent_status: succeeded",
		"latest_attempt_status: paid",
		"checkout_session_state: paid",
		"paid_at: 2026-06-02T15:30:00Z",
		"price: $2.99",
		"page_count: 2",
		"recipient_validation_approved: true",
		"recipient_address_summary_state: checked",
		"recipient_address_summary_evidence_category: exact_deliverable",
		"recipient_address_summary_provider: fake",
		"return_validation_approved: true",
		"return_address_summary_state: checked",
		"return_address_summary_evidence_category: exact_deliverable",
		"return_address_summary_provider: fake",
		"fulfillment_submission_status: missing",
		"support_next_action_investigate_fulfillment: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
	if strings.Contains(text, "receipt-paid@example.test") {
		t.Fatalf("support lookup leaked full receipt email: %q", text)
	}
}

func TestAdminPaymentsOrdersSupportLookupUnpaid(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 16, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:             "unpaid",
		contentHash:     "support-unpaid-hash",
		receiptEmail:    "receipt-unpaid@example.test",
		intentStatus:    domain.PaymentIntentRequiresAction,
		orderStatus:     domain.MailOrderPaymentRequired,
		attemptStatus:   domain.PaymentAttemptOpen,
		letterState:     domain.StatePaymentRequired,
		checkoutStatus:  domain.CheckoutLinkOpen,
		checkoutExpires: time.Now().UTC().Add(24 * time.Hour),
	})

	text := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"result: found",
		"payment_state: open",
		"payment_intent_status: requires_action",
		"latest_attempt_status: open",
		"checkout_session_state: open",
		"checkout_link_status: open",
		"checkout_url_present: true",
		"support_next_action_ask_customer_to_complete_payment: true",
		"support_next_action_retry_payment: false",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupExpired(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 17, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:             "expired",
		contentHash:     "support-expired-hash",
		receiptEmail:    "receipt-expired@example.test",
		intentStatus:    domain.PaymentIntentCanceled,
		orderStatus:     domain.MailOrderPaymentRequired,
		attemptStatus:   domain.PaymentAttemptExpired,
		letterState:     domain.StatePaymentRequired,
		checkoutStatus:  domain.CheckoutLinkExpired,
		checkoutExpires: now.Add(-time.Hour),
	})

	text := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"result: found",
		"payment_state: expired",
		"latest_attempt_status: expired",
		"checkout_session_state: expired",
		"checkout_link_status: expired",
		"support_next_action_retry_payment: true",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupQueuedFulfillment(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 17, 30, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:              "queued",
		contentHash:      "support-queued-hash",
		receiptEmail:     "receipt-queued@example.test",
		intentStatus:     domain.PaymentIntentSucceeded,
		orderStatus:      domain.MailOrderPaid,
		attemptStatus:    domain.PaymentAttemptPaid,
		letterState:      domain.StateQueued,
		submissionStatus: domain.FulfillmentStatusPending,
	})

	text := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"result: found",
		"payment_state: paid",
		"letter_state: queued",
		"fulfillment_submission_id: " + string(fixture.submission.ID),
		"fulfillment_submission_status: pending",
		"fulfillment_provider_submission_id_present: false",
		"fulfillment_attempt_count: 0",
		"support_next_action_fulfillment_wait: true",
		"support_next_action_investigate_fulfillment: false",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupSubmittedFulfillment(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 18, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:              "submitted",
		contentHash:      "support-submitted-hash",
		receiptEmail:     "receipt-submitted@example.test",
		intentStatus:     domain.PaymentIntentSucceeded,
		orderStatus:      domain.MailOrderPaid,
		attemptStatus:    domain.PaymentAttemptPaid,
		letterState:      domain.StateSubmittedToProvider,
		submissionStatus: domain.FulfillmentStatusSubmitted,
	})

	text := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"result: found",
		"payment_state: paid",
		"fulfillment_submission_id: " + string(fixture.submission.ID),
		"fulfillment_submission_status: submitted",
		"fulfillment_provider_submission_id_present: true",
		"fulfillment_submitted_at: 2026-06-02T18:00:00Z",
		"support_next_action_fulfillment_wait: true",
		"support_next_action_investigate_fulfillment: false",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupMailedFulfillment(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 18, 30, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:              "mailed",
		contentHash:      "support-mailed-hash",
		receiptEmail:     "receipt-mailed@example.test",
		intentStatus:     domain.PaymentIntentSucceeded,
		orderStatus:      domain.MailOrderPaid,
		attemptStatus:    domain.PaymentAttemptPaid,
		letterState:      domain.StateMailed,
		submissionStatus: domain.FulfillmentStatusMailed,
	})

	text := runSupportLookupForRef(t, ctx, store, fixture.mailReference)
	for _, want := range []string{
		"result: found",
		"payment_state: paid",
		"letter_state: mailed",
		"fulfillment_submission_status: mailed",
		"fulfillment_provider_submission_id_present: true",
		"fulfillment_submitted_at: 2026-06-02T18:30:00Z",
		"fulfillment_accepted_at: 2026-06-02T18:30:00Z",
		"fulfillment_mailed_at: 2026-06-02T18:30:00Z",
		"support_next_action_fulfillment_wait: false",
		"support_next_action_investigate_fulfillment: false",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupRequiresMailReference(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	var out bytes.Buffer
	err := runAdmin(ctx, []string{"payments", "orders", "support-lookup"}, &out, ioDiscard(), testStoreOpener(store))
	if err == nil || !strings.Contains(err.Error(), "--mail-ref is required") {
		t.Fatalf("error = %v, want missing mail ref", err)
	}
}

func TestAdminPaymentsOrdersSupportLookupAmbiguousReturnsCandidates(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 19, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	first := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "ambiguous-one",
		contentHash:   "support-collision-hash",
		receiptEmail:  "receipt-one@example.test",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StatePaymentAuthorized,
	})
	second := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "ambiguous-two",
		contentHash:   "support-collision-hash",
		receiptEmail:  "receipt-two@example.test",
		intentStatus:  domain.PaymentIntentRequiresAction,
		orderStatus:   domain.MailOrderPaymentRequired,
		attemptStatus: domain.PaymentAttemptOpen,
		letterState:   domain.StatePaymentRequired,
	})
	if first.mailReference != second.mailReference {
		t.Fatalf("fixtures should collide, got %s and %s", first.mailReference, second.mailReference)
	}

	text := runSupportLookupForRef(t, ctx, store, first.mailReference)
	for _, want := range []string{
		"result: ambiguous",
		"candidate_count: 2",
		"support_next_action_collect_more_info: true",
		"candidate_1_mail_reference: " + first.mailReference,
		"candidate_2_mail_reference: " + first.mailReference,
		"operator_note: multiple redacted candidates matched",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupReceiptFilterResolvesAmbiguousReference(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 6, 2, 19, 30, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	first := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "filter-one",
		contentHash:   "support-filter-collision-hash",
		receiptEmail:  "receipt-filter-one@example.test",
		intentStatus:  domain.PaymentIntentSucceeded,
		orderStatus:   domain.MailOrderPaid,
		attemptStatus: domain.PaymentAttemptPaid,
		letterState:   domain.StatePaymentAuthorized,
	})
	second := createSupportLookupFixture(t, store, supportLookupFixtureOptions{
		key:           "filter-two",
		contentHash:   "support-filter-collision-hash",
		receiptEmail:  "receipt-filter-two@example.test",
		intentStatus:  domain.PaymentIntentRequiresAction,
		orderStatus:   domain.MailOrderPaymentRequired,
		attemptStatus: domain.PaymentAttemptOpen,
		letterState:   domain.StatePaymentRequired,
	})
	if first.mailReference != second.mailReference {
		t.Fatalf("fixtures should collide, got %s and %s", first.mailReference, second.mailReference)
	}

	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "support-lookup",
		"--mail-ref", first.mailReference,
		"--receipt-email", "receipt-filter-two@example.test",
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run support lookup: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"result: found",
		"candidate_count: 1",
		"receipt_email_filter_present: true",
		"mail_order_id: " + string(second.order.ID),
		"payment_state: open",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
	if strings.Contains(text, string(first.order.ID)) {
		t.Fatalf("support lookup included filtered-out candidate: %q", text)
	}
	assertSupportLookupRedacted(t, text)
}

func TestAdminPaymentsOrdersSupportLookupNoResult(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()

	text := runSupportLookupForRef(t, ctx, store, "mail_NOPE0")
	for _, want := range []string{
		"result: no_result",
		"candidate_count: 0",
		"support_next_action_collect_more_info: true",
		"operator_note: no matching order found",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("support lookup output = %q, missing %q", text, want)
		}
	}
}

func runSupportLookupForRef(t *testing.T, ctx context.Context, store storage.Store, mailReference string) string {
	t.Helper()
	var out bytes.Buffer
	err := runAdmin(ctx, []string{
		"payments", "orders", "support-lookup",
		"--mail-ref", mailReference,
	}, &out, ioDiscard(), testStoreOpener(store))
	if err != nil {
		t.Fatalf("run support lookup: %v", err)
	}
	return out.String()
}

func createSupportLookupFixture(t *testing.T, store storage.Store, opts supportLookupFixtureOptions) supportLookupFixture {
	t.Helper()
	ctx := context.Background()
	if opts.contentHash == "" {
		opts.contentHash = "support-artifact-hash-" + opts.key
	}
	if opts.intentStatus == "" {
		opts.intentStatus = domain.PaymentIntentRequiresAction
	}
	if opts.orderStatus == "" {
		opts.orderStatus = domain.MailOrderPaymentRequired
	}
	if opts.attemptStatus == "" {
		opts.attemptStatus = domain.PaymentAttemptOpen
	}
	if opts.letterState == "" {
		opts.letterState = domain.StatePaymentRequired
	}

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	recipientAddress := domain.NewAddress("123 Private Lane\nArlington, VA 22201")
	returnAddressLines := domain.NewAddress("456 Return Road\nArlington, VA 22201")
	recipientValidation := createSupportLookupAddressValidation(t, store, user.ID, domain.AddressValidationPurposeRecipient, "Sensitive Recipient", recipientAddress)
	returnValidation := createSupportLookupAddressValidation(t, store, user.ID, domain.AddressValidationPurposeReturn, "Sensitive Sender", returnAddressLines)
	returnAddress := domain.NewReturnAddress(user.ID, "Sensitive Sender", returnAddressLines, "US")
	returnAddress.AddressValidationID = returnValidation.ID
	returnAddress.ReceiptEmail = opts.receiptEmail
	if _, err := store.SaveReturnAddress(ctx, returnAddress); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	letter := domain.NewLetterDraft("Sensitive Sender", "Sensitive Recipient", recipientAddress, "Secret body that must not appear in support output.")
	letter.UserID = user.ID
	letter.State = opts.letterState
	letter.RecipientAddressValidationID = recipientValidation.ID
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedArtifact(
		letter,
		"application/pdf",
		opts.contentHash,
		2,
		[]byte("%PDF-1.4 support lookup"),
		[]string{"Secret preview that must not appear"},
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "payment-"+opts.key)
	intent.Provider = "stripe"
	intent.ProviderIntentID = "pi_secret_support_" + opts.key
	intent.ProviderCheckoutSessionID = "cs_secret_support_" + opts.key
	intent.ProviderPaymentIntentID = "pi_secret_support_final_" + opts.key
	intent.CheckoutURL = "https://checkout.example.test/private/" + opts.key
	intent.Status = opts.intentStatus
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.PageCount
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	order := domain.NewMailOrder(user.ID, letter.ID, artifact.ID, "order-"+opts.key)
	order.Currency = "USD"
	order.AmountCents = 299
	order.ArtifactHash = artifact.ContentHash
	order.PageCount = artifact.PageCount
	order.ReceiptEmail = opts.receiptEmail
	order.ReturnName = "Sensitive Sender"
	order.ReturnAddress = domain.NewAddress("456 Return Road\nArlington, VA 22201")
	order.RecipientAddressValidationID = recipientValidation.ID
	order.ReturnAddressValidationID = returnValidation.ID
	order, err = store.CreateMailOrder(ctx, order)
	if err != nil {
		t.Fatalf("create mail order: %v", err)
	}
	attempt := domain.NewPaymentAttempt(user.ID, order.ID, 1, "attempt-"+opts.key)
	attempt.Provider = "stripe"
	attempt.ProviderIntentID = intent.ProviderIntentID
	attempt.ProviderCheckoutSessionID = intent.ProviderCheckoutSessionID
	attempt.ProviderPaymentIntentID = intent.ProviderPaymentIntentID
	attempt.CheckoutURL = intent.CheckoutURL
	attempt.Status = opts.attemptStatus
	attempt.Currency = "USD"
	attempt.AmountCents = 299
	attempt, err = store.CreatePaymentAttempt(ctx, attempt)
	if err != nil {
		t.Fatalf("create payment attempt: %v", err)
	}
	paidAttemptID := domain.PaymentAttemptID("")
	if opts.orderStatus == domain.MailOrderPaid {
		paidAttemptID = attempt.ID
	}
	order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, opts.orderStatus, attempt.ID, paidAttemptID)
	if err != nil {
		t.Fatalf("update order payment state: %v", err)
	}
	if opts.checkoutStatus != "" {
		expiresAt := opts.checkoutExpires
		if expiresAt.IsZero() {
			expiresAt = time.Now().UTC().Add(24 * time.Hour)
		}
		link := domain.NewCheckoutLink(user.ID, intent.ID, intent.Provider, intent.ProviderCheckoutSessionID, "hash-"+opts.key, "nonce-"+opts.key, expiresAt)
		link, err = store.CreateCheckoutLink(ctx, link)
		if err != nil {
			t.Fatalf("create checkout link: %v", err)
		}
		if opts.checkoutStatus != domain.CheckoutLinkOpen {
			if _, err := store.UpdateCheckoutLinkStatus(ctx, link.ID, opts.checkoutStatus); err != nil {
				t.Fatalf("update checkout link status: %v", err)
			}
		}
	}
	var submission domain.FulfillmentSubmission
	if opts.submissionStatus != "" {
		submission = domain.NewFulfillmentSubmission(user.ID, letter.ID, artifact.ID, intent.ID, "fulfillment-"+opts.key)
		submission.Provider = app.FulfillmentProviderFake
		submission, err = store.CreateFulfillmentSubmission(ctx, submission)
		if err != nil {
			t.Fatalf("create fulfillment submission: %v", err)
		}
		if opts.submissionStatus != domain.FulfillmentStatusPending {
			submission, err = store.UpdateFulfillmentSubmissionStatus(ctx, submission.ID, opts.submissionStatus, "lob_secret_support_"+opts.key, "", "")
			if err != nil {
				t.Fatalf("update fulfillment submission: %v", err)
			}
		}
	}

	return supportLookupFixture{
		mailReference: adminMailReference(artifact.ContentHash),
		letter:        letter,
		artifact:      artifact,
		intent:        intent,
		order:         order,
		attempt:       attempt,
		submission:    submission,
	}
}

func createSupportLookupAddressValidation(t *testing.T, store storage.Store, userID domain.UserID, purpose domain.AddressValidationPurpose, name string, addr domain.Address) domain.AddressValidation {
	t.Helper()
	validation := domain.NewAddressValidation(userID, purpose, name, addr)
	validation.NormalizedName = name
	validation.NormalizedAddress = addr
	validation.Country = "US"
	validation.Provider = "fake"
	validation.Status = domain.AddressValidationDeliverable
	validation.Deliverability = "deliverable"
	validation.CorrectionRequired = domain.AddressCorrectionNone
	validation.DecisionOutcome = domain.AddressValidationDecisionAutoContinue
	validation.CorrectionClass = domain.AddressValidationCorrectionClassSafeStandardization
	created, err := store.CreateAddressValidation(context.Background(), validation)
	if err != nil {
		t.Fatalf("create support lookup address validation: %v", err)
	}
	created, err = app.NewAddressValidationService(store, nil).ApproveAddressValidation(context.Background(), userID, created.ID)
	if err != nil {
		t.Fatalf("approve support lookup address validation: %v", err)
	}
	return created
}

func assertSupportLookupRedacted(t *testing.T, text string) {
	t.Helper()
	for _, leaked := range []string{
		"Sensitive Sender",
		"Sensitive Recipient",
		"Secret body",
		"Secret preview",
		"123 Private",
		"456 Return",
		"pi_secret_support",
		"cs_secret_support",
		"lob_secret_support",
		"https://checkout.example.test/private",
	} {
		if strings.Contains(text, leaked) {
			t.Fatalf("support lookup leaked %q: %q", leaked, text)
		}
	}
}
