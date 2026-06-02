package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type structuredLobProofEvidence struct {
	Provider        string `json:"provider"`
	ProviderMode    string `json:"provider_mode"`
	ProviderFixture bool   `json:"provider_fixture"`
}

type structuredLobProofCaseResult struct {
	Label                     string
	Purpose                   domain.AddressValidationPurpose
	InputKind                 string
	Provider                  string
	ProviderMode              string
	ProviderFixture           bool
	Status                    domain.AddressValidationStatus
	Decision                  domain.AddressValidationDecisionOutcome
	Correction                domain.AddressValidationCorrection
	ApprovalID                domain.AddressValidationApprovalID
	ValidationCountBefore     int
	ValidationCountAfter      int
	ValidationCountAfterReuse int
	ReuseCreatedSnapshots     int
	Passed                    bool
}

type structuredLobProofResult struct {
	StorageName            string
	ProviderName           string
	APIKeyMode             string
	APIBaseURLState        string
	UsageBeforeTotal       int
	UsageBeforeRecipient   int
	UsageBeforeReturn      int
	UsageAfterTotal        int
	UsageAfterRecipient    int
	UsageAfterReturn       int
	UsageDeltaTotal        int
	UsageDeltaRecipient    int
	UsageDeltaReturn       int
	Recipient              structuredLobProofCaseResult
	ReturnAddress          structuredLobProofCaseResult
	Passed                 bool
	PostgresContractStatus string
}

func runAddressValidationStructuredLobProof(ctx context.Context, args []string, stdout io.Writer, stderr io.Writer, openStore storeOpener) error {
	fs := flag.NewFlagSet("snailmail-admin address validations structured-lob-proof", flag.ContinueOnError)
	fs.SetOutput(stderr)
	confirmTestMode := fs.Bool("confirm-lob-test-mode", false, "confirm this should call Lob US Verification test mode through structured app inputs")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 0 {
		return fmt.Errorf("unexpected argument %q", fs.Arg(0))
	}
	if !*confirmTestMode {
		return errors.New("structured-lob-proof requires --confirm-lob-test-mode")
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if !app.IsLobTestAPIKey(apiKey) {
		if app.IsLobLiveAPIKey(apiKey) {
			return errors.New("structured-lob-proof requires LOB_API_KEY to begin with test_, got live key")
		}
		return errors.New("structured-lob-proof requires LOB_API_KEY to begin with test_")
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

	result := structuredLobProofResult{
		StorageName:            handle.Name,
		ProviderName:           providerName,
		APIKeyMode:             "test",
		APIBaseURLState:        "unset",
		PostgresContractStatus: "not_run_by_this_command",
	}
	if strings.TrimSpace(runtimecfg.String("LOB_API_BASE_URL", "")) != "" {
		result.APIBaseURLState = "set"
	}

	beforeTotal, beforeRecipient, beforeReturn, err := lobUsageCounts(ctx, handle.Store)
	if err != nil {
		return err
	}
	result.UsageBeforeTotal = beforeTotal
	result.UsageBeforeRecipient = beforeRecipient
	result.UsageBeforeReturn = beforeReturn

	user, err := handle.Store.CreateUser(ctx)
	if err != nil {
		return fmt.Errorf("create structured Lob proof user: %w", err)
	}
	validationService := app.NewAddressValidationService(handle.Store, provider)

	recipient, err := runStructuredRecipientProof(ctx, handle.Store, validationService, user.ID)
	if err != nil {
		return err
	}
	result.Recipient = recipient

	returnAddress, err := runStructuredReturnAddressProof(ctx, handle.Store, validationService, user.ID)
	if err != nil {
		return err
	}
	result.ReturnAddress = returnAddress

	afterTotal, afterRecipient, afterReturn, err := lobUsageCounts(ctx, handle.Store)
	if err != nil {
		return err
	}
	result.UsageAfterTotal = afterTotal
	result.UsageAfterRecipient = afterRecipient
	result.UsageAfterReturn = afterReturn
	result.UsageDeltaTotal = afterTotal - beforeTotal
	result.UsageDeltaRecipient = afterRecipient - beforeRecipient
	result.UsageDeltaReturn = afterReturn - beforeReturn
	result.Passed = recipient.Passed && returnAddress.Passed &&
		result.UsageDeltaTotal == 2 &&
		result.UsageDeltaRecipient == 1 &&
		result.UsageDeltaReturn == 1

	writeStructuredLobProof(stdout, result)
	if !result.Passed {
		return errors.New("structured Lob validation proof failed")
	}
	return nil
}

func runStructuredRecipientProof(ctx context.Context, store storage.Store, validationService *app.AddressValidationService, userID domain.UserID) (structuredLobProofCaseResult, error) {
	address := domain.NewStructuredAddress("deliverable", "", "Test", "FL", "11111", "US")
	before, err := userValidationCount(ctx, store, userID, domain.AddressValidationPurposeRecipient)
	if err != nil {
		return structuredLobProofCaseResult{}, err
	}
	result := structuredLobProofCaseResult{
		Label:                 "structured_recipient",
		Purpose:               domain.AddressValidationPurposeRecipient,
		InputKind:             "structured",
		ValidationCountBefore: before,
	}
	review, err := validationService.ContinueStructuredRecipientAddress(ctx, userID, "Structured Recipient", address)
	if err != nil {
		return result, fmt.Errorf("structured recipient validation: %w", err)
	}
	validation, err := store.GetAddressValidation(ctx, review.ValidationID)
	if err != nil {
		return result, fmt.Errorf("get structured recipient validation: %w", err)
	}
	result.applyValidation(validation, review.ApprovalID)
	result.ValidationCountAfter, err = userValidationCount(ctx, store, userID, domain.AddressValidationPurposeRecipient)
	if err != nil {
		return result, err
	}

	contact, err := app.NewContactService(store).SaveContact(ctx, userID, "", app.ContactInput{
		Name:                review.CanonicalName,
		Address:             review.CanonicalAddress.String(),
		AddressValidationID: review.ValidationID,
	})
	if err != nil {
		return result, fmt.Errorf("save structured checked recipient: %w", err)
	}
	if _, err := validationService.ReviewSavedRecipientValidation(ctx, contact); err != nil {
		return result, fmt.Errorf("review structured checked recipient: %w", err)
	}
	result.ValidationCountAfterReuse, err = userValidationCount(ctx, store, userID, domain.AddressValidationPurposeRecipient)
	if err != nil {
		return result, err
	}
	result.ReuseCreatedSnapshots = result.ValidationCountAfterReuse - result.ValidationCountAfter
	result.Passed = result.InputKind == "structured" &&
		result.Provider == "lob" &&
		result.ProviderMode == "test" &&
		result.ProviderFixture &&
		result.Status == domain.AddressValidationDeliverable &&
		result.Decision == domain.AddressValidationDecisionAutoContinue &&
		result.ApprovalID != "" &&
		result.ValidationCountAfter-result.ValidationCountBefore == 1 &&
		result.ReuseCreatedSnapshots == 0
	return result, nil
}

func runStructuredReturnAddressProof(ctx context.Context, store storage.Store, validationService *app.AddressValidationService, userID domain.UserID) (structuredLobProofCaseResult, error) {
	address := domain.NewStructuredAddress("missing unit", "", "Test", "FL", "11111", "US")
	before, err := userValidationCount(ctx, store, userID, domain.AddressValidationPurposeReturn)
	if err != nil {
		return structuredLobProofCaseResult{}, err
	}
	result := structuredLobProofCaseResult{
		Label:                 "structured_return_address",
		Purpose:               domain.AddressValidationPurposeReturn,
		InputKind:             "structured",
		ValidationCountBefore: before,
	}
	returnService := app.NewReturnAddressService(store, validationService)
	if _, err := returnService.SaveReturnAddress(ctx, userID, app.ReturnAddressInput{
		Name:              "Structured Sender",
		StructuredAddress: address,
		Country:           "US",
	}); err != nil {
		return result, fmt.Errorf("save structured return address: %w", err)
	}
	review, err := returnService.ValidateReturnAddressForReview(ctx, userID)
	if err != nil {
		return result, fmt.Errorf("structured return-address validation: %w", err)
	}
	approved, err := returnService.ApproveReturnAddressValidationForReview(ctx, userID, review.Validation.ValidationID)
	if err != nil {
		return result, fmt.Errorf("approve structured return-address validation: %w", err)
	}
	validation, err := store.GetAddressValidation(ctx, approved.Validation.ValidationID)
	if err != nil {
		return result, fmt.Errorf("get structured return-address validation: %w", err)
	}
	result.applyValidation(validation, approved.Validation.ApprovalID)
	result.ValidationCountAfter, err = userValidationCount(ctx, store, userID, domain.AddressValidationPurposeReturn)
	if err != nil {
		return result, err
	}

	if _, err := returnService.ReviewReturnAddress(ctx, userID); err != nil {
		return result, fmt.Errorf("review structured return address: %w", err)
	}
	result.ValidationCountAfterReuse, err = userValidationCount(ctx, store, userID, domain.AddressValidationPurposeReturn)
	if err != nil {
		return result, err
	}
	result.ReuseCreatedSnapshots = result.ValidationCountAfterReuse - result.ValidationCountAfter
	result.Passed = result.InputKind == "structured" &&
		result.Provider == "lob" &&
		result.ProviderMode == "test" &&
		result.ProviderFixture &&
		result.Status == domain.AddressValidationNeedsCorrection &&
		result.Decision == domain.AddressValidationDecisionNeedsUserChoice &&
		result.ApprovalID != "" &&
		result.ValidationCountAfter-result.ValidationCountBefore == 1 &&
		result.ReuseCreatedSnapshots == 0
	return result, nil
}

func (r *structuredLobProofCaseResult) applyValidation(validation domain.AddressValidation, approvalID domain.AddressValidationApprovalID) {
	r.Provider = strings.TrimSpace(validation.Provider)
	r.Status = validation.Status
	r.Decision = validation.DecisionOutcome
	r.Correction = validation.CorrectionRequired
	r.ApprovalID = approvalID
	evidence := structuredLobProofEvidence{}
	if err := json.Unmarshal([]byte(validation.ProviderEvidenceJSON), &evidence); err == nil {
		r.Provider = strings.TrimSpace(evidence.Provider)
		r.ProviderMode = strings.TrimSpace(evidence.ProviderMode)
		r.ProviderFixture = evidence.ProviderFixture
	}
}

func userValidationCount(ctx context.Context, store storage.Store, userID domain.UserID, purpose domain.AddressValidationPurpose) (int, error) {
	validations, err := store.ListAddressValidations(ctx, userID, purpose, 100)
	if err != nil {
		return 0, fmt.Errorf("count %s validation snapshots: %w", purpose, err)
	}
	return len(validations), nil
}

func lobUsageCounts(ctx context.Context, store storage.Store) (total int, recipient int, returnAddress int, err error) {
	totalReport, err := app.NewAddressValidationUsageService(store).Report(ctx, app.AddressValidationUsageOptions{Provider: "lob"})
	if err != nil {
		return 0, 0, 0, fmt.Errorf("read Lob usage total: %w", err)
	}
	recipientReport, err := app.NewAddressValidationUsageService(store).Report(ctx, app.AddressValidationUsageOptions{
		Provider: "lob",
		Purpose:  domain.AddressValidationPurposeRecipient,
	})
	if err != nil {
		return 0, 0, 0, fmt.Errorf("read Lob recipient usage: %w", err)
	}
	returnReport, err := app.NewAddressValidationUsageService(store).Report(ctx, app.AddressValidationUsageOptions{
		Provider: "lob",
		Purpose:  domain.AddressValidationPurposeReturn,
	})
	if err != nil {
		return 0, 0, 0, fmt.Errorf("read Lob return usage: %w", err)
	}
	return totalReport.LobRequests, recipientReport.LobRequests, returnReport.LobRequests, nil
}

func writeStructuredLobProof(w io.Writer, result structuredLobProofResult) {
	fmt.Fprintln(w, "structured_lob_validation_proof=true")
	fmt.Fprintf(w, "storage: %s\n", emptyDash(result.StorageName))
	fmt.Fprintf(w, "address_provider: %s\n", emptyDash(result.ProviderName))
	fmt.Fprintf(w, "lob_api_key_mode: %s\n", emptyDash(result.APIKeyMode))
	fmt.Fprintf(w, "lob_api_base_url: %s\n", emptyDash(result.APIBaseURLState))
	fmt.Fprintf(w, "usage_before_lob_requests: %d\n", result.UsageBeforeTotal)
	fmt.Fprintf(w, "usage_before_recipient_requests: %d\n", result.UsageBeforeRecipient)
	fmt.Fprintf(w, "usage_before_return_requests: %d\n", result.UsageBeforeReturn)
	fmt.Fprintf(w, "usage_after_lob_requests: %d\n", result.UsageAfterTotal)
	fmt.Fprintf(w, "usage_after_recipient_requests: %d\n", result.UsageAfterRecipient)
	fmt.Fprintf(w, "usage_after_return_requests: %d\n", result.UsageAfterReturn)
	fmt.Fprintf(w, "usage_delta_lob_requests: %d\n", result.UsageDeltaTotal)
	fmt.Fprintf(w, "usage_delta_recipient_requests: %d\n", result.UsageDeltaRecipient)
	fmt.Fprintf(w, "usage_delta_return_requests: %d\n", result.UsageDeltaReturn)
	fmt.Fprintf(w, "postgres_contract: %s\n", emptyDash(result.PostgresContractStatus))
	writeStructuredLobProofCase(w, result.Recipient)
	writeStructuredLobProofCase(w, result.ReturnAddress)
	fmt.Fprintf(w, "passed: %t\n", result.Passed)
}

func writeStructuredLobProofCase(w io.Writer, result structuredLobProofCaseResult) {
	fmt.Fprintf(w, "case=%s purpose=%s input=%s provider=%s provider_mode=%s provider_fixture=%t status=%s decision=%s correction=%s approval_present=%t validation_delta=%d reuse_created_snapshots=%d passed=%t\n",
		result.Label,
		result.Purpose,
		result.InputKind,
		emptyDash(result.Provider),
		emptyDash(result.ProviderMode),
		result.ProviderFixture,
		result.Status,
		result.Decision,
		result.Correction,
		result.ApprovalID != "",
		result.ValidationCountAfter-result.ValidationCountBefore,
		result.ReuseCreatedSnapshots,
		result.Passed,
	)
}
