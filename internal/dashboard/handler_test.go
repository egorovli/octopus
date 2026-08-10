package dashboard

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egorovli/octopus/internal/model"
	"github.com/egorovli/octopus/internal/store"
)

func TestDashboardHandlerBuildsViewFromSQLite(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 12*time.Hour)
	defer fixture.database.Close()

	for index, date := range []time.Time{
		fixture.localDate(2026, time.July, 20),
		fixture.localDate(2026, time.July, 27),
		fixture.localDate(2026, time.August, 3),
	} {
		fixture.saveCount(date.Add(8*time.Hour), int64(10+index*10))
		fixture.saveCount(date.Add(20*time.Hour), int64(20+index*10))
	}
	selected := fixture.localDate(2026, time.August, 10)
	fixture.saveCount(selected.Add(8*time.Hour), 0)
	fixture.saveMissing(selected.Add(8*time.Hour + 5*time.Minute))
	fixture.saveCount(selected.Add(8*time.Hour+10*time.Minute), 12)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil)
	fixture.handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("Cache-Control = %q", response.Header().Get("Cache-Control"))
	}

	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Selection != (Selection{Month: "2026-08", Cohort: "weekday", SelectedDate: "2026-08-10"}) {
		t.Fatalf("selection = %+v", view.Selection)
	}
	if view.Current.PeopleCount == nil || *view.Current.PeopleCount != 12 || view.Current.Freshness != "fresh" {
		t.Fatalf("current = %+v", view.Current)
	}
	if view.CohortDayCount != 3 {
		t.Fatalf("cohort days = %d, want 3", view.CohortDayCount)
	}
	point := aggregateAt(view.Aggregate, 8*60)
	if point == nil || point.Median != 20 || point.P10 == nil || *point.P10 != 12 || point.P90 == nil || *point.P90 != 28 {
		t.Fatalf("08:00 aggregate = %+v", point)
	}
	if len(view.SelectedDay) != 3 {
		t.Fatalf("selected day points = %d, want 3", len(view.SelectedDay))
	}
	if view.SelectedDay[0].PeopleCount == nil || *view.SelectedDay[0].PeopleCount != 0 {
		t.Fatalf("first selected point = %+v, want legitimate zero", view.SelectedDay[0])
	}
	if view.SelectedDay[1].PeopleCount != nil || view.SelectedDay[1].Outcome != model.OutcomeMissingGroup {
		t.Fatalf("missing selected point = %+v", view.SelectedDay[1])
	}
	calendarDay := calendarAt(view.Calendar, "2026-08-10")
	if calendarDay == nil || !calendarDay.HasData || calendarDay.Complete || calendarDay.ColorIntensity != nil {
		t.Fatalf("current calendar day = %+v, want selectable partial day without color", calendarDay)
	}
	if view.CalendarScale.MaximumMeanPeople == nil || *view.CalendarScale.MaximumMeanPeople != 34 {
		t.Fatalf("calendar scale = %+v, want 34", view.CalendarScale)
	}
	if view.Chart.YMaximum != 40 || view.Chart.StartMinute != 8*60 || view.Chart.EndMinute != 20*60 {
		t.Fatalf("chart domain = %+v", view.Chart)
	}
}

func TestDashboardHandlerValidatesTheExternalContract(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	fixture.saveCount(fixture.localDate(2026, time.August, 10).Add(8*time.Hour), 4)

	tests := []struct {
		name   string
		method string
		path   string
		status int
	}{
		{name: "unknown cohort", method: http.MethodGet, path: "/api/v1/dashboard?cohort=holiday", status: http.StatusBadRequest},
		{name: "mismatched selected day", method: http.MethodGet, path: "/api/v1/dashboard?month=2026-07&selected_date=2026-08-10", status: http.StatusBadRequest},
		{name: "repeated parameter", method: http.MethodGet, path: "/api/v1/dashboard?cohort=all&cohort=weekday", status: http.StatusBadRequest},
		{name: "unknown parameter", method: http.MethodGet, path: "/api/v1/dashboard?from=2020-01-01", status: http.StatusBadRequest},
		{name: "write method", method: http.MethodPost, path: "/api/v1/dashboard", status: http.StatusMethodNotAllowed},
		{name: "legacy health route", method: http.MethodGet, path: "/healthz", status: http.StatusNotFound},
		{name: "unknown route", method: http.MethodGet, path: "/admin", status: http.StatusNotFound},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := httptest.NewRecorder()
			fixture.handler.ServeHTTP(response, httptest.NewRequest(test.method, test.path, nil))
			if response.Code != test.status {
				t.Fatalf("status = %d, want %d; body = %s", response.Code, test.status, response.Body.String())
			}
		})
	}
}

func TestDashboardHandlerServesSelfContainedShellAndHealth(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()

	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("shell status = %d", response.Code)
	}
	body := response.Body.String()
	if !strings.Contains(body, "/assets/d3.min.js") || strings.Contains(body, "https://") || strings.Contains(body, "http://") {
		t.Fatalf("shell does not use only embedded assets: %s", body)
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("CSP = %q", response.Header().Get("Content-Security-Policy"))
	}

	for _, path := range []string{"/health", "/ready"} {
		response = httptest.NewRecorder()
		fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != http.StatusOK || response.Body.String() != "{\"status\":\"ok\"}\n" {
			t.Fatalf("%s status/body = %d/%q", path, response.Code, response.Body.String())
		}
	}
}

func TestDashboardHealthRemainsLiveWhenReadinessFails(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	if err := fixture.database.Close(); err != nil {
		t.Fatalf("close database: %v", err)
	}

	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/health", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("health status = %d, want %d", response.Code, http.StatusOK)
	}

	response = httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/ready", nil))
	if response.Code != http.StatusServiceUnavailable {
		t.Fatalf("readiness status = %d, want %d", response.Code, http.StatusServiceUnavailable)
	}
}

func TestDashboardViewMarksStaleCurrentAndPreservesHistoricalSelection(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	oldDate := fixture.localDate(2026, time.July, 10)
	fixture.saveCount(oldDate.Add(10*time.Hour), 0)

	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?month=2026-07&cohort=weekday&selected_date=2026-07-10", nil)
	fixture.handler.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Current.PeopleCount == nil || *view.Current.PeopleCount != 0 || view.Current.Freshness != "stale" {
		t.Fatalf("current = %+v", view.Current)
	}
	if view.Selection.SelectedDate != "2026-07-10" {
		t.Fatalf("selected date = %q", view.Selection.SelectedDate)
	}
}

func TestDashboardCoverageUsesWarsawDSTDayLength(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixtureAt(
		t,
		time.Hour,
		time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC),
	)
	defer fixture.database.Close()

	for _, date := range []time.Time{
		fixture.localDate(2026, time.March, 29),
		fixture.localDate(2026, time.October, 25),
	} {
		end := date.AddDate(0, 0, 1)
		for observedAt := date; observedAt.Before(end); observedAt = observedAt.Add(time.Hour) {
			fixture.saveCount(observedAt, 8)
		}
	}

	for _, date := range []string{"2026-03-29", "2026-10-25"} {
		response := httptest.NewRecorder()
		request := httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?month="+date[:7]+"&cohort=sun&selected_date="+date, nil)
		fixture.handler.ServeHTTP(response, request)
		if response.Code != http.StatusOK {
			t.Fatalf("%s status = %d; body = %s", date, response.Code, response.Body.String())
		}
		var view ViewModel
		if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
			t.Fatalf("decode %s response: %v", date, err)
		}
		day := calendarAt(view.Calendar, date)
		if day == nil || !day.Complete || day.PollCoverage != 1 {
			t.Fatalf("%s calendar day = %+v, want complete 100%% coverage", date, day)
		}
	}
}

func TestDashboardSelectedDayBreaksAcrossMissingPollWindow(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	date := fixture.localDate(2026, time.August, 10)
	fixture.saveCount(date.Add(8*time.Hour), 4)
	fixture.saveCount(date.Add(8*time.Hour+20*time.Minute), 6)

	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if len(view.SelectedDay) != 2 || !view.SelectedDay[1].BreakBefore {
		t.Fatalf("selected day = %+v, want break before second point", view.SelectedDay)
	}
}

func TestDashboardEmptyHistoryDoesNotInventCurrentOccupancy(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	fixture.saveMissing(fixture.localDate(2026, time.August, 10).Add(8 * time.Hour))

	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d; body = %s", response.Code, response.Body.String())
	}
	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Current.PeopleCount != nil || view.Current.Freshness != "unavailable" || view.Selection.SelectedDate != "" {
		t.Fatalf("empty-history view = %+v", view)
	}
}

type dashboardFixture struct {
	t            *testing.T
	database     *store.Store
	handler      http.Handler
	location     *time.Location
	locationName string
	serviceGroup string
}

func newDashboardFixture(t *testing.T, interval time.Duration) dashboardFixture {
	return newDashboardFixtureAt(
		t,
		interval,
		time.Date(2026, time.August, 10, 12, 0, 0, 0, time.UTC),
	)
}

func newDashboardFixtureAt(t *testing.T, interval time.Duration, now time.Time) dashboardFixture {
	t.Helper()
	ctx := context.Background()
	database, err := store.Open(ctx, filepath.Join(t.TempDir(), "octopus.sqlite"))
	if err != nil {
		t.Fatalf("store.Open() error = %v", err)
	}
	location, err := time.LoadLocation(TimeZoneName)
	if err != nil {
		database.Close()
		t.Fatalf("LoadLocation() error = %v", err)
	}
	service, err := NewService(database, ServiceOptions{
		LocationName: "GOS Suchy Las",
		ServiceGroup: "BASEN",
		PollInterval: interval,
		Now: func() time.Time {
			return now
		},
	})
	if err != nil {
		database.Close()
		t.Fatalf("NewService() error = %v", err)
	}
	handler, err := NewHandler(service)
	if err != nil {
		database.Close()
		t.Fatalf("NewHandler() error = %v", err)
	}
	return dashboardFixture{
		t:            t,
		database:     database,
		handler:      handler,
		location:     location,
		locationName: "GOS Suchy Las",
		serviceGroup: "BASEN",
	}
}

func (f dashboardFixture) localDate(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, f.location)
}

func (f dashboardFixture) saveCount(observedAt time.Time, count int64) {
	f.t.Helper()
	if err := f.database.SavePoll(context.Background(), model.Poll{
		ObservedAt: observedAt.UTC(),
		Outcome:    model.OutcomeOK,
		HTTPStatus: http.StatusOK,
		Counts: []model.Count{{
			LocationName: f.locationName,
			ServiceGroup: f.serviceGroup,
			PeopleCount:  count,
		}},
	}); err != nil {
		f.t.Fatalf("SavePoll(count) error = %v", err)
	}
}

func (f dashboardFixture) saveMissing(observedAt time.Time) {
	f.t.Helper()
	if err := f.database.SavePoll(context.Background(), model.Poll{
		ObservedAt: observedAt.UTC(),
		Outcome:    model.OutcomeMissingGroup,
		HTTPStatus: http.StatusOK,
	}); err != nil {
		f.t.Fatalf("SavePoll(missing) error = %v", err)
	}
}

func aggregateAt(points []AggregatePoint, minute int) *AggregatePoint {
	for index := range points {
		if points[index].MinuteOfDay == minute {
			return &points[index]
		}
	}
	return nil
}

func calendarAt(days []CalendarDay, date string) *CalendarDay {
	for index := range days {
		if days[index].Date == date {
			return &days[index]
		}
	}
	return nil
}
