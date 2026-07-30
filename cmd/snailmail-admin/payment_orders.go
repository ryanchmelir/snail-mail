package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type paymentOrderDetailView struct {
	Lookup string

	Order         domain.MailOrder
	Letter        domain.Letter
	Artifact      domain.RenderedArtifact
	Attempt       domain.PaymentAttempt
	AttemptFound  bool
	PaymentIntent domain.PaymentIntent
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

func runPaymentOrdersAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writePaymentOrdersUsage(stdout)
		return nil
	}
	switch args[0] {
	case "attach-return-validation":
		return runPaymentOrderAttachReturnValidation(ctx, args[1:], stdout, stderr, openStore)
	case "attach-return-profile-snapshot":
		return runPaymentOrderAttachReturnProfileSnapshot(ctx, args[1:], stdout, stderr, openStore)
	case "detail":
		return runPaymentOrderDetail(ctx, args[1:], stdout, stderr, openStore)
	case "support-lookup":
		return runPaymentOrderSupportLookup(ctx, args[1:], stdout, stderr, openStore)
	default:
		writePaymentOrdersUsage(stderr)
		return fmt.Errorf("unknown payments orders command %q", args[0])
	}
}

func runPaymentOrderDetail(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments orders detail", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orderIDRaw := fs.String("order-id", "", "mail order id")
	submissionIDRaw := fs.String("submission-id", "", "fulfillment submission id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	orderID := domain.MailOrderID(strings.TrimSpace(*orderIDRaw))
	submissionID := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionIDRaw))
	if (orderID == "") == (submissionID == "") {
		return errors.New("exactly one of --order-id or --submission-id is required")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	view, err := loadPaymentOrderDetailView(ctx, handle.Store, orderID, submissionID)
	if err != nil {
		return err
	}
	writePaymentOrderDetail(stdout, view)
	return nil
}

func writePaymentOrdersUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin payments orders detail [--order-id ID|--submission-id ID]")
	fmt.Fprintln(w, "  snailmail-admin payments orders attach-return-validation --order-id ID [--dry-run|--apply --confirm-order-return-validation]")
	fmt.Fprintln(w, "  snailmail-admin payments orders attach-return-profile-snapshot --order-id ID [--dry-run|--apply --confirm-current-sender-profile-snapshot]")
	fmt.Fprintln(w, "  snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX [--receipt-email EMAIL] [--around RFC3339] [--window 24h]")
	fmt.Fprintln(w, "prints paid order, attempt, artifact, and fulfillment-submission metadata only; no addresses, letter body, checkout URL, or raw provider ids")
}

type paymentOrderAttachReturnValidationResult struct {
	DryRun                         bool
	Applied                        bool
	Order                          domain.MailOrder
	ReturnAddressFound             bool
	ReturnAddressValidationPresent bool
	ProfileMatchesOrderReturn      bool
	ReturnValidationReady          bool
	ReturnValidationIDBefore       domain.AddressValidationID
	ReturnValidationIDAfter        domain.AddressValidationID
	Issues                         []string
}

func runPaymentOrderAttachReturnValidation(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments orders attach-return-validation", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orderIDRaw := fs.String("order-id", "", "mail order id")
	dryRunFlag := fs.Bool("dry-run", false, "report readiness without updating the order")
	applyFlag := fs.Bool("apply", false, "attach the current approved sender-profile return validation to this order")
	confirmFlag := fs.Bool("confirm-order-return-validation", false, "confirm the order return address snapshot matches the current approved sender profile")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	orderID := domain.MailOrderID(strings.TrimSpace(*orderIDRaw))
	if orderID == "" {
		return errors.New("--order-id is required")
	}
	if *dryRunFlag && *applyFlag {
		return errors.New("--dry-run cannot be combined with --apply")
	}
	if *applyFlag && !*confirmFlag {
		return errors.New("--apply requires --confirm-order-return-validation")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	result, err := attachReturnValidationForOrder(ctx, handle.Store, orderID, !*applyFlag)
	writePaymentOrderAttachReturnValidation(stdout, result)
	if err != nil {
		return err
	}
	if *applyFlag && !result.Applied {
		return storage.ErrConflict
	}
	return nil
}

func attachReturnValidationForOrder(ctx context.Context, store storage.Store, orderID domain.MailOrderID, dryRun bool) (paymentOrderAttachReturnValidationResult, error) {
	result := paymentOrderAttachReturnValidationResult{DryRun: dryRun}
	if store == nil || orderID == "" {
		return result, storage.ErrInvalidArgument
	}
	order, err := store.GetMailOrder(ctx, orderID)
	if err != nil {
		return result, err
	}
	result.Order = order
	result.ReturnValidationIDBefore = order.ReturnAddressValidationID
	if order.ReturnAddressValidationID != "" {
		result.ReturnValidationIDAfter = order.ReturnAddressValidationID
		result.Issues = append(result.Issues, "order_return_validation_already_present")
		return result, nil
	}
	if strings.TrimSpace(order.ReturnName) == "" || order.ReturnAddress.Empty() {
		result.Issues = append(result.Issues, "order_return_address_missing")
		return result, nil
	}
	returnAddress, err := store.GetReturnAddress(ctx, order.UserID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			result.Issues = append(result.Issues, "sender_profile_missing")
			return result, nil
		}
		return result, err
	}
	result.ReturnAddressFound = true
	result.ReturnAddressValidationPresent = returnAddress.AddressValidationID != ""
	result.ProfileMatchesOrderReturn = orderReturnSnapshotMatchesProfile(order, returnAddress)
	if !result.ProfileMatchesOrderReturn {
		result.Issues = append(result.Issues, "sender_profile_does_not_match_order_return")
		return result, nil
	}
	if returnAddress.AddressValidationID == "" {
		result.Issues = append(result.Issues, "sender_profile_return_validation_missing")
		return result, nil
	}
	validationService := app.NewAddressValidationService(store, nil)
	view, err := validationService.CheckApprovedAddressValidation(ctx, app.AddressValidationInput{
		UserID:  order.UserID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    order.ReturnName,
		Address: order.ReturnAddress,
		Country: returnAddress.Country,
	}, returnAddress.AddressValidationID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			result.Issues = append(result.Issues, "return_validation_not_found")
			return result, nil
		}
		return result, err
	}
	if !view.Ready {
		result.Issues = append(result.Issues, "return_validation_"+string(view.Reason))
		return result, nil
	}
	result.ReturnValidationReady = true
	result.ReturnValidationIDAfter = returnAddress.AddressValidationID
	if dryRun {
		return result, nil
	}
	updated, err := store.UpdateMailOrderReturnAddressValidation(ctx, order.ID, returnAddress.AddressValidationID)
	if err != nil {
		return result, err
	}
	result.Order = updated
	result.ReturnValidationIDAfter = updated.ReturnAddressValidationID
	result.Applied = true
	return result, nil
}

func orderReturnSnapshotMatchesProfile(order domain.MailOrder, profile domain.ReturnAddress) bool {
	return strings.TrimSpace(order.ReturnName) == strings.TrimSpace(profile.Name) &&
		order.ReturnAddress.String() == profile.MailingAddress().String()
}

func writePaymentOrderAttachReturnValidation(w io.Writer, result paymentOrderAttachReturnValidationResult) {
	mode := "apply"
	if result.DryRun {
		mode = "dry-run"
	}
	fmt.Fprintln(w, "payment_order_attach_return_validation=true")
	fmt.Fprintf(w, "mode: %s\n", mode)
	fmt.Fprintf(w, "mail_order_id: %s\n", emptyDash(string(result.Order.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(result.Order.LetterID)))
	fmt.Fprintf(w, "mail_order_status: %s\n", emptyDash(string(result.Order.Status)))
	fmt.Fprintf(w, "return_address_present: %t\n", strings.TrimSpace(result.Order.ReturnName) != "" && !result.Order.ReturnAddress.Empty())
	fmt.Fprintf(w, "sender_profile_present: %t\n", result.ReturnAddressFound)
	fmt.Fprintf(w, "sender_profile_matches_order_return: %t\n", result.ProfileMatchesOrderReturn)
	fmt.Fprintf(w, "sender_profile_return_validation_present: %t\n", result.ReturnAddressValidationPresent)
	fmt.Fprintf(w, "return_validation_ready: %t\n", result.ReturnValidationReady)
	fmt.Fprintf(w, "order_return_validation_id_present_before: %t\n", result.ReturnValidationIDBefore != "")
	fmt.Fprintf(w, "order_return_validation_id_present_after: %t\n", result.ReturnValidationIDAfter != "")
	fmt.Fprintf(w, "applied: %t\n", result.Applied)
	fmt.Fprintf(w, "issue_count: %d\n", len(result.Issues))
	for _, issue := range result.Issues {
		fmt.Fprintf(w, "issue: %s\n", issue)
	}
}

type paymentOrderAttachReturnProfileSnapshotResult struct {
	DryRun                         bool
	Applied                        bool
	Order                          domain.MailOrder
	ReturnAddressFound             bool
	ReturnAddressValidationPresent bool
	ReturnValidationReady          bool
	ReturnValidationIDBefore       domain.AddressValidationID
	ReturnValidationIDAfter        domain.AddressValidationID
	OrderReturnSnapshotBefore      bool
	OrderReturnSnapshotAfter       bool
	FulfillmentSubmissionFound     bool
	SnapshotReady                  bool
	Issues                         []string
}

func runPaymentOrderAttachReturnProfileSnapshot(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments orders attach-return-profile-snapshot", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orderIDRaw := fs.String("order-id", "", "mail order id")
	dryRunFlag := fs.Bool("dry-run", false, "report readiness without updating the order")
	applyFlag := fs.Bool("apply", false, "snapshot the current approved sender-profile return address onto this order")
	confirmFlag := fs.Bool("confirm-current-sender-profile-snapshot", false, "confirm support approved using the current sender profile to repair a historical paid order missing its return snapshot")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	orderID := domain.MailOrderID(strings.TrimSpace(*orderIDRaw))
	if orderID == "" {
		return errors.New("--order-id is required")
	}
	if *dryRunFlag && *applyFlag {
		return errors.New("--dry-run cannot be combined with --apply")
	}
	if *applyFlag && !*confirmFlag {
		return errors.New("--apply requires --confirm-current-sender-profile-snapshot")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	result, err := attachReturnProfileSnapshotForOrder(ctx, handle.Store, orderID, !*applyFlag)
	writePaymentOrderAttachReturnProfileSnapshot(stdout, result)
	if err != nil {
		return err
	}
	if *applyFlag && !result.Applied {
		return storage.ErrConflict
	}
	return nil
}

func attachReturnProfileSnapshotForOrder(ctx context.Context, store storage.Store, orderID domain.MailOrderID, dryRun bool) (paymentOrderAttachReturnProfileSnapshotResult, error) {
	result := paymentOrderAttachReturnProfileSnapshotResult{DryRun: dryRun}
	if store == nil || orderID == "" {
		return result, storage.ErrInvalidArgument
	}
	order, err := store.GetMailOrder(ctx, orderID)
	if err != nil {
		return result, err
	}
	result.Order = order
	result.ReturnValidationIDBefore = order.ReturnAddressValidationID
	result.OrderReturnSnapshotBefore = strings.TrimSpace(order.ReturnName) != "" && !order.ReturnAddress.Empty()
	if order.Status != domain.MailOrderPaid {
		result.Issues = append(result.Issues, "mail_order_not_paid")
		return result, nil
	}
	if order.ReturnAddressValidationID != "" {
		result.ReturnValidationIDAfter = order.ReturnAddressValidationID
		result.Issues = append(result.Issues, "order_return_validation_already_present")
		return result, nil
	}
	if result.OrderReturnSnapshotBefore {
		result.Issues = append(result.Issues, "order_return_address_already_present")
		return result, nil
	}
	submission, err := store.GetFulfillmentSubmissionByLetter(ctx, order.LetterID)
	if err != nil && !errors.Is(err, storage.ErrNotFound) {
		return result, err
	}
	if err == nil && submission.ID != "" {
		result.FulfillmentSubmissionFound = true
		result.Issues = append(result.Issues, "fulfillment_submission_already_exists")
		return result, nil
	}
	returnAddress, err := store.GetReturnAddress(ctx, order.UserID)
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			result.Issues = append(result.Issues, "sender_profile_missing")
			return result, nil
		}
		return result, err
	}
	result.ReturnAddressFound = true
	result.ReturnAddressValidationPresent = returnAddress.AddressValidationID != ""
	profileAddress := returnAddress.MailingAddress()
	if strings.TrimSpace(returnAddress.Name) == "" || profileAddress.Empty() {
		result.Issues = append(result.Issues, "sender_profile_return_address_missing")
		return result, nil
	}
	validationService := app.NewAddressValidationService(store, nil)
	input := app.AddressValidationInput{
		UserID:  order.UserID,
		Purpose: domain.AddressValidationPurposeReturn,
		Name:    returnAddress.Name,
		Address: profileAddress,
		Country: returnAddress.Country,
	}
	var view app.AddressValidationGateView
	if returnAddress.AddressValidationID != "" {
		view, err = validationService.CheckApprovedAddressValidation(ctx, input, returnAddress.AddressValidationID)
	} else {
		view, err = validationService.CheckApprovedAddress(ctx, input)
	}
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			result.Issues = append(result.Issues, "return_validation_not_found")
			return result, nil
		}
		return result, err
	}
	if !view.Ready {
		result.Issues = append(result.Issues, "return_validation_"+string(view.Reason))
		return result, nil
	}
	if view.ValidationID == "" {
		result.Issues = append(result.Issues, "sender_profile_return_validation_missing")
		return result, nil
	}
	result.ReturnValidationReady = true
	result.SnapshotReady = true
	result.ReturnValidationIDAfter = view.ValidationID
	if dryRun {
		return result, nil
	}
	updated, err := store.UpdateMailOrderReturnAddressSnapshot(ctx, order.ID, returnAddress.Name, profileAddress, view.ValidationID)
	if err != nil {
		return result, err
	}
	result.Order = updated
	result.ReturnValidationIDAfter = updated.ReturnAddressValidationID
	result.OrderReturnSnapshotAfter = strings.TrimSpace(updated.ReturnName) != "" && !updated.ReturnAddress.Empty()
	result.Applied = true
	return result, nil
}

func writePaymentOrderAttachReturnProfileSnapshot(w io.Writer, result paymentOrderAttachReturnProfileSnapshotResult) {
	mode := "apply"
	if result.DryRun {
		mode = "dry-run"
	}
	fmt.Fprintln(w, "payment_order_attach_return_profile_snapshot=true")
	fmt.Fprintf(w, "mode: %s\n", mode)
	fmt.Fprintf(w, "mail_order_id: %s\n", emptyDash(string(result.Order.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(result.Order.LetterID)))
	fmt.Fprintf(w, "mail_order_status: %s\n", emptyDash(string(result.Order.Status)))
	fmt.Fprintf(w, "order_return_address_present_before: %t\n", result.OrderReturnSnapshotBefore)
	fmt.Fprintf(w, "sender_profile_present: %t\n", result.ReturnAddressFound)
	fmt.Fprintf(w, "sender_profile_return_validation_present: %t\n", result.ReturnAddressValidationPresent)
	fmt.Fprintf(w, "return_validation_ready: %t\n", result.ReturnValidationReady)
	fmt.Fprintf(w, "fulfillment_submission_present: %t\n", result.FulfillmentSubmissionFound)
	fmt.Fprintf(w, "snapshot_ready: %t\n", result.SnapshotReady)
	fmt.Fprintf(w, "order_return_validation_id_present_before: %t\n", result.ReturnValidationIDBefore != "")
	fmt.Fprintf(w, "order_return_validation_id_present_after: %t\n", result.ReturnValidationIDAfter != "")
	fmt.Fprintf(w, "order_return_address_present_after: %t\n", result.OrderReturnSnapshotAfter)
	fmt.Fprintf(w, "applied: %t\n", result.Applied)
	fmt.Fprintf(w, "issue_count: %d\n", len(result.Issues))
	for _, issue := range result.Issues {
		fmt.Fprintf(w, "issue: %s\n", issue)
	}
}

func loadPaymentOrderDetailView(ctx context.Context, store storage.Store, orderID domain.MailOrderID, submissionID domain.FulfillmentSubmissionID) (paymentOrderDetailView, error) {
	if store == nil {
		return paymentOrderDetailView{}, storage.ErrInvalidArgument
	}
	view := paymentOrderDetailView{}
	var err error
	if submissionID != "" {
		view.Lookup = "submission_id"
		view.Submission, err = store.GetFulfillmentSubmission(ctx, submissionID)
		if err != nil {
			return paymentOrderDetailView{}, err
		}
		view.Order, err = store.GetMailOrderByArtifact(ctx, view.Submission.UserID, view.Submission.LetterID, view.Submission.ArtifactID)
		if err != nil {
			return paymentOrderDetailView{}, fmt.Errorf("load order for submission %s: %w", submissionID, err)
		}
	} else {
		view.Lookup = "order_id"
		view.Order, err = store.GetMailOrder(ctx, orderID)
		if err != nil {
			return paymentOrderDetailView{}, err
		}
		view.Submission, err = store.GetFulfillmentSubmissionByLetter(ctx, view.Order.LetterID)
		if err != nil && !errors.Is(err, storage.ErrNotFound) {
			return paymentOrderDetailView{}, fmt.Errorf("load fulfillment submission for order %s: %w", orderID, err)
		}
	}

	view.Letter, err = store.GetLetter(ctx, view.Order.LetterID)
	if err != nil {
		return paymentOrderDetailView{}, err
	}
	view.Artifact, err = store.GetRenderedArtifact(ctx, view.Order.ArtifactID)
	if err != nil {
		return paymentOrderDetailView{}, err
	}
	attemptID := view.Order.PaidAttemptID
	if attemptID == "" {
		attemptID = view.Order.CurrentAttemptID
	}
	if attemptID != "" {
		view.Attempt, err = store.GetPaymentAttempt(ctx, attemptID)
		if err != nil {
			return paymentOrderDetailView{}, err
		}
		view.AttemptFound = true
	}
	if view.Submission.PaymentIntentID != "" {
		view.PaymentIntent, err = store.GetPaymentIntent(ctx, view.Submission.PaymentIntentID)
		if err != nil {
			return paymentOrderDetailView{}, err
		}
	} else if view.AttemptFound {
		view.PaymentIntent, err = paymentIntentForAdminPaymentAttempt(ctx, store, view.Attempt)
		switch {
		case err == nil:
		case errors.Is(err, storage.ErrNotFound):
		case errors.Is(err, storage.ErrConflict):
			view.Issues = append(view.Issues, "payment_intent_reference_conflict")
		default:
			return paymentOrderDetailView{}, err
		}
	}

	recipientValidationID := view.Order.RecipientAddressValidationID
	if recipientValidationID != "" {
		view.RecipientValidation, err = store.GetAddressValidation(ctx, recipientValidationID)
		if err != nil {
			if !errors.Is(err, storage.ErrNotFound) {
				return paymentOrderDetailView{}, err
			}
			view.Issues = append(view.Issues, "recipient_validation_not_found")
		} else {
			view.RecipientValidationFound = true
		}
	}
	if strings.TrimSpace(view.Order.ReturnName) != "" && !view.Order.ReturnAddress.Empty() {
		view.ReturnAddress = domain.NewReturnAddress(view.Order.UserID, view.Order.ReturnName, view.Order.ReturnAddress, "US")
		view.ReturnAddress.AddressValidationID = view.Order.ReturnAddressValidationID
		view.ReturnAddressFound = true
		if view.Order.ReturnAddressValidationID != "" {
			view.ReturnValidation, err = store.GetAddressValidation(ctx, view.Order.ReturnAddressValidationID)
			if err == nil {
				view.ReturnValidationFound = true
			} else {
				if !errors.Is(err, storage.ErrNotFound) {
					return paymentOrderDetailView{}, err
				}
				view.Issues = append(view.Issues, "return_validation_not_found")
			}
		}
	}

	validationService := app.NewAddressValidationService(store, nil)
	view.RecipientValidationSummary, err = validationService.SupportSummaryForValidation(ctx, app.AddressValidationInput{
		UserID:  view.Order.UserID,
		Purpose: domain.AddressValidationPurposeRecipient,
		Name:    view.Letter.ToName,
		Address: view.Letter.ToAddress,
		Country: "US",
	}, view.Order.RecipientAddressValidationID)
	if err != nil {
		if !errors.Is(err, storage.ErrNotFound) {
			return paymentOrderDetailView{}, err
		}
		view.RecipientValidationSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeRecipient)
	}
	if view.ReturnAddressFound {
		view.ReturnValidationSummary, err = validationService.SupportSummaryForValidation(ctx, app.AddressValidationInput{
			UserID:  view.Order.UserID,
			Purpose: domain.AddressValidationPurposeReturn,
			Name:    view.ReturnAddress.Name,
			Address: view.ReturnAddress.MailingAddress(),
			Country: view.ReturnAddress.Country,
		}, view.Order.ReturnAddressValidationID)
		if err != nil {
			if !errors.Is(err, storage.ErrNotFound) {
				return paymentOrderDetailView{}, err
			}
			view.ReturnValidationSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeReturn)
		}
	} else {
		view.ReturnValidationSummary = app.MissingAddressValidationSupportSummary(domain.AddressValidationPurposeReturn)
	}

	view.Issues = append(view.Issues, paymentOrderPreflightIssues(view)...)
	view.MailEvents, _ = store.ListMailEvents(ctx, view.Order.LetterID)
	return view, nil
}

func paymentOrderPreflightIssues(view paymentOrderDetailView) []string {
	var issues []string
	if view.Order.Status != domain.MailOrderPaid {
		issues = append(issues, "mail_order_not_paid")
	}
	if view.Order.PaidAttemptID == "" {
		issues = append(issues, "paid_attempt_missing")
	}
	if !view.AttemptFound {
		issues = append(issues, "payment_attempt_missing")
	} else {
		if view.Attempt.ID != view.Order.PaidAttemptID {
			issues = append(issues, "selected_attempt_is_not_paid_attempt")
		}
		if view.Attempt.OrderID != view.Order.ID {
			issues = append(issues, "payment_attempt_order_mismatch")
		}
		if view.Attempt.Status != domain.PaymentAttemptPaid {
			issues = append(issues, "payment_attempt_not_paid")
		}
		if view.Attempt.Provider == "" {
			issues = append(issues, "payment_provider_missing")
		}
		if view.Attempt.ProviderIntentID == "" && view.Attempt.ProviderCheckoutSessionID == "" && view.Attempt.ProviderPaymentIntentID == "" {
			issues = append(issues, "payment_attempt_provider_reference_missing")
		}
	}
	if view.Artifact.ID != view.Order.ArtifactID || view.Artifact.LetterID != view.Order.LetterID || view.Artifact.UserID != view.Order.UserID {
		issues = append(issues, "artifact_order_mismatch")
	}
	if view.Order.ArtifactHash == "" || view.Artifact.ContentHash != view.Order.ArtifactHash {
		issues = append(issues, "artifact_hash_mismatch")
	}
	if view.Order.PageCount <= 0 || view.Artifact.CustomerPageCount() != view.Order.PageCount {
		issues = append(issues, "artifact_page_count_mismatch")
	}
	if view.Submission.ID == "" {
		issues = append(issues, "fulfillment_submission_missing")
	} else {
		if view.Submission.UserID != view.Order.UserID || view.Submission.LetterID != view.Order.LetterID || view.Submission.ArtifactID != view.Order.ArtifactID {
			issues = append(issues, "fulfillment_submission_order_mismatch")
		}
		if view.Submission.Provider != app.FulfillmentProviderFake && view.Submission.Provider != app.FulfillmentProviderLob {
			issues = append(issues, "fulfillment_provider_not_supported")
		}
		if view.Submission.Status != domain.FulfillmentStatusPending {
			issues = append(issues, "fulfillment_submission_not_pending")
		}
		if view.Submission.ProviderSubmissionID != "" {
			issues = append(issues, "fulfillment_provider_submission_present")
		}
		if view.Submission.AttemptCount != 0 {
			issues = append(issues, "fulfillment_attempt_count_nonzero")
		}
		if view.Submission.NextAttemptAt != nil {
			issues = append(issues, "fulfillment_next_attempt_scheduled")
		}
		if view.Submission.LeaseOwner != "" {
			issues = append(issues, "fulfillment_submission_leased")
		}
	}
	if view.PaymentIntent.ID == "" {
		issues = append(issues, "payment_intent_missing")
	} else {
		if !view.PaymentIntent.Status.Paid() {
			issues = append(issues, "payment_intent_not_paid")
		}
		if view.PaymentIntent.UserID != view.Order.UserID || view.PaymentIntent.LetterID != view.Order.LetterID || view.PaymentIntent.ArtifactID != view.Order.ArtifactID {
			issues = append(issues, "payment_intent_order_mismatch")
		}
		if view.PaymentIntent.ArtifactHash != view.Artifact.ContentHash || view.PaymentIntent.PageCount != view.Artifact.CustomerPageCount() {
			issues = append(issues, "payment_intent_artifact_mismatch")
		}
	}
	if view.Letter.State != domain.StateQueued && view.Letter.State != domain.StatePaymentAuthorized {
		issues = append(issues, "letter_not_queueable")
	}
	if view.Submission.ID == "" && view.Letter.State != domain.StatePaymentAuthorized {
		issues = append(issues, "letter_not_ready_for_new_submission")
	}
	if view.Order.RecipientAddressValidationID == "" {
		issues = append(issues, "recipient_validation_missing")
	}
	if view.Letter.RecipientAddressValidationID == "" {
		issues = append(issues, "letter_recipient_validation_missing")
	}
	if view.Order.RecipientAddressValidationID != "" && view.Letter.RecipientAddressValidationID != "" && view.Order.RecipientAddressValidationID != view.Letter.RecipientAddressValidationID {
		issues = append(issues, "recipient_validation_mismatch")
	}
	if view.RecipientValidationFound {
		if view.RecipientValidation.UserID != view.Order.UserID || view.RecipientValidation.Purpose != domain.AddressValidationPurposeRecipient {
			issues = append(issues, "recipient_validation_wrong_scope")
		}
		if !view.RecipientValidation.Approved {
			issues = append(issues, "recipient_validation_not_approved")
		}
		if view.RecipientValidation.Status.BlocksMail() {
			issues = append(issues, "recipient_validation_blocks_mail")
		}
	}
	if !view.ReturnAddressFound {
		issues = append(issues, "return_address_missing")
	} else if view.ReturnAddress.AddressValidationID == "" {
		issues = append(issues, "return_validation_missing")
	}
	if view.ReturnValidationFound {
		if view.ReturnValidation.UserID != view.Order.UserID || view.ReturnValidation.Purpose != domain.AddressValidationPurposeReturn {
			issues = append(issues, "return_validation_wrong_scope")
		}
		if !view.ReturnValidation.Approved {
			issues = append(issues, "return_validation_not_approved")
		}
		if view.ReturnValidation.Status.BlocksMail() {
			issues = append(issues, "return_validation_blocks_mail")
		}
	}
	return issues
}

func paymentIntentForAdminPaymentAttempt(ctx context.Context, store storage.Store, attempt domain.PaymentAttempt) (domain.PaymentIntent, error) {
	if store == nil || strings.TrimSpace(attempt.Provider) == "" {
		return domain.PaymentIntent{}, storage.ErrInvalidArgument
	}
	refs := uniqueAdminPaymentAttemptProviderReferences(attempt)
	if len(refs) == 0 {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	var (
		found bool
		match domain.PaymentIntent
	)
	for _, ref := range refs {
		intent, err := store.GetPaymentIntentByProviderReference(ctx, attempt.Provider, ref)
		if errors.Is(err, storage.ErrNotFound) {
			continue
		}
		if err != nil {
			return domain.PaymentIntent{}, err
		}
		if found && intent.ID != match.ID {
			return domain.PaymentIntent{}, storage.ErrConflict
		}
		match = intent
		found = true
	}
	if !found {
		return domain.PaymentIntent{}, storage.ErrNotFound
	}
	return match, nil
}

func uniqueAdminPaymentAttemptProviderReferences(attempt domain.PaymentAttempt) []string {
	seen := make(map[string]struct{}, 3)
	var refs []string
	for _, ref := range []string{
		attempt.ProviderIntentID,
		attempt.ProviderCheckoutSessionID,
		attempt.ProviderPaymentIntentID,
	} {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		if _, ok := seen[ref]; ok {
			continue
		}
		seen[ref] = struct{}{}
		refs = append(refs, ref)
	}
	return refs
}

func writePaymentOrderDetail(w io.Writer, view paymentOrderDetailView) {
	fmt.Fprintln(w, "payment_order_detail=true")
	fmt.Fprintf(w, "lookup: %s\n", view.Lookup)
	fmt.Fprintf(w, "mail_order_id: %s\n", view.Order.ID)
	fmt.Fprintf(w, "letter_id: %s\n", view.Order.LetterID)
	fmt.Fprintf(w, "letter_state: %s\n", view.Letter.State)
	fmt.Fprintf(w, "mail_order_status: %s\n", view.Order.Status)
	fmt.Fprintf(w, "mail_order_paid_at: %s\n", formatAdminTime(view.Order.PaidAt))
	fmt.Fprintf(w, "currency: %s\n", emptyDash(view.Order.Currency))
	fmt.Fprintf(w, "amount_cents: %d\n", view.Order.AmountCents)
	fmt.Fprintf(w, "current_attempt_id: %s\n", emptyDash(string(view.Order.CurrentAttemptID)))
	fmt.Fprintf(w, "paid_attempt_id: %s\n", emptyDash(string(view.Order.PaidAttemptID)))
	fmt.Fprintf(w, "payment_attempt_id: %s\n", emptyDash(string(view.Attempt.ID)))
	fmt.Fprintf(w, "payment_attempt_number: %d\n", view.Attempt.AttemptNumber)
	fmt.Fprintf(w, "payment_attempt_status: %s\n", emptyDash(string(view.Attempt.Status)))
	fmt.Fprintf(w, "payment_provider: %s\n", emptyDash(view.Attempt.Provider))
	fmt.Fprintf(w, "provider_intent_present: %t\n", view.Attempt.ProviderIntentID != "")
	fmt.Fprintf(w, "provider_checkout_session_present: %t\n", view.Attempt.ProviderCheckoutSessionID != "")
	fmt.Fprintf(w, "provider_payment_intent_present: %t\n", view.Attempt.ProviderPaymentIntentID != "")
	fmt.Fprintf(w, "payment_attempt_paid_at: %s\n", formatAdminTime(view.Attempt.PaidAt))
	fmt.Fprintf(w, "payment_intent_id: %s\n", emptyDash(string(view.PaymentIntent.ID)))
	fmt.Fprintf(w, "payment_intent_status: %s\n", emptyDash(string(view.PaymentIntent.Status)))
	fmt.Fprintf(w, "payment_intent_artifact_match: %t\n", paymentIntentArtifactMatches(view))
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", view.Artifact.ID)
	fmt.Fprintf(w, "rendered_artifact_format: %s\n", emptyDash(view.Artifact.Format))
	fmt.Fprintf(w, "rendered_artifact_hash: %s\n", emptyDash(view.Artifact.ContentHash))
	fmt.Fprintf(w, "customer_letter_page_count: %d\n", view.Order.PageCount)
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", view.Artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", view.Artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", view.Artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", view.Artifact.ByteCount)
	fmt.Fprintf(w, "artifact_matches_order: %t\n", artifactMatchesOrder(view))
	fmt.Fprintf(w, "artifact_matches_submission: %t\n", artifactMatchesSubmission(view))
	fmt.Fprintf(w, "fulfillment_submission_id: %s\n", emptyDash(string(view.Submission.ID)))
	fmt.Fprintf(w, "fulfillment_submission_status: %s\n", emptyDash(string(view.Submission.Status)))
	fmt.Fprintf(w, "fulfillment_submission_provider: %s\n", emptyDash(view.Submission.Provider))
	fmt.Fprintf(w, "fulfillment_provider_submission_id_present: %t\n", view.Submission.ProviderSubmissionID != "")
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", view.Submission.AttemptCount)
	fmt.Fprintf(w, "fulfillment_next_attempt_at: %s\n", formatOptionalTime(view.Submission.NextAttemptAt))
	fmt.Fprintf(w, "fulfillment_lease_owner: %s\n", emptyDash(view.Submission.LeaseOwner))
	fmt.Fprintf(w, "order_recipient_validation_id: %s\n", emptyDash(string(view.Order.RecipientAddressValidationID)))
	fmt.Fprintf(w, "letter_recipient_validation_id: %s\n", emptyDash(string(view.Letter.RecipientAddressValidationID)))
	fmt.Fprintf(w, "recipient_validation_ids_match: %t\n", view.Order.RecipientAddressValidationID != "" && view.Order.RecipientAddressValidationID == view.Letter.RecipientAddressValidationID)
	fmt.Fprintf(w, "recipient_validation_status: %s\n", emptyDash(string(view.RecipientValidation.Status)))
	fmt.Fprintf(w, "recipient_validation_approved: %t\n", view.RecipientValidationFound && view.RecipientValidation.Approved)
	fmt.Fprintf(w, "recipient_validation_provider: %s\n", emptyDash(view.RecipientValidation.Provider))
	writePaymentOrderAddressValidationSummary(w, "recipient", view.RecipientValidationSummary)
	fmt.Fprintf(w, "return_address_present: %t\n", view.ReturnAddressFound)
	fmt.Fprintf(w, "order_return_validation_id: %s\n", emptyDash(string(view.Order.ReturnAddressValidationID)))
	fmt.Fprintf(w, "return_validation_id: %s\n", emptyDash(string(view.Order.ReturnAddressValidationID)))
	fmt.Fprintf(w, "return_validation_status: %s\n", emptyDash(string(view.ReturnValidation.Status)))
	fmt.Fprintf(w, "return_validation_approved: %t\n", view.ReturnValidationFound && view.ReturnValidation.Approved)
	fmt.Fprintf(w, "return_validation_provider: %s\n", emptyDash(view.ReturnValidation.Provider))
	writePaymentOrderAddressValidationSummary(w, "return", view.ReturnValidationSummary)
	fmt.Fprintf(w, "ready_to_queue_lob_test_submission: %t\n", readyToQueueLobTestSubmission(view))
	fmt.Fprintf(w, "ready_for_provider_paid_preflight: %t\n", len(view.Issues) == 0)
	fmt.Fprintf(w, "ready_for_fake_paid_preflight: %t\n", len(view.Issues) == 0 && view.Submission.Provider == app.FulfillmentProviderFake)
	fmt.Fprintf(w, "ready_for_lob_test_paid_preflight: %t\n", len(view.Issues) == 0 && view.Submission.Provider == app.FulfillmentProviderLob)
	writeSupportOutcomeLatest(w, "", supportOutcomeRecordsFromEvents(view.MailEvents))
	fmt.Fprintf(w, "preflight_issue_count: %d\n", len(view.Issues))
	for _, issue := range view.Issues {
		fmt.Fprintf(w, "preflight_issue: %s\n", issue)
	}
	if len(view.Issues) == 0 {
		fmt.Fprintln(w, "operator_note: safe for one-shot provider paid-letter preflight; keep live sends disabled")
		return
	}
	if readyToQueueLobTestSubmission(view) {
		fmt.Fprintln(w, "operator_note: paid order evidence is ready for the explicit Lob test-mode queue command; no fulfillment submission exists yet")
		return
	}
	fmt.Fprintln(w, "operator_note: not safe for provider paid-letter preflight; resolve issues before any worker command")
}

func writePaymentOrderAddressValidationSummary(w io.Writer, prefix string, summary app.AddressValidationSupportSummary) {
	fmt.Fprintf(w, "%s_address_summary_state: %s\n", prefix, emptyDash(string(summary.State)))
	fmt.Fprintf(w, "%s_address_summary_evidence_category: %s\n", prefix, emptyDash(string(summary.EvidenceCategory)))
	fmt.Fprintf(w, "%s_address_summary_provider: %s\n", prefix, emptyDash(summary.Provider))
	fmt.Fprintf(w, "%s_address_summary_provider_mode: %s\n", prefix, emptyDash(summary.ProviderMode))
	fmt.Fprintf(w, "%s_address_summary_decision: %s\n", prefix, emptyDash(string(summary.DecisionOutcome)))
	fmt.Fprintf(w, "%s_address_summary_correction_class: %s\n", prefix, emptyDash(string(summary.CorrectionClass)))
	fmt.Fprintf(w, "%s_address_summary_approval_kind: %s\n", prefix, emptyDash(string(summary.ApprovalKind)))
	fmt.Fprintf(w, "%s_address_summary_selected_source: %s\n", prefix, emptyDash(string(summary.SelectedAddressSource)))
	fmt.Fprintf(w, "%s_address_summary_reason: %s\n", prefix, emptyDash(string(summary.Reason)))
	fmt.Fprintf(w, "%s_address_summary_validation_present: %t\n", prefix, summary.ValidationIDPresent)
	fmt.Fprintf(w, "%s_address_summary_approval_present: %t\n", prefix, summary.ApprovalIDPresent)
}

func readyToQueueLobTestSubmission(view paymentOrderDetailView) bool {
	return view.Submission.ID == "" &&
		len(view.Issues) == 1 &&
		view.Issues[0] == "fulfillment_submission_missing"
}

func artifactMatchesOrder(view paymentOrderDetailView) bool {
	return view.Artifact.ID == view.Order.ArtifactID &&
		view.Artifact.UserID == view.Order.UserID &&
		view.Artifact.LetterID == view.Order.LetterID &&
		view.Artifact.ContentHash == view.Order.ArtifactHash &&
		view.Artifact.CustomerPageCount() == view.Order.PageCount
}

func artifactMatchesSubmission(view paymentOrderDetailView) bool {
	return view.Submission.ID != "" &&
		view.Artifact.ID == view.Submission.ArtifactID &&
		view.Artifact.UserID == view.Submission.UserID &&
		view.Artifact.LetterID == view.Submission.LetterID
}

func paymentIntentArtifactMatches(view paymentOrderDetailView) bool {
	return view.PaymentIntent.ID != "" &&
		view.PaymentIntent.UserID == view.Order.UserID &&
		view.PaymentIntent.LetterID == view.Order.LetterID &&
		view.PaymentIntent.ArtifactID == view.Order.ArtifactID &&
		view.PaymentIntent.ArtifactHash == view.Artifact.ContentHash &&
		view.PaymentIntent.PageCount == view.Artifact.CustomerPageCount()
}
