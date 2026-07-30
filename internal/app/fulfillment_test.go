package app

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestFulfillmentServiceQueuesPaidLetterIdempotently(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider())

	first, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue paid letter: %v", err)
	}
	if first.ID == "" || first.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission = %#v", first)
	}
	if first.ArtifactID != fixture.artifact.ID || first.PaymentIntentID != fixture.intent.ID {
		t.Fatalf("submission artifact/payment = %s/%s", first.ArtifactID, first.PaymentIntentID)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}

	second, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue paid letter again: %v", err)
	}
	if second.ID != first.ID {
		t.Fatalf("second submission = %s, want %s", second.ID, first.ID)
	}
	events, err := store.ListMailEvents(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("mail event count = %d, want 1", len(events))
	}
}

func TestFulfillmentServiceQueuesPaidOrderForConfiguredProvider(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))

	dryRun, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{
		OrderID: fixture.order.ID,
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("dry-run queue paid order: %v", err)
	}
	if !dryRun.Ready() || dryRun.Submission.ID != "" {
		t.Fatalf("dry-run result = %#v", dryRun)
	}
	if _, err := store.GetFulfillmentSubmissionByLetter(ctx, fixture.letter.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("dry-run created submission err = %v", err)
	}

	applied, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("apply queue paid order: %v", err)
	}
	if !applied.Created || applied.Submission.ID == "" || applied.Submission.Provider != FulfillmentProviderFake || applied.Submission.Status != domain.FulfillmentStatusPending {
		t.Fatalf("applied result = %#v", applied)
	}
	if applied.Submission.ArtifactID != fixture.artifact.ID || applied.Submission.PaymentIntentID != fixture.intent.ID {
		t.Fatalf("submission artifact/payment = %s/%s", applied.Submission.ArtifactID, applied.Submission.PaymentIntentID)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}

	again, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order again: %v", err)
	}
	if again.Created || again.Submission.ID != applied.Submission.ID {
		t.Fatalf("again result = %#v, want existing %s", again, applied.Submission.ID)
	}
}

func TestFulfillmentServiceQueuePaidOrderDoesNotCreateSecondActiveLobSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewLobFulfillmentProvider(LobConfig{APIKey: "test_lob_key"})).
		WithAddressValidationService(NewAddressValidationService(store, nil))

	first, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if !first.Created || first.Submission.Provider != FulfillmentProviderLob || first.Submission.Status != domain.FulfillmentStatusPending {
		t.Fatalf("first queue result = %#v", first)
	}

	again, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order again: %v", err)
	}
	if again.Created || again.Submission.ID != first.Submission.ID || !again.Ready() {
		t.Fatalf("again result = %#v, want existing ready submission %s", again, first.Submission.ID)
	}

	submitted, err := store.UpdateFulfillmentSubmissionStatus(ctx, first.Submission.ID, domain.FulfillmentStatusSubmitted, "ltr_lob_existing", "", "")
	if err != nil {
		t.Fatalf("mark submitted: %v", err)
	}
	blocked, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if !errors.Is(err, ErrFulfillmentQueueBlocked) {
		t.Fatalf("queue after provider submission error = %v, want ErrFulfillmentQueueBlocked", err)
	}
	if blocked.Created || blocked.Submission.ID != submitted.ID {
		t.Fatalf("blocked result = %#v, want existing submitted row %s", blocked, submitted.ID)
	}
	for _, issue := range []string{"fulfillment_submission_not_pending", "fulfillment_provider_submission_present"} {
		if !containsString(blocked.Issues, issue) {
			t.Fatalf("issues = %v, want %s", blocked.Issues, issue)
		}
	}
	active, err := store.ListFulfillmentSubmissionsByStatus(ctx, []domain.FulfillmentSubmissionStatus{
		domain.FulfillmentStatusPending,
		domain.FulfillmentStatusSubmitted,
		domain.FulfillmentStatusAccepted,
		domain.FulfillmentStatusSubmissionUnknown,
		domain.FulfillmentStatusRetryExhausted,
	}, 10)
	if err != nil {
		t.Fatalf("list active submissions: %v", err)
	}
	if len(active) != 1 || active[0].ID != first.Submission.ID {
		t.Fatalf("active submissions = %#v, want only %s", active, first.Submission.ID)
	}
}

func TestFulfillmentServiceQueuePaidOrderIgnoresNonPaidRetryAttempts(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	retry := domain.NewPaymentAttempt(fixture.user.ID, fixture.order.ID, 2, "attempt-after-paid-reopen")
	retry.Provider = "fake"
	retry.ProviderIntentID = "pi_fake_after_paid_reopen"
	retry.Status = domain.PaymentAttemptCanceled
	retry.Currency = fixture.attempt.Currency
	retry.AmountCents = fixture.attempt.AmountCents
	if _, err := store.CreatePaymentAttempt(ctx, retry); err != nil {
		t.Fatalf("create non-paid retry attempt: %v", err)
	}
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))

	first, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if !first.Created || first.Submission.PaymentIntentID != fixture.intent.ID {
		t.Fatalf("first queue result = %#v, want paid attempt payment %s", first, fixture.intent.ID)
	}

	second, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order again: %v", err)
	}
	if second.Created || second.Submission.ID != first.Submission.ID || second.Submission.PaymentIntentID != fixture.intent.ID {
		t.Fatalf("second queue result = %#v, want existing paid-attempt submission %s", second, first.Submission.ID)
	}
}

func TestFulfillmentServiceQueuePaidOrderBlocksMismatchedActiveSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	existing := domain.NewFulfillmentSubmission(fixture.user.ID, fixture.letter.ID, fixture.artifact.ID, fixture.intent.ID, DefaultFulfillmentIdempotencyKey(fixture.user.ID, fixture.letter.ID, fixture.artifact.ID, fixture.intent.ID))
	existing.Provider = FulfillmentProviderLob
	if _, err := store.CreateFulfillmentSubmission(ctx, existing); err != nil {
		t.Fatalf("create existing submission: %v", err)
	}
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))

	result, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if !errors.Is(err, ErrFulfillmentQueueBlocked) {
		t.Fatalf("error = %v, want ErrFulfillmentQueueBlocked", err)
	}
	if !containsString(result.Issues, "fulfillment_provider_mismatch") {
		t.Fatalf("issues = %v, want provider mismatch", result.Issues)
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionReportsMissingSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider())

	dryRun, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{
		OrderID: fixture.order.ID,
		DryRun:  true,
	})
	if err != nil {
		t.Fatalf("dry-run cancel before submission: %v", err)
	}
	if dryRun.Ready() || !containsString(dryRun.Issues, "fulfillment_submission_missing") {
		t.Fatalf("dry-run = %#v, want missing submission issue", dryRun)
	}

	applied, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{OrderID: fixture.order.ID})
	if !errors.Is(err, ErrFulfillmentPreSubmissionCancelBlocked) {
		t.Fatalf("apply error = %v, want ErrFulfillmentPreSubmissionCancelBlocked", err)
	}
	if applied.Applied || !containsString(applied.Issues, "fulfillment_submission_missing") {
		t.Fatalf("applied = %#v, want blocked missing submission", applied)
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionCancelsPendingSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}

	dryRun, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{
		SubmissionID: queued.Submission.ID,
		DryRun:       true,
	})
	if err != nil {
		t.Fatalf("dry-run cancel before submission: %v", err)
	}
	if !dryRun.Ready() || dryRun.Applied || dryRun.AlreadyCancelled {
		t.Fatalf("dry-run = %#v, want ready without mutation", dryRun)
	}

	applied, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{SubmissionID: queued.Submission.ID})
	if err != nil {
		t.Fatalf("apply cancel before submission: %v", err)
	}
	if !applied.Applied || applied.Submission.Status != domain.FulfillmentStatusCancelled ||
		applied.Submission.FailureCode != FulfillmentFailureSupportPreSubmissionCancelled ||
		applied.Submission.ProviderSubmissionID != "" {
		t.Fatalf("applied = %#v, want cancelled without provider id", applied)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateCancelled {
		t.Fatalf("letter state = %s, want cancelled", letter.State)
	}
	events, err := store.ListMailEvents(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) < 2 || events[len(events)-1].ToState != domain.StateCancelled {
		t.Fatalf("mail events = %#v, want cancellation event", events)
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionRefusesLeasedSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if _, err := store.ClaimFulfillmentSubmissions(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, "worker-one", time.Minute, 1); err != nil {
		t.Fatalf("claim submission: %v", err)
	}

	result, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{SubmissionID: queued.Submission.ID})
	if !errors.Is(err, ErrFulfillmentPreSubmissionCancelBlocked) {
		t.Fatalf("apply error = %v, want ErrFulfillmentPreSubmissionCancelBlocked", err)
	}
	if result.Applied || !containsString(result.Issues, "fulfillment_submission_leased") {
		t.Fatalf("result = %#v, want leased issue", result)
	}
	got, err := store.GetFulfillmentSubmission(ctx, queued.Submission.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if got.Status != domain.FulfillmentStatusPending || got.LeaseOwner == "" {
		t.Fatalf("leased submission mutated = %#v", got)
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionRefusesSubmittedProviderRow(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if _, err := store.UpdateFulfillmentSubmissionStatus(ctx, queued.Submission.ID, domain.FulfillmentStatusSubmitted, "ltr_existing_provider", "", ""); err != nil {
		t.Fatalf("mark submitted: %v", err)
	}

	result, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{OrderID: fixture.order.ID})
	if !errors.Is(err, ErrFulfillmentPreSubmissionCancelBlocked) {
		t.Fatalf("apply error = %v, want ErrFulfillmentPreSubmissionCancelBlocked", err)
	}
	for _, issue := range []string{"fulfillment_provider_submission_present", "fulfillment_submission_already_submitted"} {
		if !containsString(result.Issues, issue) {
			t.Fatalf("issues = %v, want %s", result.Issues, issue)
		}
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionRefusesUnknownSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if _, err := store.UpdateFulfillmentSubmissionStatus(ctx, queued.Submission.ID, domain.FulfillmentStatusSubmissionUnknown, "", "submission_unknown", "provider outcome unknown"); err != nil {
		t.Fatalf("mark unknown: %v", err)
	}

	result, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{SubmissionID: queued.Submission.ID})
	if !errors.Is(err, ErrFulfillmentPreSubmissionCancelBlocked) {
		t.Fatalf("apply error = %v, want ErrFulfillmentPreSubmissionCancelBlocked", err)
	}
	if result.Applied || !containsString(result.Issues, "fulfillment_submission_unknown_requires_reconciliation") {
		t.Fatalf("result = %#v, want unknown reconciliation issue", result)
	}
}

func TestFulfillmentServiceCancelBeforeProviderSubmissionDuplicateApplyIsIdempotent(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	first, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{SubmissionID: queued.Submission.ID})
	if err != nil {
		t.Fatalf("first cancel before submission: %v", err)
	}
	events, err := store.ListMailEvents(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("list mail events after first apply: %v", err)
	}
	second, err := service.CancelBeforeProviderSubmission(ctx, FulfillmentPreSubmissionCancelRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("second cancel before submission: %v", err)
	}
	eventsAgain, err := store.ListMailEvents(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("list mail events after second apply: %v", err)
	}
	if !first.Applied || second.Applied || !second.AlreadyCancelled || !second.Ready() {
		t.Fatalf("first = %#v second = %#v, want idempotent already-cancelled second result", first, second)
	}
	if len(eventsAgain) != len(events) {
		t.Fatalf("duplicate apply added events: before %d after %d", len(events), len(eventsAgain))
	}
}

func TestFulfillmentServiceRequiresApprovedRecipientAddressBeforeQueue(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	validationService := NewAddressValidationService(store, nil)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService)

	_, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	assertAddressGateError(t, err, AddressValidationGateMissing)
	letter, getErr := store.GetLetter(ctx, fixture.letter.ID)
	if getErr != nil {
		t.Fatalf("get letter: %v", getErr)
	}
	if letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state after blocked queue = %s, want payment_authorized", letter.State)
	}

	validation, err := validationService.ValidateRecipientAddress(ctx, fixture.user.ID, fixture.letter.ToName, fixture.letter.ToAddress, "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	_, err = service.QueuePaidLetter(ctx, fixture.letter.ID)
	assertAddressGateError(t, err, AddressValidationGateUnapproved)

	if _, err := validationService.ApproveAddressValidation(ctx, fixture.user.ID, validation.ID); err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue after approval: %v", err)
	}
	if queued.Status != domain.FulfillmentStatusPending {
		t.Fatalf("queued status = %s, want pending", queued.Status)
	}
	letter, err = store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get queued letter: %v", err)
	}
	if letter.RecipientAddressValidationID != validation.ID {
		t.Fatalf("letter recipient validation id = %s, want %s", letter.RecipientAddressValidationID, validation.ID)
	}
}

func TestFulfillmentServiceRejectsUndeliverableRecipientBeforeQueue(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixtureWithAddress(t, store, domain.NewAddress("123 Undeliverable St\nArlington, VA 22201"))
	validationService := NewAddressValidationService(store, nil)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService)

	if _, err := validationService.ValidateRecipientAddress(ctx, fixture.user.ID, fixture.letter.ToName, fixture.letter.ToAddress, "US"); err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	_, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	assertAddressGateError(t, err, AddressValidationGateUndeliverable)
}

func TestFulfillmentServiceRejectsProviderUnavailableRecipientBeforeQueue(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixtureWithAddress(t, store, domain.NewAddress("123 Provider-Error St\nArlington, VA 22201"))
	validationService := NewAddressValidationService(store, nil)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService)

	if _, err := validationService.ValidateRecipientAddress(ctx, fixture.user.ID, fixture.letter.ToName, fixture.letter.ToAddress, "US"); err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	_, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	assertAddressGateError(t, err, AddressValidationGateProviderUnavailable)
}

func TestFulfillmentServiceRejectsMismatchedRecipientValidationID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validationService := NewAddressValidationService(store, nil)
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	fixture := createPaidFulfillmentFixtureForUser(t, store, user, domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), validation.ID)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService)

	_, err = service.QueuePaidLetter(ctx, fixture.letter.ID)
	assertAddressGateError(t, err, AddressValidationGateStale)
}

func TestFulfillmentServiceSubmitsCanonicalRecipientAddress(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validationService := NewAddressValidationService(store, nil)
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, "Grace", domain.NewAddress("123 Needs-Correction St\nArlington, VA 22201"), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatalf("approved validation missing canonical address: %#v", validation)
	}
	fixture := createPaidFulfillmentFixtureForUser(t, store, user, canonical.Address, validation.ID)
	provider := &capturingFulfillmentProvider{}
	service := NewFulfillmentService(store, provider).
		WithAddressValidationService(validationService)
	returnAddresses := NewReturnAddressService(store, validationService)
	if _, err := returnAddresses.SaveReturnAddress(ctx, user.ID, ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Needs-Correction Way\nNew York, NY 10001",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	returnView, err := returnAddresses.ValidateReturnAddressForReview(ctx, user.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	returnView, err = returnAddresses.ApproveReturnAddressValidationForReview(ctx, user.ID, returnView.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}

	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue canonical letter: %v", err)
	}
	if _, err := service.SubmitQueuedLetter(ctx, queued.ID); err != nil {
		t.Fatalf("submit canonical letter: %v", err)
	}
	if provider.request.ToAddress.String() != canonical.Address.String() {
		t.Fatalf("submitted address = %q, want canonical %q", provider.request.ToAddress.String(), canonical.Address.String())
	}
	if provider.request.FromAddress.String() != returnView.ReturnAddress.Address.String() {
		t.Fatalf("submitted return address = %q, want canonical %q", provider.request.FromAddress.String(), returnView.ReturnAddress.Address.String())
	}
}

func TestFulfillmentServiceSubmitsQueuedLetterThroughFakeProvider(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider())
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	submitted, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}
	if submitted.Status != domain.FulfillmentStatusSubmitted {
		t.Fatalf("status = %s, want submitted", submitted.Status)
	}
	if submitted.ProviderSubmissionID != "ltr_fake_000001" {
		t.Fatalf("provider id = %q", submitted.ProviderSubmissionID)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateSubmittedToProvider {
		t.Fatalf("letter state = %s, want submitted_to_provider", letter.State)
	}

	again, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err != nil {
		t.Fatalf("submit again: %v", err)
	}
	if again.ProviderSubmissionID != submitted.ProviderSubmissionID {
		t.Fatalf("provider id changed from %s to %s", submitted.ProviderSubmissionID, again.ProviderSubmissionID)
	}
}

func TestFulfillmentServiceRequiresApprovedReturnAddressBeforeSubmit(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	validationService := NewAddressValidationService(store, nil)
	returnAddress := domain.NewAddress("1 Return Way\nNew York, NY 10001")
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService).
		WithReturnAddressForValidation("Ada Lovelace", returnAddress, "US")
	approveFulfillmentAddressValidation(t, validationService, fixture.user.ID, domain.AddressValidationPurposeRecipient, fixture.letter.ToName, fixture.letter.ToAddress)

	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue after recipient approval: %v", err)
	}

	got, err := service.SubmitQueuedLetter(ctx, queued.ID)
	assertAddressGateError(t, err, AddressValidationGateMissing)
	if got.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission status after missing return validation = %s, want pending", got.Status)
	}

	returnValidation, err := validationService.ValidateReturnAddress(ctx, fixture.user.ID, "Ada Lovelace", returnAddress, "US")
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	got, err = service.SubmitQueuedLetter(ctx, queued.ID)
	assertAddressGateError(t, err, AddressValidationGateUnapproved)
	if got.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission status after unapproved return validation = %s, want pending", got.Status)
	}

	returnValidation, err = validationService.ApproveAddressValidation(ctx, fixture.user.ID, returnValidation.ID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	service.WithReturnAddressForValidation("Ada Lovelace", domain.NewAddress("2 Return Way\nNew York, NY 10001"), "US")
	got, err = service.SubmitQueuedLetter(ctx, queued.ID)
	assertAddressGateError(t, err, AddressValidationGateStale)
	if got.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission status after stale return validation = %s, want pending", got.Status)
	}

	canonical, ok := ApprovedCanonicalAddress(returnValidation)
	if !ok {
		t.Fatalf("approved return validation missing canonical address: %#v", returnValidation)
	}
	service.WithReturnAddressForValidation(canonical.Name, canonical.Address, canonical.Country)
	submitted, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err != nil {
		t.Fatalf("submit after return approval: %v", err)
	}
	if submitted.Status != domain.FulfillmentStatusSubmitted {
		t.Fatalf("submitted status = %s, want submitted", submitted.Status)
	}
}

func TestFulfillmentServiceRejectsStaleAccountReturnAddressValidationID(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	validationService := NewAddressValidationService(store, nil)
	approveFulfillmentAddressValidation(t, validationService, fixture.user.ID, domain.AddressValidationPurposeRecipient, fixture.letter.ToName, fixture.letter.ToAddress)
	returnAddresses := NewReturnAddressService(store, validationService)
	if _, err := returnAddresses.SaveReturnAddress(ctx, fixture.user.ID, ReturnAddressInput{
		Name:    "Ada Lovelace",
		Address: "1 Needs-Correction Way\nNew York, NY 10001",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	review, err := returnAddresses.ValidateReturnAddressForReview(ctx, fixture.user.ID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	review, err = returnAddresses.ApproveReturnAddressValidationForReview(ctx, fixture.user.ID, review.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	stale := review.ReturnAddress
	stale.Address = domain.NewAddress("2 NEEDS-CORRECTION WAY\nNEW YORK, NY 10001")
	stale.AddressValidationFingerprint = stale.ReturnAddressValidationFingerprint()
	if _, err := store.SaveReturnAddress(ctx, stale); err != nil {
		t.Fatalf("save stale return address: %v", err)
	}

	service := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validationService)
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue after recipient approval: %v", err)
	}
	got, err := service.SubmitQueuedLetter(ctx, queued.ID)
	assertAddressGateError(t, err, AddressValidationGateStale)
	if got.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission status after stale account return address = %s, want pending", got.Status)
	}
}

func TestFulfillmentServiceIngestsProviderEventsIdempotently(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider())
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	submitted, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	accepted, err := service.IngestProviderEvent(ctx, FulfillmentProviderEvent{
		Provider:             FulfillmentProviderFake,
		ProviderEventID:      "evt_fulfill_accepted",
		ProviderSubmissionID: submitted.ProviderSubmissionID,
		EventType:            "letter.rendered_pdf",
		Status:               domain.FulfillmentStatusAccepted,
		Message:              "accepted",
	})
	if err != nil {
		t.Fatalf("ingest accepted: %v", err)
	}
	if accepted.Duplicate || accepted.Submission.Status != domain.FulfillmentStatusAccepted {
		t.Fatalf("accepted result = %#v", accepted)
	}
	if accepted.Letter.State != domain.StateAcceptedByProvider {
		t.Fatalf("letter state = %s, want accepted_by_provider", accepted.Letter.State)
	}

	duplicate, err := service.IngestProviderEvent(ctx, FulfillmentProviderEvent{
		Provider:             FulfillmentProviderFake,
		ProviderEventID:      "evt_fulfill_accepted",
		ProviderSubmissionID: submitted.ProviderSubmissionID,
		EventType:            "letter.rendered_pdf",
		Status:               domain.FulfillmentStatusAccepted,
	})
	if err != nil {
		t.Fatalf("ingest duplicate: %v", err)
	}
	if !duplicate.Duplicate {
		t.Fatal("duplicate event should be marked duplicate")
	}
}

func TestFulfillmentServiceAmbiguousProviderFailureDoesNotTerminallyFailLetter(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, failingFulfillmentProvider{})
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	failed, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err == nil {
		t.Fatal("expected provider error")
	}
	if failed.Status != domain.FulfillmentStatusSubmissionUnknown {
		t.Fatalf("failed status = %s, want submission_unknown", failed.Status)
	}
	letter, getErr := store.GetLetter(ctx, fixture.letter.ID)
	if getErr != nil {
		t.Fatalf("get letter: %v", getErr)
	}
	if letter.State == domain.StateMailed {
		t.Fatal("failed provider call must not leave letter mailed")
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}
}

func TestFulfillmentServiceConfigFailureDoesNotMutateSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, invalidConfigFulfillmentProvider{})
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	got, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if !errors.Is(err, ErrFulfillmentConfigurationInvalid) {
		t.Fatalf("error = %v, want ErrFulfillmentConfigurationInvalid", err)
	}
	if got.Status != domain.FulfillmentStatusPending {
		t.Fatalf("submission status = %s, want pending", got.Status)
	}
	letter, getErr := store.GetLetter(ctx, fixture.letter.ID)
	if getErr != nil {
		t.Fatalf("get letter: %v", getErr)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}
}

func TestFulfillmentServiceRecoversUnknownSubmissionAfterReconciliation(t *testing.T) {
	ctx := context.Background()

	t.Run("release for retry", func(t *testing.T) {
		store := memory.NewStore()
		fixture := createPaidFulfillmentFixture(t, store)
		provider := &countingFailingFulfillmentProvider{}
		service := NewFulfillmentService(store, provider)
		queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
		if err != nil {
			t.Fatalf("queue: %v", err)
		}
		if _, err := service.SubmitQueuedLetter(ctx, queued.ID); err == nil {
			t.Fatal("expected provider error")
		}

		recovered, err := service.RecoverUnknownSubmission(ctx, FulfillmentUnknownRecoveryRequest{
			SubmissionID: queued.ID,
			Action:       FulfillmentUnknownRecoveryRetry,
		})
		if err != nil {
			t.Fatalf("recover unknown for retry: %v", err)
		}
		if recovered.Status != domain.FulfillmentStatusPending || recovered.FailureCode != "" || recovered.FailureMessage != "" {
			t.Fatalf("recovered submission = %#v", recovered)
		}
		letter, err := store.GetLetter(ctx, fixture.letter.ID)
		if err != nil {
			t.Fatalf("get letter: %v", err)
		}
		if letter.State != domain.StateQueued {
			t.Fatalf("letter state = %s, want queued", letter.State)
		}
		if got := provider.Count(); got != 1 {
			t.Fatalf("provider calls = %d, want recovery to avoid provider calls", got)
		}
	})

	t.Run("mark failed", func(t *testing.T) {
		store := memory.NewStore()
		fixture := createPaidFulfillmentFixture(t, store)
		service := NewFulfillmentService(store, failingFulfillmentProvider{})
		queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
		if err != nil {
			t.Fatalf("queue: %v", err)
		}
		if _, err := service.SubmitQueuedLetter(ctx, queued.ID); err == nil {
			t.Fatal("expected provider error")
		}

		recovered, err := service.RecoverUnknownSubmission(ctx, FulfillmentUnknownRecoveryRequest{
			SubmissionID: queued.ID,
			Action:       FulfillmentUnknownRecoveryMarkFailed,
			Message:      "reconciled with provider: no retry",
		})
		if err != nil {
			t.Fatalf("recover unknown as failed: %v", err)
		}
		if recovered.Status != domain.FulfillmentStatusFailed || recovered.FailureCode != "submission_unknown_reconciled" {
			t.Fatalf("recovered submission = %#v", recovered)
		}
		letter, err := store.GetLetter(ctx, fixture.letter.ID)
		if err != nil {
			t.Fatalf("get letter: %v", err)
		}
		if letter.State != domain.StateFailed {
			t.Fatalf("letter state = %s, want failed", letter.State)
		}
	})

	t.Run("reject non-unknown", func(t *testing.T) {
		store := memory.NewStore()
		fixture := createPaidFulfillmentFixture(t, store)
		service := NewFulfillmentService(store, NewFakeFulfillmentProvider())
		queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
		if err != nil {
			t.Fatalf("queue: %v", err)
		}
		_, err = service.RecoverUnknownSubmission(ctx, FulfillmentUnknownRecoveryRequest{
			SubmissionID: queued.ID,
			Action:       FulfillmentUnknownRecoveryRetry,
		})
		if !errors.Is(err, storage.ErrConflict) {
			t.Fatalf("recover pending error = %v, want ErrConflict", err)
		}
	})
}

func TestFulfillmentServiceReleasesRetryExhaustedSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, NewFakeFulfillmentProvider())
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	exhausted, err := store.UpdateFulfillmentSubmissionStatus(ctx, queued.ID, domain.FulfillmentStatusRetryExhausted, "", FulfillmentFailureRetryExhausted, "retry attempts exhausted")
	if err != nil {
		t.Fatalf("mark exhausted: %v", err)
	}

	released, err := service.ReleaseRetryExhaustedSubmission(ctx, FulfillmentRetryExhaustedRecoveryRequest{
		SubmissionID: exhausted.ID,
		Message:      "operator fixed provider config",
	})
	if err != nil {
		t.Fatalf("release retry exhausted: %v", err)
	}
	if released.Status != domain.FulfillmentStatusPending || released.FailureCode != "" || released.FailureMessage != "" {
		t.Fatalf("released submission = %#v", released)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}
}

func TestFulfillmentServiceInspectsProviderSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidFulfillmentFixture(t, store)
	provider := NewFakeFulfillmentProvider()
	service := NewFulfillmentService(store, provider)
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}
	submitted, err := service.SubmitQueuedLetter(ctx, queued.ID)
	if err != nil {
		t.Fatalf("submit: %v", err)
	}

	inspection, err := service.InspectProviderSubmission(ctx, submitted.ID)
	if err != nil {
		t.Fatalf("inspect provider submission: %v", err)
	}
	if !inspection.Supported || !inspection.Found || inspection.Provider != FulfillmentProviderFake {
		t.Fatalf("inspection = %#v", inspection)
	}
	if inspection.ProviderSubmissionID != submitted.ProviderSubmissionID {
		t.Fatalf("provider submission id = %q, want %q", inspection.ProviderSubmissionID, submitted.ProviderSubmissionID)
	}
	if inspection.Status != domain.FulfillmentStatusSubmitted {
		t.Fatalf("inspection status = %s, want submitted", inspection.Status)
	}
}

func TestFulfillmentWorkerLeasePreventsDuplicateProviderSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	provider := newBlockingFulfillmentProvider()
	service := NewFulfillmentService(store, provider).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	if _, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID}); err != nil {
		t.Fatalf("queue: %v", err)
	}

	workerOne := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker-one",
		LeaseDuration: time.Minute,
		BatchSize:     1,
	})
	workerTwo := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker-two",
		LeaseDuration: time.Minute,
		BatchSize:     1,
	})

	errCh := make(chan error, 1)
	go func() {
		_, err := workerOne.RunOnce(ctx)
		errCh <- err
	}()
	select {
	case <-provider.started:
	case err := <-errCh:
		t.Fatalf("worker one stopped before provider submission: %v", err)
	case <-time.After(time.Second):
		t.Fatal("worker one did not reach provider submission")
	}

	second, err := workerTwo.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker two run: %v", err)
	}
	if second.Claimed != 0 {
		t.Fatalf("worker two claimed = %d, want 0", second.Claimed)
	}
	close(provider.release)
	if err := <-errCh; err != nil {
		t.Fatalf("worker one run: %v", err)
	}
	if got := provider.Count(); got != 1 {
		t.Fatalf("provider submissions = %d, want 1", got)
	}
	queued, err := store.GetFulfillmentSubmissionByLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if queued.AttemptCount != 1 || queued.LastAttemptAt == nil {
		t.Fatalf("attempt count = %d last_attempt_at = %v, want one recorded worker attempt", queued.AttemptCount, queued.LastAttemptAt)
	}
}

func TestFulfillmentWorkerSubmitsLobTestModeSubmission(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")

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
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("address_placement"); got != LobAddressPlacementTopFirstPage {
			t.Fatalf("address placement = %q", got)
		}
		if got := r.FormValue("to[name]"); got != fixture.letter.ToName {
			t.Fatalf("to name = %q, want request recipient", got)
		}
		if got := r.FormValue("from[name]"); got != "Ada" {
			t.Fatalf("from name = %q, want saved return address", got)
		}
		if got := r.FormValue("metadata[rendered_artifact_id]"); got != string(fixture.artifact.ID) {
			t.Fatalf("artifact metadata = %q, want %s", got, fixture.artifact.ID)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_worker_test","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:         "test_lob_key",
		BaseURL:        server.URL,
		AllowLiveSends: false,
		ReturnName:     "Ada",
		ReturnAddress:  domain.NewAddress("987 RETURN RD\nARLINGTON, VA 22201"),
	})
	service := NewFulfillmentService(store, provider).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	if !queued.Created || queued.Submission.Provider != FulfillmentProviderLob {
		t.Fatalf("queued = %#v", queued)
	}

	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "lob-test-worker",
		LeaseDuration: time.Minute,
		BatchSize:     1,
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if !sawRequest {
		t.Fatal("Lob test server did not receive worker request")
	}
	if result.Claimed != 1 || result.Submitted != 1 || result.SubmitErrors != 0 {
		t.Fatalf("result = %#v, want one successful Lob submission", result)
	}
	submitted, err := store.GetFulfillmentSubmission(ctx, queued.Submission.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if submitted.Status != domain.FulfillmentStatusAccepted || submitted.ProviderSubmissionID != "ltr_lob_worker_test" {
		t.Fatalf("submitted = %#v", submitted)
	}
	if submitted.AttemptCount != 1 || submitted.LeaseOwner != "" || submitted.LeaseExpiresAt != nil {
		t.Fatalf("submitted worker fields = %#v", submitted)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateAcceptedByProvider {
		t.Fatalf("letter state = %s, want accepted_by_provider", letter.State)
	}
}

func TestFulfillmentWorkerSubmitsLobTestModeWithOneLineReturnAddress(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	validationService := NewAddressValidationService(store, nil)
	oneLineReturn := domain.NewAddress("987 Return Rd, Arlington, VA 22201")
	returnValidation := approveFulfillmentAddressValidation(t, validationService, fixture.user.ID, domain.AddressValidationPurposeReturn, "Ada", oneLineReturn)
	returnCanonical, ok := ApprovedCanonicalAddress(returnValidation)
	if !ok {
		t.Fatalf("approved return validation missing canonical address: %#v", returnValidation)
	}
	returnApproval, err := store.GetAddressValidationApprovalByValidation(ctx, returnValidation.ID)
	if err != nil {
		t.Fatalf("get return approval: %v", err)
	}
	storedReturn := domain.NewReturnAddress(fixture.user.ID, returnCanonical.Name, returnCanonical.Address, returnCanonical.Country)
	storedReturn.ApplyReturnAddressValidationApproval(returnApproval.ID, returnValidation.ID)
	if _, err := store.SaveReturnAddress(ctx, storedReturn); err != nil {
		t.Fatalf("save one-line return address: %v", err)
	}

	var sawRequest bool
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawRequest = true
		if err := r.ParseMultipartForm(1 << 20); err != nil {
			t.Fatalf("parse multipart: %v", err)
		}
		if got := r.FormValue("from[address_city]"); got != "ARLINGTON" {
			t.Fatalf("from city = %q", got)
		}
		if got := r.FormValue("from[address_state]"); got != "VA" {
			t.Fatalf("from state = %q", got)
		}
		if got := r.FormValue("from[address_zip]"); got != "22201" {
			t.Fatalf("from zip = %q", got)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"ltr_lob_worker_one_line_return","status":"rendered"}`))
	}))
	defer server.Close()

	provider := NewLobFulfillmentProvider(LobConfig{
		APIKey:         "test_lob_key",
		BaseURL:        server.URL,
		AllowLiveSends: false,
	})
	service := NewFulfillmentService(store, provider).
		WithAddressValidationService(validationService)
	queued, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID})
	if err != nil {
		t.Fatalf("queue paid order: %v", err)
	}
	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "lob-test-worker",
		BatchSize:     1,
		LeaseDuration: time.Minute,
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if !sawRequest {
		t.Fatal("Lob test server did not receive worker request")
	}
	if result.Claimed != 1 || result.Submitted != 1 || result.SubmitErrors != 0 {
		t.Fatalf("worker result = %#v", result)
	}
	submitted, err := store.GetFulfillmentSubmission(ctx, queued.Submission.ID)
	if err != nil {
		t.Fatalf("get submitted fulfillment: %v", err)
	}
	if submitted.Status != domain.FulfillmentStatusAccepted || submitted.ProviderSubmissionID != "ltr_lob_worker_one_line_return" {
		t.Fatalf("submitted worker fields = %#v", submitted)
	}
}

func TestFulfillmentWorkerClaimsOnlyConfiguredProvider(t *testing.T) {
	ctx := context.Background()
	store := memory.NewStore()
	fakeFixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	lobFixture := createPaidOrderFulfillmentFixture(t, store, "fake")

	fakeService := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	fakeQueued, err := fakeService.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fakeFixture.order.ID})
	if err != nil {
		t.Fatalf("queue fake order: %v", err)
	}

	lobProvider := &capturingFulfillmentProvider{providerName: FulfillmentProviderLob}
	lobService := NewFulfillmentService(store, lobProvider).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	lobQueued, err := lobService.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: lobFixture.order.ID})
	if err != nil {
		t.Fatalf("queue lob order: %v", err)
	}

	worker := NewFulfillmentWorker(store, lobProvider, FulfillmentWorkerOptions{
		Owner:         "lob-worker",
		LeaseDuration: time.Minute,
		BatchSize:     10,
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if result.Claimed != 1 || result.Submitted != 1 {
		t.Fatalf("result = %#v, want only Lob submission claimed", result)
	}
	if got := lobProvider.Count(); got != 1 {
		t.Fatalf("lob provider submissions = %d, want 1", got)
	}
	fakeSubmission, err := store.GetFulfillmentSubmission(ctx, fakeQueued.Submission.ID)
	if err != nil {
		t.Fatalf("get fake submission: %v", err)
	}
	if fakeSubmission.Status != domain.FulfillmentStatusPending ||
		fakeSubmission.AttemptCount != 0 ||
		fakeSubmission.LeaseOwner != "" ||
		fakeSubmission.LeaseExpiresAt != nil ||
		fakeSubmission.ProviderSubmissionID != "" {
		t.Fatalf("fake submission was touched by Lob worker = %#v", fakeSubmission)
	}
	lobSubmission, err := store.GetFulfillmentSubmission(ctx, lobQueued.Submission.ID)
	if err != nil {
		t.Fatalf("get lob submission: %v", err)
	}
	if lobSubmission.Status != domain.FulfillmentStatusSubmitted || lobSubmission.ProviderSubmissionID == "" {
		t.Fatalf("lob submission = %#v, want submitted", lobSubmission)
	}
}

func TestFulfillmentWorkerObservesRunOutcome(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createPaidFulfillmentFixture(t, store)
	provider := &retryableFulfillmentProvider{}
	service := NewFulfillmentService(store, provider)
	if _, err := service.QueuePaidLetter(ctx, fixture.letter.ID); err != nil {
		t.Fatalf("queue: %v", err)
	}

	var observed FulfillmentWorkerRunObservation
	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker-observed",
		LeaseDuration: time.Minute,
		BatchSize:     1,
		RetryPolicy: FulfillmentRetryPolicy{
			BaseDelay: time.Minute,
			MaxDelay:  time.Hour,
		},
		Observer: FulfillmentWorkerObserverFunc(func(_ context.Context, observation FulfillmentWorkerRunObservation) {
			observed = observation
		}),
	})
	worker.now = func() time.Time { return now }

	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if result.RetryScheduled != 1 || result.SubmitErrors != 1 {
		t.Fatalf("result = %#v, want retry and submit error counts", result)
	}
	if observed.Owner != "worker-observed" || observed.Result.RetryScheduled != 1 || observed.Result.SubmitErrors != 1 || observed.Error != "" {
		t.Fatalf("observation = %#v", observed)
	}
	if len(observed.Alerts) != 1 || observed.Alerts[0].Code != "fulfillment_submit_errors" || observed.Alerts[0].Count != 1 {
		t.Fatalf("alerts = %#v", observed.Alerts)
	}
	if !observed.StartedAt.Equal(now) || !observed.FinishedAt.Equal(now) {
		t.Fatalf("observation times = %s/%s, want %s", observed.StartedAt, observed.FinishedAt, now)
	}
}

func TestFulfillmentWorkerExhaustsRetryAttemptsForOperatorReview(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createPaidFulfillmentFixture(t, store)
	provider := &retryableFulfillmentProvider{}
	service := NewFulfillmentService(store, provider)
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	var observed FulfillmentWorkerRunObservation
	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker",
		LeaseDuration: time.Minute,
		BatchSize:     1,
		RetryPolicy: FulfillmentRetryPolicy{
			BaseDelay:   10 * time.Minute,
			MaxDelay:    time.Hour,
			MaxAttempts: 2,
		},
		Observer: FulfillmentWorkerObserverFunc(func(_ context.Context, observation FulfillmentWorkerRunObservation) {
			observed = observation
		}),
	})
	worker.now = func() time.Time { return now }

	first, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("first worker run: %v", err)
	}
	if first.RetryScheduled != 1 || first.RetryExhausted != 0 {
		t.Fatalf("first result = %#v", first)
	}
	now = now.Add(11 * time.Minute)
	second, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("second worker run: %v", err)
	}
	if second.RetryExhausted != 1 || second.RetryScheduled != 0 || second.SubmitErrors != 1 {
		t.Fatalf("second result = %#v", second)
	}
	if len(observed.Alerts) == 0 || observed.Alerts[0].Code != "fulfillment_retry_exhausted" || observed.Alerts[0].Severity != "page" {
		t.Fatalf("alerts = %#v", observed.Alerts)
	}
	got, err := store.GetFulfillmentSubmission(ctx, queued.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if got.Status != domain.FulfillmentStatusRetryExhausted || got.FailureCode != FulfillmentFailureRetryExhausted {
		t.Fatalf("exhausted submission = %#v", got)
	}
	if got.AttemptCount != 2 || got.NextAttemptAt != nil || got.LeaseOwner != "" || got.LeaseExpiresAt != nil {
		t.Fatalf("exhausted scheduling fields = %#v", got)
	}
	if !strings.Contains(got.FailureMessage, "2/2") {
		t.Fatalf("failure message = %q, want attempt count", got.FailureMessage)
	}
	letter, err := store.GetLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("get letter: %v", err)
	}
	if letter.State != domain.StateQueued {
		t.Fatalf("letter state = %s, want queued", letter.State)
	}
	now = now.Add(24 * time.Hour)
	third, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("third worker run: %v", err)
	}
	if third.Claimed != 0 {
		t.Fatalf("claimed exhausted submission = %d, want 0", third.Claimed)
	}
}

func TestFulfillmentWorkerInvalidConfigDoesNotClaimOrSchedule(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createPaidFulfillmentFixture(t, store)
	service := NewFulfillmentService(store, invalidConfigFulfillmentProvider{})
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	worker := NewFulfillmentWorker(store, invalidConfigFulfillmentProvider{}, FulfillmentWorkerOptions{
		Owner:         "worker",
		LeaseDuration: time.Minute,
		BatchSize:     1,
	})

	result, err := worker.RunOnce(ctx)
	if !errors.Is(err, ErrFulfillmentConfigurationInvalid) {
		t.Fatalf("worker error = %v, want ErrFulfillmentConfigurationInvalid", err)
	}
	if result != (FulfillmentWorkerResult{}) {
		t.Fatalf("result = %#v, want zero result", result)
	}
	got, err := store.GetFulfillmentSubmission(ctx, queued.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if got.Status != domain.FulfillmentStatusPending ||
		got.LeaseOwner != "" ||
		got.LeaseExpiresAt != nil ||
		got.AttemptCount != 0 ||
		got.LastAttemptAt != nil ||
		got.NextAttemptAt != nil {
		t.Fatalf("invalid config mutated submission = %#v", got)
	}
}

func TestFulfillmentWorkerSchedulesPendingRetryWithBackoff(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createPaidFulfillmentFixture(t, store)
	provider := &retryableFulfillmentProvider{}
	service := NewFulfillmentService(store, provider)
	queued, err := service.QueuePaidLetter(ctx, fixture.letter.ID)
	if err != nil {
		t.Fatalf("queue: %v", err)
	}

	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker",
		LeaseDuration: time.Minute,
		BatchSize:     1,
		RetryPolicy: FulfillmentRetryPolicy{
			BaseDelay: 10 * time.Minute,
			MaxDelay:  time.Hour,
		},
	})
	worker.now = func() time.Time { return now }

	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if result.Claimed != 1 || result.RetryScheduled != 1 {
		t.Fatalf("result = %#v", result)
	}
	got, err := store.GetFulfillmentSubmission(ctx, queued.ID)
	if err != nil {
		t.Fatalf("get submission: %v", err)
	}
	if got.AttemptCount != 1 || got.NextAttemptAt == nil || !got.NextAttemptAt.Equal(now.Add(10*time.Minute)) {
		t.Fatalf("scheduled submission = %#v", got)
	}
	if got.LastAttemptAt == nil || !got.LastAttemptAt.Equal(now) {
		t.Fatalf("last attempt at = %v, want %v", got.LastAttemptAt, now)
	}

	second, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run before due: %v", err)
	}
	if second.Claimed != 0 {
		t.Fatalf("claimed before due = %d, want 0", second.Claimed)
	}

	now = now.Add(11 * time.Minute)
	third, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run after due: %v", err)
	}
	if third.Claimed != 1 || third.RetryScheduled != 1 {
		t.Fatalf("after due result = %#v", third)
	}
	got, err = store.GetFulfillmentSubmission(ctx, queued.ID)
	if err != nil {
		t.Fatalf("get submission after retry: %v", err)
	}
	if got.AttemptCount != 2 || got.NextAttemptAt == nil || !got.NextAttemptAt.Equal(now.Add(20*time.Minute)) {
		t.Fatalf("second scheduled submission = %#v", got)
	}
}

func TestFulfillmentWorkerDoesNotAutoRetrySubmissionUnknown(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	store := memory.NewStoreWithClock(func() time.Time { return now })
	fixture := createPaidOrderFulfillmentFixture(t, store, "fake")
	provider := &countingFailingFulfillmentProvider{}
	service := NewFulfillmentService(store, provider).
		WithAddressValidationService(NewAddressValidationService(store, nil))
	if _, err := service.QueuePaidOrder(ctx, FulfillmentQueuePaidOrderRequest{OrderID: fixture.order.ID}); err != nil {
		t.Fatalf("queue: %v", err)
	}
	worker := NewFulfillmentWorker(store, provider, FulfillmentWorkerOptions{
		Owner:         "worker",
		LeaseDuration: time.Minute,
		BatchSize:     1,
	})
	worker.now = func() time.Time { return now }

	result, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run: %v", err)
	}
	if result.Unknown != 1 {
		t.Fatalf("result = %#v, want one unknown", result)
	}
	now = now.Add(24 * time.Hour)
	second, err := worker.RunOnce(ctx)
	if err != nil {
		t.Fatalf("worker run again: %v", err)
	}
	if second.Claimed != 0 {
		t.Fatalf("claimed unknown submission = %d, want 0", second.Claimed)
	}
	if got := provider.Count(); got != 1 {
		t.Fatalf("provider submissions = %d, want 1", got)
	}
}

type paidFulfillmentFixture struct {
	user     domain.User
	letter   domain.Letter
	artifact domain.RenderedArtifact
	intent   domain.PaymentIntent
}

type paidOrderFulfillmentFixture struct {
	paidFulfillmentFixture
	order               domain.MailOrder
	attempt             domain.PaymentAttempt
	recipientValidation domain.AddressValidation
	returnValidation    domain.AddressValidation
}

func createPaidOrderFulfillmentFixture(t *testing.T, store storage.Store, paymentProvider string) paidOrderFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	address := domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201")
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validationService := NewAddressValidationService(store, nil)
	recipientValidation := approveFulfillmentAddressValidation(t, validationService, user.ID, domain.AddressValidationPurposeRecipient, "Grace", address)
	returnAddress := domain.NewAddress("987 RETURN RD\nARLINGTON, VA 22201")
	returnValidation := approveFulfillmentAddressValidation(t, validationService, user.ID, domain.AddressValidationPurposeReturn, "Ada", returnAddress)
	returnApproval, err := store.GetAddressValidationApprovalByValidation(ctx, returnValidation.ID)
	if err != nil {
		t.Fatalf("get return approval: %v", err)
	}
	storedReturn := domain.NewReturnAddress(user.ID, "Ada", returnAddress, "US")
	storedReturn.ApplyReturnAddressValidationApproval(returnApproval.ID, returnValidation.ID)
	if _, err := store.SaveReturnAddress(ctx, storedReturn); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	base := createPaidFulfillmentFixtureForUser(t, store, user, address, recipientValidation.ID)
	order := domain.NewMailOrder(user.ID, base.letter.ID, base.artifact.ID, "order-paid-order-"+string(base.letter.ID))
	order.Currency = base.intent.Currency
	order.AmountCents = base.intent.AmountCents
	order.ArtifactHash = base.artifact.ContentHash
	order.PageCount = base.artifact.CustomerPageCount()
	order.ReturnName = "Ada"
	order.ReturnAddress = returnAddress
	order.RecipientAddressValidationID = recipientValidation.ID
	order.ReturnAddressValidationID = returnValidation.ID
	order, err = store.CreateMailOrder(ctx, order)
	if err != nil {
		t.Fatalf("create mail order: %v", err)
	}
	attempt := domain.NewPaymentAttempt(user.ID, order.ID, 1, "attempt-paid-order-"+string(base.letter.ID))
	attempt.Provider = paymentProvider
	attempt.ProviderIntentID = base.intent.ProviderIntentID
	attempt.ProviderCheckoutSessionID = base.intent.ProviderCheckoutSessionID
	attempt.ProviderPaymentIntentID = base.intent.ProviderPaymentIntentID
	attempt.Status = domain.PaymentAttemptPaid
	attempt.Currency = base.intent.Currency
	attempt.AmountCents = base.intent.AmountCents
	attempt, err = store.CreatePaymentAttempt(ctx, attempt)
	if err != nil {
		t.Fatalf("create payment attempt: %v", err)
	}
	order, err = store.UpdateMailOrderPaymentState(ctx, order.ID, domain.MailOrderPaid, attempt.ID, attempt.ID)
	if err != nil {
		t.Fatalf("mark order paid: %v", err)
	}
	return paidOrderFulfillmentFixture{
		paidFulfillmentFixture: base,
		order:                  order,
		attempt:                attempt,
		recipientValidation:    recipientValidation,
		returnValidation:       returnValidation,
	}
}

func createPaidFulfillmentFixture(t *testing.T, store storage.Store) paidFulfillmentFixture {
	return createPaidFulfillmentFixtureWithAddress(t, store, domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201"))
}

func createPaidFulfillmentFixtureWithAddress(t *testing.T, store storage.Store, address domain.Address) paidFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	return createPaidFulfillmentFixtureForUser(t, store, user, address, "")
}

func createPaidFulfillmentFixtureForUser(t *testing.T, store storage.Store, user domain.User, address domain.Address, validationID domain.AddressValidationID) paidFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	letter := domain.NewLetterDraft("Ada", "Grace", address, "Hello from fulfillment.")
	letter.UserID = user.ID
	letter.State = domain.StatePaymentAuthorized
	letter.RecipientAddressValidationID = validationID
	letter, err := store.SaveLetter(ctx, letter)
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
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-fulfillment-"+string(letter.ID))
	intent.Provider = "fake"
	intent.ProviderIntentID = "pi_fake_fulfillment_" + string(letter.ID)
	intent.ProviderPaymentIntentID = "pi_fake_fulfillment_" + string(letter.ID)
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.CustomerPageCount()
	intent, err = store.CreatePaymentIntent(ctx, intent)
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}
	return paidFulfillmentFixture{
		user:     user,
		letter:   letter,
		artifact: artifact,
		intent:   intent,
	}
}

func approveFulfillmentAddressValidation(t *testing.T, service *AddressValidationService, userID domain.UserID, purpose domain.AddressValidationPurpose, name string, address domain.Address) domain.AddressValidation {
	t.Helper()
	validation, err := service.ValidateAddress(context.Background(), AddressValidationInput{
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

func containsString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

type failingFulfillmentProvider struct{}

func (failingFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (failingFulfillmentProvider) SubmitLetter(context.Context, FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	return FulfillmentProviderSubmission{}, errors.New("provider unavailable")
}

func (failingFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

type invalidConfigFulfillmentProvider struct{}

func (invalidConfigFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (invalidConfigFulfillmentProvider) ValidateSubmitConfig() error {
	return ErrFulfillmentConfigurationInvalid
}

func (invalidConfigFulfillmentProvider) SubmitLetter(context.Context, FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	panic("SubmitLetter should not be called when config validation fails")
}

func (invalidConfigFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

type retryableFulfillmentProvider struct {
	mu    sync.Mutex
	count int
}

func (p *retryableFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (p *retryableFulfillmentProvider) SubmitLetter(context.Context, FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	p.mu.Lock()
	p.count++
	p.mu.Unlock()
	return FulfillmentProviderSubmission{}, storage.ErrInvalidArgument
}

func (p *retryableFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

func (p *retryableFulfillmentProvider) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

type blockingFulfillmentProvider struct {
	startedOnce sync.Once
	started     chan struct{}
	release     chan struct{}
	mu          sync.Mutex
	count       int
}

func newBlockingFulfillmentProvider() *blockingFulfillmentProvider {
	return &blockingFulfillmentProvider{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
}

func (p *blockingFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (p *blockingFulfillmentProvider) SubmitLetter(context.Context, FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	p.mu.Lock()
	p.count++
	p.mu.Unlock()
	p.startedOnce.Do(func() { close(p.started) })
	<-p.release
	return FulfillmentProviderSubmission{
		ProviderSubmissionID: "ltr_fake_blocking",
		Status:               domain.FulfillmentStatusSubmitted,
	}, nil
}

func (p *blockingFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

func (p *blockingFulfillmentProvider) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

type countingFailingFulfillmentProvider struct {
	mu    sync.Mutex
	count int
}

func (p *countingFailingFulfillmentProvider) ProviderName() string {
	return FulfillmentProviderFake
}

func (p *countingFailingFulfillmentProvider) SubmitLetter(context.Context, FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	p.mu.Lock()
	p.count++
	p.mu.Unlock()
	return FulfillmentProviderSubmission{}, errors.New("provider unavailable")
}

func (p *countingFailingFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

func (p *countingFailingFulfillmentProvider) Count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.count
}

type capturingFulfillmentProvider struct {
	providerName string
	request      FulfillmentRequest
	count        int
}

func (p *capturingFulfillmentProvider) ProviderName() string {
	if p.providerName != "" {
		return p.providerName
	}
	return FulfillmentProviderFake
}

func (p *capturingFulfillmentProvider) SubmitLetter(_ context.Context, request FulfillmentRequest) (FulfillmentProviderSubmission, error) {
	p.request = request
	p.count++
	return FulfillmentProviderSubmission{
		ProviderSubmissionID: "ltr_capture",
		Status:               domain.FulfillmentStatusSubmitted,
	}, nil
}

func (p *capturingFulfillmentProvider) ParseWebhook(context.Context, []byte, Header) (FulfillmentProviderEvent, error) {
	return FulfillmentProviderEvent{}, ErrWebhookEventUnsupported
}

func (p *capturingFulfillmentProvider) Count() int {
	return p.count
}
