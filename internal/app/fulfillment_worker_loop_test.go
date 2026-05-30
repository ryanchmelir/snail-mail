package app

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestFulfillmentAlertSinkObserverDeliversObservationAlerts(t *testing.T) {
	startedAt := time.Date(2026, 5, 29, 12, 0, 0, 0, time.UTC)
	finishedAt := startedAt.Add(2 * time.Second)
	sink := &recordingFulfillmentAlertSink{}

	err := (FulfillmentAlertSinkObserver{Sink: sink}).DeliverObservationAlerts(context.Background(), FulfillmentWorkerRunObservation{
		Owner:      "worker-one",
		StartedAt:  startedAt,
		FinishedAt: finishedAt,
		Alerts: []FulfillmentWorkerAlert{
			{Code: "fulfillment_retry_exhausted", Severity: "page", Count: 1, Message: "review required"},
			{Code: "fulfillment_submit_errors", Severity: "warn", Count: 2, Message: "provider errors"},
		},
	})
	if err != nil {
		t.Fatalf("deliver observation alerts: %v", err)
	}
	if len(sink.records) != 2 {
		t.Fatalf("records = %#v, want 2", sink.records)
	}
	if sink.records[0].Owner != "worker-one" ||
		sink.records[0].Source != "worker_run" ||
		sink.records[0].Code != "fulfillment_retry_exhausted" ||
		sink.records[0].Severity != "page" ||
		sink.records[0].Count != 1 ||
		!sink.records[0].StartedAt.Equal(startedAt) ||
		!sink.records[0].FinishedAt.Equal(finishedAt) {
		t.Fatalf("first record = %#v", sink.records[0])
	}
}

func TestFulfillmentWorkerLoopRunsUntilContextCanceled(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner := &scriptedFulfillmentWorkerRunner{
		results: []FulfillmentWorkerResult{
			{Submitted: 1},
			{Claimed: 0},
		},
	}
	var sleeps []time.Duration

	result, err := NewFulfillmentWorkerLoop(runner, FulfillmentWorkerLoopOptions{
		Owner:    "loop-worker",
		Interval: 10 * time.Second,
		Sleep: func(ctx context.Context, delay time.Duration) error {
			sleeps = append(sleeps, delay)
			if len(sleeps) == 2 {
				cancel()
				return ctx.Err()
			}
			return nil
		},
		JitterFunc: func(time.Duration) time.Duration { return 0 },
	}).Run(ctx)
	if err != nil {
		t.Fatalf("run loop: %v", err)
	}
	if result.Runs != 2 || result.LastResult.Claimed != 0 || result.LastError != "" {
		t.Fatalf("loop result = %#v", result)
	}
	if len(sleeps) != 2 || sleeps[0] != 10*time.Second || sleeps[1] != 10*time.Second {
		t.Fatalf("sleeps = %#v, want two interval waits", sleeps)
	}
}

func TestFulfillmentWorkerLoopBacksOffAfterRunErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runner := &scriptedFulfillmentWorkerRunner{
		results: []FulfillmentWorkerResult{
			{},
			{},
			{Claimed: 0},
		},
		errors: []error{
			errors.New("database unavailable"),
			errors.New("database unavailable"),
			nil,
		},
	}
	var sleeps []time.Duration

	result, err := NewFulfillmentWorkerLoop(runner, FulfillmentWorkerLoopOptions{
		Interval:       10 * time.Second,
		ErrorBaseDelay: 1 * time.Second,
		ErrorMaxDelay:  3 * time.Second,
		Sleep: func(ctx context.Context, delay time.Duration) error {
			sleeps = append(sleeps, delay)
			if len(sleeps) == 3 {
				cancel()
				return ctx.Err()
			}
			return nil
		},
		JitterFunc: func(time.Duration) time.Duration { return 0 },
	}).Run(ctx)
	if err != nil {
		t.Fatalf("run loop: %v", err)
	}
	if result.Runs != 3 || result.LastError != "" {
		t.Fatalf("loop result = %#v", result)
	}
	want := []time.Duration{time.Second, 2 * time.Second, 10 * time.Second}
	if len(sleeps) != len(want) {
		t.Fatalf("sleeps = %#v, want %#v", sleeps, want)
	}
	for i := range want {
		if sleeps[i] != want[i] {
			t.Fatalf("sleep[%d] = %s, want %s", i, sleeps[i], want[i])
		}
	}
}

func TestFulfillmentWorkerLoopAlertsRepeatedSubmitErrors(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	now := time.Date(2026, 5, 29, 13, 0, 0, 0, time.UTC)
	runner := &scriptedFulfillmentWorkerRunner{
		results: []FulfillmentWorkerResult{
			{SubmitErrors: 1},
			{SubmitErrors: 1},
			{SubmitErrors: 1},
		},
	}
	sink := &recordingFulfillmentAlertSink{}
	var sleeps int

	result, err := NewFulfillmentWorkerLoop(runner, FulfillmentWorkerLoopOptions{
		Owner:                        "alert-worker",
		Interval:                     time.Second,
		RepeatedSubmitErrorThreshold: 2,
		AlertSink:                    sink,
		Now:                          func() time.Time { return now },
		Sleep: func(ctx context.Context, delay time.Duration) error {
			sleeps++
			if sleeps == 3 {
				cancel()
				return ctx.Err()
			}
			return nil
		},
		JitterFunc: func(time.Duration) time.Duration { return 0 },
	}).Run(ctx)
	if err != nil {
		t.Fatalf("run loop: %v", err)
	}
	if result.Runs != 3 {
		t.Fatalf("loop result = %#v", result)
	}
	if len(sink.records) != 1 {
		t.Fatalf("alert records = %#v, want one repeated submit alert", sink.records)
	}
	alert := sink.records[0]
	if alert.Code != "fulfillment_repeated_submit_errors" ||
		alert.Severity != "page" ||
		alert.Owner != "alert-worker" ||
		alert.Source != "worker_loop" ||
		alert.Count != 1 ||
		alert.ConsecutiveRuns != 2 ||
		!alert.StartedAt.Equal(now) ||
		!alert.FinishedAt.Equal(now) {
		t.Fatalf("alert = %#v", alert)
	}
}

type scriptedFulfillmentWorkerRunner struct {
	results []FulfillmentWorkerResult
	errors  []error
	runs    int
}

func (r *scriptedFulfillmentWorkerRunner) RunOnce(context.Context) (FulfillmentWorkerResult, error) {
	i := r.runs
	r.runs++
	var result FulfillmentWorkerResult
	if i < len(r.results) {
		result = r.results[i]
	}
	var err error
	if i < len(r.errors) {
		err = r.errors[i]
	}
	return result, err
}

type recordingFulfillmentAlertSink struct {
	records []FulfillmentAlertRecord
}

func (s *recordingFulfillmentAlertSink) DeliverFulfillmentAlert(_ context.Context, alert FulfillmentAlertRecord) error {
	s.records = append(s.records, alert)
	return nil
}
