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
	Month        string
	Cohort       string
	SelectedDate string
}

type ViewModel struct {
	TimeZone            string             `json:"time_zone"`
	GeneratedAtUTC      time.Time          `json:"generated_at_utc"`
	PollIntervalSeconds float64            `json:"poll_interval_seconds"`
	Current             CurrentOccupancy   `json:"current"`
	Available           AvailableRange     `json:"available"`
	Selection           Selection          `json:"selection"`
	CohortDayCount      int                `json:"cohort_day_count"`
	Aggregate           []AggregatePoint   `json:"aggregate"`
	Calendar            []CalendarDay      `json:"calendar"`
	SelectedDay         []SelectedDayPoint `json:"selected_day"`
	Chart               ChartDomain        `json:"chart"`
	CalendarScale       CalendarScale      `json:"calendar_scale"`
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
	Month        string `json:"month"`
	Cohort       string `json:"cohort"`
	SelectedDate string `json:"selected_date"`
}

type AggregatePoint struct {
	MinuteOfDay      int      `json:"minute_of_day"`
	Median           float64  `json:"median"`
	P10              *float64 `json:"p10"`
	P25              *float64 `json:"p25"`
	P75              *float64 `json:"p75"`
	P90              *float64 `json:"p90"`
	ContributingDays int      `json:"contributing_days"`
}

type CalendarDay struct {
	Date           string   `json:"date"`
	Weekday        string   `json:"weekday"`
	HasData        bool     `json:"has_data"`
	Selectable     bool     `json:"selectable"`
	Complete       bool     `json:"complete"`
	PollCoverage   float64  `json:"poll_coverage"`
	MeanPeople     *float64 `json:"mean_people"`
	ColorIntensity *float64 `json:"color_intensity"`
}

type SelectedDayPoint struct {
	ObservedAtUTC time.Time     `json:"observed_at_utc"`
	MinuteOfDay   float64       `json:"minute_of_day"`
	PeopleCount   *int64        `json:"people_count"`
	Outcome       model.Outcome `json:"outcome"`
	BreakBefore   bool          `json:"break_before,omitempty"`
}

type ChartDomain struct {
	StartMinute int     `json:"start_minute"`
	EndMinute   int     `json:"end_minute"`
	YMaximum    float64 `json:"y_maximum"`
}

type CalendarScale struct {
	MaximumMeanPeople *float64 `json:"maximum_mean_people"`
}

type ValidationError struct {
	Message string
}

func (e *ValidationError) Error() string {
	return e.Message
}
