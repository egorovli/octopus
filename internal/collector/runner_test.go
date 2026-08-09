package collector

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/egorovli/octopus/internal/model"
	"github.com/egorovli/octopus/internal/source"
)

type fakeSource struct {
	mu       sync.Mutex
	results  []source.Result
	calls    int
	inFlight int
	maximum  int
	cancel   context.CancelFunc
}

func (f *fakeSource) Fetch(context.Context) source.Result {
	f.mu.Lock()
	f.calls++
	f.inFlight++
	if f.inFlight > f.maximum {
		f.maximum = f.inFlight
	}
	index := f.calls - 1
	result := f.results[min(index, len(f.results)-1)]
	f.inFlight--
	if f.cancel != nil && f.calls >= 2 {
		f.cancel()
	}
	f.mu.Unlock()
	return result
}

type fakeRecorder struct {
	mu    sync.Mutex
	polls []model.Poll
	err   error
}

func (f *fakeRecorder) SavePoll(_ context.Context, poll model.Poll) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.polls = append(f.polls, poll)
	return nil
}

func TestCollectOncePersistsResult(t *testing.T) {
	t.Parallel()

	source := &fakeSource{results: []source.Result{{
		Outcome:    model.OutcomeOK,
		HTTPStatus: 200,
		RawJSON:    []byte(`[]`),
		Counts:     []model.Count{{LocationName: "Pool", ServiceGroup: "BASEN", PeopleCount: 4}},
	}}}
	recorder := &fakeRecorder{}
	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	times := []time.Time{now, now.Add(50 * time.Millisecond)}
	runner := &Runner{
		Source:   source,
		Recorder: recorder,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Minute,
		Now: func() time.Time {
			value := times[0]
			times = times[1:]
			return value
		},
	}
	poll, _, err := runner.CollectOnce(context.Background())
	if err != nil {
		t.Fatalf("CollectOnce() error = %v", err)
	}
	if poll.Duration != 50*time.Millisecond || len(recorder.polls) != 1 {
		t.Fatalf("poll = %+v, recorded = %d", poll, len(recorder.polls))
	}
}

func TestCollectOnceFailsWhenPersistenceFails(t *testing.T) {
	t.Parallel()

	runner := &Runner{
		Source:   &fakeSource{results: []source.Result{{Outcome: model.OutcomeOK}}},
		Recorder: &fakeRecorder{err: errors.New("disk full")},
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Minute,
	}
	if _, _, err := runner.CollectOnce(context.Background()); err == nil {
		t.Fatal("CollectOnce() error = nil")
	}
}

func TestRunnerPollsImmediatelyAndNeverOverlaps(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(context.Background())
	source := &fakeSource{
		results: []source.Result{{Outcome: model.OutcomeOK}},
		cancel:  cancel,
	}
	recorder := &fakeRecorder{}
	runner := &Runner{
		Source:   source,
		Recorder: recorder,
		Logger:   slog.New(slog.NewTextHandler(io.Discard, nil)),
		Interval: time.Millisecond,
	}
	if err := runner.Run(ctx); err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if source.calls != 2 || source.maximum != 1 || len(recorder.polls) != 2 {
		t.Fatalf("calls/max/recorded = %d/%d/%d", source.calls, source.maximum, len(recorder.polls))
	}
}

func TestBackoffDelay(t *testing.T) {
	t.Parallel()

	interval := 5 * time.Minute
	if got := BackoffDelay(interval, 1, time.Hour); got != interval {
		t.Fatalf("first failure delay = %s", got)
	}
	if got := BackoffDelay(interval, 3, time.Hour); got != 20*time.Minute {
		t.Fatalf("third failure delay = %s", got)
	}
	if got := BackoffDelay(interval, 10, time.Hour); got != time.Hour {
		t.Fatalf("capped delay = %s", got)
	}
	if got := failureDelay(interval, 1, time.Hour, 20*time.Minute); got != 20*time.Minute {
		t.Fatalf("Retry-After delay = %s", got)
	}
	if got := failureDelay(interval, 1, time.Hour, 2*time.Hour); got != time.Hour {
		t.Fatalf("capped Retry-After delay = %s", got)
	}
}
