package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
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
	case "fulfillment":
		return runFulfillmentAdmin(ctx, args[1:], stdout, stderr, openStore)
	default:
		writeAdminUsage(stderr)
		return fmt.Errorf("unknown command %q", args[0])
	}
}

func runFulfillmentAdmin(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		writeFulfillmentUsage(stdout)
		return nil
	}
	if args[0] != "unknown" {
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
	fmt.Fprintln(w, "usage: snailmail-admin fulfillment unknown <list|release-retry|mark-failed> [flags]")
}

func writeFulfillmentUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: snailmail-admin fulfillment unknown <list|release-retry|mark-failed> [flags]")
}

func writeUnknownUsage(w io.Writer) {
	fmt.Fprintln(w, "usage:")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown list [-limit N]")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown release-retry --submission-id ID --confirm-no-provider-mail")
	fmt.Fprintln(w, "  snailmail-admin fulfillment unknown mark-failed --submission-id ID --message MESSAGE --confirm-reconciled")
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
