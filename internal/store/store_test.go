package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egorovli/octopus/internal/model"
)

func TestStorePersistsPollsCountsAndRawPayload(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "data", "octopus.sqlite")
	database, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	poll := model.Poll{
		ObservedAt: now,
		Duration:   65 * time.Millisecond,
		Outcome:    model.OutcomeOK,
		HTTPStatus: 200,
		RawJSON:    []byte(`[{"name":"GOS Suchy Las"}]`),
		Counts: []model.Count{
			{LocationName: "GOS Suchy Las", ServiceGroup: "BASEN", PeopleCount: 42},
			{LocationName: "GOS Suchy Las", ServiceGroup: "SAUNA", PeopleCount: 7},
		},
	}
	if err := database.SavePoll(ctx, poll); err != nil {
		t.Fatalf("SavePoll() error = %v", err)
	}

	var pollCount, countCount int
	var rawJSON string
	if err := database.db.QueryRow("SELECT COUNT(*), raw_json FROM polls").Scan(&pollCount, &rawJSON); err != nil {
		t.Fatalf("query polls: %v", err)
	}
	if err := database.db.QueryRow("SELECT COUNT(*) FROM counts").Scan(&countCount); err != nil {
		t.Fatalf("query counts: %v", err)
	}
	if pollCount != 1 || countCount != 2 || rawJSON != string(poll.RawJSON) {
		t.Fatalf("persisted polls/counts/raw = %d/%d/%q", pollCount, countCount, rawJSON)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat() error = %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("database permissions = %o", info.Mode().Perm())
	}
}

func TestStoreKeepsMissingGroupDistinctFromZero(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "octopus.sqlite"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	if err := database.SavePoll(ctx, model.Poll{
		ObservedAt: time.Now(),
		Outcome:    model.OutcomeMissingGroup,
		HTTPStatus: 200,
		RawJSON:    []byte(`[{"name":"GOS Suchy Las","serviceGroups":[]}]`),
	}); err != nil {
		t.Fatalf("SavePoll() error = %v", err)
	}
	var countRows int
	if err := database.db.QueryRow("SELECT COUNT(*) FROM counts").Scan(&countRows); err != nil {
		t.Fatalf("query counts: %v", err)
	}
	if countRows != 0 {
		t.Fatalf("count rows = %d, want 0", countRows)
	}
}

func TestStoreHealthAndStaleness(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "octopus.sqlite"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	if _, err := database.CheckHealth(ctx, now, time.Minute, 5*time.Second, time.Hour); err == nil || !strings.Contains(err.Error(), "no polls") {
		t.Fatalf("CheckHealth() before poll error = %v", err)
	}
	if err := database.SavePoll(ctx, model.Poll{ObservedAt: now.Add(-30 * time.Second), Outcome: model.OutcomeHTTPError}); err != nil {
		t.Fatalf("SavePoll() error = %v", err)
	}
	health, err := database.CheckHealth(ctx, now, time.Minute, 5*time.Second, time.Hour)
	if err != nil {
		t.Fatalf("CheckHealth() error = %v", err)
	}
	if health.Outcome != model.OutcomeHTTPError || health.Age != 30*time.Second {
		t.Fatalf("health = %+v", health)
	}
	if _, err := database.CheckHealth(ctx, now.Add(3*time.Minute), time.Minute, 5*time.Second, time.Hour); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale CheckHealth() error = %v", err)
	}
}

func TestStoreHealthAllowsExponentialFailureBackoff(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "octopus.sqlite"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	for index := 0; index < 3; index++ {
		if err := database.SavePoll(ctx, model.Poll{
			ObservedAt: now.Add(time.Duration(index) * time.Minute),
			Outcome:    model.OutcomeHTTPError,
		}); err != nil {
			t.Fatalf("SavePoll() error = %v", err)
		}
	}

	health, err := database.CheckHealth(ctx, now.Add(6*time.Minute), time.Minute, 5*time.Second, time.Hour)
	if err != nil {
		t.Fatalf("CheckHealth() error = %v", err)
	}
	if health.ConsecutiveFailures != 3 || health.MaxAgeSeconds != 5*time.Minute.Seconds()+5 {
		t.Fatalf("health = %+v", health)
	}
}

func TestStoreExportIncludesCoverageRows(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	database, err := Open(ctx, filepath.Join(t.TempDir(), "octopus.sqlite"))
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer database.Close()

	now := time.Date(2026, 8, 10, 12, 0, 0, 0, time.UTC)
	for _, poll := range []model.Poll{
		{
			ObservedAt: now,
			Outcome:    model.OutcomeOK,
			HTTPStatus: 200,
			Counts:     []model.Count{{LocationName: "GOS Suchy Las", ServiceGroup: "BASEN", PeopleCount: 9}},
		},
		{
			ObservedAt: now.Add(time.Minute),
			Outcome:    model.OutcomeMissingGroup,
			HTTPStatus: 200,
		},
	} {
		if err := database.SavePoll(ctx, poll); err != nil {
			t.Fatalf("SavePoll() error = %v", err)
		}
	}
	var output bytes.Buffer
	if err := database.ExportCSV(ctx, &output); err != nil {
		t.Fatalf("ExportCSV() error = %v", err)
	}
	text := output.String()
	if !strings.Contains(text, "GOS Suchy Las,BASEN,9") || !strings.Contains(text, "missing_group,200") {
		t.Fatalf("export = %q", text)
	}
}

func TestStoreMigrationsAreIdempotent(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "octopus.sqlite")
	first, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("first Open() error = %v", err)
	}
	if err := first.Close(); err != nil {
		t.Fatalf("first Close() error = %v", err)
	}
	second, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("second Open() error = %v", err)
	}
	defer second.Close()
	var migrations int
	if err := second.db.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&migrations); err != nil {
		t.Fatalf("query migrations: %v", err)
	}
	if migrations != 1 {
		t.Fatalf("migration count = %d", migrations)
	}
}
