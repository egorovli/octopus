package dashboard

import (
	"context"
	"encoding/json"
	"math"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/egorovli/octopus/internal/model"
	"github.com/egorovli/octopus/internal/store"
)

func TestDashboardHandlerBuildsMultiGroupViewFromSQLite(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 12*time.Hour)
	defer fixture.database.Close()

	for index, date := range []time.Time{
		fixture.localDate(2026, time.July, 20),
		fixture.localDate(2026, time.July, 27),
		fixture.localDate(2026, time.August, 3),
	} {
		fixture.saveCounts(date.Add(8*time.Hour), map[string]int64{"BASEN": int64(10 + index*10), "SAUNA": int64(2 + index)})
		fixture.saveCounts(date.Add(20*time.Hour), map[string]int64{"BASEN": int64(20 + index*10), "SAUNA": int64(4 + index)})
	}
	selected := fixture.localDate(2026, time.August, 10)
	fixture.saveCounts(selected.Add(8*time.Hour), map[string]int64{"BASEN": 0, "SAUNA": 1})
	fixture.saveMissing(selected.Add(8*time.Hour + 5*time.Minute))
	fixture.saveCounts(selected.Add(8*time.Hour+10*time.Minute), map[string]int64{"BASEN": 12, "SAUNA": 3})

	view := fixture.getView("/api/v1/dashboard")
	if view.Selection.Month != "2026-08" || view.Selection.Cohort != "weekday" || view.Selection.SelectedDate != "2026-08-10" || view.Selection.AnalysisStart != "2026-07-20" || view.Selection.AnalysisEnd != "2026-08-10" {
		t.Fatalf("selection = %+v", view.Selection)
	}
	if !reflect.DeepEqual(view.Selection.ServiceGroups, []string{"BASEN", "SAUNA"}) {
		t.Fatalf("selected groups = %v", view.Selection.ServiceGroups)
	}
	basen := serviceGroupAt(view.ServiceGroups, "BASEN")
	if basen == nil || basen.Current.PeopleCount == nil || *basen.Current.PeopleCount != 12 || basen.Current.Freshness != "fresh" {
		t.Fatalf("BASEN = %+v", basen)
	}
	if basen.CohortDayCount != 4 {
		t.Fatalf("BASEN cohort days = %d, want 4", basen.CohortDayCount)
	}
	point := aggregateAt(basen.Aggregate, 8*60)
	if point == nil || point.Median == nil || *point.Median != 15 || point.P10 == nil || math.Abs(*point.P10-7.2) > 0.001 || point.P90 == nil || math.Abs(*point.P90-27) > 0.001 {
		t.Fatalf("08:00 aggregate = %+v", point)
	}
	selectedBasen := selectedGroupAt(view.SelectedDay, "BASEN")
	if selectedBasen == nil || len(selectedBasen.Points) != 3 {
		t.Fatalf("selected BASEN = %+v", selectedBasen)
	}
	if selectedBasen.Points[0].PeopleCount == nil || *selectedBasen.Points[0].PeopleCount != 0 {
		t.Fatalf("first selected point = %+v, want legitimate zero", selectedBasen.Points[0])
	}
	if selectedBasen.Points[1].PeopleCount != nil || selectedBasen.Points[1].Outcome != model.OutcomeMissingGroup {
		t.Fatalf("missing selected point = %+v", selectedBasen.Points[1])
	}
	calendarDay := calendarAt(view.Calendar, "2026-08-10")
	if calendarDay == nil || !calendarDay.HasData || calendarDay.Complete || !calendarDay.Selectable {
		t.Fatalf("current calendar day = %+v", calendarDay)
	}
	calendarBasen := calendarGroupAt(calendarDay.Groups, "BASEN")
	if calendarBasen == nil || len(calendarBasen.Points) != 1 || calendarBasen.Points[0].PeopleCount != 6 {
		t.Fatalf("calendar BASEN = %+v, want 08:00 bucket median 6", calendarBasen)
	}
	if basen.CalendarMaximumPeople != 40 {
		t.Fatalf("BASEN calendar maximum = %v, want 40", basen.CalendarMaximumPeople)
	}
	if view.OverviewChart.YMaximum != 40 || view.OverviewChart.StartMinute != 8*60 || view.OverviewChart.EndMinute != 20*60 {
		t.Fatalf("overview chart domain = %+v", view.OverviewChart)
	}
	if view.ObservationChart.YMaximum != 20 || view.ObservationChart.StartMinute != 8*60 || view.ObservationChart.EndMinute != 9*60 {
		t.Fatalf("observation chart domain = %+v", view.ObservationChart)
	}
	if view.CalendarChart.StartMinute != 8*60 || view.CalendarChart.EndMinute != 20*60 {
		t.Fatalf("calendar chart domain = %+v", view.CalendarChart)
	}
}

func TestDashboardKeepsObservationWhenAnalysisCohortHasNoMatchingDay(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	fixture.saveCounts(fixture.localDate(2026, time.August, 10).Add(8*time.Hour), map[string]int64{"BASEN": 4, "SAUNA": 1})

	response := httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/dashboard?month=2026-08&cohort=tue&group=BASEN&group=SAUNA&show-sum=1", nil))
	if response.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d; body = %s", response.Code, http.StatusOK, response.Body.String())
	}
	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if view.Selection.Month != "2026-08" || view.Selection.Cohort != "tue" || view.Selection.SelectedDate != "2026-08-10" || view.Selection.AnalysisStart != "2026-08-10" || view.Selection.AnalysisEnd != "2026-08-10" {
		t.Fatalf("selection = %+v", view.Selection)
	}
	if !reflect.DeepEqual(groupIDs(view.ServiceGroups), []string{"BASEN", "SAUNA"}) {
		t.Fatalf("service groups = %v", groupIDs(view.ServiceGroups))
	}
	if !view.Selection.ShowSum || view.Sum == nil || view.Sum.Current.PeopleCount == nil || *view.Sum.Current.PeopleCount != 5 {
		t.Fatalf("sum = %+v; selection = %+v", view.Sum, view.Selection)
	}
	if len(view.Sum.Aggregate) != 96 || view.Sum.CohortDayCount != 0 || len(view.Sum.SelectedDay) != 1 || view.Sum.SelectedDay[0].PeopleCount == nil || *view.Sum.SelectedDay[0].PeopleCount != 5 {
		t.Fatalf("decoupled sum series = %+v", view.Sum)
	}
	if len(view.Calendar) != 31 || len(view.SelectedDay) != 2 || view.OverviewChart.YMaximum != 10 || view.ObservationChart.YMaximum != 10 {
		t.Fatalf("decoupled cohort view = %+v", view)
	}
	day := calendarAt(view.Calendar, "2026-08-10")
	if day == nil || !day.Selectable {
		t.Fatalf("calendar day = %+v, want independently selectable", day)
	}
}

func TestDashboardDiscoversGroupsAndBuildsStrictSum(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 12*time.Hour)
	defer fixture.database.Close()
	for index, values := range []map[string]int64{
		{"BASEN": 0, "SAUNA": 100},
		{"BASEN": 100, "SAUNA": 0},
		{"BASEN": 100, "SAUNA": 100},
	} {
		date := fixture.localDate(2026, time.August, 5+index)
		fixture.saveCounts(date.Add(8*time.Hour), values)
		fixture.saveCounts(date.Add(20*time.Hour), values)
	}
	selected := fixture.localDate(2026, time.August, 10)
	fixture.saveCounts(selected.Add(8*time.Hour), map[string]int64{"BASEN": 5, "SAUNA": 2, "NEW_SERVICE_42": 9})
	fixture.saveCounts(selected.Add(8*time.Hour+5*time.Minute), map[string]int64{"BASEN": 6, "NEW_SERVICE_42": 10})

	view := fixture.getView("/api/v1/dashboard?cohort=all&group=BASEN&group=SAUNA&show-sum=1")
	if !reflect.DeepEqual(groupIDs(view.ServiceGroups), []string{"BASEN", "SAUNA", "NEW_SERVICE_42"}) {
		t.Fatalf("discovered groups = %v", groupIDs(view.ServiceGroups))
	}
	if !view.Selection.ShowSum || view.Sum == nil {
		t.Fatalf("sum selection/view = %+v/%+v", view.Selection, view.Sum)
	}
	sumPoint := aggregateAt(view.Sum.Aggregate, 8*60)
	if sumPoint == nil || sumPoint.Median == nil || *sumPoint.Median != 100 || sumPoint.P10 == nil || sumPoint.P25 == nil || sumPoint.P75 == nil || sumPoint.P90 == nil || sumPoint.ContributingDays != 4 {
		t.Fatalf("sum aggregate = %+v, want median and percentile intervals across four daily sums", sumPoint)
	}
	basenPoint := aggregateAt(serviceGroupAt(view.ServiceGroups, "BASEN").Aggregate, 8*60)
	saunaPoint := aggregateAt(serviceGroupAt(view.ServiceGroups, "SAUNA").Aggregate, 8*60)
	if basenPoint.Median == nil || saunaPoint.Median == nil || *basenPoint.Median+*saunaPoint.Median == *sumPoint.Median {
		t.Fatalf("independent medians = %+v/%+v, want their sum distinct from combined median %+v", basenPoint, saunaPoint, sumPoint)
	}
	if len(view.Sum.SelectedDay) != 2 || view.Sum.SelectedDay[0].PeopleCount == nil || *view.Sum.SelectedDay[0].PeopleCount != 7 || view.Sum.SelectedDay[1].PeopleCount != nil {
		t.Fatalf("selected-day strict sum = %+v", view.Sum.SelectedDay)
	}
	if view.Sum.Current.PeopleCount == nil || *view.Sum.Current.PeopleCount != 7 {
		t.Fatalf("current strict sum = %+v, want latest synchronized total", view.Sum.Current)
	}

	off := fixture.getView("/api/v1/dashboard?group=&show-sum=1")
	if len(off.Selection.ServiceGroups) != 0 || off.Selection.ShowSum || off.Sum != nil || off.OverviewChart.YMaximum != 10 || off.ObservationChart.YMaximum != 10 {
		t.Fatalf("all-off view = %+v", off)
	}
}

func TestDashboardAnalysisRangeIsInclusiveAndIndependentFromSelectedDate(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixtureAt(t, 12*time.Hour, time.Date(2026, time.August, 12, 12, 0, 0, 0, time.UTC))
	defer fixture.database.Close()
	fixture.saveCount(fixture.localDate(2026, time.August, 8).Add(8*time.Hour), 80)
	fixture.saveCount(fixture.localDate(2026, time.August, 10).Add(8*time.Hour), 10)
	fixture.saveCount(fixture.localDate(2026, time.August, 11).Add(8*time.Hour), 20)

	oneDay := fixture.getView("/api/v1/dashboard?month=2026-08&selected-date=2026-08-11&cohort=weekday&analysis-start=2026-08-10&analysis-end=2026-08-10")
	oneDayPoint := aggregateAt(serviceGroupAt(oneDay.ServiceGroups, "BASEN").Aggregate, 8*60)
	selected := selectedGroupAt(oneDay.SelectedDay, "BASEN")
	if oneDayPoint == nil || oneDayPoint.Median == nil || *oneDayPoint.Median != 10 || oneDayPoint.ContributingDays != 1 {
		t.Fatalf("one-day inclusive aggregate = %+v", oneDayPoint)
	}
	if selected == nil || len(selected.Points) != 1 || selected.Points[0].PeopleCount == nil || *selected.Points[0].PeopleCount != 20 {
		t.Fatalf("selected observation = %+v", selected)
	}
	if day := calendarAt(oneDay.Calendar, "2026-08-08"); day == nil || !day.Selectable {
		t.Fatalf("weekend calendar day = %+v, want selectable under weekday analysis", day)
	}

	twoDays := fixture.getView("/api/v1/dashboard?month=2026-08&selected-date=2026-08-11&cohort=weekday&analysis-start=2026-08-10&analysis-end=2026-08-11")
	twoDayPoint := aggregateAt(serviceGroupAt(twoDays.ServiceGroups, "BASEN").Aggregate, 8*60)
	if twoDayPoint == nil || twoDayPoint.Median == nil || *twoDayPoint.Median != 15 || twoDayPoint.ContributingDays != 2 || twoDayPoint.P10 != nil || twoDayPoint.P25 != nil || twoDayPoint.P75 != nil || twoDayPoint.P90 != nil {
		t.Fatalf("two-day inclusive aggregate = %+v", twoDayPoint)
	}
	if !reflect.DeepEqual(oneDay.SelectedDay, twoDays.SelectedDay) || oneDay.ObservationChart != twoDays.ObservationChart {
		t.Fatalf("observation changed with analysis range: one=%+v/%+v two=%+v/%+v", oneDay.SelectedDay, oneDay.ObservationChart, twoDays.SelectedDay, twoDays.ObservationChart)
	}

	weekendObservation := fixture.getView("/api/v1/dashboard?month=2026-08&selected-date=2026-08-08&cohort=weekday&analysis-start=2026-08-10&analysis-end=2026-08-11")
	if weekendObservation.Selection.SelectedDate != "2026-08-08" || weekendObservation.Selection.Cohort != "weekday" {
		t.Fatalf("independent selection = %+v", weekendObservation.Selection)
	}
}

func TestDashboardDefaultsAnalysisToLatestFiftySixCalendarDays(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixtureAt(t, 24*time.Hour, time.Date(2026, time.August, 12, 12, 0, 0, 0, time.UTC))
	defer fixture.database.Close()
	first := fixture.localDate(2026, time.June, 1)
	last := fixture.localDate(2026, time.August, 10)
	fixture.saveCount(first.Add(8*time.Hour), 1)
	fixture.saveCount(last.Add(8*time.Hour), 2)

	view := fixture.getView("/api/v1/dashboard")
	if view.Selection.AnalysisStart != "2026-06-16" || view.Selection.AnalysisEnd != "2026-08-10" {
		t.Fatalf("default analysis range = %s..%s, want latest 56 calendar days", view.Selection.AnalysisStart, view.Selection.AnalysisEnd)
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
		{name: "mismatched selected day", method: http.MethodGet, path: "/api/v1/dashboard?month=2026-07&selected-date=2026-08-10", status: http.StatusBadRequest},
		{name: "repeated scalar parameter", method: http.MethodGet, path: "/api/v1/dashboard?cohort=all&cohort=weekday", status: http.StatusBadRequest},
		{name: "unknown group", method: http.MethodGet, path: "/api/v1/dashboard?group=UNKNOWN", status: http.StatusBadRequest},
		{name: "mixed empty group", method: http.MethodGet, path: "/api/v1/dashboard?group=&group=BASEN", status: http.StatusBadRequest},
		{name: "invalid sum flag", method: http.MethodGet, path: "/api/v1/dashboard?show-sum=true", status: http.StatusBadRequest},
		{name: "partial analysis range", method: http.MethodGet, path: "/api/v1/dashboard?analysis-start=2026-08-10", status: http.StatusBadRequest},
		{name: "reversed analysis range", method: http.MethodGet, path: "/api/v1/dashboard?analysis-start=2026-08-10&analysis-end=2026-08-09", status: http.StatusBadRequest},
		{name: "analysis outside history", method: http.MethodGet, path: "/api/v1/dashboard?analysis-start=2026-08-09&analysis-end=2026-08-10", status: http.StatusBadRequest},
		{name: "legacy selected date spelling", method: http.MethodGet, path: "/api/v1/dashboard?selected_date=2026-08-10", status: http.StatusBadRequest},
		{name: "legacy sum spelling", method: http.MethodGet, path: "/api/v1/dashboard?show_sum=1", status: http.StatusBadRequest},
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
	if !strings.Contains(body, "/assets/app.css?v=bf4c2ca2b217") || !strings.Contains(body, "/assets/app.js?v=35023a7b1ae2") {
		t.Fatalf("shell does not cache-bust release assets: %s", body)
	}
	if !strings.Contains(response.Header().Get("Content-Security-Policy"), "default-src 'self'") {
		t.Fatalf("CSP = %q", response.Header().Get("Content-Security-Policy"))
	}
	response = httptest.NewRecorder()
	fixture.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/assets/app.js", nil))
	if response.Code != http.StatusOK || strings.Contains(response.Body.String(), `style="`) {
		t.Fatalf("application script must not generate CSP-blocked inline styles")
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

	view := fixture.getView("/api/v1/dashboard?month=2026-07&cohort=weekday&selected-date=2026-07-10")
	current := serviceGroupAt(view.ServiceGroups, "BASEN").Current
	if current.PeopleCount == nil || *current.PeopleCount != 0 || current.Freshness != "stale" {
		t.Fatalf("current = %+v", current)
	}
	if view.Selection.SelectedDate != "2026-07-10" {
		t.Fatalf("selected date = %q", view.Selection.SelectedDate)
	}
}

func TestDashboardCoverageUsesWarsawDSTDayLength(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixtureAt(t, time.Hour, time.Date(2026, time.November, 1, 12, 0, 0, 0, time.UTC))
	defer fixture.database.Close()
	for _, date := range []time.Time{fixture.localDate(2026, time.March, 29), fixture.localDate(2026, time.October, 25)} {
		end := date.AddDate(0, 0, 1)
		for observedAt := date; observedAt.Before(end); observedAt = observedAt.Add(time.Hour) {
			fixture.saveCount(observedAt, 8)
		}
	}
	for _, date := range []string{"2026-03-29", "2026-10-25"} {
		view := fixture.getView("/api/v1/dashboard?month=" + date[:7] + "&cohort=sun&selected-date=" + date)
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

	view := fixture.getView("/api/v1/dashboard")
	selected := selectedGroupAt(view.SelectedDay, "BASEN")
	if selected == nil || len(selected.Points) != 2 || !selected.Points[1].BreakBefore {
		t.Fatalf("selected day = %+v, want break before second point", selected)
	}
}

func TestDashboardEmptyHistoryDoesNotInventCurrentOccupancy(t *testing.T) {
	t.Parallel()

	fixture := newDashboardFixture(t, 5*time.Minute)
	defer fixture.database.Close()
	fixture.saveMissing(fixture.localDate(2026, time.August, 10).Add(8 * time.Hour))

	view := fixture.getView("/api/v1/dashboard")
	if len(view.ServiceGroups) != 0 || view.Selection.SelectedDate != "" || len(view.Selection.ServiceGroups) != 0 {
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
	return newDashboardFixtureAt(t, interval, time.Date(2026, time.August, 10, 12, 0, 0, 0, time.UTC))
}

func newDashboardFixtureAt(t *testing.T, interval time.Duration, now time.Time) dashboardFixture {
	t.Helper()
	database, err := store.Open(context.Background(), filepath.Join(t.TempDir(), "octopus.sqlite"))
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
		Now:          func() time.Time { return now },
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
	f.saveCounts(observedAt, map[string]int64{f.serviceGroup: count})
}

func (f dashboardFixture) saveCounts(observedAt time.Time, counts map[string]int64) {
	f.t.Helper()
	normalized := make([]model.Count, 0, len(counts))
	for group, count := range counts {
		normalized = append(normalized, model.Count{LocationName: f.locationName, ServiceGroup: group, PeopleCount: count})
	}
	if err := f.database.SavePoll(context.Background(), model.Poll{
		ObservedAt: observedAt.UTC(),
		Outcome:    model.OutcomeOK,
		HTTPStatus: http.StatusOK,
		Counts:     normalized,
	}); err != nil {
		f.t.Fatalf("SavePoll(counts) error = %v", err)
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

func (f dashboardFixture) getView(path string) ViewModel {
	f.t.Helper()
	response := httptest.NewRecorder()
	f.handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
	if response.Code != http.StatusOK {
		f.t.Fatalf("GET %s status = %d; body = %s", path, response.Code, response.Body.String())
	}
	var view ViewModel
	if err := json.NewDecoder(response.Body).Decode(&view); err != nil {
		f.t.Fatalf("decode response: %v", err)
	}
	return view
}

func serviceGroupAt(groups []ServiceGroupView, id string) *ServiceGroupView {
	for index := range groups {
		if groups[index].ID == id {
			return &groups[index]
		}
	}
	return nil
}

func groupIDs(groups []ServiceGroupView) []string {
	result := make([]string, 0, len(groups))
	for _, group := range groups {
		result = append(result, group.ID)
	}
	return result
}

func selectedGroupAt(groups []ServiceGroupSelectedDay, id string) *ServiceGroupSelectedDay {
	for index := range groups {
		if groups[index].ServiceGroup == id {
			return &groups[index]
		}
	}
	return nil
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

func calendarGroupAt(groups []CalendarGroup, id string) *CalendarGroup {
	for index := range groups {
		if groups[index].ServiceGroup == id {
			return &groups[index]
		}
	}
	return nil
}
