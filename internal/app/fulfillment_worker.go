package app

import (
	"context"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/ryanchmelir/snail-mail/internal/domain"
	"github.com/ryanchmelir/snail-mail/internal/storage"
)

type FulfillmentWorkerOptions struct {
	Owner         string
	BatchSize     int
	LeaseDuration time.Duration
	RetryPolicy   FulfillmentRetryPolicy
	Observer      FulfillmentWorkerObserver
}

type FulfillmentRetryPolicy struct {
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	MaxAttempts int
}

type FulfillmentWorkerResult struct {
	Claimed        int
	Submitted      int
	RetryScheduled int
	Unknown        int
	Failed         int
	Skipped        int
	LeaseConflicts int
	SubmitErrors   int
	RetryExhausted int
}

type FulfillmentWorkerAlert struct {
	Code     string
	Severity string
	Count    int
	Message  string
}

type FulfillmentWorkerRunObservation struct {
	Owner      string
	StartedAt  time.Time
	FinishedAt time.Time
	Duration   time.Duration
	Result     FulfillmentWorkerResult
	Error      string
	Alerts     []FulfillmentWorkerAlert
}

type FulfillmentAlertRecord struct {
	Owner           string
	Source          string
	Code            string
	Severity        string
	Count           int
	ConsecutiveRuns int
	Message         string
	StartedAt       time.Time
	FinishedAt      time.Time
}

type FulfillmentWorkerObserver interface {
	ObserveFulfillmentWorkerRun(ctx context.Context, observation FulfillmentWorkerRunObservation)
}

type FulfillmentWorkerObserverFunc func(ctx context.Context, observation FulfillmentWorkerRunObservation)

func (f FulfillmentWorkerObserverFunc) ObserveFulfillmentWorkerRun(ctx context.Context, observation FulfillmentWorkerRunObservation) {
	if f != nil {
		f(ctx, observation)
	}
}

type FulfillmentAlertSink interface {
	DeliverFulfillmentAlert(ctx context.Context, alert FulfillmentAlertRecord) error
}

type FulfillmentAlertSinkFunc func(ctx context.Context, alert FulfillmentAlertRecord) error

func (f FulfillmentAlertSinkFunc) DeliverFulfillmentAlert(ctx context.Context, alert FulfillmentAlertRecord) error {
	if f == nil {
		return nil
	}
	return f(ctx, alert)
}

type FulfillmentAlertSinkObserver struct {
	Sink FulfillmentAlertSink
}

func (o FulfillmentAlertSinkObserver) ObserveFulfillmentWorkerRun(ctx context.Context, observation FulfillmentWorkerRunObservation) {
	_ = o.DeliverObservationAlerts(ctx, observation)
}

func (o FulfillmentAlertSinkObserver) DeliverObservationAlerts(ctx context.Context, observation FulfillmentWorkerRunObservation) error {
	if o.Sink == nil || len(observation.Alerts) == 0 {
		return nil
	}
	var deliverErr error
	for _, alert := range observation.Alerts {
		record := FulfillmentAlertRecord{
			Owner:      observation.Owner,
			Source:     "worker_run",
			Code:       alert.Code,
			Severity:   alert.Severity,
			Count:      alert.Count,
			Message:    alert.Message,
			StartedAt:  observation.StartedAt,
			FinishedAt: observation.FinishedAt,
		}
		deliverErr = errors.Join(deliverErr, o.Sink.DeliverFulfillmentAlert(ctx, record))
	}
	return deliverErr
}

type FulfillmentWorker struct {
	store   storage.Store
	service *FulfillmentService
	options FulfillmentWorkerOptions
	now     func() time.Time
}

func NewFulfillmentWorker(store storage.Store, provider FulfillmentProvider, options FulfillmentWorkerOptions) *FulfillmentWorker {
	options = normalizeFulfillmentWorkerOptions(options)
	return &FulfillmentWorker{
		store:   store,
		service: NewFulfillmentService(store, provider).WithAddressValidationService(NewAddressValidationService(store, nil)),
		options: options,
		now:     time.Now,
	}
}

func (w *FulfillmentWorker) RunOnce(ctx context.Context) (result FulfillmentWorkerResult, err error) {
	startedAt := fulfillmentWorkerNow(w)
	defer func() {
		if w != nil && w.options.Observer != nil {
			finishedAt := fulfillmentWorkerNow(w)
			observation := FulfillmentWorkerRunObservation{
				Owner:      w.options.Owner,
				StartedAt:  startedAt,
				FinishedAt: finishedAt,
				Duration:   finishedAt.Sub(startedAt),
				Result:     result,
			}
			if err != nil {
				observation.Error = err.Error()
			}
			observation.Alerts = fulfillmentWorkerAlerts(result, err)
			w.options.Observer.ObserveFulfillmentWorkerRun(ctx, observation)
		}
	}()
	if w == nil || w.store == nil || w.service == nil || w.options.Owner == "" {
		return FulfillmentWorkerResult{}, storage.ErrInvalidArgument
	}
	if err := w.validateSubmitConfig(); err != nil {
		return FulfillmentWorkerResult{}, err
	}
	providerName := strings.TrimSpace(w.service.provider.ProviderName())
	if providerName == "" {
		return FulfillmentWorkerResult{}, storage.ErrInvalidArgument
	}
	claimed, err := w.store.ClaimFulfillmentSubmissionsByProvider(
		ctx,
		[]domain.FulfillmentSubmissionStatus{domain.FulfillmentStatusPending},
		providerName,
		w.options.Owner,
		w.options.LeaseDuration,
		w.options.BatchSize,
	)
	if err != nil {
		return FulfillmentWorkerResult{}, err
	}

	result = FulfillmentWorkerResult{Claimed: len(claimed)}
	for _, submission := range claimed {
		attempted, err := w.store.MarkFulfillmentSubmissionAttempted(ctx, submission.ID, w.options.Owner)
		if err != nil {
			if errors.Is(err, storage.ErrConflict) {
				result.LeaseConflicts++
				result.Skipped++
				continue
			}
			return result, err
		}
		updated, err := w.service.SubmitQueuedLetter(ctx, submission.ID)
		if err == nil {
			result.Submitted++
			continue
		}
		result.SubmitErrors++
		if workerFatalSubmitError(err) {
			return result, err
		}
		if updated.AttemptCount == 0 {
			updated.AttemptCount = attempted.AttemptCount
		}
		switch updated.Status {
		case domain.FulfillmentStatusPending:
			if w.retryExhausted(updated.AttemptCount) {
				message := retryExhaustedMessage(updated.AttemptCount, w.options.RetryPolicy.MaxAttempts, err)
				exhausted, exhaustErr := w.store.UpdateFulfillmentSubmissionStatus(ctx, updated.ID, domain.FulfillmentStatusRetryExhausted, "", FulfillmentFailureRetryExhausted, message)
				if exhaustErr != nil {
					return result, exhaustErr
				}
				updated = exhausted
				result.RetryExhausted++
				continue
			}
			nextAttemptAt := w.nextAttemptAt(updated.AttemptCount)
			if _, scheduleErr := w.store.ScheduleFulfillmentSubmissionRetry(ctx, updated.ID, w.options.Owner, nextAttemptAt, retryFailureCode(err), err.Error()); scheduleErr != nil {
				return result, scheduleErr
			}
			result.RetryScheduled++
		case domain.FulfillmentStatusSubmissionUnknown:
			result.Unknown++
		case domain.FulfillmentStatusFailed:
			result.Failed++
		default:
			if updated.ID == "" {
				return result, err
			}
			result.Skipped++
		}
	}
	return result, nil
}

func (w *FulfillmentWorker) retryExhausted(attemptCount int) bool {
	return w != nil && w.options.RetryPolicy.MaxAttempts > 0 && attemptCount >= w.options.RetryPolicy.MaxAttempts
}

func fulfillmentWorkerNow(w *FulfillmentWorker) time.Time {
	if w != nil && w.now != nil {
		return w.now()
	}
	return time.Now()
}

func (w *FulfillmentWorker) validateSubmitConfig() error {
	if w.service == nil || w.service.provider == nil {
		return storage.ErrInvalidArgument
	}
	if validator, ok := w.service.provider.(FulfillmentSubmitConfigValidator); ok {
		return validator.ValidateSubmitConfig()
	}
	return nil
}

func (w *FulfillmentWorker) nextAttemptAt(attemptCount int) time.Time {
	now := time.Now
	if w.now != nil {
		now = w.now
	}
	return now().Add(w.options.RetryPolicy.DelayForAttempt(attemptCount))
}

func (p FulfillmentRetryPolicy) DelayForAttempt(attempt int) time.Duration {
	p = normalizeFulfillmentRetryPolicy(p)
	if attempt <= 1 {
		return p.BaseDelay
	}
	delay := p.BaseDelay
	for i := 1; i < attempt; i++ {
		delay *= 2
		if delay >= p.MaxDelay {
			return p.MaxDelay
		}
	}
	return delay
}

func normalizeFulfillmentWorkerOptions(options FulfillmentWorkerOptions) FulfillmentWorkerOptions {
	if options.Owner == "" {
		options.Owner = "worker"
	}
	if options.BatchSize <= 0 {
		options.BatchSize = 25
	}
	if options.LeaseDuration <= 0 {
		options.LeaseDuration = 2 * time.Minute
	}
	options.RetryPolicy = normalizeFulfillmentRetryPolicy(options.RetryPolicy)
	return options
}

func normalizeFulfillmentRetryPolicy(policy FulfillmentRetryPolicy) FulfillmentRetryPolicy {
	if policy.BaseDelay <= 0 {
		policy.BaseDelay = time.Minute
	}
	if policy.MaxDelay <= 0 {
		policy.MaxDelay = time.Hour
	}
	if policy.MaxDelay < policy.BaseDelay {
		policy.MaxDelay = policy.BaseDelay
	}
	if policy.MaxAttempts <= 0 {
		policy.MaxAttempts = 6
	}
	return policy
}

func retryExhaustedMessage(attemptCount int, maxAttempts int, err error) string {
	return "fulfillment retry attempts exhausted after " +
		strconv.Itoa(attemptCount) + "/" + strconv.Itoa(maxAttempts) +
		" attempts: " + err.Error()
}

func fulfillmentWorkerAlerts(result FulfillmentWorkerResult, err error) []FulfillmentWorkerAlert {
	alerts := make([]FulfillmentWorkerAlert, 0, 5)
	if result.RetryExhausted > 0 {
		alerts = append(alerts, FulfillmentWorkerAlert{
			Code:     "fulfillment_retry_exhausted",
			Severity: "page",
			Count:    result.RetryExhausted,
			Message:  "fulfillment submissions exhausted retry attempts and require operator review",
		})
	}
	if result.Unknown > 0 {
		alerts = append(alerts, FulfillmentWorkerAlert{
			Code:     "fulfillment_submission_unknown",
			Severity: "page",
			Count:    result.Unknown,
			Message:  "provider submission outcome is unknown and requires reconciliation before retry",
		})
	}
	if result.SubmitErrors > 0 {
		alerts = append(alerts, FulfillmentWorkerAlert{
			Code:     "fulfillment_submit_errors",
			Severity: "warn",
			Count:    result.SubmitErrors,
			Message:  "provider submission attempts returned errors",
		})
	}
	if result.LeaseConflicts > 0 {
		alerts = append(alerts, FulfillmentWorkerAlert{
			Code:     "fulfillment_lease_conflicts",
			Severity: "warn",
			Count:    result.LeaseConflicts,
			Message:  "worker encountered leased rows it could no longer own",
		})
	}
	if err != nil {
		alerts = append(alerts, FulfillmentWorkerAlert{
			Code:     "fulfillment_worker_error",
			Severity: "page",
			Count:    1,
			Message:  err.Error(),
		})
	}
	return alerts
}

func workerFatalSubmitError(err error) bool {
	return errors.Is(err, ErrFulfillmentConfigurationInvalid) ||
		errors.Is(err, ErrLiveFulfillmentDisabled)
}

func retryFailureCode(err error) string {
	if errors.Is(err, ErrFulfillmentConfigurationInvalid) {
		return "configuration_invalid"
	}
	if errors.Is(err, ErrLiveFulfillmentDisabled) {
		return "live_sends_disabled"
	}
	if errors.Is(err, storage.ErrInvalidArgument) {
		return "invalid_argument"
	}
	return "retryable_error"
}
