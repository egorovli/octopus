# Private Occupancy Dashboard

Status: ready-for-agent

## Problem Statement

The collector is building a useful history of swimming-pool occupancy, but that history is only available as SQLite rows and exports. The owner cannot yet answer the practical questions that motivated collecting the data: how busy the pool is now, what a typical weekday or weekend looks like, how much individual days vary, and what actually happened on a particular date.

The dashboard must make those patterns visible without turning the service into a public analytics product. It should preserve the collector's existing reliability and data semantics, especially the distinction between a real occupancy of zero and a poll where the `BASEN` service group was absent. It must also fit the project's small, self-contained deployment model and remain accessible only over the private Tailscale network.

## Solution

Add a private, read-only dashboard to the existing Go service. The same container image will be able to run a separate dashboard process alongside the collector. The dashboard process will read the existing SQLite history without modifying it, serve a small embedded single-page application, and expose one bounded JSON endpoint that returns the complete view model needed by the page.

The approved interface is prototype variant B, the “measurement lab” direction. It combines two levels of exploration:

- An overview compares the selected day with the expected occupancy curve for a chosen cohort. The expected curve is expressed as a median plus 50% and 80% percentile bands.
- A month calendar allows a concrete day to be selected. The selected date is then shown both as the comparison line in the overview and as a separate full-day chart for detailed inspection.

The page will have a compact current-occupancy indicator, filters for weekdays, weekends, all days, and individual days of the week, plus previous/next month navigation. It will deliberately omit explanatory KPI cards, editorial typography, range switches, and prose that merely restates what the charts already show.

## User Stories

1. As the pool visitor, I want to see the latest known number of people in `BASEN`, so that I can quickly judge the current occupancy.
2. As the pool visitor, I want the current value to include its observation time, so that I can tell how fresh it is.
3. As the pool visitor, I want a stale current value to be visibly marked as stale, so that an old observation is never presented as live information.
4. As the pool visitor, I want an unavailable current value to be shown as unavailable rather than zero, so that missing data is not mistaken for an empty pool.
5. As the pool visitor, I want to see the typical occupancy curve across the day, so that I can understand the normal daily rhythm at a glance.
6. As the pool visitor, I want the typical curve to use the median, so that isolated unusually busy or quiet days do not distort the central tendency.
7. As the pool visitor, I want to see a 50% interval around the median, so that I can understand the range in which an ordinary day commonly falls.
8. As the pool visitor, I want to see a wider 80% interval, so that I can understand meaningful day-to-day variation without treating extremes as normal.
9. As the pool visitor, I want to compare the selected day directly with the typical curve, so that I can see when that day departed from the usual pattern.
10. As the pool visitor, I want the selected day to be visually distinct from the statistical bands, so that the comparison remains readable where the series overlap.
11. As the pool visitor, I want to group history by weekdays, so that I can plan an ordinary work-week visit.
12. As the pool visitor, I want to group history by weekends, so that I can compare Saturday and Sunday behavior with the work week.
13. As the pool visitor, I want to group history by all days, so that I can get a broad view without applying a day-type filter.
14. As the pool visitor, I want to group history by a specific day of the week, so that I can answer questions such as whether Tuesday evenings are normally quiet.
15. As the pool visitor, I want the active cohort filter to be unmistakable, so that I always know which dates contribute to the expected curve.
16. As the pool visitor, I want to browse a calendar one month at a time, so that historical dates are easy to locate spatially.
17. As the pool visitor, I want to move to the previous or next month, so that I can explore all stored history without a separate date-range control.
18. As the pool visitor, I want month navigation to stop at the bounds of stored data, so that the interface does not lead me into empty time ranges.
19. As the pool visitor, I want future dates and dates without usable observations to be disabled, so that I do not expect a chart where none can exist.
20. As the pool visitor, I want calendar dates outside the active cohort to be muted and non-selectable, so that calendar state and aggregate state cannot contradict each other.
21. As the pool visitor, I want dates with data to communicate relative busyness compactly, so that the month itself provides a useful overview before I select a date.
22. As the pool visitor, I want to select a populated calendar date, so that I can investigate exactly what happened on that day.
23. As the pool visitor, I want a newly selected date to update both charts together, so that the overview and detail always refer to the same day.
24. As the pool visitor, I want the selected calendar date to remain visibly selected, so that I do not lose context while reading the charts.
25. As the pool visitor, I want a dedicated full-day chart for the selected date, so that individual rises, falls, and peaks are not hidden inside an aggregate view.
26. As the pool visitor, I want the detailed chart to retain the collector's actual observation cadence, so that it represents what was observed rather than a smoothed fictional curve.
27. As the pool visitor, I want gaps in collection or missing `BASEN` groups to appear as gaps, so that discontinuities are not silently interpolated or converted to zero.
28. As the pool visitor, I want a legitimate recorded zero to remain visible as zero, so that an empty pool is distinguished from unavailable data.
29. As the pool visitor, I want chart tooltips to reveal the local time and exact values, so that I can inspect a point without adding permanent textual clutter.
30. As the pool visitor, I want aggregate tooltips to report the number of contributing days, so that I can judge how much evidence supports a band at a given time.
31. As the pool visitor, I want all dates and times interpreted in `Europe/Warsaw`, so that the charts match the pool's local day even across daylight-saving transitions.
32. As the pool visitor, I want the dashboard to work on a narrow phone screen, so that I can check it before deciding whether to leave for the pool.
33. As the pool visitor, I want the charts and controls to work with keyboard focus as well as a pointer, so that the interface does not require precise mouse interaction.
34. As the pool visitor, I want the interface to use an engineering-style visual language with stable tabular numbers, so that it feels precise and calm rather than editorial.
35. As the pool visitor, I want the current count to remain compact in the header, so that it is useful without displacing the historical analysis.
36. As the pool visitor, I want the page to avoid redundant “quietest window”, “normal peak”, and similar summary cards, so that I can read those patterns directly from the chart.
37. As the service owner, I want the dashboard to be read-only, so that viewing statistics cannot alter collector history.
38. As the service owner, I want dashboard failures to be isolated from the collector process, so that a rendering or HTTP failure cannot stop polling.
39. As the service owner, I want the dashboard to use the existing SQLite database, so that the feature does not introduce another datastore or synchronization job.
40. As the service owner, I want the data endpoint to enforce a bounded query window and strict parameters, so that one request cannot read an unbounded history.
41. As the service owner, I want the page and its JavaScript to be embedded in the existing image, so that production does not depend on a CDN or external asset host.
42. As the service owner, I want the dashboard to be available only inside the private Tailscale network, so that occupancy history is not published to the internet.
43. As the service owner, I want the dashboard process to preserve the container's existing hardening, so that adding an HTTP surface does not weaken the deployment unnecessarily.
44. As the service owner, I want a lightweight health endpoint for the dashboard process, so that deployment checks can distinguish HTTP availability from collector health.
45. As the service owner, I want the dashboard's JSON response to be explicitly non-cacheable, so that a browser or proxy does not present an old current count as fresh.
46. As the service owner, I want the collector's polling behavior and source parsing to remain unchanged, so that the visualization feature does not jeopardize already-working collection.
47. As the pool visitor, I want the open dashboard to refresh its data automatically, so that a new poll appears without a full-page reload.
48. As the pool visitor, I want refresh failures to leave the last readable view in place, so that a transient request failure does not erase useful context.
49. As the pool visitor, I want the selected month, date, and cohort encoded in the URL, so that reload, browser history, and bookmarks preserve the current investigation.
50. As the pool visitor, I want interface copy in Russian and pool-local date formatting, so that labels are natural to read while dates still match the Polish facility.
51. As the pool visitor, I want partial days to remain inspectable without receiving a misleading whole-day busyness color, so that an interrupted collection remains useful but honest.
52. As the pool visitor, I want calendar colors to retain the same meaning across months, so that I can visually compare July with August.
53. As the pool visitor, I want the compact current indicator to remain current while I browse historical months, so that historical navigation never replaces the live operational signal.
54. As the pool visitor, I want the overview and detail charts to share one readable vertical scale, so that their heights are directly comparable without flattening quiet days unnecessarily.

## Implementation Decisions

- The existing image will gain a dashboard run mode, but collection and HTTP serving will run as separate processes. Production orchestration will run a collector service and a dashboard service from the same image against the same persistent SQLite volume. A dashboard crash or restart must not restart the collector.
- The collector remains the only writer. The dashboard opens a dedicated query-only database connection, never runs migrations, and exposes no mutation route. SQLite's WAL behavior must continue to work while the collector writes and the dashboard reads.
- The dashboard is an embedded single-page application served by the Go process. A pinned D3 build and all other production assets are compiled into the image. The browser must make no runtime request to a CDN, font host, analytics provider, or other third party.
- The HTTP surface consists of `GET /` for the application, `GET /api/v1/dashboard` for its complete data view model, `GET /health` for process liveness, and `GET /ready` for dashboard and database readiness. Other methods and unknown routes, including the former `/healthz` spelling, are rejected.
- The private Tailscale network is the access boundary for v1. Deployment must not add public ingress. The listen address is configurable by environment so that the service can be bound safely for its deployment context; the repository will not contain host names, tailnet details, credentials, or other private deployment identifiers.
- The JSON endpoint accepts an optional calendar month, a cohort selector, and an optional selected local date. Stable cohort values cover `weekday`, `weekend`, `all`, and each individual Monday-through-Sunday value. Invalid months, dates, cohort values, impossible cohort/date combinations, and requests outside available history produce a clear client error rather than silent fallback.
- When request state is omitted, the server uses the current `Europe/Warsaw` month, today's date when it is selectable, and the weekday or weekend cohort corresponding to the selected date. If the current day is not selectable, it chooses the nearest earlier selectable date and that date's weekday/weekend cohort.
- The client writes the normalized month, selected local date, and cohort to the URL query string. User-driven changes create navigable browser-history entries; automatic normalization replaces the current entry. Reloading or opening a bookmarked URL restores the same valid state.
- The endpoint returns a presentation-neutral dashboard view model containing: the time zone and generation time; current occupancy with observation time and freshness state; available month bounds; normalized selection state; the aggregate time series; calendar-day availability and relative occupancy; and the selected day's observation series. The client is responsible for rendering, not for rediscovering data semantics.
- The current occupancy is the most recent successful `BASEN` count. It is fresh only while its age is within two configured polling intervals. Once it exceeds that threshold, the value remains available for diagnosis but is marked stale. If no valid count exists, the response contains no numeric current value. Neither `missing_group` nor a request error may produce a synthetic zero.
- Current occupancy is independent of historical selection state. Browsing another month or selected day never replaces the header instrument with a historical value; its observation timestamp and freshness label keep that distinction explicit.
- Every date and clock time in the view model is derived from stored UTC observations using `Europe/Warsaw`. Local-day grouping must be correct across both daylight-saving transitions. Absolute observation timestamps remain available in UTC for unambiguous inspection.
- Aggregate statistics use the 56 local dates immediately preceding the selected date; the selected date itself is excluded from its comparison cohort. Only dates matching the active cohort contribute. A shorter history is allowed, and the response reports the number of contributing dates per time bucket.
- Each contributing date is first reduced into 15-minute local-time buckets using the median of its valid observations in that bucket. Percentiles are then calculated across daily bucket values, giving each day equal weight even if polling cadence varied. The aggregate exposes the median whenever at least one day contributes; it exposes the 25th/75th and 10th/90th percentile bands only when at least three days contribute. Every bucket reports its contributing-day count.
- Null, failed, and `missing_group` observations are excluded from percentile calculations and remain gaps in the selected-day series. No interpolation or carry-forward is performed across a gap. A stored, successful numeric zero is valid data and participates normally.
- The selected-day series preserves actual successful observations at their stored cadence. Outcome metadata is sufficient for the client to break the line at unavailable periods and, where useful, explain the gap in a tooltip without showing the raw upstream response.
- Calendar cells include selection eligibility, whether usable data exists, weekday identity, poll coverage, completeness, and a compact relative-busyness value. Relative busyness is the arithmetic mean of the day's valid 15-minute bucket values, describing the observed day as a whole rather than its single highest spike; it is not presented as a capacity percentage.
- An observed day is complete for calendar-color purposes when recorded polls cover at least 90% of the opportunities implied by the configured polling interval across that entire `Europe/Warsaw` local day. Expected opportunities account for 23-, 24-, and 25-hour days. A partial day remains selectable and is visibly identified as partial, but it receives no whole-day busyness color.
- Calendar busyness uses one absolute color scale across all available months. The scale runs from zero to the 95th percentile of daily mean occupancy among complete observed days; higher values use the darkest color without losing their exact tooltip value. Recomputing the reference percentile as history grows may adjust historical shades, but equal shades in one response always represent equal occupancy levels.
- Calendar navigation is one month at a time and bounded by the earliest and latest months containing usable data. Future dates, empty dates, and dates excluded by the active cohort cannot become selected. Changing the cohort keeps the current selection only if it remains eligible; otherwise the server selects the nearest eligible date in the displayed month, or the nearest earlier available month when necessary.
- The overview renders the aggregate median and nested percentile bands with the selected day overlaid. The detail section renders the selected day independently at full available width. Both charts use a consistent local-time axis for the active state and visibly break at missing intervals. They share a zero-based vertical domain whose upper bound is the visible maximum across the selected-day trace and percentile bands, rounded upward to a readable tick boundary; the domain is recalculated when selection state changes.
- The approved visual direction is variant B, “measurement lab”: a light technical canvas, sans-serif and monospace type, tabular numerals, restrained blue data marks, an orange selected-day trace, square bordered panels, compact spacing, and a filter rail on wide screens. Narrow layouts collapse the rail into a compact control region and must not introduce horizontal page scrolling.
- The current value is a small header instrument, not a hero card. The production interface contains no serif display type, floating editorial cards, large decorative shadows, visible four/eight-week switch, “best quiet window”, “normal peak”, “selected day” KPI, or prose that simply narrates visible peaks and troughs.
- Tooltips and focus states provide exact values, local times, interval bounds, and contributing-day counts. Meaning must not rely on color alone: the selected trace, median, and percentile areas also differ by line and fill treatment.
- Interface copy is Russian. Calendar names and displayed dates use Polish locale conventions in the fixed `Europe/Warsaw` time zone; counts remain locale-formatted integers and technical outcome identifiers are translated before display.
- While the document is visible, the client fetches a fresh view model once per minute and fetches immediately when the document becomes visible again. It uses ordinary HTTP requests rather than WebSocket or server-sent events and never performs a full-page refresh. A failed refresh preserves the last successful view while marking its freshness state.
- The JSON route uses no-store caching semantics. Static embedded assets may use validators or immutable caching when their names are content-addressed. HTTP server timeouts, header limits, request size limits, and graceful shutdown follow the existing service's operational conventions.
- The dashboard service retains the container's non-root execution, read-only root filesystem, dropped Linux capabilities, and no-new-privileges setting. Only its required HTTP port and existing data volume are added to its orchestration contract.
- The feature does not change the polling interval, upstream endpoint, `GOS Suchy Las` location matching, `BASEN` service-group matching, raw-response retention, or collector outcome taxonomy.

## Testing Decisions

- The primary automated seam is the dashboard's HTTP handler instantiated with a temporary SQLite database and a fixed clock. Tests issue real HTTP requests through that handler and assert the externally visible HTML and JSON contract. This single high seam covers routing, queries, analytics, time conversion, and response semantics without coupling tests to SQL strings, internal structs, CSS class names, or exact SVG path coordinates.
- Existing store tests already establish the repository's prior art for temporary SQLite fixtures and behavior-level assertions. Dashboard fixtures should be written through the store's public behavior or a deliberately small fixture helper rather than depending on schema internals throughout the test suite.
- Route tests cover the application shell, embedded production assets, absence of third-party runtime asset URLs, allowed methods, unknown routes, no-store JSON headers, content types, security headers, and graceful client errors.
- Data-contract tests cover default selection, every cohort value, month bounds, selected-date validation, the fallback to the nearest eligible date, and the maximum bounded history window.
- URL-state tests cover initial restoration, normalized replacement, user-driven history entries, reload, and back/forward navigation without binding assertions to a particular client-side routing library.
- Time tests place observations around midnight and both Warsaw daylight-saving transitions, then assert their local date, local clock bucket, ordering, and unambiguous UTC timestamp.
- Current-value tests cover fresh data, staleness after two polling intervals, a legitimate zero, `missing_group`, upstream errors, and the absence of any valid observation. They explicitly prove that unavailable data is never represented as zero.
- Statistical tests use small hand-calculable daily fixtures to verify per-day 15-minute reduction, equal weighting of days, median and percentile bands, selected-date exclusion, cohort membership, and contributing-day counts. They also prove that missing buckets are excluded rather than interpolated.
- Selected-day tests verify native observation ordering, legitimate zeroes, broken runs around unavailable outcomes, and the absence of raw upstream payloads from the browser-facing response.
- Calendar tests verify previous/next bounds, future and empty dates, cohort eligibility, selection reconciliation after a filter change, relative-busyness values, and month transitions.
- Coverage tests verify expected poll opportunities for configured intervals, interrupted and newly started collection, the 90% completeness boundary, current partial days, and 23-/25-hour Warsaw daylight-saving dates. They prove that poll outcomes count toward collection coverage while only valid occupancy counts contribute to busyness.
- Calendar-scale tests verify a single cross-month domain, the global 95th-percentile reference, clipping of higher color values without clipping tooltip values, and exclusion of partial days from the reference distribution.
- Chart-domain tests verify the shared zero baseline, inclusion of both selected and aggregate visible values, readable upward rounding, and recalculation after selection changes.
- Health tests distinguish a live readable dashboard from a process whose database cannot be opened or queried. Collector health remains independently testable through its existing command.
- A small browser acceptance pass runs the application against a deterministic fixture database. It verifies variant B at wide and phone widths, cohort changes, month navigation, day selection, synchronized overview/detail updates, keyboard focus, chart tooltips, and the absence of horizontal overflow. It is an acceptance check for the approved interaction and layout, not a pixel-perfect screenshot suite.
- Browser acceptance also verifies one-minute refresh, refresh-on-visibility, preservation of the last view after a failed request, Russian interface copy, Polish date formatting, and bookmark restoration.
- Deployment verification starts both processes against the same database, observes at least two interval-separated collector writes while repeatedly reading the dashboard, restarts only the dashboard, and confirms collection continuity, private-network reachability, health, and persistence.

## Out of Scope

- Public internet exposure, user accounts, application-level login, or a general multi-user authorization system.
- Any write, correction, deletion, annotation, or administrative endpoint for collected observations.
- Database backup or restore automation.
- Sauna analytics until a non-empty production response proves the relevant upstream group name and semantics.
- Multiple facilities, locations, or service-group selectors.
- Predictions, forecasts, recommended visit notifications, alerts, or capacity-normalized crowd percentages.
- A generalized report builder, arbitrary custom date ranges, or a visible four/eight-week history switch.
- KPI cards or generated prose for quietest periods, busiest periods, peaks, averages, or variance.
- Export to image, PDF, spreadsheet, or a public embeddable chart.
- Production theme switching or retention of prototype variants A and C.
- A separate frontend deployment, external JavaScript CDN, external font service, telemetry, or analytics tracking.
- Changes to the collector's upstream parser, polling cadence, database retention, outcome meanings, or raw-response behavior.
- Replacing SQLite, splitting the deployment into independent repositories, or building a general analytics platform.

## Further Notes

- The approved visual and interaction source is variant B on branch `codex/prototype-occupancy-charts` at commit `bd079e1`. The prototype remains throwaway evidence and uses demonstration data; production code should implement the decisions above against the real store rather than promote the prototype wholesale.
- The earlier v1 boundary deliberately excluded an HTTP dashboard. This spec explicitly supersedes only that boundary while preserving the private, small-image, SQLite, and collector-reliability decisions.
- The aggregate is descriptive rather than predictive. Percentile bands describe the available preceding observations and must remain honest about limited coverage through contributing-day counts.
- Upstream raw JSON remains a diagnostic and audit artifact in SQLite. It is not sent to the browser.
- No backup work is required for this feature, as explicitly agreed.
