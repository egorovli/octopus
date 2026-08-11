package dashboard

import (
	"time"

	"github.com/egorovli/octopus/internal/model"
)

const (
	TimeZoneName       = "Europe/Warsaw"
	ComparisonDays     = 56
	CompletenessTarget = 0.9
	BucketMinutes      = 15
)

type Query struct {
	Month                 string
	Cohort                string
	SelectedDate          string
	AnalysisStart         string
	AnalysisEnd           string
	ServiceGroups         []string
	ServiceGroupsProvided bool
	ShowSum               bool
}

type ViewModel struct {
	TimeZone            string                    `json:"time_zone"`
	GeneratedAtUTC      time.Time                 `json:"generated_at_utc"`
	PollIntervalSeconds float64                   `json:"poll_interval_seconds"`
	Available           AvailableRange            `json:"available"`
	Selection           Selection                 `json:"selection"`
	ServiceGroups       []ServiceGroupView        `json:"service_groups"`
	Calendar            []CalendarDay             `json:"calendar"`
	SelectedDay         []ServiceGroupSelectedDay `json:"selected_day"`
	Sum                 *CombinedSeries           `json:"sum,omitempty"`
	OverviewChart       ChartDomain               `json:"overview_chart"`
	ObservationChart    ChartDomain               `json:"observation_chart"`
	CalendarChart       ChartDomain               `json:"calendar_chart"`
}

type CurrentOccupancy struct {
	PeopleCount   *int64     `json:"people_count"`
	ObservedAtUTC *time.Time `json:"observed_at_utc"`
	Freshness     string     `json:"freshness"`
	AgeSeconds    *float64   `json:"age_seconds"`
}

type AvailableRange struct {
	FirstDate  string `json:"first_date"`
	LastDate   string `json:"last_date"`
	FirstMonth string `json:"first_month"`
	LastMonth  string `json:"last_month"`
}

type Selection struct {
	Month         string   `json:"month"`
	Cohort        string   `json:"cohort"`
	SelectedDate  string   `json:"selected_date"`
	AnalysisStart string   `json:"analysis_start"`
	AnalysisEnd   string   `json:"analysis_end"`
	ServiceGroups []string `json:"service_groups"`
	ShowSum       bool     `json:"show_sum"`
}

type ServiceGroupView struct {
	ID                    string           `json:"id"`
	Current               CurrentOccupancy `json:"current"`
	CohortDayCount        int              `json:"cohort_day_count"`
	Aggregate             []AggregatePoint `json:"aggregate"`
	CalendarMaximumPeople float64          `json:"calendar_maximum_people"`
}

type AggregatePoint struct {
	MinuteOfDay      int      `json:"minute_of_day"`
	Median           *float64 `json:"median"`
	P10              *float64 `json:"p10"`
	P25              *float64 `json:"p25"`
	P75              *float64 `json:"p75"`
	P90              *float64 `json:"p90"`
	ContributingDays int      `json:"contributing_days"`
}

type CalendarDay struct {
	Date         string          `json:"date"`
	Weekday      string          `json:"weekday"`
	HasData      bool            `json:"has_data"`
	Selectable   bool            `json:"selectable"`
	Complete     bool            `json:"complete"`
	PollCoverage float64         `json:"poll_coverage"`
	Groups       []CalendarGroup `json:"groups"`
}

type CalendarGroup struct {
	ServiceGroup string          `json:"service_group"`
	Points       []CalendarPoint `json:"points"`
}

type CalendarPoint struct {
	MinuteOfDay int     `json:"minute_of_day"`
	PeopleCount float64 `json:"people_count"`
	BreakBefore bool    `json:"break_before,omitempty"`
}

type ServiceGroupSelectedDay struct {
	ServiceGroup string             `json:"service_group"`
	Points       []SelectedDayPoint `json:"points"`
}

type SelectedDayPoint struct {
	ObservedAtUTC time.Time     `json:"observed_at_utc"`
	MinuteOfDay   float64       `json:"minute_of_day"`
	PeopleCount   *int64        `json:"people_count"`
	Outcome       model.Outcome `json:"outcome"`
	BreakBefore   bool          `json:"break_before,omitempty"`
}

type CombinedSeries struct {
	ServiceGroups  []string           `json:"service_groups"`
	Current        CurrentOccupancy   `json:"current"`
	CohortDayCount int                `json:"cohort_day_count"`
	Aggregate      []AggregatePoint   `json:"aggregate"`
	SelectedDay    []SelectedDayPoint `json:"selected_day"`
}

type ChartDomain struct {
	StartMinute int     `json:"start_minute"`
	EndMinute   int     `json:"end_minute"`
	YMaximum    float64 `json:"y_maximum"`
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
