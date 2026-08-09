package collector

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/egorovli/octopus/internal/model"
	"github.com/egorovli/octopus/internal/source"
)

const MaximumBackoff = time.Hour

type Source interface {
	Fetch(context.Context) source.Result
}

type Recorder interface {
	SavePoll(context.Context, model.Poll) error
}

type Runner struct {
	Source   Source
	Recorder Recorder
	Logger   *slog.Logger
	Interval time.Duration
	Now      func() time.Time
}

func (r *Runner) Run(ctx context.Context) error {
	if r.Source == nil || r.Recorder == nil || r.Logger == nil || r.Interval <= 0 {
		return fmt.Errorf("collector runner is not fully configured")
	}
	if r.Now == nil {
		r.Now = time.Now
	}

	consecutiveFailures := 0
	for {
		poll, retryAfter, err := r.CollectOnce(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}

		delay := r.Interval
		if poll.Outcome.SourceHealthy() {
			consecutiveFailures = 0
		} else {
			consecutiveFailures++
			backoffCap := max(MaximumBackoff, r.Interval)
			delay = failureDelay(r.Interval, consecutiveFailures, backoffCap, retryAfter)
		}
		r.Logger.Info("next poll scheduled",
			"delay", delay.String(),
			"consecutive_failures", consecutiveFailures,
		)

		timer := time.NewTimer(delay)
		select {
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return nil
		case <-timer.C:
		}
	}
}

func (r *Runner) CollectOnce(ctx context.Context) (model.Poll, time.Duration, error) {
	if r.Now == nil {
		r.Now = time.Now
	}
	startedAt := r.Now().UTC()
	result := r.Source.Fetch(ctx)
	observedAt := r.Now().UTC()
	duration := observedAt.Sub(startedAt)
	if duration < 0 {
		duration = 0
	}
	poll := model.Poll{
		ObservedAt: observedAt,
		Duration:   duration,
		Outcome:    result.Outcome,
		HTTPStatus: result.HTTPStatus,
		RawJSON:    result.RawJSON,
		Error:      result.Error,
		Counts:     result.Counts,
	}
	if err := r.Recorder.SavePoll(ctx, poll); err != nil {
		return model.Poll{}, 0, fmt.Errorf("persist poll: %w", err)
	}

	attributes := []any{
		"outcome", poll.Outcome,
		"http_status", poll.HTTPStatus,
		"duration_ms", poll.Duration.Milliseconds(),
		"normalized_counts", len(poll.Counts),
	}
	if poll.Error != "" {
		attributes = append(attributes, "error", poll.Error)
	}
	if poll.Outcome.SourceHealthy() {
		r.Logger.Info("poll recorded", attributes...)
	} else {
		r.Logger.Warn("poll recorded", attributes...)
	}
	return poll, result.RetryAfter, nil
}

func BackoffDelay(interval time.Duration, consecutiveFailures int, cap time.Duration) time.Duration {
	if consecutiveFailures <= 1 {
		return interval
	}
	delay := interval
	for failure := 1; failure < consecutiveFailures; failure++ {
		if delay >= cap/2 {
			return cap
		}
		delay *= 2
	}
	if delay > cap {
		return cap
	}
	return delay
}

func failureDelay(
	interval time.Duration,
	consecutiveFailures int,
	cap time.Duration,
	retryAfter time.Duration,
) time.Duration {
	delay := BackoffDelay(interval, consecutiveFailures, cap)
	if retryAfter > delay {
		return min(retryAfter, cap)
	}
	return delay
}
