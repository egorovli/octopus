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
	ReadPollObservations(context.Context, string) ([]store.PollObservation, error)
	CheckReadable(context.Context) error
}

type Service struct {
	reader              ObservationReader
	locationName        string
	primaryServiceGroup string
	pollInterval        time.Duration
	localLocation       *time.Location
	now                 func() time.Time
}

type ServiceOptions struct {
	LocationName string
	ServiceGroup string
	PollInterval time.Duration
	Now          func() time.Time
}

type dayData struct {
	date         time.Time
	polls        []store.PollObservation
	pollSlots    map[int]struct{}
	groups       map[string]*groupDayData
	pollCoverage float64
	complete     bool
}

type groupDayData struct {
	bucketValues  map[int][]float64
	bucketMedians map[int]float64
	meanPeople    *float64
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
		return nil, fmt.Errorf("location and primary service group are required")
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
		reader:              reader,
		locationName:        options.LocationName,
		primaryServiceGroup: options.ServiceGroup,
		pollInterval:        options.PollInterval,
		localLocation:       localLocation,
		now:                 now,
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
	polls, err := s.reader.ReadPollObservations(ctx, s.locationName)
	if err != nil {
		return ViewModel{}, fmt.Errorf("read dashboard observations: %w", err)
	}

	serviceGroupIDs := discoveredServiceGroups(polls, s.primaryServiceGroup)
	selectedGroups, err := resolveServiceGroups(requested, serviceGroupIDs)
	if err != nil {
		return ViewModel{}, err
	}
	now := s.now().UTC()
	today := localMidnight(now.In(s.localLocation), s.localLocation)
	days := s.buildDays(polls, today)
	observedDates := sortedObservedDates(days)
	selection, selectedDate, err := s.resolveSelection(requested, observedDates, days, today)
	if err != nil {
		return ViewModel{}, err
	}
	analysisStart, analysisEnd, err := resolveAnalysisRange(requested, observedDates)
	if err != nil {
		return ViewModel{}, err
	}
	if !analysisStart.IsZero() {
		selection.AnalysisStart = analysisStart.Format("2006-01-02")
		selection.AnalysisEnd = analysisEnd.Format("2006-01-02")
	}
	selection.ServiceGroups = selectedGroups
	selection.ShowSum = requested.showSum && len(selectedGroups) >= 2

	view := ViewModel{
		TimeZone:            TimeZoneName,
		GeneratedAtUTC:      now,
		PollIntervalSeconds: s.pollInterval.Seconds(),
		Available:           availableRange(observedDates),
		Selection:           selection,
		ServiceGroups:       []ServiceGroupView{},
		Calendar:            []CalendarDay{},
		SelectedDay:         []ServiceGroupSelectedDay{},
		OverviewChart:       defaultChartDomain(),
		ObservationChart:    defaultChartDomain(),
		CalendarChart:       calendarChartDomain(days),
	}
	for _, group := range serviceGroupIDs {
		view.ServiceGroups = append(view.ServiceGroups, ServiceGroupView{
			ID:                    group,
			Current:               s.currentOccupancy(polls, []string{group}, now),
			Aggregate:             []AggregatePoint{},
			CalendarMaximumPeople: calendarMaximum(days, group),
		})
	}
	if len(selectedGroups) >= 2 {
		view.Sum = &CombinedSeries{
			ServiceGroups: append([]string(nil), selectedGroups...),
			Current:       s.currentOccupancy(polls, selectedGroups, now),
			Aggregate:     []AggregatePoint{},
			SelectedDay:   []SelectedDayPoint{},
		}
	}
	if selectedDate.IsZero() {
		return view, nil
	}

	for index := range view.ServiceGroups {
		profile, cohortDays := aggregateProfile(days, analysisStart, analysisEnd, selection.Cohort, []string{view.ServiceGroups[index].ID})
		view.ServiceGroups[index].Aggregate = profile
		view.ServiceGroups[index].CohortDayCount = cohortDays
	}
	view.Calendar = s.calendarDays(days, selection, today, serviceGroupIDs)
	view.SelectedDay = s.selectedDay(days[selection.SelectedDate], serviceGroupIDs)
	if view.Sum != nil {
		aggregate, cohortDays := aggregateProfile(days, analysisStart, analysisEnd, selection.Cohort, selectedGroups)
		view.Sum.CohortDayCount = cohortDays
		view.Sum.Aggregate = aggregate
		view.Sum.SelectedDay = s.combinedSelectedDay(days[selection.SelectedDate], selectedGroups)
	}
	view.OverviewChart = chartDomain(view.ServiceGroups, view.SelectedDay, selectedGroups, view.Sum, selection.ShowSum, true, false)
	view.ObservationChart = chartDomain(view.ServiceGroups, view.SelectedDay, selectedGroups, view.Sum, selection.ShowSum, false, true)
	return view, nil
}

type validatedQuery struct {
	month                 *time.Time
	cohort                string
	selectedDate          *time.Time
	analysisStart         *time.Time
	analysisEnd           *time.Time
	serviceGroups         []string
	serviceGroupsProvided bool
	showSum               bool
	explicitMonth         bool
	explicitDate          bool
}

func (s *Service) validateQuery(query Query) (validatedQuery, error) {
	result := validatedQuery{
		serviceGroups:         append([]string(nil), query.ServiceGroups...),
		serviceGroupsProvided: query.ServiceGroupsProvided,
		showSum:               query.ShowSum,
	}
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
	}
	if query.SelectedDate != "" {
		selectedDate, err := time.ParseInLocation("2006-01-02", query.SelectedDate, s.localLocation)
		if err != nil || selectedDate.Format("2006-01-02") != query.SelectedDate {
			return validatedQuery{}, &ValidationError{Message: "selected-date must use YYYY-MM-DD"}
		}
		selectedDate = localMidnight(selectedDate, s.localLocation)
		result.selectedDate = &selectedDate
		result.explicitDate = true
	}
	if result.month != nil && result.selectedDate != nil && result.month.Format("2006-01") != result.selectedDate.Format("2006-01") {
		return validatedQuery{}, &ValidationError{Message: "selected-date must belong to month"}
	}
	if (query.AnalysisStart == "") != (query.AnalysisEnd == "") {
		return validatedQuery{}, &ValidationError{Message: "analysis-start and analysis-end must be provided together"}
	}
	if query.AnalysisStart != "" {
		analysisStart, err := time.ParseInLocation("2006-01-02", query.AnalysisStart, s.localLocation)
		if err != nil || analysisStart.Format("2006-01-02") != query.AnalysisStart {
			return validatedQuery{}, &ValidationError{Message: "analysis-start must use YYYY-MM-DD"}
		}
		analysisEnd, err := time.ParseInLocation("2006-01-02", query.AnalysisEnd, s.localLocation)
		if err != nil || analysisEnd.Format("2006-01-02") != query.AnalysisEnd {
			return validatedQuery{}, &ValidationError{Message: "analysis-end must use YYYY-MM-DD"}
		}
		analysisStart = localMidnight(analysisStart, s.localLocation)
		analysisEnd = localMidnight(analysisEnd, s.localLocation)
		if analysisStart.After(analysisEnd) {
			return validatedQuery{}, &ValidationError{Message: "analysis-start must not be after analysis-end"}
		}
		result.analysisStart = &analysisStart
		result.analysisEnd = &analysisEnd
	}
	return result, nil
}

func resolveServiceGroups(query validatedQuery, available []string) ([]string, error) {
	if !query.serviceGroupsProvided {
		return append([]string(nil), available...), nil
	}
	requested := make(map[string]struct{}, len(query.serviceGroups))
	availableSet := make(map[string]struct{}, len(available))
	for _, group := range available {
		availableSet[group] = struct{}{}
	}
	for _, group := range query.serviceGroups {
		if group == "" {
			return nil, &ValidationError{Message: "service group must not be empty"}
		}
		if _, ok := availableSet[group]; !ok {
			return nil, &ValidationError{Message: "unknown service group"}
		}
		requested[group] = struct{}{}
	}
	selected := make([]string, 0, len(requested))
	for _, group := range available {
		if _, ok := requested[group]; ok {
			selected = append(selected, group)
		}
	}
	return selected, nil
}

func discoveredServiceGroups(polls []store.PollObservation, primary string) []string {
	seen := make(map[string]struct{})
	for _, poll := range polls {
		for group := range poll.Counts {
			seen[group] = struct{}{}
		}
	}
	groups := make([]string, 0, len(seen))
	for group := range seen {
		groups = append(groups, group)
	}
	preferred := make(map[string]int)
	for _, group := range []string{primary, "BASEN", "SAUNA"} {
		if _, exists := preferred[group]; !exists {
			preferred[group] = len(preferred)
		}
	}
	sort.Slice(groups, func(left, right int) bool {
		leftRank, leftPreferred := preferred[groups[left]]
		rightRank, rightPreferred := preferred[groups[right]]
		if leftPreferred != rightPreferred {
			return leftPreferred
		}
		if leftPreferred && leftRank != rightRank {
			return leftRank < rightRank
		}
		return groups[left] < groups[right]
	})
	return groups
}

func (s *Service) buildDays(polls []store.PollObservation, today time.Time) map[string]*dayData {
	days := make(map[string]*dayData)
	for _, poll := range polls {
		local := poll.ObservedAt.In(s.localLocation)
		date := localMidnight(local, s.localLocation)
		key := date.Format("2006-01-02")
		day := days[key]
		if day == nil {
			day = &dayData{
				date:      date,
				pollSlots: make(map[int]struct{}),
				groups:    make(map[string]*groupDayData),
			}
			days[key] = day
		}
		day.polls = append(day.polls, poll)
		expectedPolls := expectedPollCount(date, s.pollInterval)
		slot := int(poll.ObservedAt.Sub(date) / s.pollInterval)
		if slot >= 0 && slot < expectedPolls {
			day.pollSlots[slot] = struct{}{}
		}
		minute := local.Hour()*60 + local.Minute()
		bucket := minute / BucketMinutes * BucketMinutes
		for group, count := range poll.Counts {
			groupDay := day.groups[group]
			if groupDay == nil {
				groupDay = &groupDayData{
					bucketValues:  make(map[int][]float64),
					bucketMedians: make(map[int]float64),
				}
				day.groups[group] = groupDay
			}
			groupDay.bucketValues[bucket] = append(groupDay.bucketValues[bucket], float64(count))
		}
	}

	for _, day := range days {
		for _, groupDay := range day.groups {
			var dailyValues []float64
			for bucket, values := range groupDay.bucketValues {
				median := quantile(values, 0.5)
				groupDay.bucketMedians[bucket] = median
				dailyValues = append(dailyValues, median)
			}
			if len(dailyValues) > 0 {
				mean := arithmeticMean(dailyValues)
				groupDay.meanPeople = &mean
			}
			groupDay.bucketValues = nil
		}
		expectedPolls := expectedPollCount(day.date, s.pollInterval)
		if expectedPolls > 0 {
			day.pollCoverage = math.Min(1, float64(len(day.pollSlots))/float64(expectedPolls))
		}
		day.complete = day.date.Before(today) && dayHasData(day) && day.pollCoverage >= CompletenessTarget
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
			return Selection{}, time.Time{}, &ValidationError{Message: "selected-date has no occupancy data"}
		}
		if selection.Cohort == "" {
			selection.Cohort = dayTypeCohort(today.Weekday())
		}
		return selection, time.Time{}, nil
	}

	if query.selectedDate != nil {
		key := query.selectedDate.Format("2006-01-02")
		day := days[key]
		if !dayHasData(day) {
			return Selection{}, time.Time{}, &ValidationError{Message: "selected-date has no occupancy data"}
		}
		if query.selectedDate.After(today) {
			return Selection{}, time.Time{}, &ValidationError{Message: "selected-date cannot be in the future"}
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
	candidate := latestMatchingDate(observedDates, upperBound, "all")
	if candidate.IsZero() {
		return Selection{}, time.Time{}, &ValidationError{Message: "no occupancy data is available before month"}
	}
	selection.Month = candidate.Format("2006-01")
	selection.SelectedDate = candidate.Format("2006-01-02")
	if selection.Cohort == "" {
		selection.Cohort = dayTypeCohort(candidate.Weekday())
	}
	return selection, candidate, nil
}

func resolveAnalysisRange(query validatedQuery, observedDates []time.Time) (time.Time, time.Time, error) {
	if len(observedDates) == 0 {
		if query.analysisStart != nil {
			return time.Time{}, time.Time{}, &ValidationError{Message: "analysis range requires occupancy data"}
		}
		return time.Time{}, time.Time{}, nil
	}
	first := observedDates[0]
	last := observedDates[len(observedDates)-1]
	if query.analysisStart != nil {
		if query.analysisStart.Before(first) || query.analysisEnd.After(last) {
			return time.Time{}, time.Time{}, &ValidationError{Message: "analysis range must stay within available history"}
		}
		return *query.analysisStart, *query.analysisEnd, nil
	}
	start := last.AddDate(0, 0, -(ComparisonDays - 1))
	if start.Before(first) {
		start = first
	}
	return start, last, nil
}

func (s *Service) currentOccupancy(polls []store.PollObservation, groups []string, now time.Time) CurrentOccupancy {
	current := CurrentOccupancy{Freshness: "unavailable"}
	for index := len(polls) - 1; index >= 0; index-- {
		poll := polls[index]
		var total int64
		complete := true
		for _, group := range groups {
			count, ok := poll.Counts[group]
			if !ok {
				complete = false
				break
			}
			total += count
		}
		if !complete || len(groups) == 0 {
			continue
		}
		observedAt := poll.ObservedAt.UTC()
		age := now.Sub(observedAt).Seconds()
		current.PeopleCount = &total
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

func aggregateProfile(days map[string]*dayData, analysisStart time.Time, analysisEnd time.Time, cohort string, groups []string) ([]AggregatePoint, int) {
	bucketValues := make(map[int][]float64)
	cohortDays := 0
	for _, day := range days {
		if day.date.Before(analysisStart) || day.date.After(analysisEnd) || !cohortMatches(cohort, day.date.Weekday()) {
			continue
		}
		contributed := false
		for bucket := 0; bucket < 24*60; bucket += BucketMinutes {
			value, ok := bucketSum(day, groups, bucket)
			if !ok {
				continue
			}
			bucketValues[bucket] = append(bucketValues[bucket], value)
			contributed = true
		}
		if contributed {
			cohortDays++
		}
	}
	points := make([]AggregatePoint, 0, 24*60/BucketMinutes)
	for bucket := 0; bucket < 24*60; bucket += BucketMinutes {
		values := bucketValues[bucket]
		point := AggregatePoint{MinuteOfDay: bucket, ContributingDays: len(values)}
		if len(values) > 0 {
			median := quantile(values, 0.5)
			point.Median = &median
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

func bucketSum(day *dayData, groups []string, bucket int) (float64, bool) {
	if day == nil || len(groups) == 0 {
		return 0, false
	}
	var total float64
	for _, group := range groups {
		groupDay := day.groups[group]
		if groupDay == nil {
			return 0, false
		}
		value, ok := groupDay.bucketMedians[bucket]
		if !ok {
			return 0, false
		}
		total += value
	}
	return total, true
}

func (s *Service) calendarDays(days map[string]*dayData, selection Selection, today time.Time, groups []string) []CalendarDay {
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
			Selectable: dayHasData(day) && !date.After(today),
			Groups:     []CalendarGroup{},
		}
		if day != nil {
			entry.HasData = dayHasData(day)
			entry.Complete = day.complete
			entry.PollCoverage = day.pollCoverage
		}
		for _, group := range groups {
			entry.Groups = append(entry.Groups, CalendarGroup{
				ServiceGroup: group,
				Points:       calendarPoints(day, group),
			})
		}
		calendar = append(calendar, entry)
	}
	return calendar
}

func calendarPoints(day *dayData, group string) []CalendarPoint {
	if day == nil || day.groups[group] == nil {
		return []CalendarPoint{}
	}
	buckets := make([]int, 0, len(day.groups[group].bucketMedians))
	for bucket := range day.groups[group].bucketMedians {
		buckets = append(buckets, bucket)
	}
	sort.Ints(buckets)
	points := make([]CalendarPoint, 0, len(buckets))
	previous := -BucketMinutes
	for _, bucket := range buckets {
		points = append(points, CalendarPoint{
			MinuteOfDay: bucket,
			PeopleCount: day.groups[group].bucketMedians[bucket],
			BreakBefore: len(points) > 0 && bucket-previous > BucketMinutes,
		})
		previous = bucket
	}
	return points
}

func (s *Service) selectedDay(day *dayData, groups []string) []ServiceGroupSelectedDay {
	result := make([]ServiceGroupSelectedDay, 0, len(groups))
	for _, group := range groups {
		result = append(result, ServiceGroupSelectedDay{
			ServiceGroup: group,
			Points:       s.selectedDayForGroups(day, []string{group}),
		})
	}
	return result
}

func (s *Service) combinedSelectedDay(day *dayData, groups []string) []SelectedDayPoint {
	return s.selectedDayForGroups(day, groups)
}

func (s *Service) selectedDayForGroups(day *dayData, groups []string) []SelectedDayPoint {
	if day == nil {
		return []SelectedDayPoint{}
	}
	points := make([]SelectedDayPoint, 0, len(day.polls))
	var previous time.Time
	for _, poll := range day.polls {
		local := poll.ObservedAt.In(s.localLocation)
		minute := float64(local.Hour()*60+local.Minute()) + float64(local.Second())/60 + float64(local.Nanosecond())/float64(time.Minute)
		point := SelectedDayPoint{
			ObservedAtUTC: poll.ObservedAt.UTC(),
			MinuteOfDay:   minute,
			Outcome:       poll.Outcome,
		}
		var total int64
		complete := len(groups) > 0
		for _, group := range groups {
			count, ok := poll.Counts[group]
			if !ok {
				complete = false
				break
			}
			total += count
		}
		if complete {
			point.PeopleCount = &total
		}
		if !previous.IsZero() && poll.ObservedAt.Sub(previous) > 2*s.pollInterval {
			point.BreakBefore = true
		}
		points = append(points, point)
		previous = poll.ObservedAt
	}
	return points
}

func chartDomain(
	groups []ServiceGroupView,
	selected []ServiceGroupSelectedDay,
	active []string,
	sum *CombinedSeries,
	showSum bool,
	includeAggregates bool,
	includeObservations bool,
) ChartDomain {
	activeSet := make(map[string]struct{}, len(active))
	for _, group := range active {
		activeSet[group] = struct{}{}
	}
	minimumMinute := 24 * 60
	maximumMinute := 0
	maximumPeople := 0.0
	includeAggregate := func(points []AggregatePoint) {
		for _, point := range points {
			if point.Median == nil {
				continue
			}
			minimumMinute = min(minimumMinute, point.MinuteOfDay)
			maximumMinute = max(maximumMinute, point.MinuteOfDay)
			maximumPeople = math.Max(maximumPeople, *point.Median)
			if point.P90 != nil {
				maximumPeople = math.Max(maximumPeople, *point.P90)
			}
		}
	}
	includeSelected := func(points []SelectedDayPoint) {
		for _, point := range points {
			if point.PeopleCount == nil {
				continue
			}
			minute := int(math.Floor(point.MinuteOfDay))
			minimumMinute = min(minimumMinute, minute)
			maximumMinute = max(maximumMinute, int(math.Ceil(point.MinuteOfDay)))
			maximumPeople = math.Max(maximumPeople, float64(*point.PeopleCount))
		}
	}
	if includeAggregates {
		for _, group := range groups {
			if _, ok := activeSet[group.ID]; ok {
				includeAggregate(group.Aggregate)
			}
		}
	}
	if includeObservations {
		for _, group := range selected {
			if _, ok := activeSet[group.ServiceGroup]; ok {
				includeSelected(group.Points)
			}
		}
	}
	if showSum && sum != nil {
		if includeAggregates {
			includeAggregate(sum.Aggregate)
		}
		if includeObservations {
			includeSelected(sum.SelectedDay)
		}
	}
	if minimumMinute > maximumMinute {
		return defaultChartDomain()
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

func defaultChartDomain() ChartDomain {
	return ChartDomain{StartMinute: 0, EndMinute: 24 * 60, YMaximum: 10}
}

func calendarChartDomain(days map[string]*dayData) ChartDomain {
	minimumMinute := 24 * 60
	maximumMinute := 0
	for _, day := range days {
		for _, group := range day.groups {
			for minute := range group.bucketMedians {
				minimumMinute = min(minimumMinute, minute)
				maximumMinute = max(maximumMinute, minute)
			}
		}
	}
	if minimumMinute > maximumMinute {
		return defaultChartDomain()
	}
	start := max(0, minimumMinute/60*60)
	end := min(24*60, int(math.Ceil(float64(maximumMinute)/60))*60)
	if end-start < 60 {
		end = min(24*60, start+60)
	}
	return ChartDomain{StartMinute: start, EndMinute: end, YMaximum: 10}
}

func calendarMaximum(days map[string]*dayData, group string) float64 {
	maximum := 0.0
	for _, day := range days {
		if day.groups[group] == nil {
			continue
		}
		for _, value := range day.groups[group].bucketMedians {
			maximum = math.Max(maximum, value)
		}
	}
	return math.Max(1, maximum)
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

func sortedObservedDates(days map[string]*dayData) []time.Time {
	dates := make([]time.Time, 0, len(days))
	for _, day := range days {
		if dayHasData(day) {
			dates = append(dates, day.date)
		}
	}
	sort.Slice(dates, func(left, right int) bool { return dates[left].Before(dates[right]) })
	return dates
}

func dayHasData(day *dayData) bool {
	if day == nil {
		return false
	}
	for _, group := range day.groups {
		if group.meanPeople != nil {
			return true
		}
	}
	return false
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
