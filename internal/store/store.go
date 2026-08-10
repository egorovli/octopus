package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/egorovli/octopus/internal/model"
	_ "modernc.org/sqlite"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

type Store struct {
	db       *sql.DB
	path     string
	readOnly bool
}

type Observation struct {
	ObservedAt  time.Time
	Outcome     model.Outcome
	PeopleCount *int64
}

type PollObservation struct {
	ObservedAt time.Time
	Outcome    model.Outcome
	Counts     map[string]int64
}

type Health struct {
	LastPollAt          time.Time     `json:"last_poll_at_utc"`
	Age                 time.Duration `json:"-"`
	AgeSeconds          float64       `json:"age_seconds"`
	MaxAgeSeconds       float64       `json:"max_age_seconds"`
	Outcome             model.Outcome `json:"last_outcome"`
	ConsecutiveFailures int           `json:"consecutive_failures"`
}

func Open(ctx context.Context, path string) (*Store, error) {
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		directory := filepath.Dir(path)
		if err := os.MkdirAll(directory, 0o750); err != nil {
			return nil, fmt.Errorf("create database directory: %w", err)
		}
	}

	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("open SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	store := &Store{db: db, path: path}
	if err := store.configure(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if err := store.migrate(ctx); err != nil {
		db.Close()
		return nil, err
	}
	if path != ":memory:" && !strings.HasPrefix(path, "file:") {
		if err := os.Chmod(path, 0o600); err != nil {
			db.Close()
			return nil, fmt.Errorf("secure database permissions: %w", err)
		}
	}
	return store, nil
}

func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	if path == ":memory:" {
		return nil, fmt.Errorf("read-only SQLite requires a file-backed database")
	}
	dataSourceName := path
	if !strings.HasPrefix(path, "file:") {
		dataSourceName = "file:" + filepath.ToSlash(path) + "?mode=ro"
	} else if !strings.Contains(path, "?") {
		dataSourceName += "?mode=ro"
	} else {
		dataSourceName += "&mode=ro"
	}

	db, err := sql.Open("sqlite", dataSourceName)
	if err != nil {
		return nil, fmt.Errorf("open read-only SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	for _, statement := range []string{
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
		"PRAGMA query_only=ON",
	} {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			db.Close()
			return nil, fmt.Errorf("configure read-only SQLite with %q: %w", statement, err)
		}
	}
	store := &Store{db: db, path: path, readOnly: true}
	if err := store.CheckReadable(ctx); err != nil {
		db.Close()
		return nil, err
	}
	return store, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) SavePoll(ctx context.Context, poll model.Poll) error {
	if s.readOnly {
		return fmt.Errorf("store is read-only")
	}
	if poll.ObservedAt.IsZero() {
		return fmt.Errorf("observed timestamp is required")
	}
	if !poll.Outcome.Valid() {
		return fmt.Errorf("invalid outcome %q", poll.Outcome)
	}
	if poll.Duration < 0 {
		return fmt.Errorf("duration must be non-negative")
	}
	for _, count := range poll.Counts {
		if count.LocationName == "" || count.ServiceGroup == "" || count.PeopleCount < 0 {
			return fmt.Errorf("invalid normalized count")
		}
	}

	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin poll transaction: %w", err)
	}
	defer transaction.Rollback()

	result, err := transaction.ExecContext(ctx, `
		INSERT INTO polls (
			observed_at_utc, duration_ms, outcome, http_status, raw_json, error
		) VALUES (?, ?, ?, ?, ?, ?)
	`,
		poll.ObservedAt.UTC().Format(time.RFC3339Nano),
		poll.Duration.Milliseconds(),
		string(poll.Outcome),
		nullInt(poll.HTTPStatus),
		nullStringBytes(poll.RawJSON),
		nullString(poll.Error),
	)
	if err != nil {
		return fmt.Errorf("insert poll: %w", err)
	}
	pollID, err := result.LastInsertId()
	if err != nil {
		return fmt.Errorf("read poll id: %w", err)
	}

	for _, count := range poll.Counts {
		if _, err := transaction.ExecContext(ctx, `
			INSERT INTO counts (poll_id, location_name, service_group, people_count)
			VALUES (?, ?, ?, ?)
		`, pollID, count.LocationName, count.ServiceGroup, count.PeopleCount); err != nil {
			return fmt.Errorf("insert normalized count: %w", err)
		}
	}

	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit poll transaction: %w", err)
	}
	return nil
}

func (s *Store) ReadObservations(
	ctx context.Context,
	locationName string,
	serviceGroup string,
) ([]Observation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.observed_at_utc, p.outcome, c.people_count
		FROM polls p
		LEFT JOIN counts c
			ON c.poll_id = p.id
			AND c.location_name = ?
			AND c.service_group = ?
		ORDER BY p.observed_at_utc, p.id
	`, locationName, serviceGroup)
	if err != nil {
		return nil, fmt.Errorf("query observations: %w", err)
	}
	defer rows.Close()

	var observations []Observation
	for rows.Next() {
		var observedAtText, outcomeText string
		var peopleCount sql.NullInt64
		if err := rows.Scan(&observedAtText, &outcomeText, &peopleCount); err != nil {
			return nil, fmt.Errorf("scan observation: %w", err)
		}
		observedAt, err := time.Parse(time.RFC3339Nano, observedAtText)
		if err != nil {
			return nil, fmt.Errorf("parse observation timestamp: %w", err)
		}
		observation := Observation{
			ObservedAt: observedAt.UTC(),
			Outcome:    model.Outcome(outcomeText),
		}
		if peopleCount.Valid {
			value := peopleCount.Int64
			observation.PeopleCount = &value
		}
		observations = append(observations, observation)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate observations: %w", err)
	}
	return observations, nil
}

func (s *Store) ReadPollObservations(
	ctx context.Context,
	locationName string,
) ([]PollObservation, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT p.id, p.observed_at_utc, p.outcome, c.service_group, c.people_count
		FROM polls p
		LEFT JOIN counts c
			ON c.poll_id = p.id
			AND c.location_name = ?
		ORDER BY p.observed_at_utc, p.id, c.service_group
	`, locationName)
	if err != nil {
		return nil, fmt.Errorf("query poll observations: %w", err)
	}
	defer rows.Close()

	var observations []PollObservation
	var currentPollID int64 = -1
	for rows.Next() {
		var pollID int64
		var observedAtText, outcomeText string
		var serviceGroup sql.NullString
		var peopleCount sql.NullInt64
		if err := rows.Scan(&pollID, &observedAtText, &outcomeText, &serviceGroup, &peopleCount); err != nil {
			return nil, fmt.Errorf("scan poll observation: %w", err)
		}
		if pollID != currentPollID {
			observedAt, err := time.Parse(time.RFC3339Nano, observedAtText)
			if err != nil {
				return nil, fmt.Errorf("parse poll observation timestamp: %w", err)
			}
			observations = append(observations, PollObservation{
				ObservedAt: observedAt.UTC(),
				Outcome:    model.Outcome(outcomeText),
				Counts:     make(map[string]int64),
			})
			currentPollID = pollID
		}
		if serviceGroup.Valid && peopleCount.Valid {
			observations[len(observations)-1].Counts[serviceGroup.String] = peopleCount.Int64
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate poll observations: %w", err)
	}
	return observations, nil
}

func (s *Store) CheckReadable(ctx context.Context) error {
	var quickCheck string
	if err := s.db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&quickCheck); err != nil {
		return fmt.Errorf("run SQLite quick_check: %w", err)
	}
	if quickCheck != "ok" {
		return fmt.Errorf("SQLite quick_check returned %q", quickCheck)
	}
	var pollsTable string
	if err := s.db.QueryRowContext(ctx, `
		SELECT name
		FROM sqlite_master
		WHERE type = 'table' AND name = 'polls'
	`).Scan(&pollsTable); err != nil {
		return fmt.Errorf("find polls table: %w", err)
	}
	return nil
}

func (s *Store) CheckHealth(
	ctx context.Context,
	now time.Time,
	interval time.Duration,
	httpTimeout time.Duration,
	maximumBackoff time.Duration,
) (Health, error) {
	var quickCheck string
	if err := s.db.QueryRowContext(ctx, "PRAGMA quick_check(1)").Scan(&quickCheck); err != nil {
		return Health{}, fmt.Errorf("run SQLite quick_check: %w", err)
	}
	if quickCheck != "ok" {
		return Health{}, fmt.Errorf("SQLite quick_check returned %q", quickCheck)
	}

	var observedAtText string
	var outcome string
	err := s.db.QueryRowContext(ctx, `
		SELECT observed_at_utc, outcome
		FROM polls
		ORDER BY id DESC
		LIMIT 1
	`).Scan(&observedAtText, &outcome)
	if errors.Is(err, sql.ErrNoRows) {
		return Health{}, fmt.Errorf("no polls have been recorded")
	}
	if err != nil {
		return Health{}, fmt.Errorf("read latest poll: %w", err)
	}
	observedAt, err := time.Parse(time.RFC3339Nano, observedAtText)
	if err != nil {
		return Health{}, fmt.Errorf("parse latest poll timestamp: %w", err)
	}
	age := now.UTC().Sub(observedAt.UTC())
	if age < -time.Minute {
		return Health{}, fmt.Errorf("latest poll timestamp is in the future")
	}
	consecutiveFailures, err := s.consecutiveFailures(ctx)
	if err != nil {
		return Health{}, err
	}
	backoffCap := max(maximumBackoff, interval)
	expectedDelay := failureDelay(interval, consecutiveFailures, backoffCap)
	maxAge := expectedDelay + interval + httpTimeout
	if age > maxAge {
		return Health{}, fmt.Errorf("latest poll is stale: age %s exceeds %s", age.Round(time.Second), maxAge)
	}

	return Health{
		LastPollAt:          observedAt.UTC(),
		Age:                 age,
		AgeSeconds:          age.Seconds(),
		MaxAgeSeconds:       maxAge.Seconds(),
		Outcome:             model.Outcome(outcome),
		ConsecutiveFailures: consecutiveFailures,
	}, nil
}

func (s *Store) ExportCSV(ctx context.Context, output io.Writer) error {
	rows, err := s.db.QueryContext(ctx, `
		SELECT
			p.id,
			p.observed_at_utc,
			p.outcome,
			p.http_status,
			p.duration_ms,
			c.location_name,
			c.service_group,
			c.people_count,
			p.error
		FROM polls p
		LEFT JOIN counts c ON c.poll_id = p.id
		ORDER BY p.id, c.location_name, c.service_group
	`)
	if err != nil {
		return fmt.Errorf("query export: %w", err)
	}
	defer rows.Close()

	writer := csv.NewWriter(output)
	if err := writer.Write([]string{
		"poll_id", "observed_at_utc", "outcome", "http_status", "duration_ms",
		"location_name", "service_group", "people_count", "error",
	}); err != nil {
		return fmt.Errorf("write export header: %w", err)
	}
	for rows.Next() {
		var pollID int64
		var observedAt, outcome string
		var httpStatus, peopleCount sql.NullInt64
		var durationMS int64
		var locationName, serviceGroup, pollError sql.NullString
		if err := rows.Scan(
			&pollID,
			&observedAt,
			&outcome,
			&httpStatus,
			&durationMS,
			&locationName,
			&serviceGroup,
			&peopleCount,
			&pollError,
		); err != nil {
			return fmt.Errorf("scan export row: %w", err)
		}
		record := []string{
			strconv.FormatInt(pollID, 10),
			observedAt,
			outcome,
			nullIntString(httpStatus),
			strconv.FormatInt(durationMS, 10),
			locationName.String,
			serviceGroup.String,
			nullIntString(peopleCount),
			pollError.String,
		}
		if err := writer.Write(record); err != nil {
			return fmt.Errorf("write export row: %w", err)
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate export rows: %w", err)
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		return fmt.Errorf("flush export: %w", err)
	}
	return nil
}

func (s *Store) configure(ctx context.Context) error {
	pragmas := []string{
		"PRAGMA busy_timeout=5000",
		"PRAGMA foreign_keys=ON",
		"PRAGMA journal_mode=WAL",
		"PRAGMA synchronous=NORMAL",
	}
	for _, statement := range pragmas {
		if _, err := s.db.ExecContext(ctx, statement); err != nil {
			return fmt.Errorf("configure SQLite with %q: %w", statement, err)
		}
	}
	return nil
}

func (s *Store) migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version    TEXT PRIMARY KEY,
			applied_at TEXT NOT NULL
		)
	`); err != nil {
		return fmt.Errorf("create schema migrations table: %w", err)
	}

	entries, err := fs.ReadDir(migrationFiles, "migrations")
	if err != nil {
		return fmt.Errorf("list embedded migrations: %w", err)
	}
	sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		if err := s.applyMigration(ctx, entry.Name()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) applyMigration(ctx context.Context, name string) error {
	var alreadyApplied int
	err := s.db.QueryRowContext(ctx,
		"SELECT 1 FROM schema_migrations WHERE version = ?",
		name,
	).Scan(&alreadyApplied)
	if err == nil {
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("check migration %s: %w", name, err)
	}

	contents, err := migrationFiles.ReadFile("migrations/" + name)
	if err != nil {
		return fmt.Errorf("read migration %s: %w", name, err)
	}
	transaction, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin migration %s: %w", name, err)
	}
	defer transaction.Rollback()
	if _, err := transaction.ExecContext(ctx, string(contents)); err != nil {
		return fmt.Errorf("apply migration %s: %w", name, err)
	}
	if _, err := transaction.ExecContext(ctx,
		"INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)",
		name,
		time.Now().UTC().Format(time.RFC3339Nano),
	); err != nil {
		return fmt.Errorf("record migration %s: %w", name, err)
	}
	if err := transaction.Commit(); err != nil {
		return fmt.Errorf("commit migration %s: %w", name, err)
	}
	return nil
}

func (s *Store) consecutiveFailures(ctx context.Context) (int, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT outcome
		FROM polls
		ORDER BY id DESC
		LIMIT 64
	`)
	if err != nil {
		return 0, fmt.Errorf("read recent poll outcomes: %w", err)
	}
	defer rows.Close()

	failures := 0
	for rows.Next() {
		var outcome model.Outcome
		if err := rows.Scan(&outcome); err != nil {
			return 0, fmt.Errorf("scan recent poll outcome: %w", err)
		}
		if outcome.SourceHealthy() {
			break
		}
		failures++
	}
	if err := rows.Err(); err != nil {
		return 0, fmt.Errorf("iterate recent poll outcomes: %w", err)
	}
	return failures, nil
}

func failureDelay(interval time.Duration, consecutiveFailures int, cap time.Duration) time.Duration {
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

func nullInt(value int) any {
	if value == 0 {
		return nil
	}
	return value
}

func nullString(value string) any {
	if value == "" {
		return nil
	}
	return value
}

func nullStringBytes(value []byte) any {
	if len(value) == 0 {
		return nil
	}
	return string(value)
}

func nullIntString(value sql.NullInt64) string {
	if !value.Valid {
		return ""
	}
	return strconv.FormatInt(value.Int64, 10)
}
