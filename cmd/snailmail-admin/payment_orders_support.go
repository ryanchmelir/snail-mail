package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"hash/fnv"
	"io"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type paymentOrderSupportLookupOptions struct {
	MailReference string
	ReceiptEmail  string
	Around        time.Time
	Window        time.Duration
}

type paymentOrderSupportLookupReport struct {
	MailReference         string
	ReceiptEmailFilter    string
	Around                time.Time
	Window                time.Duration
	PaymentIntentsScanned int
	Result                string
	Candidates            []paymentOrderSupportCandidate
}

type paymentOrderSupportCandidate struct {
	MailReference string

	Order         domain.MailOrder
	Letter        domain.Letter
	Artifact      domain.RenderedArtifact
	PaymentIntent domain.PaymentIntent
	Attempt       domain.PaymentAttempt
	AttemptFound  bool
	AttemptCount  int
	CheckoutLink  domain.CheckoutLink
	Submission    domain.FulfillmentSubmission
	MailEvents    []domain.MailEvent

	RecipientValidation        domain.AddressValidation
	RecipientValidationFound   bool
	RecipientValidationSummary app.AddressValidationSupportSummary
	ReturnAddress              domain.ReturnAddress
	ReturnAddressFound         bool
	ReturnValidation           domain.AddressValidation
	ReturnValidationFound      bool
	ReturnValidationSummary    app.AddressValidationSupportSummary

	Issues []string
}

func runPaymentOrderSupportLookup(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments orders support-lookup", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mailReferenceRaw := fs.String("mail-ref", "", "customer-visible mail reference, for example mail_ABCDE")
	receiptEmailRaw := fs.String("receipt-email", "", "optional receipt email to disambiguate candidates")
	aroundRaw := fs.String("around", "", "optional approximate order time as RFC3339")
	window := fs.Duration("window", 24*time.Hour, "time window around --around")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	mailReference, err := normalizeSupportMailReference(*mailReferenceRaw)
	if err != nil {
		return err
	}
	if *window <= 0 {
		return errors.New("--window must be positive")
	}
	var around time.Time
	if strings.TrimSpace(*aroundRaw) != "" {
		around, err = time.Parse(time.RFC3339Nano, strings.TrimSpace(*aroundRaw))
		if err != nil {
			return fmt.Errorf("parse --around: %w", err)
		}
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	report, err := loadPaymentOrderSupportLookup(ctx, handle.Store, paymentOrderSupportLookupOptions{
		MailReference: mailReference,
		ReceiptEmail:  *receiptEmailRaw,
		Around:        around,
		Window:        *window,
	})
	if err != nil {
		return err
	}
	writePaymentOrderSupportLookup(stdout, report)
	return nil
}

func loadPaymentOrderSupportLookup(ctx context.Context, store storage.Store, opts paymentOrderSupportLookupOptions) (paymentOrderSupportLookupReport, error) {
	if store == nil {
		return paymentOrderSupportLookupReport{}, storage.ErrInvalidArgument
	}
	mailReference, err := normalizeSupportMailReference(opts.MailReference)
	if err != nil {
		return paymentOrderSupportLookupReport{}, err
	}
	if opts.Window <= 0 {
		opts.Window = 24 * time.Hour
	}
	receiptEmail := normalizeSupportEmail(opts.ReceiptEmail)
	report := paymentOrderSupportLookupReport{
		MailReference:      mailReference,
		ReceiptEmailFilter: receiptEmail,
		Around:             opts.Around,
		Window:             opts.Window,
		Result:             "no_result",
	}

	intents, err := store.ListPaymentIntentsForBackfill(ctx)
	if err != nil {
		return paymentOrderSupportLookupReport{}, err
	}
	report.PaymentIntentsScanned = len(intents)

	candidatesByKey := make(map[string]paymentOrderSupportCandidate)
	for _, intent := range intents {
		if adminMailReference(
			intent.ArtifactHash,
			string(intent.ArtifactID),
			string(intent.LetterID),
			string(intent.ID),
		) != mailReference {
			continue
		}
		candidate, err := loadPaymentOrderSupportCandidate(ctx, store, mailReference, intent)
		if err != nil {
			return paymentOrderSupportLookupReport{}, err
		}
		if receiptEmail != "" && normalizeSupportEmail(candidate.Order.ReceiptEmail) != receiptEmail {
			continue
		}
		if !opts.Around.IsZero() && !withinSupportLookupWindow(supportCandidateTime(candidate), opts.Around, opts.Window) {
			continue
		}
		key := supportCandidateKey(candidate, intent)
		existing, ok := candidatesByKey[key]
		if ok && supportCandidateSortTime(existing).After(supportCandidateSortTime(candidate)) {
			continue
		}
		candidatesByKey[key] = candidate
	}

	for _, candidate := range candidatesByKey {
		report.Candidates = append(report.Candidates, candidate)
	}
	sort.Slice(report.Candidates, func(i, j int) bool {
		left := supportCandidateSortTime(report.Candidates[i])
		right := supportCandidateSortTime(report.Candidates[j])
		if !left.Equal(right) {
			return left.After(right)
		}
		return string(report.Candidates[i].Order.ID) < string(report.Candidates[j].Order.ID)
	})

	switch len(report.Candidates) {
	case 0:
		report.Result = "no_result"
	case 1:
		report.Result = "found"
	default:
		report.Result = "ambiguous"
	}
	return report, nil
}

func loadPaymentOrderSupportCandidate(ctx context.Context, store storage.Store, mailReference string, intent domain.PaymentIntent) (paymentOrderSupportCandidate, error) {
	candidate := paymentOrderSupportCandidate{
		MailReference: mailReference,
		PaymentIntent: intent,
	}
	var err error
	candidate.Letter, err = store.GetLetter(ctx, intent.LetterID)
	if err != nil {
		return paymentOrderSupportCandidate{}, err
	}
	candidate.Artifact, err = store.GetRenderedArtifact(ctx, intent.ArtifactID)
	if err != nil {
		return paymentOrderSupportCandidate{}, err
	}
	candidate.Order, err = store.GetMailOrderByArtifact(ctx, intent.UserID, intent.LetterID, intent.ArtifactID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			candidate.Issues = append(candidate.Issues, "mail_order_missing")
			return candidate, nil
		}
		return paymentOrderSupportCandidate{}, err
	}
	candidate.Submission, err = store.GetFulfillmentSubmissionByLetter(ctx, candidate.Order.LetterID)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return paymentOrderSupportCandidate{}, err
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, candidate.Order.ID)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return paymentOrderSupportCandidate{}, err
	}
	candidate.AttemptCount = len(attempts)
	if len(attempts) > 0 {
		candidate.Attempt = supportLatestAttempt(candidate.Order, attempts)
		candidate.AttemptFound = true
		if latestIntent, lookupErr := paymentIntentForAdminPaymentAttempt(ctx, store, candidate.Attempt); lookupErr == nil {
			candidate.PaymentIntent = latestIntent
		} else if errors.Is(lookupErr, storage.ErrConflict) {
			candidate.Issues = append(candidate.Issues, "payment_intent_reference_conflict")
		}
	} else {
		candidate.Issues = append(candidate.Issues, "payment_attempt_missing")
	}
	if candidate.PaymentIntent.ID != "" {
		candidate.CheckoutLink, err = store.GetCheckoutLinkByPaymentIntent(ctx, candidate.PaymentIntent.ID)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return paymentOrderSupportCandidate{}, err
		}
	}
	candidate.MailEvents, _ = store.ListMailEvents(ctx, candidate.Order.LetterID)
	candidate.RecipientValidation, err = store.GetAddressValidation(ctx, candidate.Order.RecipientAddressValidationID)
	if err == nil {
		candidate.RecipientValidationFound = true
	} else if candidate.Order.RecipientAddressValidationID != "" && !errors.Is(err, storage.ErrNotFound) {
		return paymentOrderSupportCandidate{}, err
	}
	if strings.TrimSpace(candidate.Order.ReturnName) != "" && !candidate.Order.ReturnAddress.Empty() {
		candidate.ReturnAddress = domain.NewReturnAddress(candidate.Order.UserID, candidate.Order.ReturnName, candidate.Order.ReturnAddress, "US")
		candidate.ReturnAddress.AddressValidationID = candidate.Order.ReturnAddressValidationID
		candidate.ReturnAddressFound = true
		if candidate.Order.ReturnAddressValidationID != "" {
			candidate.ReturnValidation, err = store.GetAddressValidation(ctx, candidate.Order.ReturnAddressValidationID)
			if err == nil {
				candidate.ReturnValidationFound = true
			} else if !errors.Is(err, storage.ErrNotFound) {
				return paymentOrderSupportCandidate{}, err
			}
		}
	}
	if err := loadPaymentOrderSupportAddressSummaries(ctx, store, &candidate); err != nil {
		return paymentOrderSupportCandidate{}, err
	}
	candidate.Issues = append(candidate.Issues, supportDataIssues(candidate)...)
	return candidate, nil
}

func writePaymentOrderSupportLookup(w io.Writer, report paymentOrderSupportLookupReport) {
	fmt.Fprintln(w, "payment_order_support_lookup=true")
	fmt.Fprintln(w, "lookup: mail_reference")
	fmt.Fprintf(w, "mail_reference: %s\n", report.MailReference)
	fmt.Fprintf(w, "result: %s\n", report.Result)
	fmt.Fprintf(w, "payment_intents_scanned: %d\n", report.PaymentIntentsScanned)
	fmt.Fprintf(w, "candidate_count: %d\n", len(report.Candidates))
	fmt.Fprintf(w, "receipt_email_filter_present: %t\n", report.ReceiptEmailFilter != "")
	fmt.Fprintf(w, "around_filter_present: %t\n", !report.Around.IsZero())
	if !report.Around.IsZero() {
		fmt.Fprintf(w, "around: %s\n", formatAdminTime(report.Around))
		fmt.Fprintf(w, "window: %s\n", report.Window)
	}
	switch report.Result {
	case "found":
		writePaymentOrderSupportDetail(w, report.Candidates[0], "")
	case "ambiguous":
		fmt.Fprintln(w, "support_next_action_collect_more_info: true")
		for i, candidate := range report.Candidates {
			writePaymentOrderSupportCandidateSummary(w, candidate, fmt.Sprintf("candidate_%d_", i+1))
		}
		fmt.Fprintln(w, "operator_note: multiple redacted candidates matched; ask for receipt email or approximate time before acting")
	default:
		fmt.Fprintln(w, "support_next_action_collect_more_info: true")
		fmt.Fprintln(w, "operator_note: no matching order found; verify the mail reference, receipt email, and approximate time")
	}
}

func writePaymentOrderSupportDetail(w io.Writer, candidate paymentOrderSupportCandidate, prefix string) {
	actions := supportNextActions(candidate)
	fmt.Fprintf(w, "%smail_order_id: %s\n", prefix, emptyDash(string(candidate.Order.ID)))
	fmt.Fprintf(w, "%sletter_id: %s\n", prefix, emptyDash(string(candidate.Letter.ID)))
	fmt.Fprintf(w, "%sletter_state: %s\n", prefix, emptyDash(string(candidate.Letter.State)))
	fmt.Fprintf(w, "%smail_order_status: %s\n", prefix, emptyDash(string(candidate.Order.Status)))
	fmt.Fprintf(w, "%smail_order_created_at: %s\n", prefix, formatAdminTime(candidate.Order.CreatedAt))
	fmt.Fprintf(w, "%smail_order_paid_at: %s\n", prefix, formatAdminTime(candidate.Order.PaidAt))
	fmt.Fprintf(w, "%sreceipt_email_present: %t\n", prefix, strings.TrimSpace(candidate.Order.ReceiptEmail) != "")
	fmt.Fprintf(w, "%sreceipt_email_redacted: %s\n", prefix, emptyDash(redactSupportEmail(candidate.Order.ReceiptEmail)))
	fmt.Fprintf(w, "%spayment_state: %s\n", prefix, supportPaymentState(candidate))
	fmt.Fprintf(w, "%spayment_intent_status: %s\n", prefix, emptyDash(string(candidate.PaymentIntent.Status)))
	fmt.Fprintf(w, "%spaid_at: %s\n", prefix, formatAdminTime(supportPaidAt(candidate)))
	fmt.Fprintf(w, "%slatest_attempt_id: %s\n", prefix, emptyDash(string(candidate.Attempt.ID)))
	fmt.Fprintf(w, "%slatest_attempt_number: %d\n", prefix, candidate.Attempt.AttemptNumber)
	fmt.Fprintf(w, "%sattempt_count: %d\n", prefix, candidate.AttemptCount)
	fmt.Fprintf(w, "%slatest_attempt_status: %s\n", prefix, emptyDash(string(candidate.Attempt.Status)))
	fmt.Fprintf(w, "%slatest_attempt_provider: %s\n", prefix, emptyDash(candidate.Attempt.Provider))
	fmt.Fprintf(w, "%scheckout_session_state: %s\n", prefix, supportCheckoutSessionState(candidate))
	fmt.Fprintf(w, "%scheckout_link_status: %s\n", prefix, emptyDash(string(candidate.CheckoutLink.Status)))
	fmt.Fprintf(w, "%scheckout_expires_at: %s\n", prefix, formatAdminTime(candidate.CheckoutLink.ExpiresAt))
	fmt.Fprintf(w, "%scheckout_url_present: %t\n", prefix, candidate.Attempt.CheckoutURL != "" || candidate.PaymentIntent.CheckoutURL != "")
	fmt.Fprintf(w, "%sprovider_checkout_session_present: %t\n", prefix, candidate.Attempt.ProviderCheckoutSessionID != "" || candidate.PaymentIntent.ProviderCheckoutSessionID != "")
	fmt.Fprintf(w, "%sprovider_payment_intent_present: %t\n", prefix, candidate.Attempt.ProviderPaymentIntentID != "" || candidate.PaymentIntent.ProviderPaymentIntentID != "")
	fmt.Fprintf(w, "%sprice: %s\n", prefix, app.Money{Currency: candidate.Order.Currency, Cents: candidate.Order.AmountCents}.Display())
	fmt.Fprintf(w, "%scurrency: %s\n", prefix, emptyDash(candidate.Order.Currency))
	fmt.Fprintf(w, "%samount_cents: %d\n", prefix, candidate.Order.AmountCents)
	fmt.Fprintf(w, "%spage_count: %d\n", prefix, candidate.Order.PageCount)
	fmt.Fprintf(w, "%scustomer_letter_page_count: %d\n", prefix, candidate.Order.PageCount)
	fmt.Fprintf(w, "%srendered_artifact_id: %s\n", prefix, emptyDash(string(candidate.Artifact.ID)))
	fmt.Fprintf(w, "%srendered_artifact_format: %s\n", prefix, emptyDash(candidate.Artifact.Format))
	fmt.Fprintf(w, "%srendered_artifact_written_page_count: %d\n", prefix, candidate.Artifact.CustomerPageCount())
	fmt.Fprintf(w, "%smailpiece_pdf_page_count: %d\n", prefix, candidate.Artifact.PageCount)
	fmt.Fprintf(w, "%srendered_artifact_byte_count: %d\n", prefix, candidate.Artifact.ByteCount)
	fmt.Fprintf(w, "%srendered_artifact_hash_present: %t\n", prefix, strings.TrimSpace(candidate.Artifact.ContentHash) != "")
	fmt.Fprintf(w, "%sartifact_matches_order: %t\n", prefix, supportArtifactMatchesOrder(candidate))
	fmt.Fprintf(w, "%srecipient_validation_status: %s\n", prefix, emptyDash(string(candidate.RecipientValidation.Status)))
	fmt.Fprintf(w, "%srecipient_validation_approved: %t\n", prefix, candidate.RecipientValidationFound && candidate.RecipientValidation.Approved)
	fmt.Fprintf(w, "%srecipient_validation_provider: %s\n", prefix, emptyDash(candidate.RecipientValidation.Provider))
	writePaymentOrderAddressValidationSummary(w, prefix+"recipient", candidate.RecipientValidationSummary)
	fmt.Fprintf(w, "%sreturn_validation_status: %s\n", prefix, emptyDash(string(candidate.ReturnValidation.Status)))
	fmt.Fprintf(w, "%sreturn_validation_approved: %t\n", prefix, candidate.ReturnValidationFound && candidate.ReturnValidation.Approved)
	fmt.Fprintf(w, "%sreturn_validation_provider: %s\n", prefix, emptyDash(candidate.ReturnValidation.Provider))
	writePaymentOrderAddressValidationSummary(w, prefix+"return", candidate.ReturnValidationSummary)
	fmt.Fprintf(w, "%sfulfillment_submission_id: %s\n", prefix, emptyDash(string(candidate.Submission.ID)))
	fmt.Fprintf(w, "%sfulfillment_submission_status: %s\n", prefix, supportFulfillmentState(candidate))
	fmt.Fprintf(w, "%sfulfillment_submission_provider: %s\n", prefix, emptyDash(candidate.Submission.Provider))
	fmt.Fprintf(w, "%sfulfillment_provider_submission_id_present: %t\n", prefix, candidate.Submission.ProviderSubmissionID != "")
	fmt.Fprintf(w, "%sfulfillment_attempt_count: %d\n", prefix, candidate.Submission.AttemptCount)
	fmt.Fprintf(w, "%sfulfillment_submitted_at: %s\n", prefix, formatOptionalTime(candidate.Submission.SubmittedAt))
	fmt.Fprintf(w, "%sfulfillment_accepted_at: %s\n", prefix, formatOptionalTime(candidate.Submission.AcceptedAt))
	fmt.Fprintf(w, "%sfulfillment_mailed_at: %s\n", prefix, formatOptionalTime(candidate.Submission.MailedAt))
	fmt.Fprintf(w, "%sfulfillment_cancelled_at: %s\n", prefix, formatOptionalTime(candidate.Submission.CancelledAt))
	writeSupportOutcomeLatest(w, prefix, supportOutcomeRecordsFromEvents(candidate.MailEvents))
	fmt.Fprintf(w, "%ssupport_next_action_collect_more_info: %t\n", prefix, actions.CollectMoreInfo)
	fmt.Fprintf(w, "%ssupport_next_action_ask_customer_to_complete_payment: %t\n", prefix, actions.AskCustomerToCompletePayment)
	fmt.Fprintf(w, "%ssupport_next_action_retry_payment: %t\n", prefix, actions.RetryPayment)
	fmt.Fprintf(w, "%ssupport_next_action_fulfillment_wait: %t\n", prefix, actions.FulfillmentWait)
	fmt.Fprintf(w, "%ssupport_next_action_investigate_fulfillment: %t\n", prefix, actions.InvestigateFulfillment)
	fmt.Fprintf(w, "%ssupport_next_action_investigate_data_mismatch: %t\n", prefix, actions.InvestigateDataMismatch)
	fmt.Fprintf(w, "%ssupport_issue_count: %d\n", prefix, len(candidate.Issues))
	for _, issue := range candidate.Issues {
		fmt.Fprintf(w, "%ssupport_issue: %s\n", prefix, issue)
	}
}

func writePaymentOrderSupportCandidateSummary(w io.Writer, candidate paymentOrderSupportCandidate, prefix string) {
	fmt.Fprintf(w, "%smail_reference: %s\n", prefix, candidate.MailReference)
	fmt.Fprintf(w, "%smail_order_id: %s\n", prefix, emptyDash(string(candidate.Order.ID)))
	fmt.Fprintf(w, "%screated_at: %s\n", prefix, formatAdminTime(supportCandidateTime(candidate)))
	fmt.Fprintf(w, "%spaid_at: %s\n", prefix, formatAdminTime(supportPaidAt(candidate)))
	fmt.Fprintf(w, "%sreceipt_email_present: %t\n", prefix, strings.TrimSpace(candidate.Order.ReceiptEmail) != "")
	fmt.Fprintf(w, "%sreceipt_email_redacted: %s\n", prefix, emptyDash(redactSupportEmail(candidate.Order.ReceiptEmail)))
	fmt.Fprintf(w, "%spayment_state: %s\n", prefix, supportPaymentState(candidate))
	fmt.Fprintf(w, "%slatest_attempt_status: %s\n", prefix, emptyDash(string(candidate.Attempt.Status)))
	fmt.Fprintf(w, "%scheckout_session_state: %s\n", prefix, supportCheckoutSessionState(candidate))
	fmt.Fprintf(w, "%spage_count: %d\n", prefix, candidate.Order.PageCount)
	fmt.Fprintf(w, "%scustomer_letter_page_count: %d\n", prefix, candidate.Order.PageCount)
	fmt.Fprintf(w, "%smailpiece_pdf_page_count: %d\n", prefix, candidate.Artifact.PageCount)
	fmt.Fprintf(w, "%sprice: %s\n", prefix, app.Money{Currency: candidate.Order.Currency, Cents: candidate.Order.AmountCents}.Display())
	fmt.Fprintf(w, "%sfulfillment_submission_status: %s\n", prefix, supportFulfillmentState(candidate))
	writeSupportOutcomeLatest(w, prefix, supportOutcomeRecordsFromEvents(candidate.MailEvents))
	fmt.Fprintf(w, "%ssupport_issue_count: %d\n", prefix, len(candidate.Issues))
}

type supportNextActionFlags struct {
	CollectMoreInfo              bool
	AskCustomerToCompletePayment bool
	RetryPayment                 bool
	FulfillmentWait              bool
	InvestigateFulfillment       bool
	InvestigateDataMismatch      bool
}

func supportNextActions(candidate paymentOrderSupportCandidate) supportNextActionFlags {
	paid := supportPaymentState(candidate) == "paid"
	checkoutState := supportCheckoutSessionState(candidate)
	fulfillmentState := supportFulfillmentState(candidate)
	flags := supportNextActionFlags{
		InvestigateDataMismatch: len(candidate.Issues) > 0,
	}
	if !paid && checkoutState == "open" {
		flags.AskCustomerToCompletePayment = true
	}
	if !paid {
		switch checkoutState {
		case "expired", "canceled", "failed":
			flags.RetryPayment = true
		}
	}
	if paid {
		switch fulfillmentState {
		case "pending", "submitted", "accepted":
			flags.FulfillmentWait = true
		case "missing", "submission_unknown", "retry_exhausted", "failed":
			flags.InvestigateFulfillment = true
		}
	}
	return flags
}

func supportLatestAttempt(order domain.MailOrder, attempts []domain.PaymentAttempt) domain.PaymentAttempt {
	if order.PaidAttemptID != "" {
		for _, attempt := range attempts {
			if attempt.ID == order.PaidAttemptID {
				return attempt
			}
		}
	}
	if order.CurrentAttemptID != "" {
		for _, attempt := range attempts {
			if attempt.ID == order.CurrentAttemptID {
				return attempt
			}
		}
	}
	return attempts[len(attempts)-1]
}

func supportDataIssues(candidate paymentOrderSupportCandidate) []string {
	var issues []string
	if candidate.Order.ID == "" {
		return issues
	}
	if !supportArtifactMatchesOrder(candidate) {
		issues = append(issues, "artifact_order_mismatch")
	}
	if candidate.PaymentIntent.ID != "" {
		if candidate.PaymentIntent.UserID != candidate.Order.UserID ||
			candidate.PaymentIntent.LetterID != candidate.Order.LetterID ||
			candidate.PaymentIntent.ArtifactID != candidate.Order.ArtifactID {
			issues = append(issues, "payment_intent_order_mismatch")
		}
	}
	if candidate.AttemptFound && candidate.Attempt.OrderID != candidate.Order.ID {
		issues = append(issues, "payment_attempt_order_mismatch")
	}
	if candidate.Order.RecipientAddressValidationID != "" && !candidate.RecipientValidationFound {
		issues = append(issues, "recipient_validation_not_found")
	}
	if issue := supportAddressSummaryIssue("recipient", candidate.RecipientValidationSummary); issue != "" {
		issues = append(issues, issue)
	}
	if candidate.Order.ReturnAddressValidationID != "" && !candidate.ReturnValidationFound {
		issues = append(issues, "return_validation_not_found")
	}
	if issue := supportAddressSummaryIssue("return", candidate.ReturnValidationSummary); issue != "" {
		issues = append(issues, issue)
	}
	if candidate.Submission.ID != "" &&
		(candidate.Submission.UserID != candidate.Order.UserID ||
			candidate.Submission.LetterID != candidate.Order.LetterID ||
			candidate.Submission.ArtifactID != candidate.Order.ArtifactID) {
		issues = append(issues, "fulfillment_submission_order_mismatch")
	}
	return issues
}

func supportAddressSummaryIssue(prefix string, summary app.AddressValidationSupportSummary) string {
	switch summary.State {
	case "", app.AddressValidationSupportChecked, app.AddressValidationSupportStandardizedForMail, app.AddressValidationSupportUpdatedForThisLetter:
		return ""
	case app.AddressValidationSupportStaleMismatch:
		return prefix + "_address_validation_stale_mismatch"
	case app.AddressValidationSupportMissing:
		return prefix + "_address_validation_missing"
	case app.AddressValidationSupportNeedsUserChoice:
		return prefix + "_address_validation_needs_user_choice"
	case app.AddressValidationSupportUndeliverable:
		return prefix + "_address_validation_undeliverable"
	case app.AddressValidationSupportProviderUnavailable:
		return prefix + "_address_validation_provider_unavailable"
	default:
		return prefix + "_address_validation_unresolved"
	}
}

func loadPaymentOrderSupportAddressSummaries(ctx context.Context, store storage.Store, candidate *paymentOrderSupportCandidate) error {
	if candidate == nil {
		return nil
	}
	validationService := app.NewAddressValidationService(store, nil)
	recipientSummary, err := validationService.SupportSummaryForValidation(ctx, app.AddressValidationInput{
		UserID:  candidate.Order.UserID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    candidate.Letter.ToName,
		Address: candidate.Letter.ToAddress,
		Country: "US",
	}, candidate.Order.RecipientAddressValidationID)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return err
		}
		recipientSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeRecipient)
	}
	candidate.RecipientValidationSummary = recipientSummary

	if !candidate.ReturnAddressFound {
		candidate.ReturnValidationSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeReturn)
		return nil
	}
	returnSummary, err := validationService.SupportSummaryForValidation(ctx, app.AddressValidationInput{
		UserID:  candidate.Order.UserID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    candidate.ReturnAddress.Name,
		Address: candidate.ReturnAddress.MailingAddress(),
		Country: candidate.ReturnAddress.Country,
	}, candidate.Order.ReturnAddressValidationID)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return err
		}
		returnSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeReturn)
	}
	candidate.ReturnValidationSummary = returnSummary
	return nil
}

func supportPaymentState(candidate paymentOrderSupportCandidate) string {
	if candidate.Order.Status == domain.MailOrderPaid ||
		candidate.Attempt.Status == domain.PaymentAttemptPaid ||
		candidate.PaymentIntent.Status.Paid() {
		return "paid"
	}
	switch candidate.Attempt.Status {
	case domain.PaymentAttemptProcessing:
		return "processing"
	case domain.PaymentAttemptFailed:
		return "failed"
	case domain.PaymentAttemptCanceled:
		return "canceled"
	case domain.PaymentAttemptExpired:
		return "expired"
	case domain.PaymentAttemptSuperseded:
		return "superseded"
	case domain.PaymentAttemptOpen:
		return "open"
	}
	switch candidate.PaymentIntent.Status {
	case domain.PaymentIntentProcessing:
		return "processing"
	case domain.PaymentIntentFailed:
		return "failed"
	case domain.PaymentIntentCanceled:
		return "canceled"
	default:
		return "open"
	}
}

func supportCheckoutSessionState(candidate paymentOrderSupportCandidate) string {
	if candidate.Attempt.Status == domain.PaymentAttemptPaid || candidate.PaymentIntent.Status.Paid() {
		return "paid"
	}
	switch candidate.Attempt.Status {
	case domain.PaymentAttemptExpired:
		return "expired"
	case domain.PaymentAttemptCanceled:
		return "canceled"
	case domain.PaymentAttemptFailed:
		return "failed"
	case domain.PaymentAttemptProcessing:
		return "processing"
	case domain.PaymentAttemptSuperseded:
		return "superseded"
	}
	if candidate.CheckoutLink.Status == domain.CheckoutLinkExpired {
		return "expired"
	}
	if candidate.CheckoutLink.Status == domain.CheckoutLinkOpen {
		if !candidate.CheckoutLink.ExpiresAt.IsZero() && !time.Now().UTC().Before(candidate.CheckoutLink.ExpiresAt) {
			return "expired"
		}
		return "open"
	}
	if candidate.Attempt.CheckoutURL != "" || candidate.PaymentIntent.CheckoutURL != "" {
		return "open"
	}
	return "missing"
}

func supportFulfillmentState(candidate paymentOrderSupportCandidate) string {
	if candidate.Submission.ID == "" {
		return "missing"
	}
	return string(candidate.Submission.Status)
}

func supportPaidAt(candidate paymentOrderSupportCandidate) time.Time {
	if !candidate.Order.PaidAt.IsZero() {
		return candidate.Order.PaidAt
	}
	if !candidate.Attempt.PaidAt.IsZero() {
		return candidate.Attempt.PaidAt
	}
	return time.Time{}
}

func supportCandidateTime(candidate paymentOrderSupportCandidate) time.Time {
	if !candidate.Order.CreatedAt.IsZero() {
		return candidate.Order.CreatedAt
	}
	if !candidate.Artifact.CreatedAt.IsZero() {
		return candidate.Artifact.CreatedAt
	}
	return candidate.PaymentIntent.CreatedAt
}

func supportCandidateSortTime(candidate paymentOrderSupportCandidate) time.Time {
	if paidAt := supportPaidAt(candidate); !paidAt.IsZero() {
		return paidAt
	}
	return supportCandidateTime(candidate)
}

func supportCandidateKey(candidate paymentOrderSupportCandidate, intent domain.PaymentIntent) string {
	if candidate.Order.ID != "" {
		return "order:" + string(candidate.Order.ID)
	}
	if candidate.Artifact.ID != "" {
		return "artifact:" + string(candidate.Artifact.ID)
	}
	return "payment:" + string(intent.ID)
}

func supportArtifactMatchesOrder(candidate paymentOrderSupportCandidate) bool {
	return candidate.Order.ID != "" &&
		candidate.Artifact.ID == candidate.Order.ArtifactID &&
		candidate.Artifact.UserID == candidate.Order.UserID &&
		candidate.Artifact.LetterID == candidate.Order.LetterID &&
		candidate.Artifact.ContentHash == candidate.Order.ArtifactHash &&
		candidate.Artifact.CustomerPageCount() == candidate.Order.PageCount
}

func normalizeSupportMailReference(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("--mail-ref is required")
	}
	parts := strings.SplitN(raw, "_", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "mail") || strings.TrimSpace(parts[1]) == "" {
		return "", fmt.Errorf("invalid --mail-ref %q; expected mail_XXXXX", raw)
	}
	return "mail_" + strings.ToUpper(strings.TrimSpace(parts[1])), nil
}

func adminMailReference(values ...string) string {
	seed := ""
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value != "" {
			seed = value
			break
		}
	}
	if seed == "" {
		return "mail_PENDING"
	}
	hash := fnv.New32a()
	_, _ = hash.Write([]byte(seed))
	code := strings.ToUpper(strconv.FormatUint(uint64(hash.Sum32()), 36))
	if len(code) > 5 {
		code = code[:5]
	}
	for len(code) < 5 {
		code = "0" + code
	}
	return "mail_" + code
}

func normalizeSupportEmail(raw string) string {
	return strings.ToLower(strings.TrimSpace(raw))
}

func redactSupportEmail(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	parts := strings.SplitN(raw, "@", 2)
	if len(parts) != 2 {
		return firstRune(raw) + "***"
	}
	return firstRune(parts[0]) + "***@" + redactSupportEmailDomain(parts[1])
}

func redactSupportEmailDomain(domain string) string {
	domain = strings.TrimSpace(domain)
	if domain == "" {
		return "***"
	}
	lastDot := strings.LastIndex(domain, ".")
	if lastDot <= 0 || lastDot == len(domain)-1 {
		return firstRune(domain) + "***"
	}
	return firstRune(domain[:lastDot]) + "***" + domain[lastDot:]
}

func firstRune(value string) string {
	for _, r := range value {
		return string(r)
	}
	return ""
}

func withinSupportLookupWindow(value time.Time, around time.Time, window time.Duration) bool {
	if value.IsZero() {
		return false
	}
	value = value.UTC()
	around = around.UTC()
	if value.Before(around) {
		return around.Sub(value) <= window
	}
	return value.Sub(around) <= window
}
