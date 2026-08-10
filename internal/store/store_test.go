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

func TestStoreReadOnlyProjectsObservationsWithoutWriteAuthority(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "octopus.sqlite")
	writer, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	zero := int64(0)
	for index, poll := range []model.Poll{
		{
			ObservedAt: time.Date(2026, 8, 10, 8, 0, 0, 0, time.UTC),
			Outcome:    model.OutcomeOK,
			Counts: []model.Count{
				{LocationName: "GOS Suchy Las", ServiceGroup: "BASEN", PeopleCount: zero},
				{LocationName: "GOS Suchy Las", ServiceGroup: "SAUNA", PeopleCount: 4},
			},
		},
		{
			ObservedAt: time.Date(2026, 8, 10, 8, 5, 0, 0, time.UTC),
			Outcome:    model.OutcomeMissingGroup,
		},
	} {
		if err := writer.SavePoll(ctx, poll); err != nil {
			t.Fatalf("SavePoll(%d) error = %v", index, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("writer Close() error = %v", err)
	}

	reader, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly() error = %v", err)
	}
	defer reader.Close()
	observations, err := reader.ReadObservations(ctx, "GOS Suchy Las", "BASEN")
	if err != nil {
		t.Fatalf("ReadObservations() error = %v", err)
	}
	if len(observations) != 2 {
		t.Fatalf("len(observations) = %d, want 2", len(observations))
	}
	if observations[0].PeopleCount == nil || *observations[0].PeopleCount != 0 {
		t.Fatalf("first count = %v, want legitimate zero", observations[0].PeopleCount)
	}
	if observations[1].PeopleCount != nil || observations[1].Outcome != model.OutcomeMissingGroup {
		t.Fatalf("missing observation = %+v", observations[1])
	}
	polls, err := reader.ReadPollObservations(ctx, "GOS Suchy Las")
	if err != nil {
		t.Fatalf("ReadPollObservations() error = %v", err)
	}
	if len(polls) != 2 || polls[0].Counts["BASEN"] != 0 || polls[0].Counts["SAUNA"] != 4 {
		t.Fatalf("poll observations = %+v", polls)
	}
	if len(polls[1].Counts) != 0 || polls[1].Outcome != model.OutcomeMissingGroup {
		t.Fatalf("missing poll observation = %+v", polls[1])
	}
	if err := reader.SavePoll(ctx, model.Poll{
		ObservedAt: time.Now(),
		Outcome:    model.OutcomeOK,
	}); err == nil || !strings.Contains(err.Error(), "read-only") {
		t.Fatalf("SavePoll() error = %v, want read-only failure", err)
	}
}

func TestOpenReadOnlyRequiresExistingSchema(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	if _, err := OpenReadOnly(ctx, filepath.Join(t.TempDir(), "missing.sqlite")); err == nil {
		t.Fatal("OpenReadOnly() error = nil, want missing database failure")
	}
}

func TestReadOnlyStoreSeesConcurrentWALWrites(t *testing.T) {
	t.Parallel()

	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "octopus.sqlite")
	writer, err := Open(ctx, path)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer writer.Close()
	if err := writer.SavePoll(ctx, model.Poll{
		ObservedAt: time.Date(2026, 8, 10, 10, 0, 0, 0, time.UTC),
		Outcome:    model.OutcomeMissingGroup,
	}); err != nil {
		t.Fatalf("first SavePoll() error = %v", err)
	}

	reader, err := OpenReadOnly(ctx, path)
	if err != nil {
		t.Fatalf("OpenReadOnly() error = %v", err)
	}
	defer reader.Close()
	if err := writer.SavePoll(ctx, model.Poll{
		ObservedAt: time.Date(2026, 8, 10, 10, 5, 0, 0, time.UTC),
		Outcome:    model.OutcomeOK,
		Counts: []model.Count{{
			LocationName: "GOS Suchy Las",
			ServiceGroup: "BASEN",
			PeopleCount:  17,
		}},
	}); err != nil {
		t.Fatalf("concurrent SavePoll() error = %v", err)
	}
	observations, err := reader.ReadObservations(ctx, "GOS Suchy Las", "BASEN")
	if err != nil {
		t.Fatalf("ReadObservations() error = %v", err)
	}
	if len(observations) != 2 || observations[1].PeopleCount == nil || *observations[1].PeopleCount != 17 {
		t.Fatalf("observations after WAL write = %+v", observations)
	}
}
