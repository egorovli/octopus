# Occupancy Dashboard

Status: ready-for-agent

## Problem Statement

The collector is building a useful history of swimming-pool occupancy, but that history is only available as SQLite rows and exports. The owner cannot yet answer the practical questions that motivated collecting the data: how busy the pool is now, what a typical weekday or weekend looks like, how much individual days vary, and what actually happened on a particular date.

The dashboard must make those patterns visible without turning the service into a general analytics platform. It should preserve the collector's existing reliability and data semantics, especially the distinction between a real occupancy of zero and a poll where a service group was absent. It must also fit the project's small, self-contained deployment model and remain a read-only surface when published through the existing Traefik ingress.

## Solution

Add a read-only dashboard to the existing Go service. The same container image runs a separate dashboard process alongside the collector. The dashboard process reads the existing SQLite history without modifying it, serves a small embedded single-page application, and exposes one bounded JSON endpoint that returns the complete view model needed by the page.

The approved interface is the converged minimal overlay from the prototype branch. It combines two levels of exploration:

- An overview overlays the median occupancy profile for every selected service group. When at least three days contribute to a bucket, a subtle outer P10–P90 corridor and a stronger inner P25–P75 corridor make day-to-day variation visible behind each median line; exact bounds remain available in the tooltip.
- A month calendar allows a concrete day to be selected and embeds a smoothed mini-profile for every selected service group. The selected date is shown separately at full observation cadence for detailed inspection.

The page discovers service groups from stored history and presents one independent toggle per group, with the latest occupancy count inside the control. Known upstream IDs receive localized labels (`BASEN` → `Бассейн`, `SAUNA` → `Сауна`); unknown IDs remain visible under their raw identifier. Any combination, including none, is valid. A separate optional control overlays the arithmetic sum of the selected groups. The typical-load panel owns filters for weekdays, weekends, all days, and individual days of the week plus an inclusive start/end analysis range. The calendar separately owns the concrete observation day and previous/next month navigation. The interface deliberately omits explanatory KPI cards, editorial typography, preset range switches, and prose that merely restates what the charts already show.

The two time contexts are independent. Selecting a calendar date changes only the raw-observation chart. Changing the analysis cohort or inclusive date range changes only the typical-load chart. Sparse cohorts remain valid and produce an explicit sample-size warning rather than silently borrowing or changing the observation day.

## User Stories

1. As the pool visitor, I want to see the latest known number of people in every discovered service group, so that I can quickly judge current occupancy.
2. As the pool visitor, I want the current value to include its observation time, so that I can tell how fresh it is.
3. As the pool visitor, I want a stale current value to be visibly marked as stale, so that an old observation is never presented as live information.
4. As the pool visitor, I want an unavailable current value to be shown as unavailable rather than zero, so that missing data is not mistaken for an empty pool.
5. As the pool visitor, I want to see the typical occupancy curve across the day, so that I can understand the normal daily rhythm at a glance.
6. As the pool visitor, I want the typical curve to use the median, so that isolated unusually busy or quiet days do not distort the central tendency.
7. As the pool visitor, I want the tooltip to show the 50% interval around the median, so that I can inspect ordinary variation without permanently filling the chart with bands.
8. As the pool visitor, I want the tooltip to show the wider 80% interval, so that meaningful day-to-day variation remains available on demand.
9. As the pool visitor, I want the selected day in a dedicated chart with a scale derived only from its observations, so that changing the analysis range cannot make the raw chart appear to change.
10. As the pool visitor, I want every service group to keep one stable visual identity across both charts and the calendar, so that overlapping traces remain understandable.
11. As the pool visitor, I want to group history by weekdays, so that I can plan an ordinary work-week visit.
12. As the pool visitor, I want to group history by weekends, so that I can compare Saturday and Sunday behavior with the work week.
13. As the pool visitor, I want to group history by all days, so that I can get a broad view without applying a day-type filter.
14. As the pool visitor, I want to group history by a specific day of the week, so that I can answer questions such as whether Tuesday evenings are normally quiet.
15. As the pool visitor, I want the active cohort filter to be unmistakable, so that I always know which dates contribute to the expected curve.
16. As the pool visitor, I want to browse a calendar one month at a time, so that historical dates are easy to locate spatially.
17. As the pool visitor, I want to move to the previous or next month, so that I can explore all stored observation days.
18. As the pool visitor, I want month navigation to stop at the bounds of stored data, so that the interface does not lead me into empty time ranges.
19. As the pool visitor, I want future dates and dates without usable observations to be disabled, so that I do not expect a chart where none can exist.
20. As the pool visitor, I want every observed calendar date to remain selectable regardless of the analysis cohort, so that observation and aggregate state are visibly independent.
21. As the pool visitor, I want dates with data to contain compact daily mini-profiles, so that the month communicates both timing and magnitude before I select a date.
22. As the pool visitor, I want to select a populated calendar date, so that I can investigate exactly what happened on that day.
23. As the pool visitor, I want a newly selected date to update only the raw-observation chart, so that the typical profile remains a stable comparison context.
24. As the pool visitor, I want the selected calendar date to remain visibly selected, so that I do not lose context while reading the charts.
25. As the pool visitor, I want a dedicated full-day chart for the selected date, so that individual rises, falls, and peaks are not hidden inside an aggregate view.
26. As the pool visitor, I want the detailed chart to retain the collector's actual observation cadence, so that it represents what was observed rather than a smoothed fictional curve.
27. As the pool visitor, I want gaps in collection or missing service groups to appear as gaps, so that discontinuities are not silently interpolated or converted to zero.
28. As the pool visitor, I want a legitimate recorded zero to remain visible as zero, so that an empty pool is distinguished from unavailable data.
29. As the pool visitor, I want chart tooltips to reveal the local time and exact values, so that I can inspect a point without adding permanent textual clutter.
30. As the pool visitor, I want aggregate tooltips to report the number of contributing days, so that I can judge how much evidence supports a band at a given time.
31. As the pool visitor, I want all dates and times interpreted in `Europe/Warsaw`, so that the charts match the pool's local day even across daylight-saving transitions.
32. As the pool visitor, I want the dashboard to work on a narrow phone screen, so that I can check it before deciding whether to leave for the pool.
33. As the pool visitor, I want the charts and controls to work with keyboard focus as well as a pointer, so that the interface does not require precise mouse interaction.
34. As the pool visitor, I want the interface to use an engineering-style visual language with stable tabular numbers, so that it feels precise and calm rather than editorial.
35. As the pool visitor, I want each service-group toggle to include its current count, so that current occupancy remains compact and directly associated with the line it controls.
36. As the pool visitor, I want the page to avoid redundant “quietest window”, “normal peak”, and similar summary cards, so that I can read those patterns directly from the chart.
37. As the service owner, I want the dashboard to be read-only, so that viewing statistics cannot alter collector history.
38. As the service owner, I want dashboard failures to be isolated from the collector process, so that a rendering or HTTP failure cannot stop polling.
39. As the service owner, I want the dashboard to use the existing SQLite database, so that the feature does not introduce another datastore or synchronization job.
40. As the service owner, I want the data endpoint to enforce a bounded query window and strict parameters, so that one request cannot read an unbounded history.
41. As the service owner, I want the page and its JavaScript to be embedded in the existing image, so that production does not depend on a CDN or external asset host.
42. As the service owner, I want public ingress to expose only the read-only dashboard routes through the existing Traefik service, without exposing SQLite, the collector process, or an administrative surface.
43. As the service owner, I want the dashboard process to preserve the container's existing hardening, so that adding an HTTP surface does not weaken the deployment unnecessarily.
44. As the service owner, I want a lightweight health endpoint for the dashboard process, so that deployment checks can distinguish HTTP availability from collector health.
45. As the service owner, I want the dashboard's JSON response to be explicitly non-cacheable, so that a browser or proxy does not present an old current count as fresh.
46. As the service owner, I want the collector's polling behavior and source parsing to remain unchanged, so that the visualization feature does not jeopardize already-working collection.
47. As the pool visitor, I want the open dashboard to refresh its data automatically, so that a new poll appears without a full-page reload.
48. As the pool visitor, I want refresh failures to leave the last readable view in place, so that a transient request failure does not erase useful context.
49. As the pool visitor, I want the selected month, observation date, analysis cohort, and analysis range encoded in the URL, so that reload, browser history, and bookmarks preserve the current investigation.
50. As the pool visitor, I want interface copy in Russian and pool-local date formatting, so that labels are natural to read while dates still match the Polish facility.
51. As the pool visitor, I want partial days to remain inspectable and retain visible gaps, so that an interrupted collection remains useful but honest.
52. As the pool visitor, I want service-group colors and calendar scales to retain the same meaning across months, so that I can visually compare July with August.
53. As the pool visitor, I want current values in the group controls to remain current while I browse historical months, so that historical navigation never replaces the live operational signal.
54. As the pool visitor, I want the overview, observation, and calendar domains derived independently from the data each presents, so that one control cannot visually rescale an unrelated chart.
55. As the pool visitor, I want to enable or disable every discovered service group independently, so that I can inspect any combination on one overlay chart.
56. As the pool visitor, I want all service groups to be switchable off, so that the empty state is explicit rather than forcing an arbitrary line.
57. As the pool visitor, I want newly discovered upstream service groups to appear automatically, so that collection and visualization do not require a release for every new raw ID.
58. As the pool visitor, I want known raw IDs to have localized human labels while unknown IDs remain visible unchanged, so that presentation never destroys upstream identity.
59. As the pool visitor, I want an optional arithmetic-sum line when at least two groups are active, so that I can inspect combined service activity when that is useful.
60. As the pool visitor, I want the sum to be absent wherever any component group is missing, so that unavailable data is never treated as zero.
61. As the pool visitor, I want the interface to state that the sum is not a unique-visitor count, because service groups may overlap.
62. As the pool visitor, I want calendar mini-profiles to be smoothed enough to read at their tiny size while the detailed chart keeps raw observations, so that compactness does not erase access to the underlying data.
63. As the pool visitor, I want selected groups, sum visibility, and both independent time contexts encoded in the URL, so that bookmarks restore the full investigation state.

## Implementation Decisions

- The existing image will gain a dashboard run mode, but collection and HTTP serving will run as separate processes. Production orchestration will run a collector service and a dashboard service from the same image against the same persistent SQLite volume. A dashboard crash or restart must not restart the collector.
- The collector remains the only writer. The dashboard opens a dedicated query-only database connection, never runs migrations, and exposes no mutation route. SQLite's WAL behavior must continue to work while the collector writes and the dashboard reads.
- The dashboard is an embedded single-page application served by the Go process. A pinned D3 build and all other production assets are compiled into the image. The browser must make no runtime request to a CDN, font host, analytics provider, or other third party.
- The HTTP surface consists of `GET /` for the application, `GET /api/v1/dashboard` for its complete data view model, `GET /health` for process liveness, and `GET /ready` for dashboard and database readiness. Other methods and unknown routes, including the former `/healthz` spelling, are rejected.
- Production ingress is the existing ordinary DNS/Traefik route. Only the read-only dashboard HTTP surface is attached to Traefik; the database and collector remain unexposed. The listen address is configurable by environment, and the repository contains no private SSH target, credentials, or tailnet details.
- The JSON endpoint accepts an optional calendar month, analysis cohort, selected local observation date, inclusive analysis start/end dates, repeated raw service-group IDs, and sum-visibility flag. Stable cohort values cover `weekday`, `weekend`, `all`, and each individual Monday-through-Sunday value. Invalid months, dates, ranges, cohorts, service-group IDs, and requests outside available history produce a clear client error rather than silent fallback. An explicitly empty group parameter represents the valid all-off state; omitted group parameters select every discovered group.
- When request state is omitted, the server selects the latest observed local date at or before today and its calendar month. The default cohort is weekday or weekend according to that observation date. The default inclusive analysis range ends on the latest observed date and begins 55 calendar days earlier, clamped to the first available date when history is shorter.
- The client writes canonical kebab-case query parameters: `month`, `selected-date`, `cohort`, `analysis-start`, `analysis-end`, repeated `group`, and optional `show-sum=1`. User-driven changes create navigable browser-history entries; automatic normalization replaces the current entry. Reloading or opening a bookmarked URL restores the same valid state.
- The endpoint returns a presentation-neutral dashboard view model containing: the time zone and generation time; all discovered raw service-group IDs with current occupancy and per-group aggregate series; available date/month bounds; normalized observation and analysis selection state; calendar-day availability with per-group 15-minute profiles; the selected day's per-group observation series; independent chart domains; and a strict combined series for the active group set when at least two groups are selected.
- A discovered service group is any raw ID with at least one valid normalized count for the configured location anywhere in retained history. Its absence from the latest poll never removes it from the catalog. `TARGET_SERVICE_GROUP` remains the collector's target/outcome anchor and preferred first group, not a visualization allowlist.
- Current occupancy is computed independently for every discovered group from its most recent valid count. It is fresh only while its age is within two configured polling intervals. Once it exceeds that threshold, the value remains available for diagnosis but is marked stale. If no valid count exists, the response contains no numeric current value. Missing data or a request error may never produce a synthetic zero.
- Current occupancy is independent of historical selection state. Browsing another month or selected day never replaces group controls with historical values; observation timestamps and freshness labels keep that distinction explicit.
- Every date and clock time in the view model is derived from stored UTC observations using `Europe/Warsaw`. Local-day grouping must be correct across both daylight-saving transitions. Absolute observation timestamps remain available in UTC for unambiguous inspection.
- Aggregate statistics are computed independently for every discovered group over the explicitly selected inclusive local-date range. Only dates matching the analysis cohort contribute. The observation date has no special inclusion or exclusion rule and does not alter the range. Every series reports the number of contributing dates per time bucket, and the interface warns when fewer than three matching days contribute.
- Each contributing date is first reduced into 15-minute local-time buckets using the median of its valid observations in that bucket. Percentiles are then calculated across daily bucket values, giving each day equal weight even if polling cadence varied. The aggregate exposes the median whenever at least one day contributes; it exposes the 25th/75th and 10th/90th percentile bands only when at least three days contribute. Every bucket reports its contributing-day count.
- Null, failed, and absent-group observations are excluded from percentile calculations and remain gaps in every selected-day and calendar series. No interpolation or carry-forward is performed across a gap. A stored, successful numeric zero is valid data and participates normally.
- The selected-day response preserves actual observations for every group at the stored poll cadence. Outcome metadata and explicit break markers let the client break each line at unavailable periods without receiving raw upstream responses.
- Calendar cells include selection eligibility, whether any usable group data exists, weekday identity, poll coverage, completeness, and per-group 15-minute bucket medians. Every group's calendar vertical scale is stable across all available months and independent of other groups, so a quiet service remains legible without making cross-group heights look numerically comparable.
- An observed day is complete when recorded polls cover at least 90% of the opportunities implied by the configured polling interval across that entire `Europe/Warsaw` local day. Expected opportunities account for 23-, 24-, and 25-hour days. A partial day remains selectable, visibly identified as partial, and retains its measured profile without pretending the day is complete.
- Calendar sparklines use a five-sample triangular moving average (about one hour at the 15-minute bucket cadence) strictly as a compact presentation transform. Smoothing never crosses a missing bucket. The full selected-day chart is unsmoothed.
- Calendar navigation is one month at a time and bounded by the earliest and latest months containing usable data. Future and empty dates cannot become selected. Every observed date remains eligible regardless of the analysis cohort, and changing the cohort or analysis range preserves the selected observation date.
- The overview overlays one median line per active service group. A subtle outer P10–P90 corridor and stronger inner P25–P75 corridor sit behind every visible median series, including the optional sum, only where at least three days contribute; sparse buckets retain the median without fabricated shading. White line halos preserve separation, while tooltips expose exact interval bounds and contributing-day counts. The detail section overlays the active groups' actual selected-day observations and keeps its decorative zero-to-value gradient. Both charts use a local-time axis and visibly break at missing intervals, but each has its own zero-based domain derived only from its active traces and optional sum. Calendar mini-profiles use a third time domain derived from all available history.
- The optional combined profile sums same-day group bucket values first and only when every active group has a value, then computes percentiles across those daily sums. It is not the sum of independently computed medians. The selected-day sum likewise exists only at polls where every active group has a count. The UI labels this as an arithmetic sum, never unique visitors.
- The approved visual direction is the converged minimal technical overlay with the time-controls prototype's Variant A and the interval prototype's Variant A: a light engineering canvas, sans-serif and monospace type, tabular numerals, stable ID-derived group colors, square bordered panels, compact spacing, nested 80%/50% corridors behind typical-profile medians, analysis controls inside the typical-load panel, calendar controls beside raw observations, and no second split/overlay mode. Narrow layouts must not introduce horizontal page scrolling.
- Current values live inside compact service-group toggles, not a hero card. The production interface contains no serif display type, floating editorial cards, large decorative shadows, visible four/eight-week switch, “best quiet window”, “normal peak”, “selected day” KPI, or prose that simply narrates visible peaks and troughs.
- Tooltips and focus states provide exact values, local times, interval bounds, and contributing-day counts. Known aliases are presentation only; API and URL state always use raw IDs. Group colors are stable functions of raw IDs with explicit stable overrides for known groups, so discovering a new group never recolors an existing one.
- Interface copy is Russian. Calendar names and displayed dates use Polish locale conventions in the fixed `Europe/Warsaw` time zone; counts remain locale-formatted integers and technical outcome identifiers are translated before display.
- While the document is visible, the client fetches a fresh view model once per minute and fetches immediately when the document becomes visible again. It uses ordinary HTTP requests rather than WebSocket or server-sent events and never performs a full-page refresh. A failed refresh preserves the last successful view while marking its freshness state.
- The JSON route uses no-store caching semantics. Static embedded assets may use validators or immutable caching when their names are content-addressed. HTTP server timeouts, header limits, request size limits, and graceful shutdown follow the existing service's operational conventions.
- The dashboard service retains the container's non-root execution, read-only root filesystem, dropped Linux capabilities, and no-new-privileges setting. Only its required HTTP port and existing data volume are added to its orchestration contract.
- The feature does not change the polling interval, upstream endpoint, `GOS Suchy Las` location matching, target `BASEN` outcome semantics, all-group raw-response normalization, raw-response retention, or collector outcome taxonomy.

## Testing Decisions

- The primary automated seam is the dashboard's HTTP handler instantiated with a temporary SQLite database and a fixed clock. Tests issue real HTTP requests through that handler and assert the externally visible HTML and JSON contract. This single high seam covers routing, queries, analytics, time conversion, and response semantics without coupling tests to SQL strings, internal structs, CSS class names, or exact SVG path coordinates.
- Existing store tests already establish the repository's prior art for temporary SQLite fixtures and behavior-level assertions. Dashboard fixtures should be written through the store's public behavior or a deliberately small fixture helper rather than depending on schema internals throughout the test suite.
- Route tests cover the application shell, embedded production assets, absence of third-party runtime asset URLs, allowed methods, unknown routes, no-store JSON headers, content types, security headers, and graceful client errors.
- Data-contract tests cover default selection, every cohort value, month bounds, selected-date validation, the fallback to the nearest eligible date, and the maximum bounded history window.
- URL-state tests cover initial restoration, normalized replacement, user-driven history entries, reload, and back/forward navigation without binding assertions to a particular client-side routing library.
- Time tests place observations around midnight and both Warsaw daylight-saving transitions, then assert their local date, local clock bucket, ordering, and unambiguous UTC timestamp.
- Current-value tests cover fresh data, staleness after two polling intervals, a legitimate zero, `missing_group`, upstream errors, and the absence of any valid observation. They explicitly prove that unavailable data is never represented as zero.
- Statistical tests use small hand-calculable daily fixtures to verify per-day 15-minute reduction, equal weighting of days, median and percentile bands, inclusive range endpoints, cohort membership, and contributing-day counts. They also prove that missing buckets are excluded rather than interpolated.
- Multi-group tests verify dynamic discovery, stable raw IDs, target-first ordering, unknown groups, independent current freshness, arbitrary active combinations including none, and retention of a group that is absent from the latest poll.
- Sum tests prove same-poll and same-bucket strictness, missing-component gaps, sum-before-percentile ordering, legitimate zero participation, and the absence of any unique-visitor claim.
- Selected-day tests verify native observation ordering, legitimate zeroes, broken runs around unavailable outcomes, and the absence of raw upstream payloads from the browser-facing response.
- Calendar tests verify previous/next bounds, future and empty dates, cohort-independent eligibility, selection preservation after an analysis-filter change, per-group bucket profiles, preserved gaps, and month transitions.
- Coverage tests verify expected poll opportunities for configured intervals, interrupted and newly started collection, the 90% completeness boundary, current partial days, and 23-/25-hour Warsaw daylight-saving dates. They prove that poll outcomes count toward collection coverage while only valid occupancy counts contribute to busyness.
- Calendar-scale tests verify one stable cross-month maximum per raw group and independence between groups with very different count ranges.
- Chart-domain tests verify each chart's zero baseline, isolation between observation and analysis domains, readable upward rounding, and recalculation only after the chart's own inputs change.
- Health tests distinguish a live readable dashboard from a process whose database cannot be opened or queried. Collector health remains independently testable through its existing command.
- A small browser acceptance pass runs the application against a deterministic fixture database. It verifies the converged minimal overlay at wide and phone widths, group and sum toggles, cohort/range changes, month navigation, day selection, independence between overview and observation updates, keyboard focus, chart tooltips, calendar smoothing, and the absence of horizontal overflow. It is an acceptance check for the approved interaction and layout, not a pixel-perfect screenshot suite.
- Browser acceptance also verifies one-minute refresh, refresh-on-visibility, preservation of the last view after a failed request, Russian interface copy, Polish date formatting, and bookmark restoration.
- Deployment verification starts both processes against the same database, observes interval-separated collector writes while repeatedly reading the dashboard, restarts only the dashboard, and confirms collection continuity, public HTTPS reachability, health, and persistence.

## Out of Scope

- User accounts, application-level login, or a general multi-user authorization system.
- Any write, correction, deletion, annotation, or administrative endpoint for collected observations.
- Database backup or restore automation.
- Multiple facilities or locations.
- Treating arithmetic service-group sums as unique visitor counts or attempting to deduplicate people across upstream groups.
- Predictions, forecasts, recommended visit notifications, alerts, or capacity-normalized crowd percentages.
- A generalized report builder or preset four/eight-week history switch beyond the bounded inclusive analysis range.
- KPI cards or generated prose for quietest periods, busiest periods, peaks, averages, or variance.
- Export to image, PDF, spreadsheet, or a public embeddable chart.
- Production theme switching or retention of prototype variants A and C.
- A separate frontend deployment, external JavaScript CDN, external font service, telemetry, or analytics tracking.
- Changes to the collector's upstream parser, polling cadence, database retention, outcome meanings, or raw-response behavior.
- Replacing SQLite, splitting the deployment into independent repositories, or building a general analytics platform.

## Further Notes

- The approved time-control source is Variant A on branch `codex/prototype-decoupled-time-controls` at commit `2fdf323`, building on the converged minimal overlay at commit `570bdfc`. The approved interval source is Variant A on branch `codex/prototype-typical-interval-bands` at commit `094219b`. Both prototypes remain throwaway evidence; production code must implement the decisions above against the real store rather than promote prototype code wholesale.
- The earlier v1 boundary deliberately excluded an HTTP dashboard. This spec explicitly supersedes that boundary and the later private-only ingress assumption while preserving the small-image, SQLite, read-only, and collector-reliability decisions.
- The aggregate is descriptive rather than predictive. Percentile bands describe the selected inclusive analysis range and must remain honest about limited coverage through contributing-day counts and sparse-sample warnings.
- Upstream raw JSON remains a diagnostic and audit artifact in SQLite. It is not sent to the browser.
- No backup work is required for this feature, as explicitly agreed.
