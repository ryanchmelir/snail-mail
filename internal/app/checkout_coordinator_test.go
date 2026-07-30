package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestCheckoutCoordinatorCreatesTokenBeforeProviderSession(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "coordinator-nonce", nil
		},
	})
	expiresAt := time.Unix(1_700_000_000, 0).UTC()
	provider := &coordinatorProvider{
		id:        "cs_test_coordinator",
		expiresAt: expiresAt,
		onCreate: func(request PaymentIntentRequest) {
			if request.PageCount != 1 {
				t.Fatalf("provider checkout page count = %d, want written page count 1", request.PageCount)
			}
			if !strings.HasPrefix(request.SuccessURL, "https://stamps.sh/pay/") || !strings.HasSuffix(request.SuccessURL, "/success") {
				t.Fatalf("success url = %q", request.SuccessURL)
			}
			if !strings.HasPrefix(request.CancelURL, "https://stamps.sh/pay/") || !strings.HasSuffix(request.CancelURL, "/cancel") {
				t.Fatalf("cancel url = %q", request.CancelURL)
			}
			token := strings.TrimSuffix(strings.TrimPrefix(request.SuccessURL, "https://stamps.sh/pay/"), "/success")
			if request.CancelURL != "https://stamps.sh/pay/"+token+"/cancel" {
				t.Fatalf("cancel url = %q, want same token %q", request.CancelURL, token)
			}
			if request.PreviewURL != "https://stamps.sh/pay/"+token+"/preview" {
				t.Fatalf("preview url = %q, want same token %q", request.PreviewURL, token)
			}
			resolution, err := links.Lookup(ctx, token)
			if err != nil {
				t.Fatalf("checkout link should exist before provider create: %v", err)
			}
			if resolution.Payment.CheckoutURL != "" {
				t.Fatalf("payment checkout url should not be filled before provider create: %q", resolution.Payment.CheckoutURL)
			}
			link, err := store.GetCheckoutLinkByPaymentIntent(ctx, resolution.Payment.ID)
			if err != nil {
				t.Fatalf("get reserved checkout link before provider create: %v", err)
			}
			if !strings.HasPrefix(link.ProviderCheckoutSessionID, "pending_checkout_") {
				t.Fatalf("reserved checkout link provider session = %q, want pending checkout placeholder", link.ProviderCheckoutSessionID)
			}
			orders, err := store.ListMailOrders(ctx, user.ID)
			if err != nil {
				t.Fatalf("list mail orders before provider create: %v", err)
			}
			if len(orders) != 1 {
				t.Fatalf("mail order count before provider create = %d, want 1", len(orders))
			}
			attempts, err := store.ListPaymentAttemptsByOrder(ctx, orders[0].ID)
			if err != nil {
				t.Fatalf("list payment attempts before provider create: %v", err)
			}
			if len(attempts) != 1 {
				t.Fatalf("attempt count before provider create = %d, want 1", len(attempts))
			}
			if attempts[0].CheckoutURL != "" || attempts[0].ProviderCheckoutSessionID != "" || !strings.HasPrefix(attempts[0].ProviderIntentID, "pending_checkout_") {
				t.Fatalf("pre-provider attempt = %#v", attempts[0])
			}
		},
	}
	coordinator := NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe)

	review, err := coordinator.StartCheckout(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Hello from a coordinated checkout.",
	})
	if err != nil {
		t.Fatalf("start checkout: %v", err)
	}
	if !strings.HasPrefix(review.Presentation.ShortCheckoutURL, "https://stamps.sh/pay/") {
		t.Fatalf("short checkout url = %q", review.Presentation.ShortCheckoutURL)
	}
	if review.Presentation.RawProviderURL != "https://checkout.stripe.test/pay/cs_test_coordinator" {
		t.Fatalf("raw provider url = %q", review.Presentation.RawProviderURL)
	}
	if review.PaymentIntent.ShortCheckoutURL != review.Presentation.ShortCheckoutURL {
		t.Fatalf("payment intent short url = %q, want %q", review.PaymentIntent.ShortCheckoutURL, review.Presentation.ShortCheckoutURL)
	}

	stored, err := store.GetPaymentIntent(ctx, review.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get payment intent: %v", err)
	}
	if stored.ProviderIntentID != "cs_test_coordinator" || stored.ProviderCheckoutSessionID != "cs_test_coordinator" {
		t.Fatalf("stored provider references = %#v", stored)
	}
	if stored.CheckoutURL != "https://checkout.stripe.test/pay/cs_test_coordinator" {
		t.Fatalf("stored checkout url = %q", stored.CheckoutURL)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, stored.LetterID, stored.ArtifactID)
	if err != nil {
		t.Fatalf("get dual-write mail order: %v", err)
	}
	if order.Status != domain.MailOrderPaymentRequired || order.CurrentAttemptID == "" {
		t.Fatalf("mail order payment state = %#v", order)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list dual-write attempts: %v", err)
	}
	if len(attempts) != 1 {
		t.Fatalf("dual-write attempt count = %d, want 1", len(attempts))
	}
	if attempts[0].ProviderIntentID != "cs_test_coordinator" || attempts[0].ProviderCheckoutSessionID != "cs_test_coordinator" || attempts[0].CheckoutURL != stored.CheckoutURL {
		t.Fatalf("dual-write attempt refs = %#v", attempts[0])
	}
	link, err := store.GetCheckoutLinkByPaymentIntent(ctx, stored.ID)
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if link.ProviderCheckoutSessionID != "cs_test_coordinator" || !link.ExpiresAt.Equal(expiresAt) {
		t.Fatalf("checkout link = %#v", link)
	}
}

func TestCheckoutCoordinatorReusesCompletedCheckoutWithoutProviderCall(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "coordinator-reuse-nonce", nil
		},
	})
	provider := &coordinatorProvider{id: "cs_test_reuse"}
	coordinator := NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe)
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Reuse this coordinated checkout.",
	}
	first, err := coordinator.StartCheckout(ctx, user.ID, "checkout-key", input)
	if err != nil {
		t.Fatalf("start first checkout: %v", err)
	}
	provider.failIfCalled = true
	second, err := coordinator.StartCheckout(ctx, user.ID, "checkout-key", input)
	if err != nil {
		t.Fatalf("start second checkout: %v", err)
	}
	if second.StoredPaymentIntent.ID != first.StoredPaymentIntent.ID {
		t.Fatalf("second payment = %s, want %s", second.StoredPaymentIntent.ID, first.StoredPaymentIntent.ID)
	}
	if second.Presentation.ShortCheckoutURL != first.Presentation.ShortCheckoutURL {
		t.Fatalf("second short url = %q, want %q", second.Presentation.ShortCheckoutURL, first.Presentation.ShortCheckoutURL)
	}
}

func TestCheckoutServiceWithCoordinatorDelegatesToCoordinator(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "service-coordinator-nonce", nil
		},
	})
	provider := &coordinatorProvider{
		id: "cs_test_service_delegate",
		onCreate: func(request PaymentIntentRequest) {
			if !strings.HasPrefix(request.SuccessURL, "https://stamps.sh/pay/") || !strings.HasSuffix(request.SuccessURL, "/success") {
				t.Fatalf("success url = %q", request.SuccessURL)
			}
			if !strings.HasPrefix(request.CancelURL, "https://stamps.sh/pay/") || !strings.HasSuffix(request.CancelURL, "/cancel") {
				t.Fatalf("cancel url = %q", request.CancelURL)
			}
			token := strings.TrimSuffix(strings.TrimPrefix(request.SuccessURL, "https://stamps.sh/pay/"), "/success")
			if request.PreviewURL != "https://stamps.sh/pay/"+token+"/preview" {
				t.Fatalf("preview url = %q, want same token %q", request.PreviewURL, token)
			}
		},
	}
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe))

	review, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "The service should delegate through the installed coordinator.",
	})
	if err != nil {
		t.Fatalf("create checkout through service: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls = %d, want 1", provider.calls)
	}
	if review.StoredPaymentIntent.ProviderCheckoutSessionID != "cs_test_service_delegate" {
		t.Fatalf("provider checkout session id = %q", review.StoredPaymentIntent.ProviderCheckoutSessionID)
	}
	if review.Presentation.ShortCheckoutURL == "" {
		t.Fatal("short checkout url should be populated")
	}
}

func TestCheckoutCoordinatorPassesContactEmailToProviderAndOrder(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "contact-email-nonce", nil
		},
	})
	provider := &coordinatorProvider{
		id: "cs_test_contact_email",
		onCreate: func(request PaymentIntentRequest) {
			if request.CustomerEmail != "ada@example.test" {
				t.Fatalf("customer email = %q, want ada@example.test", request.CustomerEmail)
			}
			if request.PreviewURL == "" || !strings.Contains(request.PreviewURL, "/preview") {
				t.Fatalf("preview url = %q", request.PreviewURL)
			}
		},
	}
	coordinator := NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe)

	review, err := coordinator.StartCheckout(ctx, user.ID, "checkout-contact-email", DraftInput{
		FromName:     "Ada",
		ContactEmail: " ada@example.test ",
		ToName:       "Grace",
		Address:      "123 Main St",
		Body:         "Send this with a customer email prefill.",
	})
	if err != nil {
		t.Fatalf("start checkout: %v", err)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, review.StoredPaymentIntent.LetterID, review.StoredPaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get mail order: %v", err)
	}
	if order.ReceiptEmail != "ada@example.test" {
		t.Fatalf("order receipt email = %q, want ada@example.test", order.ReceiptEmail)
	}
}

func TestCheckoutServiceWithCoordinatorRequiresApprovedRecipientAddress(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			return "service-coordinator-gated-nonce", nil
		},
	})
	provider := &coordinatorProvider{id: "cs_test_service_gate", failIfCalled: true}
	validationService := NewAddressValidationService(store, nil)
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), provider).
		WithAddressValidationService(validationService).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe))
	approveCheckoutReturnAddress(t, ctx, store, validationService, user.ID)
	input := DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Deliverable St\nArlington, VA 22201",
		Body:     "The coordinator should respect address approval before provider checkout.",
	}

	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateMissing)
	if provider.calls != 0 {
		t.Fatalf("provider calls before approval = %d, want 0", provider.calls)
	}

	validation, err := validationService.ValidateRecipientAddress(ctx, user.ID, input.ToName, domain.NewAddress(input.Address), "US")
	if err != nil {
		t.Fatalf("validate recipient: %v", err)
	}
	validation, err = validationService.ApproveAddressValidation(ctx, user.ID, validation.ID)
	if err != nil {
		t.Fatalf("approve recipient: %v", err)
	}
	provider.failIfCalled = false
	_, err = service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", input)
	assertAddressGateError(t, err, AddressValidationGateStale)
	if provider.calls != 0 {
		t.Fatalf("provider calls after stale original address = %d, want 0", provider.calls)
	}

	canonical, ok := ApprovedCanonicalAddress(validation)
	if !ok {
		t.Fatalf("approved validation missing canonical address: %#v", validation)
	}
	canonicalInput := input
	canonicalInput.ToName = canonical.Name
	canonicalInput.Address = canonical.Address.String()
	review, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", canonicalInput)
	if err != nil {
		t.Fatalf("start checkout with canonical address after approval: %v", err)
	}
	if provider.calls != 1 {
		t.Fatalf("provider calls after approval = %d, want 1", provider.calls)
	}
	if !review.RecipientAddressValidation.Ready || review.RecipientAddressValidation.ValidationID != validation.ID {
		t.Fatalf("recipient validation view = %#v", review.RecipientAddressValidation)
	}
	letter, err := store.GetLetter(ctx, review.StoredPaymentIntent.LetterID)
	if err != nil {
		t.Fatalf("get checkout letter: %v", err)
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
}

func TestCheckoutServiceRetryCreatesNewAttemptForCanceledPayment(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	nonce := 0
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("retry-nonce-%d", nonce), nil
		},
	})
	provider := &coordinatorProvider{ids: []string{"cs_test_original", "cs_test_retry"}}
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe))

	first, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName:     "Ada",
		ContactEmail: "ada@example.test",
		ToName:       "Grace",
		Address:      "123 Main St",
		Body:         "Retry this canceled checkout.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentCanceled); err != nil {
		t.Fatalf("mark canceled: %v", err)
	}

	retry, err := service.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry checkout: %v", err)
	}
	if retry.StoredPaymentIntent.ID == first.StoredPaymentIntent.ID {
		t.Fatalf("retry reused original payment id %s", retry.StoredPaymentIntent.ID)
	}
	if retry.StoredPaymentIntent.LetterID != first.StoredPaymentIntent.LetterID || retry.StoredPaymentIntent.ArtifactID != first.StoredPaymentIntent.ArtifactID {
		t.Fatalf("retry letter/artifact = %s/%s, want %s/%s", retry.StoredPaymentIntent.LetterID, retry.StoredPaymentIntent.ArtifactID, first.StoredPaymentIntent.LetterID, first.StoredPaymentIntent.ArtifactID)
	}
	if retry.StoredPaymentIntent.IdempotencyKey != DefaultPaymentRetryIdempotencyKey(user.ID, first.StoredPaymentIntent.ID) {
		t.Fatalf("retry idempotency key = %q", retry.StoredPaymentIntent.IdempotencyKey)
	}
	if retry.StoredPaymentIntent.ProviderCheckoutSessionID != "cs_test_retry" {
		t.Fatalf("retry provider checkout session id = %q", retry.StoredPaymentIntent.ProviderCheckoutSessionID)
	}
	if retry.Presentation.ShortCheckoutURL == "" || retry.Presentation.ShortCheckoutURL == first.Presentation.ShortCheckoutURL {
		t.Fatalf("retry short url = %q, first = %q", retry.Presentation.ShortCheckoutURL, first.Presentation.ShortCheckoutURL)
	}
	if provider.calls != 2 {
		t.Fatalf("provider calls = %d, want 2", provider.calls)
	}
	if len(provider.requests) != 2 || !strings.Contains(provider.requests[1].SuccessURL, "/pay/") || !strings.HasSuffix(provider.requests[1].SuccessURL, "/success") {
		t.Fatalf("retry success url = %q", provider.requests[1].SuccessURL)
	}
	if provider.requests[1].CustomerEmail != "ada@example.test" {
		t.Fatalf("retry customer email = %q, want ada@example.test", provider.requests[1].CustomerEmail)
	}
	retryToken := strings.TrimSuffix(strings.TrimPrefix(provider.requests[1].SuccessURL, "https://stamps.sh/pay/"), "/success")
	if provider.requests[1].PreviewURL != "https://stamps.sh/pay/"+retryToken+"/preview" {
		t.Fatalf("retry preview url = %q, want same token %q", provider.requests[1].PreviewURL, retryToken)
	}

	oldLink, err := store.GetCheckoutLinkByPaymentIntent(ctx, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get old checkout link: %v", err)
	}
	if oldLink.Status != domain.CheckoutLinkExpired {
		t.Fatalf("old link status = %s, want expired", oldLink.Status)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, first.StoredPaymentIntent.LetterID, first.StoredPaymentIntent.ArtifactID)
	if err != nil {
		t.Fatalf("get retry mail order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list retry attempts: %v", err)
	}
	if len(attempts) != 2 {
		t.Fatalf("retry attempt count = %d, want 2", len(attempts))
	}
	if attempts[0].Status != domain.PaymentAttemptSuperseded || attempts[0].SupersededByAttemptID != attempts[1].ID {
		t.Fatalf("first dual-write attempt = %#v", attempts[0])
	}
	if attempts[1].RetryOfAttemptID != attempts[0].ID || attempts[1].ProviderCheckoutSessionID != "cs_test_retry" {
		t.Fatalf("retry dual-write attempt = %#v", attempts[1])
	}
	if order.CurrentAttemptID != attempts[1].ID {
		t.Fatalf("order current attempt = %s, want %s", order.CurrentAttemptID, attempts[1].ID)
	}
}

func TestCheckoutServiceRetryReusesExistingRetryAttempt(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	nonce := 0
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("retry-reuse-nonce-%d", nonce), nil
		},
	})
	provider := &coordinatorProvider{ids: []string{"cs_test_failed", "cs_test_failed_retry"}}
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe))
	first, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Retry this failed checkout idempotently.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	if _, err := store.UpdatePaymentIntentStatus(ctx, first.StoredPaymentIntent.ID, domain.PaymentIntentFailed); err != nil {
		t.Fatalf("mark failed: %v", err)
	}
	retry, err := service.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry checkout: %v", err)
	}

	provider.failIfCalled = true
	again, err := service.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry checkout again: %v", err)
	}
	if again.StoredPaymentIntent.ID != retry.StoredPaymentIntent.ID {
		t.Fatalf("retry id = %s, want %s", again.StoredPaymentIntent.ID, retry.StoredPaymentIntent.ID)
	}
}

func TestCheckoutServiceRetryCreatesNewAttemptForExpiredCheckoutLink(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	nonce := 0
	links := NewCheckoutLinkService(store, CheckoutLinkConfig{
		Secret:        "test-secret",
		PublicBaseURL: "https://stamps.sh",
		GenerateNonce: func() (string, error) {
			nonce++
			return fmt.Sprintf("retry-expired-nonce-%d", nonce), nil
		},
	})
	provider := &coordinatorProvider{ids: []string{"cs_test_expired", "cs_test_expired_retry"}}
	service := NewPersistentCheckoutService(store, DefaultPricingPolicy(), NewFakePaymentProvider()).
		WithCheckoutCoordinator(NewCheckoutCoordinator(store, DefaultPricingPolicy(), provider, links, PaymentProviderStripe))
	first, err := service.CreatePaymentIntentForUser(ctx, user.ID, "checkout-key", DraftInput{
		FromName: "Ada",
		ToName:   "Grace",
		Address:  "123 Main St",
		Body:     "Retry this expired checkout link.",
	})
	if err != nil {
		t.Fatalf("create first checkout: %v", err)
	}
	link, err := store.GetCheckoutLinkByPaymentIntent(ctx, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get checkout link: %v", err)
	}
	if _, err := store.UpdateCheckoutLinkProviderSession(ctx, link.ID, link.ProviderCheckoutSessionID, time.Now().UTC().Add(-time.Hour)); err != nil {
		t.Fatalf("expire checkout link: %v", err)
	}

	retry, err := service.RetryPaymentIntentForUser(ctx, user.ID, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("retry expired checkout: %v", err)
	}
	if retry.StoredPaymentIntent.ID == first.StoredPaymentIntent.ID {
		t.Fatalf("retry reused original payment id %s", retry.StoredPaymentIntent.ID)
	}
	expiredLink, err := store.GetCheckoutLinkByPaymentIntent(ctx, first.StoredPaymentIntent.ID)
	if err != nil {
		t.Fatalf("get expired link: %v", err)
	}
	if expiredLink.Status != domain.CheckoutLinkExpired {
		t.Fatalf("expired link status = %s, want expired", expiredLink.Status)
	}
}

type coordinatorProvider struct {
	id           string
	ids          []string
	expiresAt    time.Time
	onCreate     func(PaymentIntentRequest)
	failIfCalled bool
	calls        int
	requests     []PaymentIntentRequest
}

func (p *coordinatorProvider) CreatePaymentIntent(_ context.Context, request PaymentIntentRequest) (PaymentIntent, error) {
	if p.failIfCalled {
		return PaymentIntent{}, errors.New("provider should not be called")
	}
	if p.onCreate != nil {
		p.onCreate(request)
	}
	p.calls++
	p.requests = append(p.requests, request)
	id := p.id
	if len(p.ids) >= p.calls {
		id = p.ids[p.calls-1]
	}
	if id == "" {
		id = "cs_test_coordinator"
	}
	expiresAt := p.expiresAt
	if expiresAt.IsZero() {
		expiresAt = time.Now().UTC().Add(24 * time.Hour)
	}
	return PaymentIntent{
		ID:                        id,
		Provider:                  PaymentProviderStripe,
		ProviderCheckoutSessionID: id,
		ProviderPaymentIntentID:   "pi_" + id,
		CheckoutURL:               "https://checkout.stripe.test/pay/" + id,
		CheckoutExpiresAt:         expiresAt,
		Amount:                    request.Amount,
		Status:                    PaymentIntentRequiresAction,
		ArtifactHash:              request.ArtifactHash,
		PageCount:                 request.PageCount,
	}, nil
}
