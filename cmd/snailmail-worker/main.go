package main

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/app"
	runtimecfg "github.com/ryanchmelir/snail-mail/internal/runtime"
)

func main() {
	_ = runtimecfg.LoadEnv()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	owner := runtimecfg.String("SNAILMAIL_FULFILLMENT_WORKER_OWNER", "worker")
	gate, err := fulfillmentWorkerGateFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	if !gate.Enabled {
		log.Print(gate.Message)
		return
	}
	log.Printf("snail-mail fulfillment worker mode: %s", gate.Mode)
	alertSink, alertSinkName, err := fulfillmentAlertSinkFromEnv()
	if err != nil {
		log.Fatal(err)
	}
	alertSink = loggingFulfillmentAlertDeliverySink{Sink: alertSink}
	log.Printf("snail-mail fulfillment alert sink: %s", alertSinkName)

	store, err := runtimecfg.OpenStore(ctx)
	if err != nil {
		logFatalFulfillmentWorkerError(ctx, owner, alertSink, err)
	}
	defer store.Close()
	log.Printf("snail-mail worker storage: %s", store.Name)

	provider, name, err := runtimecfg.FulfillmentProviderFromEnv()
	if err != nil {
		logFatalFulfillmentWorkerError(ctx, owner, alertSink, err)
	}
	log.Printf("snail-mail fulfillment provider: %s", name)

	alertObserver := app.FulfillmentAlertSinkObserver{Sink: alertSink}
	worker := app.NewFulfillmentWorker(store.Store, provider, app.FulfillmentWorkerOptions{
		Owner:         owner,
		BatchSize:     runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LIMIT", 25),
		LeaseDuration: time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_LEASE_SECONDS", 120)) * time.Second,
		RetryPolicy: app.FulfillmentRetryPolicy{
			BaseDelay:   time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_BASE_SECONDS", 60)) * time.Second,
			MaxDelay:    time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_MAX_SECONDS", 3600)) * time.Second,
			MaxAttempts: runtimecfg.Int("SNAILMAIL_FULFILLMENT_RETRY_MAX_ATTEMPTS", 6),
		},
		Observer: app.FulfillmentWorkerObserverFunc(func(ctx context.Context, observation app.FulfillmentWorkerRunObservation) {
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
			if err := alertObserver.DeliverObservationAlerts(ctx, observation); err != nil {
				log.Printf("fulfillment alert delivery error=%q", err)
			}
		}),
	})
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false) {
		loopOptions := app.FulfillmentWorkerLoopOptions{
			Owner:                        owner,
			Interval:                     time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LOOP_INTERVAL_SECONDS", 60)) * time.Second,
			Jitter:                       time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LOOP_JITTER_SECONDS", 0)) * time.Second,
			ErrorBaseDelay:               time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_BASE_SECONDS", 60)) * time.Second,
			ErrorMaxDelay:                time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_WORKER_LOOP_ERROR_MAX_SECONDS", 300)) * time.Second,
			RepeatedSubmitErrorThreshold: runtimecfg.Int("SNAILMAIL_FULFILLMENT_ALERT_SUBMIT_ERROR_RUNS", 3),
			AlertSink:                    alertSink,
		}
		log.Printf(
			"fulfillment worker loop starting owner=%s interval_seconds=%d jitter_seconds=%d error_base_seconds=%d error_max_seconds=%d repeated_submit_error_runs=%d",
			owner,
			int(loopOptions.Interval.Seconds()),
			int(loopOptions.Jitter.Seconds()),
			int(loopOptions.ErrorBaseDelay.Seconds()),
			int(loopOptions.ErrorMaxDelay.Seconds()),
			loopOptions.RepeatedSubmitErrorThreshold,
		)
		result, err := app.NewFulfillmentWorkerLoop(worker, loopOptions).Run(ctx)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("fulfillment worker loop stopped runs=%d last_error=%q", result.Runs, result.LastError)
		return
	}
	result, err := worker.RunOnce(ctx)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("fulfillment worker completed claimed=%d submitted=%d retry_scheduled=%d retry_exhausted=%d unknown=%d failed=%d skipped=%d lease_conflicts=%d submit_errors=%d", result.Claimed, result.Submitted, result.RetryScheduled, result.RetryExhausted, result.Unknown, result.Failed, result.Skipped, result.LeaseConflicts, result.SubmitErrors)
}

type logFulfillmentAlertSink struct{}

func (logFulfillmentAlertSink) DeliverFulfillmentAlert(_ context.Context, alert app.FulfillmentAlertRecord) error {
	log.Printf(
		"fulfillment alert source=%s owner=%s code=%s severity=%s count=%d consecutive_runs=%d started_at=%s finished_at=%s message=%q",
		alert.Source,
		alert.Owner,
		alert.Code,
		alert.Severity,
		alert.Count,
		alert.ConsecutiveRuns,
		formatFulfillmentAlertTime(alert.StartedAt),
		formatFulfillmentAlertTime(alert.FinishedAt),
		alert.Message,
	)
	return nil
}

func formatFulfillmentAlertTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

type multiFulfillmentAlertSink []app.FulfillmentAlertSink

func (s multiFulfillmentAlertSink) DeliverFulfillmentAlert(ctx context.Context, alert app.FulfillmentAlertRecord) error {
	var deliverErr error
	for _, sink := range s {
		if sink == nil {
			continue
		}
		deliverErr = errors.Join(deliverErr, sink.DeliverFulfillmentAlert(ctx, alert))
	}
	return deliverErr
}

type loggingFulfillmentAlertDeliverySink struct {
	Sink app.FulfillmentAlertSink
}

func (s loggingFulfillmentAlertDeliverySink) DeliverFulfillmentAlert(ctx context.Context, alert app.FulfillmentAlertRecord) error {
	if s.Sink == nil {
		return nil
	}
	if err := s.Sink.DeliverFulfillmentAlert(ctx, alert); err != nil {
		log.Printf("fulfillment alert delivery error=%q", err)
	}
	return nil
}

func fulfillmentAlertSinkFromEnv() (app.FulfillmentAlertSink, string, error) {
	logSink := logFulfillmentAlertSink{}
	sink := strings.ToLower(strings.TrimSpace(runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_SINK", "log")))
	switch sink {
	case "", "log":
		return logSink, "log", nil
	case "webhook":
		webhook, err := app.NewFulfillmentWebhookAlertSink(app.FulfillmentWebhookAlertSinkConfig{
			URL:         runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_URL", ""),
			BearerToken: runtimecfg.String("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TOKEN", ""),
			Timeout:     time.Duration(runtimecfg.Int("SNAILMAIL_FULFILLMENT_ALERT_WEBHOOK_TIMEOUT_SECONDS", 5)) * time.Second,
		})
		if err != nil {
			return nil, "", err
		}
		return multiFulfillmentAlertSink{logSink, webhook}, "log,webhook", nil
	default:
		return nil, "", fmt.Errorf("unknown SNAILMAIL_FULFILLMENT_ALERT_SINK %q", sink)
	}
}

func logFatalFulfillmentWorkerError(ctx context.Context, owner string, sink app.FulfillmentAlertSink, err error) {
	now := time.Now()
	_ = sink.DeliverFulfillmentAlert(ctx, app.FulfillmentAlertRecord{
		Owner:      owner,
		Source:     "worker_startup",
		Code:       "fulfillment_worker_error",
		Severity:   "page",
		Count:      1,
		Message:    err.Error(),
		StartedAt:  now,
		FinishedAt: now,
	})
	log.Fatal(err)
}

type fulfillmentWorkerGate struct {
	Enabled bool
	Mode    string
	Message string
}

func fulfillmentWorkerGateFromEnv() (fulfillmentWorkerGate, error) {
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_ENABLED", false) {
		return fulfillmentWorkerGate{Enabled: true, Mode: "standard"}, nil
	}
	if !runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED", false) {
		return fulfillmentWorkerGate{
			Message: "fulfillment disabled; set SNAILMAIL_FULFILLMENT_ENABLED=true to submit mail",
		}, nil
	}
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_WORKER_LOOP", false) {
		return fulfillmentWorkerGate{}, errors.New("SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED requires SNAILMAIL_FULFILLMENT_WORKER_LOOP=false")
	}
	if runtimecfg.Bool("SNAILMAIL_FULFILLMENT_LIVE_SENDS", false) {
		return fulfillmentWorkerGate{}, fmt.Errorf("%w: Lob test worker requires SNAILMAIL_FULFILLMENT_LIVE_SENDS=false", app.ErrLiveFulfillmentDisabled)
	}
	provider := strings.ToLower(strings.TrimSpace(runtimecfg.String("SNAILMAIL_FULFILLMENT_PROVIDER", "fake")))
	if provider != app.FulfillmentProviderLob {
		return fulfillmentWorkerGate{}, fmt.Errorf("SNAILMAIL_FULFILLMENT_LOB_TEST_WORKER_ENABLED requires SNAILMAIL_FULFILLMENT_PROVIDER=lob, got %q", provider)
	}
	apiKey := runtimecfg.String("LOB_API_KEY", "")
	if app.IsLobLiveAPIKey(apiKey) {
		return fulfillmentWorkerGate{}, fmt.Errorf("%w: Lob test worker requires LOB_API_KEY to begin with test_", app.ErrLiveFulfillmentDisabled)
	}
	if !app.IsLobTestAPIKey(apiKey) {
		return fulfillmentWorkerGate{}, fmt.Errorf("%w: Lob test worker requires LOB_API_KEY to begin with test_", app.ErrFulfillmentConfigurationInvalid)
	}
	return fulfillmentWorkerGate{Enabled: true, Mode: "lob_test"}, nil
}
