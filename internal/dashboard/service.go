package dashboard

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/egorovli/octopus/internal/store"
)

type ObservationReader interface {
	ReadObservations(context.Context, string, string) ([]store.Observation, error)
	CheckReadable(context.Context) error
}

type Service struct {
	reader        ObservationReader
	locationName  string
	serviceGroup  string
	pollInterval  time.Duration
	localLocation *time.Location
	now           func() time.Time
}

type ServiceOptions struct {
	LocationName string
	ServiceGroup string
	PollInterval time.Duration
	Now          func() time.Time
}

type dayData struct {
	date          time.Time
	observations  []store.Observation
	pollSlots     map[int]struct{}
	bucketMedians map[int]float64
	meanPeople    *float64
	pollCoverage  float64
	complete      bool
}

var validCohorts = map[string]time.Weekday{
	"sun": time.Sunday,
	"mon": time.Monday,
	"tue": time.Tuesday,
	"wed": time.Wednesday,
	"thu": time.Thursday,
	"fri": time.Friday,
	"sat": time.Saturday,
}

func NewService(reader ObservationReader, options ServiceOptions) (*Service, error) {
	if reader == nil {
		return nil, fmt.Errorf("observation reader is required")
	}
	if strings.TrimSpace(options.LocationName) == "" || strings.TrimSpace(options.ServiceGroup) == "" {
		return nil, fmt.Errorf("location and service group are required")
	}
	if options.PollInterval <= 0 {
		return nil, fmt.Errorf("poll interval must be positive")
	}
	localLocation, err := time.LoadLocation(TimeZoneName)
	if err != nil {
		return nil, fmt.Errorf("load %s time zone: %w", TimeZoneName, err)
	}
	now := options.Now
	if now == nil {
		now = time.Now
	}
	return &Service{
		reader:        reader,
		locationName:  options.LocationName,
		serviceGroup:  options.ServiceGroup,
		pollInterval:  options.PollInterval,
		localLocation: localLocation,
		now:           now,
	}, nil
}

func (s *Service) CheckReadable(ctx context.Context) error {
	return s.reader.CheckReadable(ctx)
}

func (s *Service) View(ctx context.Context, query Query) (ViewModel, error) {
	requested, err := s.validateQuery(query)
	if err != nil {
		return ViewModel{}, err
	}
	observations, err := s.reader.ReadObservations(ctx, s.locationName, s.serviceGroup)
	if err != nil {
		return ViewModel{}, fmt.Errorf("read dashboard observations: %w", err)
	}

	now := s.now().UTC()
	today := localMidnight(now.In(s.localLocation), s.localLocation)
	days := s.buildDays(observations, today)
	observedDates := sortedObservedDates(days)
	selection, selectedDate, err := s.resolveSelection(requested, observedDates, days, today)
	if err != nil {
		return ViewModel{}, err
	}

	calendarScaleMaximum := calendarScaleMaximum(days)
	view := ViewModel{
		TimeZone:            TimeZoneName,
		GeneratedAtUTC:      now,
		PollIntervalSeconds: s.pollInterval.Seconds(),
		Current:             s.currentOccupancy(observations, now),
		Available:           availableRange(observedDates),
		Selection:           selection,
		Aggregate:           []AggregatePoint{},
		Calendar:            []CalendarDay{},
		SelectedDay:         []SelectedDayPoint{},
		Chart:               ChartDomain{StartMinute: 0, EndMinute: 24 * 60, YMaximum: 10},
		CalendarScale:       CalendarScale{MaximumMeanPeople: calendarScaleMaximum},
	}
	if selectedDate.IsZero() {
		return view, nil
	}

	view.Aggregate, view.CohortDayCount = aggregateProfile(days, selectedDate, selection.Cohort)
	view.Calendar = s.calendarDays(days, selection, today, calendarScaleMaximum)
	view.SelectedDay = s.selectedDay(days[selection.SelectedDate])
	view.Chart = chartDomain(view.Aggregate, view.SelectedDay)
	return view, nil
}

type validatedQuery struct {
	month          *time.Time
	cohort         string
	selectedDate   *time.Time
	explicitMonth  bool
	explicitCohort bool
	explicitDate   bool
}

func (s *Service) validateQuery(query Query) (validatedQuery, error) {
	result := validatedQuery{}
	if query.Month != "" {
		month, err := time.ParseInLocation("2006-01", query.Month, s.localLocation)
		if err != nil || month.Format("2006-01") != query.Month {
			return validatedQuery{}, &ValidationError{Message: "month must use YYYY-MM"}
		}
		month = localMidnight(month, s.localLocation)
		result.month = &month
		result.explicitMonth = true
	}
	if query.Cohort != "" {
		if !validCohort(query.Cohort) {
			return validatedQuery{}, &ValidationError{Message: "unsupported cohort"}
		}
		result.cohort = query.Cohort
		result.explicitCohort = true
	}
	if query.SelectedDate != "" {
		selectedDate, err := time.ParseInLocation("2006-01-02", query.SelectedDate, s.localLocation)
		if err != nil || selectedDate.Format("2006-01-02") != query.SelectedDate {
			return validatedQuery{}, &ValidationError{Message: "selected_date must use YYYY-MM-DD"}
		}
		selectedDate = localMidnight(selectedDate, s.localLocation)
		result.selectedDate = &selectedDate
		result.explicitDate = true
	}
	if result.month != nil && result.selectedDate != nil && result.month.Format("2006-01") != result.selectedDate.Format("2006-01") {
		return validatedQuery{}, &ValidationError{Message: "selected_date must belong to month"}
	}
	if result.cohort != "" && result.selectedDate != nil && !cohortMatches(result.cohort, result.selectedDate.Weekday()) {
		return validatedQuery{}, &ValidationError{Message: "selected_date does not match cohort"}
	}
	return result, nil
}

func (s *Service) buildDays(observations []store.Observation, today time.Time) map[string]*dayData {
	days := make(map[string]*dayData)
	for _, observation := range observations {
		local := observation.ObservedAt.In(s.localLocation)
		date := localMidnight(local, s.localLocation)
		key := date.Format("2006-01-02")
		day := days[key]
		if day == nil {
			day = &dayData{
				date:          date,
				pollSlots:     make(map[int]struct{}),
				bucketMedians: make(map[int]float64),
			}
			days[key] = day
		}
		day.observations = append(day.observations, observation)
		expectedPolls := expectedPollCount(date, s.pollInterval)
		slot := int(observation.ObservedAt.Sub(date) / s.pollInterval)
		if slot >= 0 && slot < expectedPolls {
			day.pollSlots[slot] = struct{}{}
		}
	}

	for _, day := range days {
		bucketValues := make(map[int][]float64)
		for _, observation := range day.observations {
			if observation.PeopleCount == nil {
				continue
			}
			local := observation.ObservedAt.In(s.localLocation)
			minute := local.Hour()*60 + local.Minute()
			bucket := minute / BucketMinutes * BucketMinutes
			bucketValues[bucket] = append(bucketValues[bucket], float64(*observation.PeopleCount))
		}
		var dailyValues []float64
		for bucket, values := range bucketValues {
			median := quantile(values, 0.5)
			day.bucketMedians[bucket] = median
			dailyValues = append(dailyValues, median)
		}
		if len(dailyValues) > 0 {
			mean := arithmeticMean(dailyValues)
			day.meanPeople = &mean
		}
		expectedPolls := expectedPollCount(day.date, s.pollInterval)
		if expectedPolls > 0 {
			day.pollCoverage = math.Min(1, float64(len(day.pollSlots))/float64(expectedPolls))
		}
		day.complete = day.date.Before(today) && day.meanPeople != nil && day.pollCoverage >= CompletenessTarget
	}
	return days
}

func (s *Service) resolveSelection(
	query validatedQuery,
	observedDates []time.Time,
	days map[string]*dayData,
	today time.Time,
) (Selection, time.Time, error) {
	defaultMonth := today.Format("2006-01")
	if query.month != nil {
		defaultMonth = query.month.Format("2006-01")
	}
	selection := Selection{Month: defaultMonth, Cohort: query.cohort}
	if len(observedDates) == 0 {
		if query.explicitDate {
			return Selection{}, time.Time{}, &ValidationError{Message: "selected_date has no occupancy data"}
		}
		if selection.Cohort == "" {
			selection.Cohort = dayTypeCohort(today.Weekday())
		}
		return selection, time.Time{}, nil
	}

	if query.selectedDate != nil {
		key := query.selectedDate.Format("2006-01-02")
		day := days[key]
		if day == nil || day.meanPeople == nil {
			return Selection{}, time.Time{}, &ValidationError{Message: "selected_date has no occupancy data"}
		}
		if query.selectedDate.After(today) {
			return Selection{}, time.Time{}, &ValidationError{Message: "selected_date cannot be in the future"}
		}
		if selection.Cohort == "" {
			selection.Cohort = dayTypeCohort(query.selectedDate.Weekday())
		}
		selection.Month = query.selectedDate.Format("2006-01")
		selection.SelectedDate = key
		return selection, *query.selectedDate, nil
	}

	upperBound := today
	if query.month != nil {
		upperBound = query.month.AddDate(0, 1, 0).Add(-time.Nanosecond)
		if upperBound.After(today) {
			upperBound = today
		}
	}
	if selection.Cohort != "" {
		candidate := latestMatchingDate(observedDates, upperBound, selection.Cohort)
		if candidate.IsZero() {
			return Selection{}, time.Time{}, &ValidationError{Message: "no occupancy data matches cohort"}
		}
		selection.Month = candidate.Format("2006-01")
		selection.SelectedDate = candidate.Format("2006-01-02")
		return selection, candidate, nil
	}

	candidate := latestMatchingDate(observedDates, upperBound, "all")
	if candidate.IsZero() {
		return Selection{}, time.Time{}, &ValidationError{Message: "no occupancy data is available before month"}
	}
	selection.Month = candidate.Format("2006-01")
	selection.SelectedDate = candidate.Format("2006-01-02")
	selection.Cohort = dayTypeCohort(candidate.Weekday())
	return selection, candidate, nil
}

func (s *Service) currentOccupancy(observations []store.Observation, now time.Time) CurrentOccupancy {
	current := CurrentOccupancy{Freshness: "unavailable"}
	for index := len(observations) - 1; index >= 0; index-- {
		observation := observations[index]
		if observation.PeopleCount == nil {
			continue
		}
		value := *observation.PeopleCount
		observedAt := observation.ObservedAt.UTC()
		age := now.Sub(observedAt).Seconds()
		current.PeopleCount = &value
		current.ObservedAtUTC = &observedAt
		current.AgeSeconds = &age
		current.Freshness = "fresh"
		if age < 0 || time.Duration(age*float64(time.Second)) > 2*s.pollInterval {
			current.Freshness = "stale"
		}
		break
	}
	return current
}

func aggregateProfile(days map[string]*dayData, selectedDate time.Time, cohort string) ([]AggregatePoint, int) {
	start := selectedDate.AddDate(0, 0, -ComparisonDays)
	bucketValues := make(map[int][]float64)
	cohortDays := 0
	for _, day := range days {
		if day.date.Before(start) || !day.date.Before(selectedDate) || !cohortMatches(cohort, day.date.Weekday()) || day.meanPeople == nil {
			continue
		}
		cohortDays++
		for bucket, value := range day.bucketMedians {
			bucketValues[bucket] = append(bucketValues[bucket], value)
		}
	}
	buckets := make([]int, 0, len(bucketValues))
	for bucket := range bucketValues {
		buckets = append(buckets, bucket)
	}
	sort.Ints(buckets)
	points := make([]AggregatePoint, 0, len(buckets))
	for _, bucket := range buckets {
		values := bucketValues[bucket]
		point := AggregatePoint{
			MinuteOfDay:      bucket,
			Median:           quantile(values, 0.5),
			ContributingDays: len(values),
		}
		if len(values) >= 3 {
			p10 := quantile(values, 0.1)
			p25 := quantile(values, 0.25)
			p75 := quantile(values, 0.75)
			p90 := quantile(values, 0.9)
			point.P10, point.P25, point.P75, point.P90 = &p10, &p25, &p75, &p90
		}
		points = append(points, point)
	}
	return points, cohortDays
}

func (s *Service) calendarDays(
	days map[string]*dayData,
	selection Selection,
	today time.Time,
	scaleMaximum *float64,
) []CalendarDay {
	month, _ := time.ParseInLocation("2006-01", selection.Month, s.localLocation)
	month = localMidnight(month, s.localLocation)
	end := month.AddDate(0, 1, 0)
	calendar := make([]CalendarDay, 0, 31)
	for date := month; date.Before(end); date = date.AddDate(0, 0, 1) {
		key := date.Format("2006-01-02")
		day := days[key]
		entry := CalendarDay{
			Date:       key,
			Weekday:    weekdayToken(date.Weekday()),
			Selectable: false,
		}
		if day != nil {
			entry.HasData = day.meanPeople != nil
			entry.Complete = day.complete
			entry.PollCoverage = day.pollCoverage
			entry.MeanPeople = cloneFloat(day.meanPeople)
			entry.Selectable = entry.HasData && !date.After(today) && cohortMatches(selection.Cohort, date.Weekday())
			if day.complete && day.meanPeople != nil && scaleMaximum != nil && *scaleMaximum > 0 {
				intensity := math.Min(1, math.Max(0, *day.meanPeople / *scaleMaximum))
				entry.ColorIntensity = &intensity
			}
		}
		calendar = append(calendar, entry)
	}
	return calendar
}

func (s *Service) selectedDay(day *dayData) []SelectedDayPoint {
	if day == nil {
		return []SelectedDayPoint{}
	}
	points := make([]SelectedDayPoint, 0, len(day.observations))
	var previous time.Time
	for _, observation := range day.observations {
		local := observation.ObservedAt.In(s.localLocation)
		minute := float64(local.Hour()*60+local.Minute()) + float64(local.Second())/60 + float64(local.Nanosecond())/float64(time.Minute)
		point := SelectedDayPoint{
			ObservedAtUTC: observation.ObservedAt.UTC(),
			MinuteOfDay:   minute,
			PeopleCount:   cloneInt64(observation.PeopleCount),
			Outcome:       observation.Outcome,
		}
		if !previous.IsZero() && observation.ObservedAt.Sub(previous) > 2*s.pollInterval {
			point.BreakBefore = true
		}
		points = append(points, point)
		previous = observation.ObservedAt
	}
	return points
}

func chartDomain(aggregate []AggregatePoint, selected []SelectedDayPoint) ChartDomain {
	minimumMinute := 24 * 60
	maximumMinute := 0
	maximumPeople := 0.0
	for _, point := range aggregate {
		minimumMinute = min(minimumMinute, point.MinuteOfDay)
		maximumMinute = max(maximumMinute, point.MinuteOfDay)
		maximumPeople = math.Max(maximumPeople, point.Median)
		if point.P90 != nil {
			maximumPeople = math.Max(maximumPeople, *point.P90)
		}
	}
	for _, point := range selected {
		if point.PeopleCount == nil {
			continue
		}
		minute := int(math.Floor(point.MinuteOfDay))
		minimumMinute = min(minimumMinute, minute)
		maximumMinute = max(maximumMinute, int(math.Ceil(point.MinuteOfDay)))
		maximumPeople = math.Max(maximumPeople, float64(*point.PeopleCount))
	}
	if minimumMinute > maximumMinute {
		return ChartDomain{StartMinute: 0, EndMinute: 24 * 60, YMaximum: 10}
	}
	start := max(0, minimumMinute/60*60)
	end := min(24*60, int(math.Ceil(float64(maximumMinute)/60))*60)
	if end-start < 60 {
		end = min(24*60, start+60)
	}
	return ChartDomain{
		StartMinute: start,
		EndMinute:   end,
		YMaximum:    math.Max(10, math.Ceil(maximumPeople/10)*10),
	}
}

func availableRange(observedDates []time.Time) AvailableRange {
	if len(observedDates) == 0 {
		return AvailableRange{}
	}
	first := observedDates[0]
	last := observedDates[len(observedDates)-1]
	return AvailableRange{
		FirstDate:  first.Format("2006-01-02"),
		LastDate:   last.Format("2006-01-02"),
		FirstMonth: first.Format("2006-01"),
		LastMonth:  last.Format("2006-01"),
	}
}

func calendarScaleMaximum(days map[string]*dayData) *float64 {
	var means []float64
	for _, day := range days {
		if day.complete && day.meanPeople != nil {
			means = append(means, *day.meanPeople)
		}
	}
	if len(means) == 0 {
		return nil
	}
	value := math.Max(1, quantile(means, 0.95))
	return &value
}

func sortedObservedDates(days map[string]*dayData) []time.Time {
	dates := make([]time.Time, 0, len(days))
	for _, day := range days {
		if day.meanPeople != nil {
			dates = append(dates, day.date)
		}
	}
	sort.Slice(dates, func(left, right int) bool { return dates[left].Before(dates[right]) })
	return dates
}

func latestMatchingDate(dates []time.Time, upperBound time.Time, cohort string) time.Time {
	for index := len(dates) - 1; index >= 0; index-- {
		date := dates[index]
		if !date.After(upperBound) && cohortMatches(cohort, date.Weekday()) {
			return date
		}
	}
	return time.Time{}
}

func expectedPollCount(date time.Time, interval time.Duration) int {
	seconds := date.AddDate(0, 0, 1).Sub(date).Seconds()
	return int(math.Ceil(seconds / interval.Seconds()))
}

func localMidnight(value time.Time, location *time.Location) time.Time {
	local := value.In(location)
	return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, location)
}

func validCohort(cohort string) bool {
	if cohort == "weekday" || cohort == "weekend" || cohort == "all" {
		return true
	}
	_, ok := validCohorts[cohort]
	return ok
}

func cohortMatches(cohort string, weekday time.Weekday) bool {
	switch cohort {
	case "all":
		return true
	case "weekday":
		return weekday >= time.Monday && weekday <= time.Friday
	case "weekend":
		return weekday == time.Saturday || weekday == time.Sunday
	default:
		return validCohorts[cohort] == weekday
	}
}

func dayTypeCohort(weekday time.Weekday) string {
	if weekday == time.Saturday || weekday == time.Sunday {
		return "weekend"
	}
	return "weekday"
}

func weekdayToken(weekday time.Weekday) string {
	for token, candidate := range validCohorts {
		if candidate == weekday {
			return token
		}
	}
	return ""
}

func arithmeticMean(values []float64) float64 {
	var sum float64
	for _, value := range values {
		sum += value
	}
	return sum / float64(len(values))
}

func quantile(values []float64, probability float64) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]float64(nil), values...)
	sort.Float64s(sorted)
	if len(sorted) == 1 {
		return sorted[0]
	}
	position := probability * float64(len(sorted)-1)
	lower := int(math.Floor(position))
	upper := int(math.Ceil(position))
	if lower == upper {
		return sorted[lower]
	}
	weight := position - float64(lower)
	return sorted[lower]*(1-weight) + sorted[upper]*weight
}

func cloneFloat(value *float64) *float64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneInt64(value *int64) *int64 {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}
