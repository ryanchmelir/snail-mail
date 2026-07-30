package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type storeOpener func(context.Context) (runtimecfg.StoreHandle, error)

func main() {
	_ = runtimecfg.LoadEnv()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := runAdmin(ctx, os.Args[1:], os.Stdout, os.Stderr, runtimecfg.OpenStore); err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
}

func runAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if stdout == nil {
		stdout = io.Discard
	}
	if stderr == nil {
		stderr = io.Discard
	}
	if openStore == nil {
		return storage.ErrInvalidArgument
	}
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeAdminUsage(stdout)
		return nil
	}
	switch args[0] {
	case "address":
		return runAddressAdmin(ctx, args[1:], stdout, stderr, openStore)
	case "fulfillment":
		return runFulfillmentAdmin(ctx, args[1:], stdout, stderr, openStore)
	case "payments":
		return runPaymentsAdmin(ctx, args[1:], stdout, stderr, openStore)
	case "support":
		return runSupportAdmin(ctx, args[1:], stdout, stderr, openStore)
	default:
		writeAdminUsage(stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runAddressAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeAddressUsage(stdout)
		return nil
	}
	if args[0] != "validations" {
		writeAddressUsage(stderr)
		return fmt.Errorf("unknown address command %q", args[0])
	}
	if len(args) < 2 || args[1] == "help" || args[1] == "-h" || args[1] == "--help" {
		writeAddressValidationsUsage(stdout)
		return nil
	}
	switch args[1] {
	case "usage":
		return runAddressValidationUsage(ctx, args[2:], stdout, stderr, openStore)
	case "lob-test-fixtures":
		return runAddressValidationLobTestFixtures(ctx, args[2:], stdout, stderr, openStore)
	case "structured-lob-proof":
		return runAddressValidationStructuredLobProof(ctx, args[2:], stdout, stderr, openStore)
	default:
		writeAddressValidationsUsage(stderr)
		return fmt.Errorf("unknown address validations command %q", args[1])
	}
}

func runAddressValidationUsage(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin address validations usage", flag.ContinueOnError)
	fs.SetOutput(stderr)
	sinceRaw := fs.String("since", "", "UTC lower bound as YYYY-MM-DD or RFC3339")
	untilRaw := fs.String("until", "", "UTC upper bound as YYYY-MM-DD or RFC3339; date-only values include that whole UTC day")
	provider := fs.String("provider", "", "optional provider filter, for example lob or fake")
	purposeRaw := fs.String("purpose", "", "optional purpose filter: recipient or return")
	lobUnitCostCents := fs.Float64("lob-unit-cost-cents", 0, "current Lob address-validation unit cost in cents for spend estimation")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *lobUnitCostCents < 0 {
		return errors.New("--lob-unit-cost-cents must be greater than or equal to zero")
	}
	since, err := parseAdminTimeBoundary(*sinceRaw, false)
	if err != nil {
		return fmt.Errorf("--since: %w", err)
	}
	until, err := parseAdminTimeBoundary(*untilRaw, true)
	if err != nil {
		return fmt.Errorf("--until: %w", err)
	}
	purpose := domain.AddressValidationPurpose(strings.TrimSpace(*purposeRaw))
	if purpose != "" && !purpose.Valid() {
		return fmt.Errorf("--purpose must be %q or %q", domain.AddressValidationPurposeRecipient, domain.AddressValidationPurposeReturn)
	}
	if !since.IsZero() && !until.IsZero() && !until.After(since) {
		return errors.New("--until must be after --since")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	report, err := app.NewAddressValidationUsageService(handle.Store).Report(ctx, app.AddressValidationUsageOptions{
		Since:            since,
		Until:            until,
		Provider:         *provider,
		Purpose:          purpose,
		LobUnitCostCents: *lobUnitCostCents,
	})
	if err != nil {
		return fmt.Errorf("address validation usage: %w", err)
	}
	writeAddressValidationUsageReport(stdout, report)
	return nil
}

type lobAddressValidationFixtureCase struct {
	Label              string
	Purpose            domain.AddressValidationPurpose
	Name               string
	Address            domain.Address
	ExpectedStatus     domain.AddressValidationStatus
	ExpectedCorrection domain.AddressValidationCorrection
	ExpectedDecision   domain.AddressValidationDecisionOutcome
	ExpectedReason     string
	Arbitrary          bool
}

func runAddressValidationLobTestFixtures(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin address validations lob-test-fixtures", flag.ContinueOnError)
	fs.SetOutput(stderr)
	confirmTestMode := fs.Bool("confirm-lob-test-mode", false, "confirm this should call Lob US Verification test mode with documented fixture values")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*confirmTestMode {
		return errors.New("lob-test-fixtures requires --confirm-lob-test-mode")
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if !app.IsLobTestAPIKey(apiKey) {
		if app.IsLobLiveAPIKey(apiKey) {
			return errors.New("lob-test-fixtures requires LOB_API_KEY to begin with test_, got live key")
		}
		return errors.New("lob-test-fixtures requires LOB_API_KEY to begin with test_")
	}
	provider, providerName, err := runtimecfg.AddressValidationProviderFromEnv()
	if err != nil {
		return err
	}
	if providerName != "lob" {
		return fmt.Errorf("SNAILMAIL_ADDRESS_VALIDATION_PROVIDER must be lob for this operator path, got %q", providerName)
	}
	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	user, err := handle.Store.CreateUser(ctx)
	if err != nil {
		return fmt.Errorf("create fixture QA user: %w", err)
	}
	service := app.NewAddressValidationService(handle.Store, provider)
	cases := lobAddressValidationFixtureCases()
	results := make([]domain.AddressValidation, 0, len(cases))
	passed := true
	for _, tc := range cases {
		validation, err := service.ValidateAddress(ctx, app.AddressValidationInput{
			UserID:  user.ID,
			Purpose: tc.Purpose,
			Name:    tc.Name,
			Address: tc.Address,
			Country: "US",
		})
		if err != nil {
			return fmt.Errorf("validate Lob fixture %s: %w", tc.Label, err)
		}
		results = append(results, validation)
		if validation.Status != tc.ExpectedStatus ||
			validation.CorrectionRequired != tc.ExpectedCorrection ||
			validation.DecisionOutcome != tc.ExpectedDecision ||
			!hasAdminString(validation.DecisionReasonCodes, tc.ExpectedReason) {
			passed = false
		}
	}

	writeAddressValidationLobTestFixtures(stdout, runtimecfg.String("LOB_API_BASE_URL", ""), cases, results, passed)
	if !passed {
		return errors.New("Lob address validation test fixture contract failed")
	}
	return nil
}

func lobAddressValidationFixtureCases() []lobAddressValidationFixtureCase {
	return []lobAddressValidationFixtureCase{
		{
			Label:              "deliverable",
			Purpose:            domain.AddressValidationPurposeRecipient,
			Name:               "Lob Fixture Recipient",
			Address:            domain.NewAddress("deliverable\nTest, FL 11111"),
			ExpectedStatus:     domain.AddressValidationDeliverable,
			ExpectedCorrection: domain.AddressCorrectionNone,
			ExpectedDecision:   domain.AddressValidationDecisionAutoContinue,
			ExpectedReason:     "lob_test_fixture_deliverable",
		},
		{
			Label:              "missing_unit",
			Purpose:            domain.AddressValidationPurposeRecipient,
			Name:               "Lob Fixture Missing Unit",
			Address:            domain.NewAddress("missing unit\nTest, FL 11111"),
			ExpectedStatus:     domain.AddressValidationNeedsCorrection,
			ExpectedCorrection: domain.AddressCorrectionMissingUnit,
			ExpectedDecision:   domain.AddressValidationDecisionNeedsUserChoice,
			ExpectedReason:     "provider_missing_unit",
		},
		{
			Label:              "incorrect_unit",
			Purpose:            domain.AddressValidationPurposeRecipient,
			Name:               "Lob Fixture Incorrect Unit",
			Address:            domain.NewAddress("incorrect unit\nTest, FL 11111"),
			ExpectedStatus:     domain.AddressValidationNeedsCorrection,
			ExpectedCorrection: domain.AddressCorrectionIncorrectUnit,
			ExpectedDecision:   domain.AddressValidationDecisionNeedsUserChoice,
			ExpectedReason:     "provider_incorrect_unit",
		},
		{
			Label:              "undeliverable_block_match",
			Purpose:            domain.AddressValidationPurposeRecipient,
			Name:               "Lob Fixture Undeliverable",
			Address:            domain.NewAddress("undeliverable block match\nTest, FL 11111"),
			ExpectedStatus:     domain.AddressValidationUndeliverable,
			ExpectedCorrection: domain.AddressCorrectionUnknown,
			ExpectedDecision:   domain.AddressValidationDecisionBlockUndeliverable,
			ExpectedReason:     "provider_undeliverable",
		},
		{
			Label:              "arbitrary_real_looking",
			Purpose:            domain.AddressValidationPurposeRecipient,
			Name:               "Lob Fixture Arbitrary",
			Address:            domain.NewAddress("4218 Kings Ct.\nJacksonville, FL 32217"),
			ExpectedStatus:     domain.AddressValidationProviderUnavailable,
			ExpectedCorrection: domain.AddressCorrectionUnknown,
			ExpectedDecision:   domain.AddressValidationDecisionBlockProviderUnavailable,
			ExpectedReason:     "lob_test_fixture_required",
			Arbitrary:          true,
		},
	}
}

func runPaymentsAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writePaymentsUsage(stdout)
		return nil
	}
	if args[0] == "orders" {
		return runPaymentOrdersAdmin(ctx, args[1:], stdout, stderr, openStore)
	}
	if args[0] != "order-attempts" {
		writePaymentsUsage(stderr)
		return fmt.Errorf("unknown payments command %q", args[0])
	}
	if len(args) < 2 || args[1] == "help" || args[1] == "-h" || args[1] == "--help" {
		writePaymentOrderAttemptsUsage(stdout)
		return nil
	}
	switch args[1] {
	case "backfill":
		return runPaymentOrderAttemptBackfill(ctx, args[2:], stdout, stderr, openStore)
	case "parity":
		return runPaymentOrderAttemptParity(ctx, args[2:], stdout, stderr, openStore)
	default:
		writePaymentOrderAttemptsUsage(stderr)
		return fmt.Errorf("unknown payments order-attempts command %q", args[1])
	}
}

func runPaymentOrderAttemptBackfill(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments order-attempts backfill", flag.ContinueOnError)
	fs.SetOutput(stderr)
	apply := fs.Bool("apply", false, "write missing order/attempt records; default is dry-run report only")
	dryRun := fs.Bool("dry-run", false, "force dry-run report mode")
	limit := fs.Int("limit", 0, "maximum order groups to scan")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if *apply && *dryRun {
		return errors.New("--apply and --dry-run cannot be combined")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	report, err := app.NewOrderAttemptBackfillService(handle.Store).Run(ctx, app.OrderAttemptBackfillOptions{
		Apply: *apply,
		Limit: *limit,
	})
	writeOrderAttemptBackfillReport(stdout, report)
	if err != nil {
		return fmt.Errorf("payments order-attempts backfill: %w", err)
	}
	return nil
}

func runPaymentOrderAttemptParity(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin payments order-attempts parity", flag.ContinueOnError)
	fs.SetOutput(stderr)
	limit := fs.Int("limit", 0, "maximum legacy payment rows to compare")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	checkoutLinkConfig, err := runtimecfg.CheckoutLinkConfigFromEnv()
	if err != nil {
		return fmt.Errorf("checkout link config: %w", err)
	}
	checkoutLinks := app.NewCheckoutLinkService(handle.Store, checkoutLinkConfig)
	report, err := app.NewPaymentReadParityAuditService(handle.Store, checkoutLinks).Run(ctx, app.PaymentReadParityAuditOptions{
		Limit: *limit,
	})
	writePaymentReadParityAuditReport(stdout, report)
	if err != nil {
		return fmt.Errorf("payments order-attempts parity: %w", err)
	}
	return nil
}

func runFulfillmentAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeFulfillmentUsage(stdout)
		return nil
	}
	if args[0] != "unknown" {
		if args[0] == "alerts" {
			return runFulfillmentAlertsAdmin(ctx, args[1:], stdout, stderr)
		}
		if args[0] == "submissions" {
			return runFulfillmentSubmissionsAdmin(ctx, args[1:], stdout, stderr, openStore)
		}
		if args[0] == "lob" {
			return runFulfillmentLobAdmin(ctx, args[1:], stdout, stderr)
		}
		if args[0] == "queue" {
			return runFulfillmentQueueAdmin(ctx, args[1:], stdout, stderr, openStore)
		}
		writeFulfillmentUsage(stderr)
		return fmt.Errorf("unknown fulfillment command %q", args[0])
	}
	if len(args) < 2 || args[1] == "help" || args[1] == "-h" || args[1] == "--help" {
		writeUnknownUsage(stdout)
		return nil
	}
	switch args[1] {
	case "list":
		return runUnknownList(ctx, args[2:], stdout, stderr, openStore)
	case "release-retry":
		return runUnknownRecovery(ctx, args[2:], stdout, stderr, openStore, app.FulfillmentUnknownRecoveryRetry)
	case "mark-failed":
		return runUnknownRecovery(ctx, args[2:], stdout, stderr, openStore, app.FulfillmentUnknownRecoveryMarkFailed)
	default:
		writeUnknownUsage(stderr)
		return fmt.Errorf("unknown fulfillment unknown command %q", args[1])
	}
}

func runFulfillmentSubmissionsAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeSubmissionsUsage(stdout)
		return nil
	}
	switch args[0] {
	case "list":
		return runSubmissionsList(ctx, args[1:], stdout, stderr, openStore)
	case "detail":
		return runSubmissionsDetail(ctx, args[1:], stdout, stderr, openStore)
	case "inspect-provider":
		return runSubmissionsInspectProvider(ctx, args[1:], stdout, stderr, openStore)
	case "submit-lob-test":
		return runSubmissionsSubmitLobTest(ctx, args[1:], stdout, stderr, openStore)
	case "release-retry":
		return runRetryExhaustedRelease(ctx, args[1:], stdout, stderr, openStore)
	case "cancel-before-submission":
		return runSubmissionsCancelBeforeSubmission(ctx, args[1:], stdout, stderr, openStore)
	default:
		writeSubmissionsUsage(stderr)
		return fmt.Errorf("unknown fulfillment submissions command %q", args[0])
	}
}

func runFulfillmentQueueAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeFulfillmentQueueUsage(stdout)
		return nil
	}
	switch args[0] {
	case "paid-order":
		return runQueuePaidOrder(ctx, args[1:], stdout, stderr, openStore)
	default:
		writeFulfillmentQueueUsage(stderr)
		return fmt.Errorf("unknown fulfillment queue command %q", args[0])
	}
}

func runQueuePaidOrder(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment queue paid-order", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orderIDRaw := fs.String("order-id", "", "mail order id")
	dryRunFlag := fs.Bool("dry-run", false, "report readiness without creating a fulfillment submission")
	confirmLobTestMode := fs.Bool("confirm-lob-test-mode", false, "confirm Lob test credentials are configured and no real mail can be submitted")
	confirmLiveSend := fs.Bool("confirm-live-send", false, "confirm this command may create one pending production Lob submission for real mail")
	confirmQueueOne := fs.Bool("confirm-queue-one", false, "confirm this command may create one pending submission for the explicit order")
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
	if *dryRunFlag && (*confirmLobTestMode || *confirmLiveSend || *confirmQueueOne) {
		return errors.New("--dry-run cannot be combined with queue confirmation flags")
	}
	if *confirmLobTestMode && *confirmLiveSend {
		return errors.New("choose either --confirm-lob-test-mode or --confirm-live-send, not both")
	}
	if (*confirmLobTestMode || *confirmLiveSend || *confirmQueueOne) && !(*confirmQueueOne && (*confirmLobTestMode || *confirmLiveSend)) {
		return errors.New("queue apply requires --confirm-queue-one and exactly one of --confirm-lob-test-mode or --confirm-live-send")
	}
	dryRun := !(*confirmQueueOne && (*confirmLobTestMode || *confirmLiveSend))

	var provider app.FulfillmentProvider
	var err error
	if *confirmLobTestMode {
		provider, _, err = lobTestModeAdminProviderFromEnv()
		if err != nil {
			return err
		}
	} else {
		provider, _, err = configuredLobAdminProviderFromEnv(*confirmLiveSend)
		if err != nil {
			return err
		}
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	service := app.NewFulfillmentService(handle.Store, provider).
		WithAddressValidationService(app.NewAddressValidationService(handle.Store, nil))
	result, err := service.QueuePaidOrder(ctx, app.FulfillmentQueuePaidOrderRequest{
		OrderID: orderID,
		DryRun:  dryRun,
	})
	writeFulfillmentQueuePaidOrderResult(stdout, result)
	if err != nil {
		return fmt.Errorf("queue paid order %s: %w", orderID, err)
	}
	return nil
}

func runFulfillmentAlertsAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeFulfillmentAlertsUsage(stdout)
		return nil
	}
	switch args[0] {
	case "webhook-smoke":
		return runFulfillmentAlertWebhookSmoke(ctx, args[1:], stdout, stderr, newAdminFulfillmentWebhookAlertSink)
	default:
		writeFulfillmentAlertsUsage(stderr)
		return fmt.Errorf("unknown fulfillment alerts command %q", args[0])
	}
}

func runFulfillmentAlertWebhookSmoke(
	ctx context.Context,
	args []string,
	stdout io.Writer,
	stderr io.Writer,
	newWebhookSink func(app.FulfillmentWebhookAlertSinkConfig) (app.FulfillmentAlertSink, error),
) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment alerts webhook-smoke", flag.ContinueOnError)
	fs.SetOutput(stderr)
	url := fs.String("url", runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL", ""), "HTTPS alert webhook URL; defaults to SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL")
	timeoutSeconds := fs.Int("timeout-seconds", runtimecfg.Int("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS", 5), "webhook request timeout in seconds")
	confirm := fs.Bool("confirm-alert-smoke", false, "confirm this should send one synthetic fulfillment alert to the configured webhook")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*confirm {
		return errors.New("webhook-smoke requires --confirm-alert-smoke")
	}
	if strings.TrimSpace(*url) == "" {
		return errors.New("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL or --url is required")
	}
	if *timeoutSeconds <= 0 {
		return errors.New("--timeout-seconds must be greater than zero")
	}
	if newWebhookSink == nil {
		return storage.ErrInvalidArgument
	}

	token := runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN", "")
	sink, err := newWebhookSink(app.FulfillmentWebhookAlertSinkConfig{
		URL:         *url,
		BearerToken: token,
		Timeout:     time.Duration(*timeoutSeconds) * time.Second,
	})
	if err != nil {
		return err
	}
	now := time.Now().UTC()
	alert := app.FulfillmentAlertRecord{
		Owner:           "platform-staging-smoke",
		Source:          "admin_smoke",
		Code:            "fulfillment_alert_webhook_smoke",
		Severity:        "info",
		Count:           1,
		ConsecutiveRuns: 1,
		Message:         "synthetic fulfillment alert webhook smoke test; no customer data",
		StartedAt:       now,
		FinishedAt:      now,
	}
	if err := sink.DeliverFulfillmentAlert(ctx, alert); err != nil {
		return fmt.Errorf("fulfillment alert webhook smoke: %w", err)
	}

	fmt.Fprintln(stdout, "fulfillment_alert_webhook_smoke=true")
	fmt.Fprintln(stdout, "sink: webhook")
	fmt.Fprintf(stdout, "url_host: %s\n", alertWebhookURLHost(*url))
	fmt.Fprintf(stdout, "token_configured: %t\n", strings.TrimSpace(token) != "")
	fmt.Fprintf(stdout, "timeout_seconds: %d\n", *timeoutSeconds)
	return nil
}

func newAdminFulfillmentWebhookAlertSink(config app.FulfillmentWebhookAlertSinkConfig) (app.FulfillmentAlertSink, error) {
	return app.NewFulfillmentWebhookAlertSink(config)
}

func alertWebhookURLHost(raw string) string {
	raw = strings.TrimSpace(raw)
	parsed, err := url.Parse(raw)
	if err != nil || parsed.Host == "" {
		return "-"
	}
	host := parsed.Hostname()
	if host == "" {
		return "-"
	}
	if port := parsed.Port(); port != "" {
		return net.JoinHostPort(host, port)
	}
	return host
}

func runFulfillmentLobAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeLobUsage(stdout)
		return nil
	}
	switch args[0] {
	case "verify-test-submit":
		return runLobVerifyTestSubmit(ctx, args[1:], stdout, stderr)
	default:
		writeLobUsage(stderr)
		return fmt.Errorf("unknown fulfillment lob command %q", args[0])
	}
}

func runLobVerifyTestSubmit(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment lob verify-test-submit", flag.ContinueOnError)
	fs.SetOutput(stderr)
	confirmTestMode := fs.Bool("confirm-lob-test-mode", false, "confirm this should create a Lob test-mode letter with a test API key")
	idempotencyKey := fs.String("idempotency-key", "", "optional Lob idempotency key for a repeatable verification")
	timeoutSeconds := fs.Int("timeout-seconds", 15, "request timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*confirmTestMode {
		return errors.New("verify-test-submit requires --confirm-lob-test-mode and a Lob test API key")
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if !app.IsLobTestAPIKey(apiKey) {
		if app.IsLobLiveAPIKey(apiKey) {
			return fmt.Errorf("%w: verify-test-submit requires LOB_API_KEY to begin with test_", app.ErrLiveFulfillmentDisabled)
		}
		return fmt.Errorf("%w: verify-test-submit requires LOB_API_KEY to begin with test_", app.ErrFulfillmentConfigurationInvalid)
	}
	if *timeoutSeconds <= 0 {
		return errors.New("--timeout-seconds must be greater than zero")
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(*timeoutSeconds)*time.Second)
	defer cancel()
	provider := app.NewLobFulfillmentProvider(app.LobConfig{
		APIKey:         apiKey,
		BaseURL:        runtimecfg.String("LOB_API_BASE_URL", ""),
		AllowLiveSends: false,
		ReturnName:     runtimecfg.String("SNAILMAIL_RETURN_NAME", ""),
		ReturnAddress:  domain.NewAddress(runtimecfg.String("SNAILMAIL_RETURN_ADDRESS", "")),
	})
	result, err := app.VerifyLobTestSubmission(ctx, provider, app.LobTestSubmissionVerificationOptions{
		IdempotencyKey: *idempotencyKey,
	})
	if err != nil {
		return err
	}
	writeLobTestVerification(stdout, result)
	return nil
}

func runUnknownList(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment unknown list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	limit := fs.Int("limit", 100, "maximum rows to print")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	submissions, err := handle.Store.ListFulfillmentSubmissionsByStatus(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusSubmissionUnknown}, *limit)
	if err != nil {
		return err
	}
	if len(submissions) == 0 {
		fmt.Fprintln(stdout, "no submission_unknown fulfillment submissions")
		return nil
	}

	tw := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tLETTER\tSTATUS\tPROVIDER\tPROVIDER_SUBMISSION\tATTEMPTS\tUPDATED_AT\tFAILURE")
	for _, submission := range submissions {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\n",
			submission.ID,
			submission.LetterID,
			submission.Status,
			submission.Provider,
			emptyDash(submission.ProviderSubmissionID),
			submission.AttemptCount,
			formatAdminTime(submission.UpdatedAt),
			emptyDash(submission.FailureCode),
		)
	}
	return tw.Flush()
}

func runSubmissionsList(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	statusesRaw := fs.String("status", "pending,submission_unknown,retry_exhausted,failed", "comma-separated statuses")
	limit := fs.Int("limit", 100, "maximum rows to print")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	statuses, err := parseSubmissionStatuses(*statusesRaw)
	if err != nil {
		return err
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	submissions, err := handle.Store.ListFulfillmentSubmissionsByStatus(ctx, statuses, *limit)
	if err != nil {
		return err
	}
	if len(submissions) == 0 {
		fmt.Fprintln(stdout, "no fulfillment submissions matched")
		return nil
	}
	writeSubmissionsTable(stdout, submissions)
	return nil
}

func runSubmissionsDetail(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions detail", flag.ContinueOnError)
	fs.SetOutput(stderr)
	submissionID := fs.String("submission-id", "", "fulfillment submission id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	id := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionID))
	if id == "" {
		return errors.New("--submission-id is required")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()
	submission, letter, err := loadSubmissionDetail(ctx, handle.Store, id)
	if err != nil {
		return err
	}
	writeSubmissionDetail(stdout, submission, letter)
	return nil
}

func runSubmissionsInspectProvider(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions inspect-provider", flag.ContinueOnError)
	fs.SetOutput(stderr)
	submissionID := fs.String("submission-id", "", "fulfillment submission id")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	id := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionID))
	if id == "" {
		return errors.New("--submission-id is required")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	submission, letter, err := loadSubmissionDetail(ctx, handle.Store, id)
	if err != nil {
		return err
	}
	provider, providerName, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		return err
	}
	if provider.ProviderName() != submission.Provider {
		return fmt.Errorf("configured fulfillment provider %q cannot inspect submission provider %q; set SNAILMAIL_FULFILLMENT_PROVIDER=%s", providerName, submission.Provider, submission.Provider)
	}
	service := app.NewFulfillmentService(handle.Store, provider)
	inspection, err := service.InspectProviderSubmission(ctx, id)
	if err != nil {
		return err
	}
	writeSubmissionDetail(stdout, submission, letter)
	fmt.Fprintln(stdout)
	writeProviderInspection(stdout, inspection)
	return nil
}

func runSubmissionsCancelBeforeSubmission(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions cancel-before-submission", flag.ContinueOnError)
	fs.SetOutput(stderr)
	orderIDRaw := fs.String("order-id", "", "mail order id")
	submissionIDRaw := fs.String("submission-id", "", "fulfillment submission id")
	dryRunFlag := fs.Bool("dry-run", false, "report cancellation readiness without changing state")
	applyFlag := fs.Bool("apply", false, "cancel the pending unsubmitted fulfillment submission")
	confirm := fs.Bool("confirm-pre-provider-cancel", false, "confirm support intends to cancel before provider submission")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	orderID := domain.MailOrderID(strings.TrimSpace(*orderIDRaw))
	submissionID := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionIDRaw))
	if (orderID == "" && submissionID == "") || (orderID != "" && submissionID != "") {
		return errors.New("provide exactly one of --order-id or --submission-id")
	}
	if *dryRunFlag && *applyFlag {
		return errors.New("--dry-run cannot be combined with --apply")
	}
	if *confirm && !*applyFlag {
		return errors.New("--confirm-pre-provider-cancel requires --apply")
	}
	if *applyFlag && !*confirm {
		return errors.New("cancel-before-submission apply requires --confirm-pre-provider-cancel")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	service := app.NewFulfillmentService(handle.Store, nil)
	result, err := service.CancelBeforeProviderSubmission(ctx, app.FulfillmentPreSubmissionCancelRequest{
		OrderID:      orderID,
		SubmissionID: submissionID,
		DryRun:       !*applyFlag,
	})
	writeFulfillmentPreSubmissionCancelResult(stdout, result)
	if err != nil {
		target := string(orderID)
		if target == "" {
			target = string(submissionID)
		}
		return fmt.Errorf("cancel before provider submission %s: %w", target, err)
	}
	return nil
}

func runSubmissionsSubmitLobTest(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions submit-lob-test", flag.ContinueOnError)
	fs.SetOutput(stderr)
	submissionIDRaw := fs.String("submission-id", "", "fulfillment submission id")
	confirmLobTestMode := fs.Bool("confirm-lob-test-mode", false, "confirm this should submit exactly one Lob test-mode letter with a test API key")
	timeoutSeconds := fs.Int("timeout-seconds", 15, "request timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*confirmLobTestMode {
		return errors.New("submit-lob-test requires --confirm-lob-test-mode")
	}
	if *timeoutSeconds <= 0 {
		return errors.New("--timeout-seconds must be greater than zero")
	}
	submissionID := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionIDRaw))
	if submissionID == "" {
		return errors.New("--submission-id is required")
	}
	provider, _, err := lobTestModeAdminProviderFromEnv()
	if err != nil {
		return err
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	before, err := handle.Store.GetFulfillmentSubmission(ctx, submissionID)
	if err != nil {
		return err
	}
	if before.Provider != app.FulfillmentProviderLob {
		return fmt.Errorf("submission provider %q is not lob", before.Provider)
	}
	if before.Status != domain.FulfillmentStatusPending {
		return fmt.Errorf("submission status %q is not pending", before.Status)
	}
	if before.ProviderSubmissionID != "" {
		return errors.New("submission already has a provider submission id")
	}

	ctx, cancel := context.WithTimeout(ctx, time.Duration(*timeoutSeconds)*time.Second)
	defer cancel()
	service := app.NewFulfillmentService(handle.Store, provider).
		WithAddressValidationService(app.NewAddressValidationService(handle.Store, nil))
	updated, err := service.SubmitQueuedLetter(ctx, submissionID)
	if err != nil {
		after, getErr := handle.Store.GetFulfillmentSubmission(context.Background(), submissionID)
		if getErr != nil {
			after = before
		}
		artifact, _ := handle.Store.GetRenderedArtifact(context.Background(), before.ArtifactID)
		writeLobTestSubmissionSubmitFailure(stdout, before, after, artifact, err)
		return fmt.Errorf("submit Lob test submission %s: %w", submissionID, err)
	}
	artifact, err := handle.Store.GetRenderedArtifact(context.Background(), updated.ArtifactID)
	if err != nil {
		return err
	}
	writeLobTestSubmissionSubmit(stdout, before, updated, artifact)
	return nil
}

func lobTestModeAdminProviderFromEnv() (app.FulfillmentProvider, string, error) {
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false) {
		return nil, "", errors.New("SNAILMAIL_FULFILLMENT_ENABLED must remain false for this operator path")
	}
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false) {
		return nil, "", errors.New("SNAILMAIL_FULFILLMENT_WORKER_LOOP must remain false for this operator path")
	}
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false) {
		return nil, "", fmt.Errorf("%w: SNAILMAIL_FULFILLMENT_LIVE_SENDS must remain false", app.ErrLiveFulfillmentDisabled)
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if !app.IsLobTestAPIKey(apiKey) {
		if app.IsLobLiveAPIKey(apiKey) {
			return nil, "", fmt.Errorf("%w: Lob test-mode preflight requires LOB_API_KEY to begin with test_", app.ErrLiveFulfillmentDisabled)
		}
		return nil, "", fmt.Errorf("%w: Lob test-mode preflight requires LOB_API_KEY to begin with test_", app.ErrFulfillmentConfigurationInvalid)
	}
	provider, providerName, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		return nil, "", err
	}
	if providerName != app.FulfillmentProviderLob {
		return nil, "", fmt.Errorf("SNAILMAIL_FULFILLMENT_PROVIDER must be lob for this operator path, got %q", providerName)
	}
	if validator, ok := provider.(app.FulfillmentSubmitConfigValidator); ok {
		if err := validator.ValidateSubmitConfig(); err != nil {
			return nil, "", err
		}
	}
	return provider, providerName, nil
}

func configuredLobAdminProviderFromEnv(confirmLiveSend bool) (app.FulfillmentProvider, string, error) {
	provider, providerName, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		return nil, "", err
	}
	if providerName != app.FulfillmentProviderLob {
		return nil, "", fmt.Errorf("SNAILMAIL_FULFILLMENT_PROVIDER must be lob for this operator path, got %q", providerName)
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if confirmLiveSend {
		if !app.IsLobLiveAPIKey(apiKey) {
			return nil, "", fmt.Errorf("%w: live production queue requires LOB_API_KEY to begin with live_", app.ErrFulfillmentConfigurationInvalid)
		}
		if !runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false) {
			return nil, "", fmt.Errorf("%w: SNAILMAIL_FULFILLMENT_LIVE_SENDS must be true for live production queue", app.ErrLiveFulfillmentDisabled)
		}
	} else if app.IsLobLiveAPIKey(apiKey) && !runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false) {
		return nil, "", fmt.Errorf("%w: live Lob key is configured but live sends are disabled", app.ErrLiveFulfillmentDisabled)
	}
	return provider, providerName, nil
}

func runRetryExhaustedRelease(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin fulfillment submissions release-retry", flag.ContinueOnError)
	fs.SetOutput(stderr)
	submissionID := fs.String("submission-id", "", "fulfillment submission id")
	confirmOperatorReviewed := fs.Bool("confirm-operator-reviewed", false, "confirm operator reviewed the exhausted retry and remediated the cause")
	message := fs.String("message", "", "operator review message")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	id := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionID))
	if id == "" {
		return errors.New("--submission-id is required")
	}
	if !*confirmOperatorReviewed {
		return errors.New("release-retry requires --confirm-operator-reviewed after remediating the exhausted retry cause")
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	service := app.NewFulfillmentService(handle.Store, nil)
	submission, err := service.ReleaseRetryExhaustedSubmission(ctx, app.FulfillmentRetryExhaustedRecoveryRequest{
		SubmissionID: id,
		Message:      *message,
	})
	if err != nil {
		return fmt.Errorf("release retry-exhausted submission %s: %w", id, err)
	}
	fmt.Fprintf(stdout, "submission_id=%s action=release_retry status=%s letter_id=%s provider=%s provider_submission_id=%s\n",
		submission.ID,
		submission.Status,
		submission.LetterID,
		submission.Provider,
		emptyDash(submission.ProviderSubmissionID),
	)
	return nil
}

func runUnknownRecovery(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener, action app.FulfillmentUnknownRecoveryAction) error {
	commandName := "release-retry"
	if action == app.FulfillmentUnknownRecoveryMarkFailed {
		commandName = "mark-failed"
	}
	fs := flag.NewFlagSet("snailmail-admin fulfillment unknown "+commandName, flag.ContinueOnError)
	fs.SetOutput(stderr)
	submissionID := fs.String("submission-id", "", "fulfillment submission id")
	confirmNoProviderMail := fs.Bool("confirm-no-provider-mail", false, "confirm reconciliation found no provider mailpiece")
	confirmReconciled := fs.Bool("confirm-reconciled", false, "confirm provider reconciliation is complete")
	message := fs.String("message", "", "operator reconciliation message")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	id := domain.FulfillmentSubmissionID(strings.TrimSpace(*submissionID))
	if id == "" {
		return errors.New("--submission-id is required")
	}

	switch action {
	case app.FulfillmentUnknownRecoveryRetry:
		if !*confirmNoProviderMail {
			return errors.New("release-retry requires --confirm-no-provider-mail after provider reconciliation proves no mailpiece exists")
		}
	case app.FulfillmentUnknownRecoveryMarkFailed:
		if !*confirmReconciled {
			return errors.New("mark-failed requires --confirm-reconciled after provider reconciliation")
		}
		if strings.TrimSpace(*message) == "" {
			return errors.New("mark-failed requires --message")
		}
	default:
		return storage.ErrInvalidArgument
	}

	handle, err := openStore(ctx)
	if err != nil {
		return err
	}
	defer handle.Close()

	service := app.NewFulfillmentService(handle.Store, nil)
	submission, err := service.RecoverUnknownSubmission(ctx, app.FulfillmentUnknownRecoveryRequest{
		SubmissionID: id,
		Action:       action,
		Message:      *message,
	})
	if err != nil {
		return fmt.Errorf("recover unknown submission %s: %w", id, err)
	}

	fmt.Fprintf(stdout, "submission_id=%s action=%s status=%s letter_id=%s provider=%s provider_submission_id=%s\n",
		submission.ID,
		action,
		submission.Status,
		submission.LetterID,
		submission.Provider,
		emptyDash(submission.ProviderSubmissionID),
	)
	return nil
}

func writeAdminUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin address validations usage [flags]")
	fmt.Fprintln(w, "  snailmail-admin address validations lob-test-fixtures --confirm-lob-test-mode")
	fmt.Fprintln(w, "  snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode")
	fmt.Fprintln(w, "  snailmail-admin fulfillment <unknown|submissions|lob|queue> ...")
	fmt.Fprintln(w, "  snailmail-admin payments orders detail [--order-id ID|--submission-id ID]")
	fmt.Fprintln(w, "  snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX [--receipt-email EMAIL] [--around RFC3339]")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts backfill [--dry-run|--apply] [--limit N]")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts parity [--limit N]")
	fmt.Fprintln(w, "  snailmail-admin support outcomes <record-refund|record-cancellation|record-manual-review> [flags]")
}

func writeAddressUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin address validations usage [flags]")
	fmt.Fprintln(w, "  snailmail-admin address validations lob-test-fixtures --confirm-lob-test-mode")
	fmt.Fprintln(w, "  snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode")
}

func writeAddressValidationsUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin address validations usage [--since YYYY-MM-DD|RFC3339] [--until YYYY-MM-DD|RFC3339] [--provider NAME] [--purpose recipient|return] [--lob-unit-cost-cents N]")
	fmt.Fprintln(w, "reports aggregate persisted validation snapshots only; it does not call an address provider")
	fmt.Fprintln(w, "  snailmail-admin address validations lob-test-fixtures --confirm-lob-test-mode")
	fmt.Fprintln(w, "calls Lob test mode with documented US Verification fixture values and prints redacted outcome evidence")
	fmt.Fprintln(w, "  snailmail-admin address validations structured-lob-proof --confirm-lob-test-mode")
	fmt.Fprintln(w, "calls Lob test mode through structured app inputs and verifies saved-recipient/sender-profile reuse without printing addresses")
}

func writeFulfillmentUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment alerts <webhook-smoke> [flags]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment lob <verify-test-submit> [flags]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment queue <paid-order> [flags]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown <list|release-retry|mark-failed> [flags]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions <list|detail|inspect-provider|submit-lob-test|cancel-before-submission> [flags]")
}

func writeFulfillmentAlertsUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment alerts webhook-smoke --confirm-alert-smoke [--url URL] [--timeout-seconds N]")
	fmt.Fprintln(w, "sends one synthetic redacted alert to the configured webhook; it does not enable fulfillment or live sends")
}

func writeLobUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment lob verify-test-submit --confirm-lob-test-mode [--idempotency-key KEY] [--timeout-seconds N]")
}

func writeFulfillmentQueueUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment queue paid-order --order-id ID [--dry-run]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment queue paid-order --order-id ID --confirm-lob-test-mode --confirm-queue-one")
	fmt.Fprintln(w, "  snailmail-admin fulfillment queue paid-order --order-id ID --confirm-live-send --confirm-queue-one")
	fmt.Fprintln(w, "creates at most one pending Lob submission for one explicit paid, validated order; a running worker may submit it")
}

func writeUnknownUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown list [-limit N]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown release-retry --submission-id ID --confirm-no-provider-mail")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown mark-failed --submission-id ID --message MESSAGE --confirm-reconciled")
}

func writeSubmissionsUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions list [-status pending,submission_unknown,retry_exhausted,failed] [-limit N]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions detail --submission-id ID")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions inspect-provider --submission-id ID")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions submit-lob-test --submission-id ID --confirm-lob-test-mode")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions release-retry --submission-id ID --confirm-operator-reviewed")
	fmt.Fprintln(w, "  snailmail-admin fulfillment submissions cancel-before-submission [--order-id ID|--submission-id ID] [--dry-run|--apply --confirm-pre-provider-cancel]")
}

func writePaymentsUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin payments orders detail [--order-id ID|--submission-id ID]")
	fmt.Fprintln(w, "  snailmail-admin payments orders support-lookup --mail-ref mail_XXXXX [--receipt-email EMAIL] [--around RFC3339]")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts backfill [--dry-run|--apply] [--limit N]")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts parity [--limit N]")
}

func writePaymentOrderAttemptsUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts backfill [--dry-run|--apply] [--limit N]")
	fmt.Fprintln(w, "  snailmail-admin payments order-attempts parity [--limit N]")
	fmt.Fprintln(w, "default mode is dry-run; pass --apply only after reviewing the report")
	fmt.Fprintln(w, "parity mode is read-only; it compares legacy reads with order/attempt shadow reads")
}

func writeSupportUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin support outcomes <record-refund|record-cancellation|record-manual-review> [flags]")
}

func writeSupportOutcomesUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin support outcomes record-refund [--mail-ref mail_XXXXX|--order-id ID|--submission-id ID] --outcome refunded|refund_pending|refund_denied|refund_not_required --reason-code CODE [--dry-run|--apply --confirm-record-outcome]")
	fmt.Fprintln(w, "  snailmail-admin support outcomes record-cancellation [--mail-ref mail_XXXXX|--order-id ID|--submission-id ID] --outcome cancelled_before_provider|provider_cancelled|provider_cannot_cancel|no_provider_mailpiece|provider_mailpiece_exists|reconciled_failed --reason-code CODE [--dry-run|--apply --confirm-record-outcome]")
	fmt.Fprintln(w, "  snailmail-admin support outcomes record-manual-review [--mail-ref mail_XXXXX|--order-id ID|--submission-id ID] --outcome blocked|manual_review|released|escalated --reason-code CODE [--dry-run|--apply --confirm-record-outcome]")
	fmt.Fprintln(w, "mail reference lookup also accepts --receipt-email, --around RFC3339, and --window DURATION; output is redacted and writes append support_outcome mail events only")
}

func parseSubmissionStatuses(raw string) ([]domain.FulfillmentSubmissionStatus, error) {
	parts := strings.Split(raw, ",")
	statuses := make([]domain.FulfillmentSubmissionStatus, 0, len(parts))
	for _, part := range parts {
		status := domain.FulfillmentSubmissionStatus(strings.TrimSpace(part))
		if status == "" {
			continue
		}
		if !status.Valid() {
			return nil, fmt.Errorf("invalid fulfillment status %q", status)
		}
		statuses = append(statuses, status)
	}
	if len(statuses) == 0 {
		return nil, errors.New("--status must include at least one status")
	}
	return statuses, nil
}

func loadSubmissionDetail(ctx context.Context, store storage.Store, id domain.FulfillmentSubmissionID) (domain.FulfillmentSubmission, domain.Letter, error) {
	submission, err := store.GetFulfillmentSubmission(ctx, id)
	if err != nil {
		return domain.FulfillmentSubmission{}, domain.Letter{}, err
	}
	letter, err := store.GetLetter(ctx, submission.LetterID)
	if err != nil {
		return domain.FulfillmentSubmission{}, domain.Letter{}, err
	}
	return submission, letter, nil
}

func writeSubmissionsTable(w io.Writer, submissions []domain.FulfillmentSubmission) {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "ID\tLETTER\tSTATUS\tPROVIDER\tPROVIDER_SUBMISSION\tATTEMPTS\tNEXT_ATTEMPT\tLEASE\tFAILURE")
	for _, submission := range submissions {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%d\t%s\t%s\t%s\n",
			submission.ID,
			submission.LetterID,
			submission.Status,
			submission.Provider,
			emptyDash(submission.ProviderSubmissionID),
			submission.AttemptCount,
			formatOptionalTime(submission.NextAttemptAt),
			leaseSummary(submission),
			emptyDash(submission.FailureCode),
		)
	}
	_ = tw.Flush()
}

func writeSubmissionDetail(w io.Writer, submission domain.FulfillmentSubmission, letter domain.Letter) {
	fmt.Fprintf(w, "submission_id: %s\n", submission.ID)
	fmt.Fprintf(w, "letter_id: %s\n", submission.LetterID)
	fmt.Fprintf(w, "letter_state: %s\n", letter.State)
	fmt.Fprintf(w, "user_id: %s\n", submission.UserID)
	fmt.Fprintf(w, "provider: %s\n", submission.Provider)
	fmt.Fprintf(w, "provider_submission_id: %s\n", emptyDash(submission.ProviderSubmissionID))
	fmt.Fprintf(w, "status: %s\n", submission.Status)
	fmt.Fprintf(w, "attempt_count: %d\n", submission.AttemptCount)
	fmt.Fprintf(w, "last_attempt_at: %s\n", formatOptionalTime(submission.LastAttemptAt))
	fmt.Fprintf(w, "next_attempt_at: %s\n", formatOptionalTime(submission.NextAttemptAt))
	fmt.Fprintf(w, "lease_owner: %s\n", emptyDash(submission.LeaseOwner))
	fmt.Fprintf(w, "lease_expires_at: %s\n", formatOptionalTime(submission.LeaseExpiresAt))
	fmt.Fprintf(w, "failure_code: %s\n", emptyDash(submission.FailureCode))
	fmt.Fprintf(w, "failure_message: %s\n", emptyDash(submission.FailureMessage))
	fmt.Fprintf(w, "idempotency_key: %s\n", submission.IdempotencyKey)
	fmt.Fprintf(w, "operator_note: %s\n", operatorNote(submission))
}

func writeProviderInspection(w io.Writer, inspection app.FulfillmentProviderInspection) {
	fmt.Fprintf(w, "provider_inspection_supported: %t\n", inspection.Supported)
	fmt.Fprintf(w, "provider_inspection_provider: %s\n", emptyDash(inspection.Provider))
	fmt.Fprintf(w, "provider_inspection_lookup_mode: %s\n", emptyDash(inspection.LookupMode))
	fmt.Fprintf(w, "provider_inspection_found: %t\n", inspection.Found)
	fmt.Fprintf(w, "provider_inspection_match_count: %d\n", inspection.MatchCount)
	fmt.Fprintf(w, "provider_inspection_submission_id: %s\n", emptyDash(inspection.ProviderSubmissionID))
	fmt.Fprintf(w, "provider_inspection_raw_status: %s\n", emptyDash(inspection.RawStatus))
	fmt.Fprintf(w, "provider_inspection_status: %s\n", emptyDash(string(inspection.Status)))
	fmt.Fprintf(w, "provider_inspection_checked_at: %s\n", emptyDash(inspection.CheckedAt))
	fmt.Fprintf(w, "provider_inspection_message: %s\n", emptyDash(inspection.Message))
}

func writeFulfillmentQueuePaidOrderResult(w io.Writer, result app.FulfillmentQueuePaidOrderResult) {
	mode := "apply"
	if result.DryRun {
		mode = "dry-run"
	}
	fmt.Fprintln(w, "fulfillment_queue_paid_order=true")
	fmt.Fprintf(w, "mode: %s\n", mode)
	fmt.Fprintf(w, "provider: %s\n", emptyDash(result.Provider))
	fmt.Fprintf(w, "lob_test_key: %t\n", app.IsLobTestAPIKey(runtimecfg.String("LOB_API_KEY", "")))
	fmt.Fprintf(w, "fulfillment_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false))
	fmt.Fprintf(w, "live_sends_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false))
	fmt.Fprintf(w, "worker_loop_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false))
	fmt.Fprintf(w, "mail_order_id: %s\n", emptyDash(string(result.Order.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(result.Letter.ID)))
	fmt.Fprintf(w, "letter_state: %s\n", emptyDash(string(result.Letter.State)))
	fmt.Fprintf(w, "mail_order_status: %s\n", emptyDash(string(result.Order.Status)))
	fmt.Fprintf(w, "payment_attempt_id: %s\n", emptyDash(string(result.Attempt.ID)))
	fmt.Fprintf(w, "payment_attempt_status: %s\n", emptyDash(string(result.Attempt.Status)))
	fmt.Fprintf(w, "payment_provider: %s\n", emptyDash(result.Attempt.Provider))
	fmt.Fprintf(w, "payment_provider_references_present: %t\n", result.Attempt.ProviderIntentID != "" || result.Attempt.ProviderCheckoutSessionID != "" || result.Attempt.ProviderPaymentIntentID != "")
	fmt.Fprintf(w, "payment_intent_id: %s\n", emptyDash(string(result.PaymentIntent.ID)))
	fmt.Fprintf(w, "payment_intent_status: %s\n", emptyDash(string(result.PaymentIntent.Status)))
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", emptyDash(string(result.Artifact.ID)))
	fmt.Fprintf(w, "rendered_artifact_hash: %s\n", emptyDash(result.Artifact.ContentHash))
	fmt.Fprintf(w, "customer_letter_page_count: %d\n", result.Order.PageCount)
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", result.Artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", result.Artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", result.Artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", result.Artifact.ByteCount)
	fmt.Fprintf(w, "recipient_validation_id_present: %t\n", result.Order.RecipientAddressValidationID != "")
	fmt.Fprintf(w, "return_validation_id_present: %t\n", result.Order.ReturnAddressValidationID != "")
	fmt.Fprintln(w, "return_validation_required: true")
	fmt.Fprintf(w, "created: %t\n", result.Created)
	fmt.Fprintf(w, "fulfillment_submission_id: %s\n", emptyDash(string(result.Submission.ID)))
	fmt.Fprintf(w, "fulfillment_submission_status: %s\n", emptyDash(string(result.Submission.Status)))
	fmt.Fprintf(w, "fulfillment_submission_provider: %s\n", emptyDash(result.Submission.Provider))
	fmt.Fprintf(w, "fulfillment_provider_submission_id_present: %t\n", result.Submission.ProviderSubmissionID != "")
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", result.Submission.AttemptCount)
	fmt.Fprintf(w, "ready_to_queue_lob_test_submission: %t\n", result.Ready())
	fmt.Fprintf(w, "ready_for_lob_test_paid_preflight: %t\n", result.Ready() && result.Submission.ID != "" && result.Submission.Provider == app.FulfillmentProviderLob)
	fmt.Fprintf(w, "queue_issue_count: %d\n", len(result.Issues))
	for _, issue := range result.Issues {
		fmt.Fprintf(w, "queue_issue: %s\n", issue)
	}
	if len(result.Issues) == 0 {
		if result.Submission.ID == "" {
			fmt.Fprintln(w, "operator_note: dry-run passed; apply once with confirmations to create one Lob test-mode pending submission")
			return
		}
		fmt.Fprintln(w, "operator_note: pending Lob test-mode submission is ready for read-only detail and explicit submit-lob-test")
		return
	}
	fmt.Fprintln(w, "operator_note: not safe to queue; resolve issues before creating a fulfillment submission")
}

func writeFulfillmentPreSubmissionCancelResult(w io.Writer, result app.FulfillmentPreSubmissionCancelResult) {
	mode := "apply"
	if result.DryRun {
		mode = "dry-run"
	}
	fmt.Fprintln(w, "fulfillment_cancel_before_submission=true")
	fmt.Fprintf(w, "mode: %s\n", mode)
	fmt.Fprintf(w, "lookup: %s\n", emptyDash(result.Lookup))
	fmt.Fprintf(w, "applied: %t\n", result.Applied)
	fmt.Fprintf(w, "already_cancelled: %t\n", result.AlreadyCancelled)
	fmt.Fprintf(w, "mail_order_id: %s\n", emptyDash(string(result.Order.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(result.Letter.ID)))
	fmt.Fprintf(w, "letter_state: %s\n", emptyDash(string(result.Letter.State)))
	fmt.Fprintf(w, "mail_order_status: %s\n", emptyDash(string(result.Order.Status)))
	fmt.Fprintf(w, "payment_attempt_id: %s\n", emptyDash(string(result.Attempt.ID)))
	fmt.Fprintf(w, "payment_attempt_status: %s\n", emptyDash(string(result.Attempt.Status)))
	fmt.Fprintf(w, "payment_provider: %s\n", emptyDash(result.Attempt.Provider))
	fmt.Fprintf(w, "payment_provider_references_present: %t\n", result.Attempt.ProviderIntentID != "" || result.Attempt.ProviderCheckoutSessionID != "" || result.Attempt.ProviderPaymentIntentID != "")
	fmt.Fprintf(w, "payment_intent_id: %s\n", emptyDash(string(result.PaymentIntent.ID)))
	fmt.Fprintf(w, "payment_intent_status: %s\n", emptyDash(string(result.PaymentIntent.Status)))
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", emptyDash(string(result.Artifact.ID)))
	fmt.Fprintf(w, "rendered_artifact_hash: %s\n", emptyDash(result.Artifact.ContentHash))
	fmt.Fprintf(w, "customer_letter_page_count: %d\n", result.Order.PageCount)
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", result.Artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", result.Artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", result.Artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", result.Artifact.ByteCount)
	fmt.Fprintf(w, "fulfillment_submission_id: %s\n", emptyDash(string(result.Submission.ID)))
	fmt.Fprintf(w, "fulfillment_submission_status: %s\n", emptyDash(string(result.Submission.Status)))
	fmt.Fprintf(w, "fulfillment_submission_provider: %s\n", emptyDash(result.Submission.Provider))
	fmt.Fprintf(w, "fulfillment_provider_submission_id_present: %t\n", result.Submission.ProviderSubmissionID != "")
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", result.Submission.AttemptCount)
	fmt.Fprintf(w, "fulfillment_next_attempt_at: %s\n", formatOptionalTime(result.Submission.NextAttemptAt))
	fmt.Fprintf(w, "fulfillment_lease_present: %t\n", result.Submission.LeaseOwner != "")
	fmt.Fprintf(w, "fulfillment_lease_expires_at: %s\n", formatOptionalTime(result.Submission.LeaseExpiresAt))
	fmt.Fprintf(w, "fulfillment_failure_code: %s\n", emptyDash(result.Submission.FailureCode))
	fmt.Fprintf(w, "fulfillment_failure_message_present: %t\n", result.Submission.FailureMessage != "")
	fmt.Fprintf(w, "support_mail_event_count: %d\n", len(result.MailEvents))
	fmt.Fprintf(w, "ready_for_pre_submission_cancel: %t\n", result.Ready() && !result.AlreadyCancelled)
	fmt.Fprintf(w, "cancel_issue_count: %d\n", len(result.Issues))
	for _, issue := range result.Issues {
		fmt.Fprintf(w, "cancel_issue: %s\n", issue)
	}
	if len(result.Issues) == 0 {
		if result.AlreadyCancelled {
			fmt.Fprintln(w, "operator_note: already cancelled before provider submission; no provider mail was submitted by this command")
			return
		}
		if result.Applied {
			fmt.Fprintln(w, "operator_note: cancelled before provider submission; fulfillment is terminal and workers will not claim it")
			return
		}
		fmt.Fprintln(w, "operator_note: dry-run passed; apply once with --apply --confirm-pre-provider-cancel to stop before provider submission")
		return
	}
	fmt.Fprintln(w, "operator_note: not safe to cancel through this command; inspect issues before any support action")
}

func writeLobTestSubmissionSubmit(w io.Writer, before domain.FulfillmentSubmission, updated domain.FulfillmentSubmission, artifact domain.RenderedArtifact) {
	fmt.Fprintln(w, "lob_test_submission_submit=true")
	fmt.Fprintf(w, "submission_id: %s\n", updated.ID)
	fmt.Fprintf(w, "letter_id: %s\n", updated.LetterID)
	fmt.Fprintf(w, "provider: %s\n", updated.Provider)
	fmt.Fprintf(w, "lob_test_key: %t\n", app.IsLobTestAPIKey(runtimecfg.String("LOB_API_KEY", "")))
	fmt.Fprintf(w, "fulfillment_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false))
	fmt.Fprintf(w, "live_sends_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false))
	fmt.Fprintf(w, "worker_loop_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false))
	fmt.Fprintf(w, "before_status: %s\n", before.Status)
	fmt.Fprintf(w, "after_status: %s\n", updated.Status)
	fmt.Fprintf(w, "provider_submission_id_present: %t\n", updated.ProviderSubmissionID != "")
	fmt.Fprintf(w, "provider_submission_id_redacted: %s\n", redactProviderID(updated.ProviderSubmissionID))
	fmt.Fprintln(w, "mailpiece_renderer: deterministic_app_pdf")
	fmt.Fprintf(w, "address_placement: %s\n", app.LobAddressPlacementTopFirstPage)
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", updated.AttemptCount)
	fmt.Fprintf(w, "fulfillment_next_attempt_at: %s\n", formatOptionalTime(updated.NextAttemptAt))
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", artifact.ID)
	fmt.Fprintf(w, "rendered_artifact_hash: %s\n", artifact.ContentHash)
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", artifact.ByteCount)
	fmt.Fprintf(w, "payment_intent_id: %s\n", updated.PaymentIntentID)
	fmt.Fprintln(w, "lob_request_attempted: true")
	fmt.Fprintln(w, "operator_note: Lob test-mode submit path completed; live sends remained disabled")
}

func writeLobTestSubmissionSubmitFailure(w io.Writer, before domain.FulfillmentSubmission, after domain.FulfillmentSubmission, artifact domain.RenderedArtifact, submitErr error) {
	if after.ID == "" {
		after = before
	}
	failure := classifyLobTestSubmitFailure(submitErr)
	fmt.Fprintln(w, "lob_test_submission_submit=false")
	fmt.Fprintf(w, "submission_id: %s\n", emptyDash(string(before.ID)))
	fmt.Fprintf(w, "letter_id: %s\n", emptyDash(string(before.LetterID)))
	fmt.Fprintf(w, "provider: %s\n", emptyDash(before.Provider))
	fmt.Fprintf(w, "lob_test_key: %t\n", app.IsLobTestAPIKey(runtimecfg.String("LOB_API_KEY", "")))
	fmt.Fprintf(w, "fulfillment_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false))
	fmt.Fprintf(w, "live_sends_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false))
	fmt.Fprintf(w, "worker_loop_enabled: %t\n", runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false))
	fmt.Fprintf(w, "before_status: %s\n", emptyDash(string(before.Status)))
	fmt.Fprintf(w, "after_status: %s\n", emptyDash(string(after.Status)))
	fmt.Fprintf(w, "provider_submission_id_present: %t\n", after.ProviderSubmissionID != "")
	fmt.Fprintf(w, "provider_submission_id_redacted: %s\n", redactProviderID(after.ProviderSubmissionID))
	fmt.Fprintln(w, "mailpiece_renderer: deterministic_app_pdf")
	fmt.Fprintf(w, "address_placement: %s\n", app.LobAddressPlacementTopFirstPage)
	fmt.Fprintf(w, "fulfillment_attempt_count: %d\n", after.AttemptCount)
	fmt.Fprintf(w, "fulfillment_next_attempt_at: %s\n", formatOptionalTime(after.NextAttemptAt))
	fmt.Fprintf(w, "rendered_artifact_id: %s\n", emptyDash(string(artifact.ID)))
	fmt.Fprintf(w, "rendered_artifact_hash: %s\n", emptyDash(artifact.ContentHash))
	fmt.Fprintf(w, "rendered_artifact_written_page_count: %d\n", artifact.CustomerPageCount())
	fmt.Fprintf(w, "rendered_artifact_page_count: %d\n", artifact.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", artifact.PageCount)
	fmt.Fprintf(w, "rendered_artifact_byte_count: %d\n", artifact.ByteCount)
	fmt.Fprintf(w, "payment_intent_id: %s\n", emptyDash(string(before.PaymentIntentID)))
	fmt.Fprintf(w, "lob_request_attempted: %s\n", failure.RequestAttempted)
	fmt.Fprintf(w, "failure_phase: %s\n", failure.Phase)
	fmt.Fprintf(w, "failure_code: %s\n", failure.Code)
	fmt.Fprintf(w, "failure_message: %s\n", emptyDash(failure.Message))
	fmt.Fprintln(w, "operator_note: Lob test-mode submit did not complete; inspect failure_phase before retrying the same explicit submission")
}

type lobTestSubmitFailure struct {
	RequestAttempted string
	Phase            string
	Code             string
	Message          string
}

func classifyLobTestSubmitFailure(err error) lobTestSubmitFailure {
	message := sanitizedAdminError(err)
	switch {
	case errors.Is(err, app.ErrLobAddressInvalid):
		return lobTestSubmitFailure{RequestAttempted: "false", Phase: "pre_lob_request", Code: "lob_address_invalid", Message: message}
	case errors.Is(err, app.ErrLiveFulfillmentDisabled):
		return lobTestSubmitFailure{RequestAttempted: "false", Phase: "pre_lob_request", Code: "live_fulfillment_disabled", Message: message}
	case errors.Is(err, app.ErrFulfillmentConfigurationInvalid):
		return lobTestSubmitFailure{RequestAttempted: "false", Phase: "pre_lob_request", Code: "fulfillment_configuration_invalid", Message: message}
	case errors.Is(err, app.ErrAddressValidationBlocked):
		return lobTestSubmitFailure{RequestAttempted: "false", Phase: "pre_lob_request", Code: "address_validation_blocked", Message: message}
	case errors.Is(err, storage.ErrInvalidArgument):
		return lobTestSubmitFailure{RequestAttempted: "false", Phase: "pre_lob_request", Code: "invalid_fulfillment_request", Message: message}
	}
	var lobErr app.LobAPIError
	if errors.As(err, &lobErr) {
		return lobTestSubmitFailure{
			RequestAttempted: "true",
			Phase:            "lob_response",
			Code:             fmt.Sprintf("lob_api_error_%d", lobErr.StatusCode),
			Message:          fmt.Sprintf("Lob API returned HTTP %d; inspect Lob dashboard/logs using redacted metadata", lobErr.StatusCode),
		}
	}
	var netErr net.Error
	if errors.Is(err, context.DeadlineExceeded) || errors.Is(err, context.Canceled) || errors.As(err, &netErr) {
		return lobTestSubmitFailure{RequestAttempted: "unknown", Phase: "lob_request_error", Code: "lob_request_error", Message: "Lob request failed before a confirmed provider response"}
	}
	return lobTestSubmitFailure{RequestAttempted: "unknown", Phase: "unknown", Code: "unknown_error", Message: message}
}

func sanitizedAdminError(err error) string {
	if err == nil {
		return ""
	}
	message := strings.TrimSpace(err.Error())
	replacer := strings.NewReplacer("\r", " ", "\n", " ", "\t", " ")
	message = replacer.Replace(message)
	message = strings.Join(strings.Fields(message), " ")
	return message
}

func redactProviderID(id string) string {
	id = strings.TrimSpace(id)
	if id == "" {
		return "-"
	}
	prefix := "id"
	if idx := strings.Index(id, "_"); idx > 0 {
		prefix = id[:idx]
	}
	if len(id) <= 4 {
		return prefix + "_..."
	}
	return prefix + "_..." + id[len(id)-4:]
}

func writeOrderAttemptBackfillReport(w io.Writer, report app.OrderAttemptBackfillReport) {
	mode := "dry-run"
	if report.Apply {
		mode = "apply"
	}
	fmt.Fprintf(w, "mode: %s\n", mode)
	fmt.Fprintf(w, "payment_intents_scanned: %d\n", report.PaymentIntentsScanned)
	fmt.Fprintf(w, "groups_scanned: %d\n", report.GroupsScanned)
	fmt.Fprintf(w, "orders_existing: %d\n", report.OrdersExisting)
	fmt.Fprintf(w, "orders_to_create: %d\n", report.OrdersToCreate)
	fmt.Fprintf(w, "orders_created: %d\n", report.OrdersCreated)
	fmt.Fprintf(w, "orders_to_update: %d\n", report.OrdersToUpdate)
	fmt.Fprintf(w, "orders_updated: %d\n", report.OrdersUpdated)
	fmt.Fprintf(w, "attempts_existing: %d\n", report.AttemptsExisting)
	fmt.Fprintf(w, "attempts_to_create: %d\n", report.AttemptsToCreate)
	fmt.Fprintf(w, "attempts_created: %d\n", report.AttemptsCreated)
	fmt.Fprintf(w, "attempts_to_update: %d\n", report.AttemptsToUpdate)
	fmt.Fprintf(w, "attempts_updated: %d\n", report.AttemptsUpdated)
	fmt.Fprintf(w, "issues: %d\n", len(report.Issues))
	if len(report.Issues) == 0 {
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SEVERITY\tCODE\tPAYMENT_INTENT\tORDER\tATTEMPT\tMESSAGE")
	for _, issue := range report.Issues {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n",
			issue.Severity,
			issue.Code,
			emptyDash(string(issue.PaymentIntentID)),
			emptyDash(string(issue.MailOrderID)),
			emptyDash(string(issue.PaymentAttemptID)),
			issue.Message,
		)
	}
	_ = tw.Flush()
}

func writePaymentReadParityAuditReport(w io.Writer, report app.PaymentReadParityAuditReport) {
	fmt.Fprintln(w, "payment_read_shadow_audit=true")
	fmt.Fprintln(w, "mode: read-only")
	fmt.Fprintln(w, "legacy_read_model: legacy")
	fmt.Fprintln(w, "shadow_read_model: order_attempt")
	fmt.Fprintf(w, "payment_intents_scanned: %d\n", report.PaymentIntentsScanned)
	fmt.Fprintf(w, "users_scanned: %d\n", report.UsersScanned)
	fmt.Fprintf(w, "payment_views_compared: %d\n", report.PaymentViewsCompared)
	fmt.Fprintf(w, "latest_open_compared: %d\n", report.LatestOpenCompared)
	fmt.Fprintf(w, "mismatches: %d\n", len(report.Mismatches))
	fmt.Fprintln(w, "operator_note: read-only shadow audit; does not change SNAILMAIL_PAYMENT_READ_MODEL, create checkout links, expire checkout links, run apply, or print checkout URLs")
	if len(report.Mismatches) == 0 {
		fmt.Fprintln(w, "no payment read parity mismatches found")
		return
	}
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "SEVERITY\tCODE\tSCOPE\tFIELD\tUSER\tPAYMENT_INTENT\tORDER\tATTEMPT\tLEGACY\tORDER_ATTEMPT\tMESSAGE")
	for _, mismatch := range report.Mismatches {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			mismatch.Severity,
			mismatch.Code,
			mismatch.Scope,
			mismatch.Field,
			emptyDash(string(mismatch.UserID)),
			emptyDash(string(mismatch.PaymentIntentID)),
			emptyDash(string(mismatch.MailOrderID)),
			emptyDash(string(mismatch.PaymentAttemptID)),
			emptyDash(mismatch.Legacy),
			emptyDash(mismatch.OrderAttempt),
			mismatch.Message,
		)
	}
	_ = tw.Flush()
}

func writeAddressValidationUsageReport(w io.Writer, report app.AddressValidationUsageReport) {
	fmt.Fprintln(w, "address_validation_usage=true")
	fmt.Fprintf(w, "generated_at: %s\n", formatAdminTime(report.GeneratedAt))
	fmt.Fprintf(w, "window_since: %s\n", formatAdminTime(report.Filter.Since))
	fmt.Fprintf(w, "window_until: %s\n", formatAdminTime(report.Filter.Until))
	fmt.Fprintf(w, "provider_filter: %s\n", emptyDash(report.Filter.Provider))
	fmt.Fprintf(w, "purpose_filter: %s\n", emptyDash(string(report.Filter.Purpose)))
	fmt.Fprintf(w, "total_requests: %d\n", report.TotalRequests)
	fmt.Fprintf(w, "approved_requests: %d\n", report.ApprovedRequests)
	fmt.Fprintf(w, "lob_requests: %d\n", report.LobRequests)
	fmt.Fprintf(w, "lob_unit_cost_cents: %.4f\n", report.LobUnitCostCents)
	fmt.Fprintf(w, "lob_estimated_cost_usd: %.4f\n", report.LobEstimatedCostUSD)
	fmt.Fprintln(w, "operator_note: counts come from persisted validation snapshots; no address text is included")
	if len(report.Buckets) == 0 {
		fmt.Fprintln(w, "no address validation usage matched")
		return
	}

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "PROVIDER\tPURPOSE\tSTATUS\tDELIVERABILITY\tCORRECTION\tRAW_STATUS\tREQUESTS\tAPPROVED\tFIRST_CREATED_AT\tLAST_CREATED_AT")
	for _, bucket := range report.Buckets {
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%d\t%s\t%s\n",
			emptyDash(bucket.Provider),
			emptyDash(string(bucket.Purpose)),
			emptyDash(string(bucket.Status)),
			emptyDash(bucket.Deliverability),
			emptyDash(string(bucket.CorrectionRequired)),
			emptyDash(bucket.ProviderRawStatus),
			bucket.RequestCount,
			bucket.ApprovedCount,
			formatAdminTime(bucket.FirstCreatedAt),
			formatAdminTime(bucket.LastCreatedAt),
		)
	}
	_ = tw.Flush()
}

func writeAddressValidationLobTestFixtures(w io.Writer, baseURL string, cases []lobAddressValidationFixtureCase, results []domain.AddressValidation, passed bool) {
	fmt.Fprintln(w, "lob_address_validation_test_fixtures=true")
	fmt.Fprintln(w, "address_provider: lob")
	fmt.Fprintln(w, "lob_api_key_mode: test")
	if strings.TrimSpace(baseURL) == "" {
		fmt.Fprintln(w, "lob_api_base_url: unset")
	} else {
		fmt.Fprintln(w, "lob_api_base_url: set")
	}
	fmt.Fprintf(w, "case_count: %d\n", len(results))
	fmt.Fprintf(w, "passed: %t\n", passed)
	fmt.Fprintln(w, "operator_note: Lob test mode proves request-shape and documented fixture handling only; arbitrary real-looking addresses are not real deliverability proof")

	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(tw, "CASE\tPURPOSE\tSTATUS\tDELIVERABILITY\tCORRECTION\tDECISION\tREASONS\tTEST_MODE_NOTE")
	for i, result := range results {
		tc := cases[i]
		note := "documented_fixture"
		if tc.Arbitrary {
			note = "test_mode_cannot_verify_arbitrary_address"
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			tc.Label,
			result.Purpose,
			result.Status,
			emptyDash(result.Deliverability),
			result.CorrectionRequired,
			result.DecisionOutcome,
			emptyDash(strings.Join(result.DecisionReasonCodes, ",")),
			note,
		)
	}
	_ = tw.Flush()
}

func hasAdminString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

func writeLobTestVerification(w io.Writer, result app.LobTestSubmissionVerificationResult) {
	fmt.Fprintln(w, "lob_test_submission_verified=true")
	fmt.Fprintf(w, "provider: %s\n", result.Provider)
	fmt.Fprintf(w, "key_mode: %s\n", result.KeyMode)
	fmt.Fprintf(w, "live_sends_allowed: %t\n", result.LiveSendsAllowed)
	fmt.Fprintf(w, "response_shape_valid: %t\n", result.RawStatusValidated)
	fmt.Fprintf(w, "provider_submission_id: %s\n", result.ProviderSubmissionID)
	fmt.Fprintf(w, "mailpiece_renderer: %s\n", result.MailpieceRenderer)
	fmt.Fprintf(w, "address_placement: %s\n", result.AddressPlacement)
	fmt.Fprintf(w, "raw_status: %s\n", result.RawStatus)
	fmt.Fprintf(w, "status: %s\n", result.Status)
	fmt.Fprintf(w, "idempotency_key: %s\n", result.IdempotencyKey)
	fmt.Fprintf(w, "artifact_hash: %s\n", result.ArtifactHash)
	fmt.Fprintf(w, "written_page_count: %d\n", result.WrittenPageCount)
	fmt.Fprintf(w, "page_count: %d\n", result.PageCount)
	fmt.Fprintf(w, "mailpiece_pdf_page_count: %d\n", result.PageCount)
	fmt.Fprintf(w, "verified_at: %s\n", result.VerifiedAt)
	fmt.Fprintf(w, "operator_note: %s\n", result.Message)
}

func operatorNote(submission domain.FulfillmentSubmission) string {
	switch submission.Status {
	case domain.FulfillmentStatusSubmissionUnknown:
		if submission.ProviderSubmissionID == "" {
			return "inspect provider by metadata before release-retry; release only after proving no provider mailpiece exists"
		}
		return "inspect provider by provider_submission_id; retry release is blocked while provider_submission_id is present"
	case domain.FulfillmentStatusRetryExhausted:
		return "retry attempts are exhausted; inspect detail/provider state and remediate the cause before release-retry"
	case domain.FulfillmentStatusPending:
		if submission.NextAttemptAt != nil {
			return "pending retry is scheduled; worker will not claim until next_attempt_at"
		}
		if submission.LeaseOwner != "" {
			return "pending submission is leased; repeated leases without progress need worker investigation"
		}
		return "pending submission is due for worker claim"
	case domain.FulfillmentStatusFailed:
		return "terminal failed submission; inspect failure fields and provider state before any manual remediation"
	default:
		return "no manual recovery action is defined for this status"
	}
}

func emptyDash(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return "-"
	}
	return value
}

func formatAdminTime(t time.Time) string {
	if t.IsZero() {
		return "-"
	}
	return t.UTC().Format(time.RFC3339)
}

func formatOptionalTime(t *time.Time) string {
	if t == nil {
		return "-"
	}
	return formatAdminTime(*t)
}

func parseAdminTimeBoundary(raw string, includeDate bool) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	if parsed, err := time.Parse("2006-01-02", raw); err == nil {
		if includeDate {
			parsed = parsed.Add(24 * time.Hour)
		}
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid time %q; use YYYY-MM-DD or RFC3339", raw)
	}
	return parsed.UTC(), nil
}

func leaseSummary(submission domain.FulfillmentSubmission) string {
	if submission.LeaseOwner == "" {
		return "-"
	}
	return submission.LeaseOwner + " until " + formatOptionalTime(submission.LeaseExpiresAt)
}
