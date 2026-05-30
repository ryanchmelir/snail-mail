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
			BaseDelay:   time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_BASE_SECONDS", 60)) * time.Second,
			MaxDelay:    time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_MAX_SECONDS", 3600)) * time.Second,
			MaxAttempts: runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS", 6),
		},
		Observer: app.FulfillmentWorkerObserverFunc(func(_ context.Context, observation app.FulfillmentWorkerRunObservation) {
			log.Printf(
				"fulfillment worker outcome owner=%s claimed=%d submitted=%d retry_scheduled=%d retry_exhausted=%d unknown=%d failed=%d skipped=%d lease_conflicts=%d submit_errors=%d duration_ms=%d error=%q",
				observation.Owner,
				observation.Result.Claimed,
				observation.Result.Submitted,
				observation.Result.RetryScheduled,
				observation.Result.RetryExhausted,
				observation.Result.Unknown,
				observation.Result.Failed,
				observation.Result.Skipped,
				observation.Result.LeaseConflicts,
				observation.Result.SubmitErrors,
				observation.Duration.Milliseconds(),
				observation.Error,
			)
			for _, alert := range observation.Alerts {
				log.Printf("fulfillment worker alert code=%s severity=%s count=%d message=%q", alert.Code, alert.Severity, alert.Count, alert.Message)
			}
		}),
	})
	result, err := worker.RunOnce(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("fulfillment worker completed claimed=%d submitted=%d retry_scheduled=%d retry_exhausted=%d unknown=%d failed=%d skipped=%d lease_conflicts=%d submit_errors=%d", result.Claimed, result.Submitted, result.RetryScheduled, result.RetryExhausted, result.Unknown, result.Failed, result.Skipped, result.LeaseConflicts, result.SubmitErrors)
}
