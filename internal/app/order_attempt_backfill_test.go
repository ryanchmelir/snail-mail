package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/render"
	"github.com/ryanchmelir/snail-mail/internal/storage"
	"github.com/ryanchmelir/snail-mail/internal/storage/memory"
)

func TestOrderAttemptBackfillDryRunDoesNotWrite(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, letter, artifact := createBackfillLetterArtifact(t, store, "dry run")
	first := createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-original", "cs_original", domain.PaymentIntentCanceled)
	second := createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-retry", "cs_retry", domain.PaymentIntentRequiresAction)

	service := NewOrderAttemptBackfillService(store)
	report, err := service.Run(ctx, OrderAttemptBackfillOptions{})
	if err != nil {
		t.Fatalf("dry-run backfill: %v", err)
	}
	if report.Apply {
		t.Fatal("default backfill should be dry-run")
	}
	if report.PaymentIntentsScanned != 2 || report.GroupsScanned != 1 || report.OrdersToCreate != 1 || report.AttemptsToCreate != 2 {
		t.Fatalf("dry-run report = %#v", report)
	}
	if _, err := store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("dry-run created order or returned unexpected error: %v", err)
	}

	report, err = service.Run(ctx, OrderAttemptBackfillOptions{Apply: true})
	if err != nil {
		t.Fatalf("apply backfill: %v", err)
	}
	if !report.Apply || report.OrdersCreated != 1 || report.AttemptsCreated != 2 {
		t.Fatalf("apply report = %#v", report)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID)
	if err != nil {
		t.Fatalf("get backfilled order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list backfilled attempts: %v", err)
	}
	if len(attempts) != 2 {
		t.Fatalf("attempt count = %d, want 2", len(attempts))
	}
	if attempts[0].AttemptNumber != 1 || attempts[0].Status != domain.PaymentAttemptSuperseded || attempts[0].SupersededByAttemptID != attempts[1].ID {
		t.Fatalf("first attempt = %#v", attempts[0])
	}
	if attempts[1].AttemptNumber != 2 || attempts[1].Status != domain.PaymentAttemptOpen || attempts[1].ProviderIntentID != second.ProviderIntentID {
		t.Fatalf("second attempt = %#v", attempts[1])
	}
	if order.CurrentAttemptID != attempts[1].ID || order.Status != domain.MailOrderPaymentRequired {
		t.Fatalf("order rollup = %#v", order)
	}
	if attempts[0].ProviderIntentID != first.ProviderIntentID {
		t.Fatalf("first provider intent = %q, want %q", attempts[0].ProviderIntentID, first.ProviderIntentID)
	}

	report, err = service.Run(ctx, OrderAttemptBackfillOptions{})
	if err != nil {
		t.Fatalf("audit after apply: %v", err)
	}
	if report.OrdersToCreate != 0 || report.AttemptsToCreate != 0 || report.AttemptsToUpdate != 0 || len(report.Issues) != 0 {
		t.Fatalf("post-apply audit report = %#v", report)
	}
}

func TestOrderAttemptBackfillRollsUpPaidAttempt(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, letter, artifact := createBackfillLetterArtifact(t, store, "paid")
	createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-failed", "cs_failed", domain.PaymentIntentFailed)
	paid := createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-paid", "cs_paid", domain.PaymentIntentSucceeded)

	report, err := NewOrderAttemptBackfillService(store).Run(ctx, OrderAttemptBackfillOptions{Apply: true})
	if err != nil {
		t.Fatalf("apply paid backfill: %v", err)
	}
	if report.OrdersCreated != 1 || report.AttemptsCreated != 2 {
		t.Fatalf("paid report = %#v", report)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID)
	if err != nil {
		t.Fatalf("get paid order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list paid attempts: %v", err)
	}
	if order.Status != domain.MailOrderPaid || order.PaidAttemptID != attempts[1].ID || order.CurrentAttemptID != attempts[1].ID {
		t.Fatalf("paid order = %#v attempts = %#v", order, attempts)
	}
	if attempts[1].ProviderIntentID != paid.ProviderIntentID || attempts[1].Status != domain.PaymentAttemptPaid || attempts[1].PaidAt.IsZero() {
		t.Fatalf("paid attempt = %#v", attempts[1])
	}
	if attempts[0].Status != domain.PaymentAttemptSuperseded || attempts[0].SupersededByAttemptID != attempts[1].ID {
		t.Fatalf("superseded attempt = %#v", attempts[0])
	}
}

func TestOrderAttemptBackfillUsesExpiredCheckoutLinkState(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, letter, artifact := createBackfillLetterArtifact(t, store, "expired")
	intent := createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-expired", "cs_expired", domain.PaymentIntentRequiresAction)
	link := domain.NewCheckoutLink(user.ID, intent.ID, intent.Provider, intent.ProviderCheckoutSessionID, "hash-expired", "nonce-expired", time.Now().UTC().Add(-time.Hour))
	if _, err := store.CreateCheckoutLink(ctx, link); err != nil {
		t.Fatalf("create expired checkout link: %v", err)
	}

	if _, err := NewOrderAttemptBackfillService(store).Run(ctx, OrderAttemptBackfillOptions{Apply: true}); err != nil {
		t.Fatalf("apply expired backfill: %v", err)
	}
	order, err := store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID)
	if err != nil {
		t.Fatalf("get expired order: %v", err)
	}
	attempts, err := store.ListPaymentAttemptsByOrder(ctx, order.ID)
	if err != nil {
		t.Fatalf("list expired attempts: %v", err)
	}
	if len(attempts) != 1 || attempts[0].Status != domain.PaymentAttemptExpired || attempts[0].ExpiredAt.IsZero() {
		t.Fatalf("expired attempts = %#v", attempts)
	}
	if order.Status != domain.MailOrderPaymentRequired || order.PaidAttemptID != "" {
		t.Fatalf("expired order = %#v", order)
	}
}

func TestOrderAttemptBackfillApplyStopsOnBlockingAuditIssue(t *testing.T) {
	store := memory.NewStore()
	ctx := context.Background()
	user, letter, artifact := createBackfillLetterArtifact(t, store, "ambiguous")
	createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-paid-one", "cs_paid_one", domain.PaymentIntentSucceeded)
	createLegacyBackfillPayment(t, store, user.ID, letter.ID, artifact, "checkout-paid-two", "cs_paid_two", domain.PaymentIntentSucceeded)

	service := NewOrderAttemptBackfillService(store)
	report, err := service.Run(ctx, OrderAttemptBackfillOptions{})
	if err != nil {
		t.Fatalf("dry-run ambiguous backfill: %v", err)
	}
	if !report.HasErrors() || len(report.Issues) != 1 || report.Issues[0].Code != "ambiguous_paid_attempts" {
		t.Fatalf("ambiguous dry-run report = %#v", report)
	}

	_, err = service.Run(ctx, OrderAttemptBackfillOptions{Apply: true})
	if !errors.Is(err, storage.ErrConflict) {
		t.Fatalf("apply ambiguous error = %v, want ErrConflict", err)
	}
	if _, err := store.GetMailOrderByArtifact(ctx, user.ID, letter.ID, artifact.ID); !errors.Is(err, storage.ErrNotFound) {
		t.Fatalf("ambiguous apply created order or returned unexpected error: %v", err)
	}
}

func createBackfillLetterArtifact(t *testing.T, store storage.Store, suffix string) (domain.User, domain.Letter, domain.RenderedArtifact) {
	t.Helper()
	ctx := context.Background()
	user, err := store.CreateUser(ctx)
	if err != nil {
		t.Fatalf("create user: %v", err)
	}
	letter := domain.NewLetterDraft("Ada", "Grace", domain.NewAddress("123 Main St"), "Hello from "+suffix)
	letter.UserID = user.ID
	letter, err = store.SaveLetter(ctx, letter)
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
	return user, letter, artifact
}

func createLegacyBackfillPayment(t *testing.T, store storage.Store, userID domain.UserID, letterID domain.LetterID, artifact domain.RenderedArtifact, idempotencyKey string, providerID string, status domain.PaymentIntentStatus) domain.PaymentIntent {
	t.Helper()
	intent := domain.NewPaymentIntent(userID, letterID, artifact.ID, idempotencyKey)
	intent.Provider = PaymentProviderStripe
	intent.ProviderIntentID = providerID
	intent.ProviderCheckoutSessionID = providerID
	intent.ProviderPaymentIntentID = "pi_" + providerID
	intent.CheckoutURL = "https://checkout.stripe.test/pay/" + providerID
	intent.Status = status
	intent.Currency = "USD"
	intent.AmountCents = 299
	intent.ArtifactHash = artifact.ContentHash
	intent.PageCount = artifact.CustomerPageCount()
	created, err := store.CreatePaymentIntent(context.Background(), intent)
	if err != nil {
		t.Fatalf("create legacy payment %s: %v", idempotencyKey, err)
	}
	return created
}
