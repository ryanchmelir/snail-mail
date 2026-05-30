package app

import (
	"context"
	"errors"
	"math/rand"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type FulfillmentWorkerRunner interface {
	RunOnce(ctx context.Context) (FulfillmentWorkerResult, error)
}

type FulfillmentWorkerLoopOptions struct {
	Owner                        string
	Interval                     time.Duration
	Jitter                       time.Duration
	ErrorBaseDelay               time.Duration
	ErrorMaxDelay                time.Duration
	RepeatedSubmitErrorThreshold int
	AlertSink                    FulfillmentAlertSink
	Sleep                        func(ctx context.Context, delay time.Duration) error
	JitterFunc                   func(max time.Duration) time.Duration
	Now                          func() time.Time
}

type FulfillmentWorkerLoopResult struct {
	Runs       int
	LastResult FulfillmentWorkerResult
	LastError  string
}

type FulfillmentWorkerLoop struct {
	runner  FulfillmentWorkerRunner
	options FulfillmentWorkerLoopOptions
}

func NewFulfillmentWorkerLoop(runner FulfillmentWorkerRunner, options FulfillmentWorkerLoopOptions) *FulfillmentWorkerLoop {
	return &FulfillmentWorkerLoop{
		runner:  runner,
		options: normalizeFulfillmentWorkerLoopOptions(options),
	}
}

func (l *FulfillmentWorkerLoop) Run(ctx context.Context) (FulfillmentWorkerLoopResult, error) {
	if l == nil || l.runner == nil {
		return FulfillmentWorkerLoopResult{}, storage.ErrInvalidArgument
	}

	var loopResult FulfillmentWorkerLoopResult
	consecutiveRunErrors := 0
	consecutiveSubmitErrorRuns := 0

	for {
		if ctx.Err() != nil {
			return loopResult, nil
		}

		runResult, err := l.runner.RunOnce(ctx)
		loopResult.Runs++
		loopResult.LastResult = runResult
		loopResult.LastError = ""
		if err != nil {
			loopResult.LastError = err.Error()
			consecutiveRunErrors++
		} else {
			consecutiveRunErrors = 0
		}

		if runResult.SubmitErrors > 0 {
			consecutiveSubmitErrorRuns++
			l.alertRepeatedSubmitErrors(ctx, runResult.SubmitErrors, consecutiveSubmitErrorRuns)
		} else {
			consecutiveSubmitErrorRuns = 0
		}

		delay := l.nextDelay(consecutiveRunErrors)
		if err := l.options.Sleep(ctx, delay); err != nil {
			if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
				return loopResult, nil
			}
			return loopResult, err
		}
	}
}

func (l *FulfillmentWorkerLoop) nextDelay(consecutiveRunErrors int) time.Duration {
	if consecutiveRunErrors > 0 {
		return fulfillmentWorkerLoopBackoff(l.options.ErrorBaseDelay, l.options.ErrorMaxDelay, consecutiveRunErrors) + l.options.JitterFunc(l.options.Jitter)
	}
	return l.options.Interval + l.options.JitterFunc(l.options.Jitter)
}

func (l *FulfillmentWorkerLoop) alertRepeatedSubmitErrors(ctx context.Context, submitErrors int, consecutiveRuns int) {
	if l == nil || l.options.AlertSink == nil {
		return
	}
	threshold := l.options.RepeatedSubmitErrorThreshold
	if threshold <= 0 || consecutiveRuns < threshold || consecutiveRuns%threshold != 0 {
		return
	}
	now := l.options.Now()
	_ = l.options.AlertSink.DeliverFulfillmentAlert(ctx, FulfillmentAlertRecord{
		Owner:           l.options.Owner,
		Source:          "worker_loop",
		Code:            "fulfillment_repeated_submit_errors",
		Severity:        "page",
		Count:           submitErrors,
		ConsecutiveRuns: consecutiveRuns,
		Message:         "fulfillment submissions returned provider errors across consecutive worker runs",
		StartedAt:       now,
		FinishedAt:      now,
	})
}

func normalizeFulfillmentWorkerLoopOptions(options FulfillmentWorkerLoopOptions) FulfillmentWorkerLoopOptions {
	if options.Owner == "" {
		options.Owner = "worker"
	}
	if options.Interval <= 0 {
		options.Interval = time.Minute
	}
	if options.ErrorBaseDelay <= 0 {
		options.ErrorBaseDelay = options.Interval
	}
	if options.ErrorMaxDelay <= 0 {
		options.ErrorMaxDelay = 5 * time.Minute
	}
	if options.ErrorMaxDelay < options.ErrorBaseDelay {
		options.ErrorMaxDelay = options.ErrorBaseDelay
	}
	if options.RepeatedSubmitErrorThreshold <= 0 {
		options.RepeatedSubmitErrorThreshold = 3
	}
	if options.Sleep == nil {
		options.Sleep = sleepFulfillmentWorkerLoop
	}
	if options.JitterFunc == nil {
		options.JitterFunc = randomFulfillmentWorkerLoopJitter
	}
	if options.Now == nil {
		options.Now = time.Now
	}
	return options
}

func fulfillmentWorkerLoopBackoff(base time.Duration, max time.Duration, consecutiveErrors int) time.Duration {
	if consecutiveErrors <= 1 {
		return base
	}
	delay := base
	for i := 1; i < consecutiveErrors; i++ {
		if delay >= max/2 {
			return max
		}
		delay *= 2
		if delay >= max {
			return max
		}
	}
	return delay
}

func sleepFulfillmentWorkerLoop(ctx context.Context, delay time.Duration) error {
	if delay <= 0 {
		return nil
	}
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

func randomFulfillmentWorkerLoopJitter(max time.Duration) time.Duration {
	if max <= 0 {
		return 0
	}
	return time.Duration(rand.Int63n(int64(max) + 1))
}
