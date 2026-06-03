package app

import (
	"context"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestPaymentWebhookServiceUpdatesIntentAndAuthorizesLetter(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from webhook land.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	result, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_000001",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("ingest webhook: %v", err)
	}

	if result.PaymentIntent.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("payment status = %s, want %s", result.PaymentIntent.Status, domain.PaymentIntentSucceeded)
	}
	if result.Letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", result.Letter.State, domain.StatePaymentAuthorized)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, result.PaymentIntent.LetterID, result.PaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get dual-write order: %v", err)
	}
	if order.Status != domain.MailOrderPaid || order.PaidAttemptID == "" {
		t.Fatalf("dual-write order = %#v", order)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list dual-write attempts: %v", err)
	}
	if len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptPaid || attempts[0].ID != order.PaidAttemptID {
		t.Fatalf("dual-write attempts = %#v, order = %#v", attempts, order)
	}

	events, err := store.ListMailEvents(ctx, result.Letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 1 || events[0].ToState != domain.StatePaymentAuthorized {
		t.Fatalf("events = %#v, want payment authorized event", events)
	}
}

func TestPaymentWebhookServiceIsIdempotentForDuplicateProviderEvents(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello twice.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	event := PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_000001",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	}
	first, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("first webhook: %v", err)
	}
	second, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("second webhook: %v", err)
	}

	if !second.Duplicate {
		t.Fatal("second webhook should be marked duplicate")
	}
	if second.Event.ID != first.Event.ID {
		t.Fatalf("duplicate event id = %s, want %s", second.Event.ID, first.Event.ID)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, first.PaymentIntent.LetterID, first.PaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get duplicate dual-write order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list duplicate dual-write attempts: %v", err)
	}
	if len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptPaid {
		t.Fatalf("duplicate dual-write attempts = %#v", attempts)
	}

	events, err := store.ListMailEvents(ctx, first.Letter.ID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 1 {
		t.Fatalf("mail event count = %d, want 1", len(events))
	}
}

func TestPaymentWebhookServiceQueuesFulfillmentAfterPaidWebhook(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	review, webhooks := createFulfillmentReadyWebhookCheckout(t, store)

	result, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_paid_queue",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("ingest paid webhook: %v", err)
	}

	if result.PaymentIntent.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("payment status = %s, want succeeded", result.PaymentIntent.Status)
	}
	if !result.Fulfillment.Created || result.Fulfillment.Submission.ID == "" {
		t.Fatalf("fulfillment result = %#v, want created submission", result.Fulfillment)
	}
	if result.Fulfillment.Submission.Status != domain.FulfillmentStatusPending || result.Fulfillment.Submission.Provider != FulfillmentProviderFake {
		t.Fatalf("submission = %#v", result.Fulfillment.Submission)
	}
	if result.Letter.State != domain.StateQueued {
		t.Fatalf("result letter state = %s, want queued", result.Letter.State)
	}

	submission, err := store.GetFulfillmentSubmissionByLetter(ctx, result.PaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get fulfillment submission: %v", err)
	}
	if submission.ID != result.Fulfillment.Submission.ID || submission.PaymentIntentID != review.StoredPaymentIntent.ID {
		t.Fatalf("stored submission = %#v, result = %#v", submission, result.Fulfillment.Submission)
	}

	order, err := store.GetMailOrderByArtifact(ctx, result.PaymentIntent.UserID, result.PaymentIntent.LetterID, result.PaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get mail order: %v", err)
	}
	if order.Status != domain.MailOrderPaid || order.PaidAttemptID == "" {
		t.Fatalf("order = %#v, want paid order", order)
	}
}

func TestPaymentWebhookServiceDuplicatePaidWebhookReusesFulfillmentSubmission(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	review, webhooks := createFulfillmentReadyWebhookCheckout(t, store)
	event := PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_duplicate_queue",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	}

	first, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("first webhook: %v", err)
	}
	second, err := webhooks.Ingest(ctx, event)
	if err != nil {
		t.Fatalf("duplicate webhook: %v", err)
	}

	if !second.Duplicate {
		t.Fatal("second webhook should be marked duplicate")
	}
	if !first.Fulfillment.Created {
		t.Fatalf("first fulfillment = %#v, want created", first.Fulfillment)
	}
	if second.Fulfillment.Created {
		t.Fatalf("duplicate fulfillment = %#v, want existing submission", second.Fulfillment)
	}
	if second.Fulfillment.Submission.ID != first.Fulfillment.Submission.ID {
		t.Fatalf("duplicate submission = %s, want %s", second.Fulfillment.Submission.ID, first.Fulfillment.Submission.ID)
	}
	assertOneActiveFulfillmentSubmission(t, ctx, store, first.Fulfillment.Submission.ID)

	events, err := store.ListMailEvents(ctx, first.PaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(events) != 2 {
		t.Fatalf("mail event count = %d, want payment authorized and fulfillment queued", len(events))
	}
}

func TestPaymentWebhookServiceSeparatePaidWebhookReusesFulfillmentSubmission(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	review, webhooks := createFulfillmentReadyWebhookCheckout(t, store)

	checkoutComplete, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_checkout_paid",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "checkout.session.completed",
		Status:           PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("checkout completion webhook: %v", err)
	}
	paymentSucceeded, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:         "fake",
		ProviderEventID:  "evt_fake_payment_paid",
		ProviderIntentID: review.PaymentIntent.ID,
		EventType:        "payment_intent.succeeded",
		Status:           PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("payment succeeded webhook: %v", err)
	}

	if !checkoutComplete.Fulfillment.Created {
		t.Fatalf("checkout fulfillment = %#v, want created", checkoutComplete.Fulfillment)
	}
	if paymentSucceeded.Fulfillment.Created {
		t.Fatalf("payment fulfillment = %#v, want existing submission", paymentSucceeded.Fulfillment)
	}
	if paymentSucceeded.Fulfillment.Submission.ID != checkoutComplete.Fulfillment.Submission.ID {
		t.Fatalf("payment submission = %s, want %s", paymentSucceeded.Fulfillment.Submission.ID, checkoutComplete.Fulfillment.Submission.ID)
	}
	assertOneActiveFulfillmentSubmission(t, ctx, store, checkoutComplete.Fulfillment.Submission.ID)
}

func TestPaymentWebhookServiceIngestsSignedStripePayload(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(
		store,
		DefaultPricingPolicy(),
		NewFakePaymentProviderFor(PaymentProviderStripe, "pi_stripe_fake"),
	)
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello with a Stripe-shaped webhook.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	payload := []byte(`{"id":"evt_stripe_000001","type":"payment_intent.succeeded","data":{"object":{"id":"` + review.PaymentIntent.ID + `","status":"succeeded"}}}`)
	now := time.Unix(1_700_000_000, 0)
	decoder := StripeWebhookDecoder{
		Verifier: StripeWebhookVerifier{
			Secret: "whsec_test",
			Now:    func() time.Time { return now },
		},
	}

	result, err := webhooks.IngestPayload(ctx, payload, NewStripeSignatureHeader("whsec_test", now, payload), decoder)
	if err != nil {
		t.Fatalf("ingest stripe payload: %v", err)
	}
	if result.PaymentIntent.Provider != PaymentProviderStripe {
		t.Fatalf("provider = %q, want %q", result.PaymentIntent.Provider, PaymentProviderStripe)
	}
	if result.PaymentIntent.Status != domain.PaymentIntentSucceeded {
		t.Fatalf("status = %s, want %s", result.PaymentIntent.Status, domain.PaymentIntentSucceeded)
	}
	if result.Letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", result.Letter.State, domain.StatePaymentAuthorized)
	}
}

func TestPaymentWebhookServiceLinksStripeCheckoutSessionToPaymentIntentEvents(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(
		store,
		DefaultPricingPolicy(),
		staticCheckoutSessionProvider{checkoutSessionID: "cs_test_123"},
	)
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello through hosted Checkout.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	if review.StoredPaymentIntent.ProviderPaymentIntentID != "" {
		t.Fatalf("stored payment intent id = %q, want empty before Checkout completes", review.StoredPaymentIntent.ProviderPaymentIntentID)
	}

	completed, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:                  PaymentProviderStripe,
		ProviderEventID:           "evt_checkout_complete",
		ProviderIntentID:          "cs_test_123",
		ProviderCheckoutSessionID: "cs_test_123",
		ProviderPaymentIntentID:   "pi_test_456",
		EventType:                 "checkout.session.completed",
		Status:                    PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("ingest checkout completion: %v", err)
	}
	if completed.PaymentIntent.ProviderPaymentIntentID != "pi_test_456" {
		t.Fatalf("provider payment intent id = %q", completed.PaymentIntent.ProviderPaymentIntentID)
	}
	if completed.Letter.State != domain.StatePaymentAuthorized {
		t.Fatalf("letter state = %s, want %s", completed.Letter.State, domain.StatePaymentAuthorized)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, completed.PaymentIntent.LetterID, completed.PaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get checkout session order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list checkout session attempts: %v", err)
	}
	if order.Status != domain.MailOrderPaid || len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptPaid || attempts[0].ProviderPaymentIntentID != "pi_test_456" {
		t.Fatalf("checkout session dual-write order = %#v attempts = %#v", order, attempts)
	}

	followup, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:                PaymentProviderStripe,
		ProviderEventID:         "evt_payment_succeeded",
		ProviderIntentID:        "pi_test_456",
		ProviderPaymentIntentID: "pi_test_456",
		EventType:               "payment_intent.succeeded",
		Status:                  PaymentIntentSucceeded,
	})
	if err != nil {
		t.Fatalf("ingest payment intent followup: %v", err)
	}
	if followup.PaymentIntent.ID != review.StoredPaymentIntent.ID {
		t.Fatalf("payment intent id = %s, want %s", followup.PaymentIntent.ID, review.StoredPaymentIntent.ID)
	}

	mailEvents, err := store.ListMailEvents(ctx, review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("list mail events: %v", err)
	}
	if len(mailEvents) != 1 {
		t.Fatalf("mail event count = %d, want 1", len(mailEvents))
	}
}

func TestPaymentWebhookServiceMarksCheckoutSessionExpiredAttempt(t *testing.T) {
	store := memory.NewStore()
	checkout := NewPersistentCheckoutService(
		store,
		DefaultPricingPolicy(),
		staticCheckoutSessionProvider{checkoutSessionID: "cs_test_expired"},
	)
	webhooks := NewPaymentWebhookService(store)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello through an expired hosted Checkout.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}

	result, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:                  PaymentProviderStripe,
		ProviderEventID:           "evt_checkout_expired",
		ProviderIntentID:          "cs_test_expired",
		ProviderCheckoutSessionID: "cs_test_expired",
		EventType:                 "checkout.session.expired",
		Status:                    PaymentIntentCanceled,
	})
	if err != nil {
		t.Fatalf("ingest checkout expiration: %v", err)
	}
	if result.PaymentIntent.Status != domain.PaymentIntentCanceled {
		t.Fatalf("legacy payment status = %s, want canceled", result.PaymentIntent.Status)
	}

	order, err := store.GetMailOrderByArtifact(ctx, user.ID, review.StoredPaymentIntent.LetterID, review.StoredPaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get expired order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list expired attempts: %v", err)
	}
	if order.Status != domain.MailOrderPaymentRequired || order.PaidAttemptID != "" {
		t.Fatalf("expired order = %#v", order)
	}
	if len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptExpired || attempts[0].ExpiredAt.IsZero() {
		t.Fatalf("expired attempt = %#v", attempts)
	}
	again, err := webhooks.Ingest(ctx, PaymentWebhookEvent{
		Provider:                  PaymentProviderStripe,
		ProviderEventID:           "evt_checkout_expired",
		ProviderIntentID:          "cs_test_expired",
		ProviderCheckoutSessionID: "cs_test_expired",
		EventType:                 "checkout.session.expired",
		Status:                    PaymentIntentCanceled,
	})
	if err != nil {
		t.Fatalf("ingest duplicate checkout expiration: %v", err)
	}
	if !again.Duplicate {
		t.Fatal("duplicate checkout expiration should be marked duplicate")
	}
	attempts, err = store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list duplicate expired attempts: %v", err)
	}
	if len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptExpired {
		t.Fatalf("duplicate expired attempt = %#v", attempts)
	}
}

type staticCheckoutSessionProvider struct {
	checkoutSessionID string
	paymentIntentID   string
}

func (p staticCheckoutSessionProvider) CreatePaymentIntent(_ context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	return PaymentIntent{
		ID:                        p.checkoutSessionID,
		Provider:                  PaymentProviderStripe,
		ProviderCheckoutSessionID: p.checkoutSessionID,
		ProviderPaymentIntentID:   p.paymentIntentID,
		CheckoutURL:               "https://checkout.stripe.com/c/pay/" + p.checkoutSessionID,
		Amount:                    request.Amount,
		Status:                    PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}

func createFulfillmentReadyWebhookCheckout(t *testing.T, store *memory.Store) (CheckoutReview, *PaymentWebhookService) {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	validation := NewAddressValidationService(store, nil)
	recipientAddress := domain.NewAddress("123 MAIN ST\nARLINGTON, VA 22201")
	approveFulfillmentAddressValidation(t, validation, user.ID, domain.AddressValidationPurposeRecipient, "Grace", recipientAddress)
	returnAddress := domain.NewAddress("987 RETURN RD\nARLINGTON, VA 22201")
	returnValidation := approveFulfillmentAddressValidation(t, validation, user.ID, domain.AddressValidationPurposeReturn, "Ada", returnAddress)
	returnApproval, err := store.GetAddressValidationApprovalByValidation(ctx, returnValidation.ID)
	if err != nil {
		t.Fatalf("get return approval: %v", err)
	}
	storedReturn := domain.NewReturnAddress(user.ID, "Ada", returnAddress, "US")
	storedReturn.ApplyReturnAddressValidationApproval(returnApproval.ID, returnValidation.ID)
	if _, err := store.SaveReturnAddress(ctx, storedReturn); err != nil {
		t.Fatalf("save return address: %v", err)
	}

	checkout := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithAddressValidationService(validation)
	review, err := checkout.CreatePaymentIntentForUser(ctx, user.ID, "checkout-ready-for-fulfillment", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 MAIN ST\nARLINGTON, VA 22201",
		Body:     "Hello from a fulfillment-ready webhook checkout.",
	})
	if err != nil {
		t.Fatalf("checkout: %v", err)
	}
	fulfillment := NewFulfillmentService(store, NewFakeFulfillmentProvider()).
		WithAddressValidationService(validation)
	webhooks := NewPaymentWebhookService(store).WithFulfillmentService(fulfillment)
	return review, webhooks
}

func assertOneActiveFulfillmentSubmission(t *testing.T, ctx context.Context, store *memory.Store, wantID domain.FulfillmentSubmissionID) {
	t.Helper()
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
	if len(active) != 1 || active[0].ID != wantID {
		t.Fatalf("active submissions = %#v, want only %s", active, wantID)
	}
}
