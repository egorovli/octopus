# Octopus occupancy source analysis

Captured **2026-08-09 23:07–23:10 CEST (Europe/Warsaw)** from the public Park Wodny Octopus website and API. The capture was made after the official closing time, so it establishes the endpoint and client contract but not the normal open-hours payload.

## Executive finding

The homepage does not derive the count from rendered WordPress content. It contains a small inline JavaScript client that performs an unauthenticated cross-origin `GET` against:

`https://api.octopus.suchylas.pl:8443/BxNetRest/rest/people/license/amount`

It calls the endpoint immediately, then once every 60 seconds. It looks for location `GOS Suchy Las`, then service group `BASEN`, and writes that group's `peopleCount` to `#pool-count`. This behavior is directly visible in the [homepage HTML](https://octopus.suchylas.pl/) and the same homepage content is published through [WordPress page 8754](https://octopus.suchylas.pl/wp-json/wp/v2/pages/8754).

This is a practical source for a small server-side collector. Poll the JSON API directly; do not render or scrape the homepage.

The sauna count is **not yet proven to be exposed**. The official [sauna page](https://octopus.suchylas.pl/spa/) has no live-count widget or occupancy request, and the captured API response had an empty `serviceGroups` array. Because the capture was after closing time, it cannot establish the normal open-hours groups. A live-hours capture is required before designing a sauna field.

## Occupancy-related endpoint inventory

Only one live occupancy endpoint was found in the homepage markup and runtime behavior:

- `GET https://api.octopus.suchylas.pl:8443/BxNetRest/rest/people/license/amount` — the JSON source used by the homepage.

The page also publishes ordinary WordPress surfaces such as [page 8754 in the WordPress REST API](https://octopus.suchylas.pl/wp-json/wp/v2/pages/8754) and embeds `https://octopus.suchylas.pl/wp-admin/admin-ajax.php` in plugin configuration. Neither is used by the count script, and no second pool- or sauna-count request was found. Static scripts, styles, images, and the map/widget traffic are presentation dependencies, not collector inputs.

## Observed rendering and refresh path

The [homepage](https://octopus.suchylas.pl/) ships this sequence in an inline script:

1. Static HTML starts with `#pool-count` containing `Ładowanie...`.
2. `fetchData()` calls the API with `fetch(url)` and no request options, credentials, token, or custom headers.
3. It rejects non-2xx responses through `response.ok`, then calls `response.json()`.
4. It initializes `poolCount` to the string `"0"`.
5. It iterates every location, matches `location.name === "GOS Suchy Las"`, then every `location.serviceGroups` item, matching `serviceGroup.serviceGroup === "BASEN"`.
6. It assigns `serviceGroup.peopleCount` directly to `#pool-count.textContent`.
7. It invokes `fetchData()` immediately and schedules `setInterval(fetchData, 60000)`.

In the live browser capture, the final rendered value was `0`, with no fetch error logged. The direct API response taken in the same interval was the empty-group payload below, which explains how the page can reach `0` without a `BASEN` record.

### Error and edge-case behavior

Observed from the [homepage client](https://octopus.suchylas.pl/):

- Network failure, non-2xx status, JSON parse failure, or a thrown shape error is caught; the browser logs `Fetch error:` and renders `Błąd ładowania`.
- A valid response with no matching location or no matching `BASEN` group is **not** treated as an error; the client renders its default `0`.
- Therefore, `0` is ambiguous in the existing UI: it can mean a true zero, a closed/offline service group, or a valid response in which the expected group is absent.
- There is no request timeout, abort, retry policy, backoff, or stale-data indicator.
- The interval does not await the previous interval invocation. In the unusual case that a request lasts more than 60 seconds, calls could overlap.
- The API response and UI expose no measurement timestamp. The page shows only the latest received value.

For a historical collector, a missing `BASEN` group should be stored as `missing`/`unknown` (along with the raw response), not silently coerced to zero.

## Exact API observation

An anonymous request with the homepage as `Origin` was sent at **2026-08-09 23:08:58 CEST**. No `Authorization` header or cookie was supplied.

```http
GET /BxNetRest/rest/people/license/amount HTTP/1.1
Host: api.octopus.suchylas.pl:8443
Origin: https://octopus.suchylas.pl
```

Observed response from the [first-party API endpoint](https://api.octopus.suchylas.pl:8443/BxNetRest/rest/people/license/amount):

```http
HTTP/1.1 200
Access-Control-Allow-Origin: *
Vary: Origin
Access-Control-Expose-Headers: Authorization
Cache-Control: no-cache, no-store, max-age=0, must-revalidate
Pragma: no-cache
Expires: 0
Content-Type: application/json;charset=UTF-8

[{"name":"GOS Suchy Las","serviceGroups":[]}]
```

Facts established by that response:

- The endpoint is publicly readable without application authentication.
- Cross-origin browser reads are explicitly allowed with `Access-Control-Allow-Origin: *`.
- The response asks clients and intermediaries not to cache it.
- No rate-limit headers, `ETag`, `Last-Modified`, source timestamp, or measurement timestamp were present.
- The observed response contained only aggregate location/group structure and no person-level identifiers.

A read-only CORS preflight returned `200`, `Access-Control-Allow-Origin: *`, and `Access-Control-Allow-Methods: GET,POST,PUT,PATCH,DELETE,OPTIONS`. That advertises server-wide method policy; it is **not** evidence that mutation methods are valid or authorized for this resource. A collector should use only the already-demonstrated `GET`.

## Payload contract: observed versus expected by the page

Observed after hours:

```json
[
  {
    "name": "GOS Suchy Las",
    "serviceGroups": []
  }
]
```

The homepage consumer expects, but this capture did not observe, items shaped at least like:

```json
{
  "name": "GOS Suchy Las",
  "serviceGroups": [
    {
      "serviceGroup": "BASEN",
      "peopleCount": "<value passed through to the UI>"
    }
  ]
}
```

The current evidence does not establish the runtime JSON type of `peopleCount`, whether the list can contain multiple locations, or what other service-group names appear during opening hours. The page performs no type or range validation.

## Sauna status

### Facts

- The [sauna page](https://octopus.suchylas.pl/spa/) publishes hours of **14:00–21:45 every day** but contains no occupancy display, API call, `peopleCount` handling, or `BxNetRest` reference.
- The API response at 23:08 CEST contained no service groups at all.
- The homepage intentionally reads only `BASEN`; it ignores every other possible group.

### Unproven hypothesis

Because the response model is a list of service groups, the same endpoint may expose a sauna-related group while the facility is open. There is not enough first-party evidence to name that group or promise that it exists. The next research step is one polite API capture while both pool and sauna are open (after 14:00 and before 21:45), retaining the complete raw response rather than filtering it in advance.

## Reliability and source-integrity assessment

### API

The API is technically suitable for low-frequency collection today: anonymous `GET` returns JSON, CORS is open, and the official homepage itself demonstrates a one-minute cadence. Server-to-server collection does not depend on CORS.

Operational weaknesses inferred from the evidence:

- It is an undocumented implementation endpoint on non-default port `8443`, so URL and schema changes may happen without notice.
- Its TLS server currently presents the leaf and root certificates but omits the issuing `Certum DV TLS G2 R39 CA` intermediate. macOS and browsers may recover it, while a minimal Linux trust bundle fails with `x509: certificate signed by unknown authority`. The collector image must supply that public intermediate without disabling TLS verification; the definitive server-side fix is for the API operator to serve the complete chain.
- No version, freshness timestamp, capacity, opening/closed state, or stable error schema was observed.
- Empty groups outside opening hours make semantic interpretation stateful; the collector should know official hours but must still preserve the raw response.
- `no-store` means the collector must timestamp and persist each successful observation itself.

### Website

The current [homepage](https://octopus.suchylas.pl/) response contains a very large amount of unrelated multilingual online-casino/affiliate content and outbound links below the legitimate pool content. This is an observed integrity warning. It strongly suggests SEO injection or CMS compromise, but the cause was not confirmed. It makes homepage scraping especially brittle and is another reason to isolate collection to the small JSON endpoint with strict schema validation.

## Crawl guidance and responsible polling

The website's [robots.txt](https://octopus.suchylas.pl/robots.txt) disallows only `/wp-admin/`, allows `/wp-admin/admin-ajax.php`, and points to the [WordPress sitemap](https://octopus.suchylas.pl/wp-sitemap.xml). The API host's `/robots.txt` returned `404`. The [public page sitemap](https://octopus.suchylas.pl/wp-sitemap-posts-page-1.xml) did not expose an API policy or terms page.

These are facts about what was published, not affirmative legal permission. CORS also proves technical browser access, not a redistribution license.

For a personal, single-instance collector, a **60-second or slower** interval is proportionate to the site's own browser behavior. Recommended operational etiquette:

- use one in-flight request at a time, a short timeout, and exponential backoff with jitter after timeouts, `429`, or `5xx`;
- avoid parallel probing and never call mutation methods;
- send an identifiable `User-Agent` with a contact address;
- retain raw JSON and distinguish `ok`, `missing_group`, `http_error`, `parse_error`, and `timeout`;
- consider polling only around published opening hours, with a small margin, while recording explicit gaps rather than manufacturing zeros;
- seek written confirmation from GOS before commercial use, redistribution, or materially higher-volume collection.

## Practical conclusion for the planned service

Use the API directly. A robust first version can be a tiny scheduled process that performs one `GET` every one to five minutes, timestamps receipt in UTC, saves the raw response plus parsed groups, and derives the pool series only when a valid `GOS Suchy Las` / `BASEN` record is present.

Before finalizing the database schema, perform an open-hours capture to answer the only material source question left: whether sauna occupancy appears in `serviceGroups`, and under what exact name and value type.

## Smallest sensible collector design

This is a design recommendation, not a fact established by the source investigation.

Use one long-running, non-root Go process in a minimal container with an embedded SQLite database mounted at `/data`. The process should own the polling loop instead of running cron inside the container. This keeps deployment to one image and one persistent volume, while still allowing a graceful shutdown, an HTTP timeout, non-overlapping requests, and a container health check. A multi-stage build ending in a distroless/static runtime is a reasonable target; the exact image size should be measured after choosing the SQLite driver.

Start with a five-minute interval. That produces 12 samples per hour and roughly 105,000 polls per year, which is ample resolution for hour-of-day and weekday/weekend comparisons. Make the interval configurable so one-minute sampling can be enabled later if near-real-time alerts become a requirement.

Normalize every group returned by the API rather than hard-coding only `BASEN`. This lets the first open-hours run discover a sauna group without a redeploy and preserves unexpected future groups for inspection. Keep the specific location and group names configurable, but treat exact API strings as source identifiers rather than translating them in storage.

A small relational model is enough:

```sql
CREATE TABLE polls (
  id                INTEGER PRIMARY KEY,
  observed_at_utc   TEXT NOT NULL,
  duration_ms       INTEGER,
  outcome           TEXT NOT NULL,
  http_status       INTEGER,
  raw_json          TEXT,
  error             TEXT
);

CREATE TABLE counts (
  poll_id            INTEGER NOT NULL REFERENCES polls(id),
  location_name      TEXT NOT NULL,
  service_group      TEXT NOT NULL,
  people_count       INTEGER NOT NULL,
  PRIMARY KEY (poll_id, location_name, service_group)
);
```

`outcome` should distinguish at least `ok`, `missing_group`, `http_error`, `parse_error`, and `timeout`. A successful empty `serviceGroups` response belongs in `polls` with its raw JSON and must not generate a zero-valued `counts` row. Validate that `peopleCount` is a non-negative integer before normalization; preserve the raw payload when validation fails.

Store timestamps in UTC and apply `Europe/Warsaw` only when grouping for charts. Later analysis should report coverage alongside averages and percentiles so closures and outages do not look like quiet periods. SQLite can retain this volume indefinitely for a personal deployment; retention or an external database becomes a separate decision only if the service grows beyond one writer or must integrate with existing infrastructure.

Suggested configuration surface:

- `OCTOPUS_API_URL`
- `POLL_INTERVAL` (default `5m`)
- `DATABASE_PATH` (default `/data/octopus.sqlite`)
- `HTTP_TIMEOUT` (default `5s`)
- `USER_AGENT` with a contact address

The first implementation boundary should be the collector, migrations, health check, structured logs, and a documented SQLite query/export path. A graphing UI can be a second step after several weeks of real data reveal the actual group names, gaps, and useful aggregations.

## Addendum — frontend parser reverse engineering (2026-08-10)

Captured **2026-08-10 00:13–00:15 CEST (Europe/Warsaw)** from the live [homepage](https://octopus.suchylas.pl/), its first-party [WordPress page resource](https://octopus.suchylas.pl/wp-json/wp/v2/pages/8754), and the read-only [occupancy endpoint](https://api.octopus.suchylas.pl:8443/BxNetRest/rest/people/license/amount). No production mutation was attempted.

### Exact source location

The occupancy client is **not an external bundle, module, or WordPress AJAX action**. It is one classic inline `<script>` embedded in the homepage's Elementor HTML widget:

- WordPress page ID: `8754` (`slug: home`, `status: publish`)
- Elementor widget: `data-id="b5792a2"`
- widget type: `html.default`
- function: top-level `async function fetchData()`
- script attributes: no `src` and no `type="module"`

The live HTML contained exactly one `fetchData` definition, one occupancy-endpoint URL, and one `setInterval(fetchData, 60000)` call during this capture. The WordPress resource reported `modified: 2026-08-06T10:36:06`; it publishes the same widget markup and is the most focused first-party reference for the current source.

The rendered target is a single `<span class="liczba" id="pool-count">` whose source value starts as `Ładowanie...`. The script appears after that element, calls `fetchData()` immediately, and then registers the 60-second interval without awaiting the first call.

### Exact parsing algorithm

The parser requires a top-level value with `.forEach`, which for ordinary JSON means an array. For each entry it uses strict, case-sensitive equality on `location.name`; only `GOS Suchy Las` enters the nested loop. It then requires `location.serviceGroups.forEach` and strictly matches `BASEN`. The operative assignments are:

```js
location.name === 'GOS Suchy Las'
serviceGroup.serviceGroup === 'BASEN'
poolCount = serviceGroup.peopleCount
```

There is no summing, counting, normalization, trimming, case folding, numeric conversion, range check, or early exit. `poolCount` starts as the string `0`; every matching record overwrites it, so the **last matching `BASEN` in traversal order wins**, including across duplicate matching locations. The stale source comment mentions a `SKALAR` object, but the executable code matches `GOS Suchy Las`.

After both loops finish, the value is assigned directly to `#pool-count.textContent`. A numeric `peopleCount` therefore renders as its decimal text and a string passes through as text. A missing or `null` final `peopleCount` produces empty text in the DOM. Any other JSON type is accepted and stringified by the DOM rather than rejected.

`SAUNA` and every other group are ignored by this frontend. A non-empty payload that contains only `SAUNA` still renders `0`; this says nothing about whether the API exposes sauna during opening hours.

### Controlled fixture results

The exact nested-loop logic was run locally against synthetic fixtures; the production endpoint remained read-only.

| Fixture | Rendered/result | Consequence |
|---|---:|---|
| One exact `BASEN` with numeric `peopleCount: 37` | `37` | Representative non-empty payload works; number is passed through. |
| `SAUNA: 9`, then exact `BASEN: 41` | `41` | No cross-group aggregation; sauna is ignored. |
| Two exact `BASEN` groups with `11`, then `22` | `22` | Last match wins; values are not summed. |
| Two matching locations with pool counts `10`, then `20` | `20` | Last match also wins across locations. |
| Group `Basen` or location `GOS Suchy Las ` | `0` | Matching is exact, case-sensitive, and whitespace-sensitive. |
| Matching location with empty `serviceGroups` | `0` | Missing group is silently collapsed to zero. |
| Valid `BASEN: 7`, then a matching group with no `peopleCount` | empty text | A later missing value overwrites an earlier valid value. |
| Matching location with no `serviceGroups` | caught `TypeError` | Whole refresh becomes `Błąd ładowania`. |
| Non-matching object with no `serviceGroups` | `0` | Nested shape is not inspected unless the location name matches. |

These fixtures establish frontend behavior, not a claim that production emits every tested shape.

### Success, empty, and error behavior

- `[]`, no matching location, no matching group, or an empty group array are treated as successful responses and render `0`.
- A true numeric zero also renders `0`, so the UI cannot distinguish it from an absent location/group.
- A malformed top-level object, `null` array entry, malformed matching location, or malformed group entry throws during traversal and is caught.
- Fetch rejection, non-2xx response, JSON parse failure, and traversal failure all converge on one behavior: log `Fetch error:` and replace the visible count with `Błąd ładowania`.
- Non-2xx response bodies are not parsed because the `response.ok` check throws first.
- A malformed record encountered after a valid record still fails the whole refresh because the DOM write occurs only after traversal completes.
- The prior good value is not retained on failure; the error label replaces it. There is no timestamp or stale marker.
- The initial call and interval callbacks ignore the returned promises. Most failures are handled internally, but if the target DOM element itself were absent, the catch block's second write would also fail and leave a rejected promise.
- The interval is not serialized. Slow calls can overlap, and responses can update the same span in completion order rather than request order.

### Live-data limit remains

The fresh API response at **2026-08-10 00:14 CEST** was still:

```json
[{"name":"GOS Suchy Las","serviceGroups":[]}]
```

No real non-empty production payload has yet been observed. Consequently, the actual production type and range of `peopleCount`, duplicate policy upstream, and the presence or exact name of a sauna group remain open questions. The synthetic `37` fixture proves what the frontend would do with the expected shape; it does not prove that this exact shape was emitted live.
