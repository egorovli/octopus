# Decouple observation day from typical-load analysis

Type: task
Status: resolved

## Question

How should the dashboard separate the concrete day being inspected from the date range used to calculate the typical-load median?

## Validated design

Variant A from prototype commit `2fdf323` won because it preserves the familiar dashboard hierarchy while making the two time contexts explicit:

- the calendar controls only the raw observation day;
- the typical-load panel owns one cohort toggle group and an inclusive analysis start/end range;
- the default analysis range is the latest 56 calendar days, clamped to all available history when collection is newer;
- changing analysis controls must not change the raw-observation chart;
- canonical query parameters use kebab-case.

The full three-variant prototype remains on branch `codex/prototype-decoupled-time-controls` at commit `2fdf323` and is intentionally not production code.

## Comments

- Selected by the owner after reviewing all three variants against live data.

## Answer

Production now implements Variant A. The selected calendar day controls only the raw-observation series. The typical-load panel has its own cohort and inclusive start/end controls, defaults to the latest 56 calendar days clamped to available history, reports sparse samples explicitly, and uses canonical kebab-case query parameters. The charts also use independent domains so an analysis change cannot visually rescale raw observations.
