# Add visible typical-profile intervals

Type: task
Status: resolved

## Question

How should the typical-profile chart show day-to-day variation around each median without making the multi-series dashboard difficult to read?

## Validated design

The owner selected Variant A from the three-variant prototype on branch `codex/prototype-typical-interval-bands` at commit `094219b`:

- render a subtle outer P10–P90 corridor and a stronger inner P25–P75 corridor behind every visible median series;
- include the optional arithmetic sum when it is visible;
- render intervals only where the API supplies real percentile values, currently requiring at least three contributing days per bucket;
- keep exact 50% and 80% bounds plus `n` in the tooltip;
- preserve the selected-day chart's existing raw-observation fill.

## Comments

- The prototype used the live median shape with clearly labeled modeled spread because the selected weekday range contained only two days. Production must never model or fabricate interval data.

## Answer

Production now implements Variant A from prototype commit `094219b`. The overview renders outer P10–P90 and inner P25–P75 corridors behind BASEN, SAUNA, unknown service groups, and the optional arithmetic sum. Exact bounds and contributing-day counts remain in the tooltip, including for the sum. The former decorative zero-to-median overview fill is removed so it cannot be mistaken for variance; the selected-day chart retains its raw-observation fill.

Browser verification against a deterministic dense five-day fixture produced six real interval paths for BASEN, SAUNA, and the sum at both 960 px and 390 px with no horizontal overflow. The same fixture restricted to two days produced no interval paths and kept every median line. No interval data is modeled or fabricated in production.
