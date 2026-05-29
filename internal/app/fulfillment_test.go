package app

import (
	"context"
	"errors"
	"testing"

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

type paidFulfillmentFixture struct {
	user     domain.User
	letter   domain.Letter
	artifact domain.RenderedArtifact
	intent   domain.PaymentIntent
}

func createPaidFulfillmentFixture(t *testing.T, store storage.Store) paidFulfillmentFixture {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St\nArlington, VA 22201"), "Hello from fulfillment.")
	letter.UserID = user.ID
	letter.State = domain.StatePaymentAuthorized
	letter, err = store.SaveLetter(ctx, letter)
	if err != nil {
		t.Fatalf("save letter: %v", err)
	}
	pdf := render.RenderPDFLetter(letter, render.PDFOptions{})
	artifact, err := store.CreateRenderedArtifact(ctx, domain.NewRenderedArtifact(
		letter,
		pdf.Format,
		pdf.ContentHash,
		pdf.PageCount,
		pdf.Content,
		render.PreviewLines(pdf, 6),
	))
	if err != nil {
		t.Fatalf("create artifact: %v", err)
	}
	intent := domain.NewPaymentIntent(user.ID, letter.ID, artifact.ID, "checkout-fulfillment")
	intent.Provider = "fake"
	intent.ProviderIntentID = "pi_fake_fulfillment"
	intent.ProviderPaymentIntentID = "pi_fake_fulfillment"
	intent.Status = domain.PaymentIntentSucceeded
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.PageCount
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
