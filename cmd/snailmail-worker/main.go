package main

import (
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/ryanchmelir/snail-mail/internal/app"
	"github.com/ryanchmelir/snail-mail/internal/domain"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
)

func main() {
	_ = runtimecfg.LoadEnv()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	store, err := runtimecfg.OpenStore(ctx)
	if err != nil {
		log.Fatal(err)
	}
	defer store.Close()
	log.Printf("snail-mail worker storage: %s", store.Name)

	if !runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false) {
		log.Print("fulfillment disabled; set SNAILMAIL_FULFILLMENT_ENABLED=true to submit mail")
		return
	}

	provider, name, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("snail-mail fulfillment provider: %s", name)
	if validator, ok := provider.(app.FulfillmentSubmitConfigValidator); ok {
		if err := validator.ValidateSubmitConfig(); err != nil {
			log.Fatalf("fulfillment provider config invalid: %v", err)
		}
	}

	limit := runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LIMIT", 25)
	submissions, err := store.Store.ListFulfillmentSubmissionsByStatus(ctx, []domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending}, limit)
	if err != nil {
		log.Fatal(err)
	}
	service := app.NewFulfillmentService(store.Store, provider)
	for _, submission := range submissions {
		updated, err := service.SubmitQueuedLetter(ctx, submission.ID)
		if err != nil {
			if errors.Is(err, app.ErrLiveFulfillmentDisabled) {
				log.Fatalf("live fulfillment blocked for submission %s: %v", submission.ID, err)
			}
			log.Printf("submit fulfillment %s failed: %v", submission.ID, err)
			continue
		}
		log.Printf("submitted fulfillment %s status=%s provider_id=%s", updated.ID, updated.Status, updated.ProviderSubmissionID)
	}
}
