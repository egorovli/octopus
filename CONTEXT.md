# Occupancy

This context records observations of swimming-pool occupancy and turns their history into an honest view of current and typical busyness.

## Language

**Poll**:
A single attempt to observe occupancy at a specific instant. A poll always has an outcome, even when it produces no occupancy count.
_Avoid_: Sample, reading

**Occupancy count**:
A non-negative number of people observed for one location and service group by a successful poll.
_Avoid_: Capacity, attendance

**Service group**:
The upstream raw identifier for one separately reported occupancy count, such as `BASEN` or `SAUNA`. It remains the storage and API identity even when the interface supplies a localized label.
_Avoid_: Facility, unique visitor category

**Poll outcome**:
The result of a poll, describing either a successful observation or why no occupancy count was produced.
_Avoid_: Status

**Missing group**:
A successful upstream response in which the target service group is absent. It represents unavailable occupancy, never an occupancy count of zero.
_Avoid_: Empty pool, zero occupancy

**Current occupancy**:
The latest occupancy count for one service group, or for a strict combination of groups, together with whether it is still fresh enough to describe the present.
_Avoid_: Live count

**Combined occupancy**:
The arithmetic sum of selected service groups at an instant or time bucket where every selected group has a value. It is unavailable when any component is missing and never claims to count unique people because groups may overlap.
_Avoid_: Total visitors, unique visitors, partial sum

**Selected day**:
The local calendar day chosen for detailed inspection and comparison with earlier days.
_Avoid_: Current day

**Observed day**:
A local calendar day with at least one occupancy count. It remains an observed day even when collection covered only part of it.
_Avoid_: Complete day, valid day

**Poll coverage**:
The extent to which the expected observation opportunities in a local day are represented by recorded polls, regardless of whether those polls produced occupancy counts.
_Avoid_: Occupancy coverage, uptime

**Complete observed day**:
An observed day with enough poll coverage to support a whole-day busyness summary.
_Avoid_: Full day, valid day

**Cohort**:
The set of earlier local calendar days that match the active day filter and contribute to an occupancy profile. The selected day is not part of its own cohort.
_Avoid_: Range, period

**Occupancy profile**:
The time-of-day distribution derived from a cohort, expressed by a median and percentile intervals rather than a single average line.
_Avoid_: Forecast, prediction
