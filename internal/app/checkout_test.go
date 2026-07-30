package app

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestCheckoutServiceCreatesFakePaymentIntentFromRenderedArtifact(t *testing.T) {
	service := NewCheckoutService(DefaultPricingPolicy(), NewFakePaymentProvider())

	review, err := service.CreatePaymentIntent(context.Background(), DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     strings.Repeat("hello from the terminal ", 200),
	})
	if err != nil {
		t.Fatalf("create payment intent: %v", err)
	}

	if review.PaymentIntent.ID != "pi_fake_000001" {
		t.Fatalf("payment intent id = %q", review.PaymentIntent.ID)
	}
	if review.PaymentIntent.Amount.Cents != review.Quote.Total.Cents {
		t.Fatalf("payment amount = %d, quote = %d", review.PaymentIntent.Amount.Cents, review.Quote.Total.Cents)
	}
	if review.PaymentIntent.ArtifactHash != review.Preview.Artifact.ContentHash {
		t.Fatalf("intent artifact hash = %q, preview hash = %q", review.PaymentIntent.ArtifactHash, review.Preview.Artifact.ContentHash)
	}
	if review.PaymentIntent.Status != PaymentIntentRequiresConfirmation {
		t.Fatalf("payment status = %q", review.PaymentIntent.Status)
	}
}

func TestBuildSendReviewPricesWrittenPagesNotMailpiecePages(t *testing.T) {
	review := BuildSendReview(DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "A one-page customer letter.",
	}, DefaultPricingPolicy())

	if review.Preview.Artifact.PageCount != 2 || review.Preview.Artifact.WrittenPageCount != 1 {
		t.Fatalf("artifact page counts = mailpiece %d written %d, want 2/1", review.Preview.Artifact.PageCount, review.Preview.Artifact.WrittenPageCount)
	}
	if review.Quote.PageCount != 1 || review.Quote.Total.Cents != 299 {
		t.Fatalf("quote = %#v, want one written page at $2.99", review.Quote)
	}
}

func TestCheckoutServiceRejectsIncompleteDraft(t *testing.T) {
	service := NewCheckoutService(DefaultPricingPolicy(), NewFakePaymentProvider())

	_, err := service.CreatePaymentIntent(context.Background(), DraftInput{})
	if !errors.Is(err, ErrIncompleteDraft) {
		t.Fatalf("error = %v, want ErrIncompleteDraft", err)
	}
}

func TestCheckoutServicePersistsPaymentIntentIdempotently(t *testing.T) {
	store := memory.NewStore()
	payments := NewFakePaymentProvider()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), payments)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from a durable checkout.",
	}

	first, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	if err != nil {
		t.Fatalf("create first payment intent: %v", err)
	}
	if first.StoredPaymentIntent.ID == "" {
		t.Fatal("stored payment intent id should be assigned")
	}
	if first.StoredPaymentIntent.LetterID == "" || first.StoredPaymentIntent.ArtifactID == "" {
		t.Fatal("payment intent should reference saved letter and artifact")
	}
	if first.StoredPaymentIntent.ProviderIntentID != "pi_fake_000001" {
		t.Fatalf("provider intent id = %q", first.StoredPaymentIntent.ProviderIntentID)
	}
	if first.StoredPaymentIntent.ProviderPaymentIntentID != "pi_fake_000001" {
		t.Fatalf("provider payment intent id = %q", first.StoredPaymentIntent.ProviderPaymentIntentID)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, first.StoredPaymentIntent.LetterID, first.StoredPaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get dual-write order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list dual-write attempts: %v", err)
	}
	if len(attempts) != 1 || attempts[0].ProviderIntentID != "pi_fake_000001" || attempts[0].Status != domain.PaymentAttemptOpen {
		t.Fatalf("dual-write attempts = %#v", attempts)
	}

	second, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	if err != nil {
		t.Fatalf("create second payment intent: %v", err)
	}
	if second.StoredPaymentIntent.ID != first.StoredPaymentIntent.ID {
		t.Fatalf("second stored intent = %s, want %s", second.StoredPaymentIntent.ID, first.StoredPaymentIntent.ID)
	}
	if second.PaymentIntent.ID != "pi_fake_000001" {
		t.Fatalf("second provider intent = %s, want pi_fake_000001", second.PaymentIntent.ID)
	}

	got, err := store.GetPaymentIntentByIdempotencyKey(ctx, user.ID, "checkout-key")
	if err != nil {
		t.Fatalf("get payment intent by idempotency key: %v", err)
	}
	if got.ID != first.StoredPaymentIntent.ID {
		t.Fatalf("stored id = %s, want %s", got.ID, first.StoredPaymentIntent.ID)
	}
}

func TestCheckoutServiceRequiresApprovedRecipientAddress(t *testing.T) {
	store := memory.NewStore()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	validationService := NewAddressValidationService(store, nil)
	service.WithAddressValidationService(validationService)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	approveCheckoutReturnAddress(t, ctx, store, validationService, user.ID)
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Deliverable St\nArlington, VA 22201",
		Body:     "Hello from a gated checkout.",
	}

	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateMissing)

	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, input.ToName, domain.NewAddress(input.Address), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateUnapproved)

	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateStale)

	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatalf("approved validation missing canonical address: %#v", validation)
	}
	canonicalInput := input
	canonicalInput.ToName = canonical.Name
	canonicalInput.Address = canonical.Address.String()
	review, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", canonicalInput)
	if err != nil {
		t.Fatalf("create checkout with canonical address after approval: %v", err)
	}
	if !review.RecipientAddressValidation.Ready || review.RecipientAddressValidation.ValidationID != validation.ID {
		t.Fatalf("recipient validation view = %#v", review.RecipientAddressValidation)
	}
	if review.Preview.DisplayAddressBlock() != canonical.Address.String() {
		t.Fatalf("preview address = %q, want canonical %q", review.Preview.DisplayAddressBlock(), canonical.Address.String())
	}
	letter, err := store.GetLetter(ctx, review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get checkout letter: %v", err)
	}
	if letter.ToAddress.String() != canonical.Address.String() {
		t.Fatalf("letter address = %q, want canonical %q", letter.ToAddress.String(), canonical.Address.String())
	}
	if letter.RecipientAddressValidationID != validation.ID {
		t.Fatalf("letter recipient validation id = %s, want %s", letter.RecipientAddressValidationID, validation.ID)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, review.StoredPaymentIntent.LetterID, review.StoredPaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get checkout order: %v", err)
	}
	if order.RecipientAddressValidationID != validation.ID {
		t.Fatalf("order recipient validation id = %s, want %s", order.RecipientAddressValidationID, validation.ID)
	}
	if order.ReturnAddressValidationID == "" {
		t.Fatal("order should snapshot return address validation id")
	}

	staleInput := input
	staleInput.Address = "124 Deliverable St\nArlington, VA 22201"
	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key-2", staleInput)
	assertAddressGateError(t, err, AddressValidationGateStale)
}

func TestCheckoutServiceUsesCanonicalCorrectedRecipientAddress(t *testing.T) {
	store := memory.NewStore()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	validationService := NewAddressValidationService(store, nil)
	service.WithAddressValidationService(validationService)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	approveCheckoutReturnAddress(t, ctx, store, validationService, user.ID)
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Needs-Correction St\nArlington, VA 22201",
		Body:     "Canonical corrections should be rendered and paid.",
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, input.ToName, domain.NewAddress(input.Address), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}

	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-canonical-original", input)
	assertAddressGateError(t, err, AddressValidationGateStale)

	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatalf("approved validation missing canonical address: %#v", validation)
	}
	canonicalInput := input
	canonicalInput.ToName = canonical.Name
	canonicalInput.Address = canonical.Address.String()
	review, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-canonical", canonicalInput)
	if err != nil {
		t.Fatalf("create checkout with canonical correction: %v", err)
	}
	if review.Preview.DisplayAddressBlock() != canonical.Address.String() {
		t.Fatalf("preview address = %q, want canonical %q", review.Preview.DisplayAddressBlock(), canonical.Address.String())
	}
	if review.Artifact.ContentHash != review.Preview.Artifact.ContentHash {
		t.Fatalf("artifact hash = %q, preview hash = %q", review.Artifact.ContentHash, review.Preview.Artifact.ContentHash)
	}
	letter, err := store.GetLetter(ctx, review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get checkout letter: %v", err)
	}
	if letter.ToName != canonical.Name || letter.ToAddress.String() != canonical.Address.String() {
		t.Fatalf("letter recipient = %q %q, want canonical %q %q", letter.ToName, letter.ToAddress.String(), canonical.Name, canonical.Address.String())
	}
	if letter.RecipientAddressValidationID != validation.ID {
		t.Fatalf("letter validation id = %s, want %s", letter.RecipientAddressValidationID, validation.ID)
	}
}

func TestCheckoutServiceRequiresApprovedReturnAddress(t *testing.T) {
	store := memory.NewStore()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	validationService := NewAddressValidationService(store, nil)
	service.WithAddressValidationService(validationService)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Deliverable St\nArlington, VA 22201",
		Body:     "Checkout should require a validated sender profile.",
	}
	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, input.ToName, domain.NewAddress(input.Address), "US")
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
	input.ToName = canonical.Name
	input.Address = canonical.Address.String()

	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateMissing)
}

func approveCheckoutReturnAddress(t *testing.T, ctx context.Context, store storage.Store, validationService *AddressValidationService, userID domain.UserID) domain.AddressValidation {
	t.Helper()
	returnAddresses := NewReturnAddressService(store, validationService)
	if _, err := returnAddresses.SaveReturnAddress(ctx, userID, ReturnAddressInput{
		Name:    "Ada",
		Address: "987 Return Rd\nArlington, VA 22201",
		Country: "US",
	}); err != nil {
		t.Fatalf("save return address: %v", err)
	}
	review, err := returnAddresses.ValidateReturnAddressForReview(ctx, userID)
	if err != nil {
		t.Fatalf("validate return address: %v", err)
	}
	approved, err := returnAddresses.ApproveReturnAddressValidationForReview(ctx, userID, review.Validation.ValidationID)
	if err != nil {
		t.Fatalf("approve return address: %v", err)
	}
	validation, err := store.GetAddressValidation(ctx, approved.ReturnAddress.AddressValidationID)
	if err != nil {
		t.Fatalf("get approved return validation: %v", err)
	}
	return validation
}

func TestCheckoutServiceRejectsProviderUnavailableRecipientValidation(t *testing.T) {
	store := memory.NewStore()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	validationService := NewAddressValidationService(store, nil)
	service.WithAddressValidationService(validationService)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Provider-Error St\nArlington, VA 22201",
		Body:     "Provider unavailable should fail closed at checkout.",
	}
	if _, err := validationService.ValidateRecipientAddress(ctx, user.ID, input.ToName, domain.NewAddress(input.Address), "US"); err != nil {
		t.Fatalf("validate recipient: %v", err)
	}

	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-provider-unavailable", input)
	assertAddressGateError(t, err, AddressValidationGateProviderUnavailable)
}

func TestCheckoutServiceAddsShortCheckoutPresentation(t *testing.T) {
	store := memory.NewStore()
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "33333333445566778899aabbccddeeff", nil
		},
	})
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), staticCheckoutSessionProvider{checkoutSessionID: "cs_test_short"}).
		WithCheckoutLinkService(links)
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	review, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from a short checkout presentation.",
	})
	if err != nil {
		t.Fatalf("create checkout: %v", err)
	}
	if !strings.HasPrefix(review.Presentation.ShortCheckoutURL, "https://stamps.sh/pay/") {
		t.Fatalf("short checkout url = %q", review.Presentation.ShortCheckoutURL)
	}
	if review.Presentation.RawProviderURL != "https://checkout.stripe.com/c/pay/cs_test_short" {
		t.Fatalf("raw provider url = %q", review.Presentation.RawProviderURL)
	}
	if review.PaymentIntent.ShortCheckoutURL != review.Presentation.ShortCheckoutURL {
		t.Fatalf("payment intent short url = %q, want %q", review.PaymentIntent.ShortCheckoutURL, review.Presentation.ShortCheckoutURL)
	}
}

func TestCheckoutServiceRejectsIdempotencyKeyReuseWithDifferentArtifact(t *testing.T) {
	store := memory.NewStore()
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider())
	ctx := context.Background()

	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}

	input := DraftInput{FromName: "Ada", ToName: "Grace", Address: "123 Main St", Body: "First body"}
	if _, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input); err != nil {
		t.Fatalf("create first payment intent: %v", err)
	}

	input.Body = "Different body"
	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("error = %v, want ErrConflict", err)
	}
}
