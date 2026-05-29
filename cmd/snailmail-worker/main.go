package main

import (
	"context"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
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

	worker := app.NewFulfillmentWorker(store.Store, provider, app.FulfillmentWorkerOptions{
		Owner:         runtimecfg.String("SNAILMAIL_FULFILLMENT_WORKER_OWNER", "worker"),
		BatchSize:     runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LIMIT", 25),
		LeaseDuration: time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_LEASE_SECONDS", 120)) * time.Second,
		RetryPolicy: app.FulfillmentRetryPolicy{
			BaseDelay: time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_BASE_SECONDS", 60)) * time.Second,
			MaxDelay:  time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_MAX_SECONDS", 3600)) * time.Second,
		},
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("fulfillment worker claimed=%d submitted=%d retry_scheduled=%d unknown=%d failed=%d skipped=%d", result.Claimed, result.Submitted, result.RetryScheduled, result.Unknown, result.Failed, result.Skipped)
}
