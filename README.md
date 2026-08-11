# Octopus occupancy

A small private collector and public read-only dashboard for the aggregate occupancy feed used by [Park Wodny Octopus](https://octopus.suchylas.pl/). The collector polls the source JSON directly, keeps the complete successful response in SQLite, and normalizes every returned service group. The dashboard turns that history into per-group current counts, overlaid typical profiles, calendar sparklines, and selected-day traces.

The service deliberately does not scrape the WordPress page or turn a missing group into zero. See the [source analysis](docs/research/2026-08-09-octopus-occupancy-source-analysis.md) for the observed endpoint contract and its limitations.

## Run with Docker Compose

Requirements:

- Docker with Compose support;
- outbound HTTPS access to `api.octopus.suchylas.pl` on TCP port `8443`.

Start both processes:

```sh
docker compose up --build -d
docker compose logs -f collector
```

Both services use one image. The collector is the only SQLite writer; the dashboard opens the same database in query-only mode. They run as a non-root user with a read-only root filesystem, dropped capabilities, and no-new-privileges. SQLite is the only persistent state and lives in the named `octopus-data` volume at `/data/octopus.sqlite`.

By default the dashboard is published only on the Docker host loopback:

```text
http://127.0.0.1:8080/
```

For direct administration on the private server, set `DASHBOARD_PUBLISH_ADDRESS` in the untracked `.env` to the host's Tailscale IPv4 address. Do not bind port 8080 to a public interface.

The production server exposes the read-only page at [octopus.egorov.io](https://octopus.egorov.io/) through its existing Traefik instance. The production overlay connects only the dashboard container to Traefik's external Docker network; the collector and SQLite volume remain on the project-private network:

```sh
docker compose -f compose.yaml -f compose.public.yaml up -d
```

The server `.env` sets `COMPOSE_FILE=compose.yaml:compose.public.yaml` so normal operational commands keep the overlay enabled. `octopus.egorov.io` is a proxied Cloudflare `A` record for the server. Traefik terminates HTTPS with its `cloudflare` ACME certificate resolver and forwards only that hostname to dashboard port 8080. The dashboard has no application login; its occupancy data and read-only API are public.

The API server currently omits its issuing TLS intermediate certificate. The image supplements the normal distroless trust bundle with that specific [public Certum intermediate](certs/README.md), verified by its published fingerprint. Normal certificate and hostname verification stays enabled.

Stop it gracefully:

```sh
docker compose down
```

`docker compose down` preserves the named volume. Do not add `--volumes` unless you intentionally want Docker to remove the collected history.

## Configuration

Copy `.env.example` to `.env` to override defaults.

| Variable | Default | Meaning |
| --- | --- | --- |
| `OCTOPUS_API_URL` | Public Octopus JSON endpoint | Source URL |
| `POLL_INTERVAL` | `5m` | Delay after a completed poll; must be between `1m` and `24h` |
| `HTTP_TIMEOUT` | `5s` | Per-request timeout; must be shorter than the poll interval |
| `USER_AGENT` | Private collector identifier | HTTP user agent; an optional contact address is considerate |
| `TARGET_LOCATION` | `GOS Suchy Las` | Location whose expected group determines `ok` versus `missing_group` |
| `TARGET_SERVICE_GROUP` | `BASEN` | Expected pool group; all valid groups are still stored |
| `DATABASE_PATH` | `/data/octopus.sqlite` | SQLite path; Compose intentionally fixes this inside the volume |
| `DASHBOARD_LISTEN_ADDR` | `:8080` | HTTP listen address inside the dashboard container |
| `DASHBOARD_PUBLISH_ADDRESS` | `127.0.0.1` | Host interface used by Compose; set to the private Tailscale IPv4 on the server |
| `DASHBOARD_PORT` | `8080` | Host port used by Compose |

The public hostname and Traefik network are deliberately fixed in `compose.public.yaml`; they are deployment topology rather than application settings.

Polling starts immediately and continues around the clock. Successful source responses reset failure backoff, including valid responses where the expected group is absent. Transport, HTTP, timeout, or parse failures are recorded and exponentially delay subsequent requests up to one hour. A valid `Retry-After` response header is honored up to the same one-hour cap.

## Data semantics

Each attempt creates one `polls` row containing:

- receipt time in UTC;
- request duration and HTTP status;
- one of `ok`, `missing_group`, `http_error`, `parse_error`, or `timeout`;
- the complete raw JSON for successful HTTP responses, including parse failures;
- any error description.

Every validated location/service-group count creates a related `counts` row. A successful response with an empty `serviceGroups` array creates no `counts` rows and is classified as `missing_group`; it is never manufactured into a zero.

The parser accepts `peopleCount` as either a JSON integer or a quoted base-10 integer, rejects negative/fractional values, rejects duplicate groups, and limits source responses to 1 MiB. Unknown valid groups are retained automatically. This is how a possible sauna group will be discovered without changing the deployment.

All stored timestamps are UTC. Apply the `Europe/Warsaw` time zone only in the analysis or graphing layer so daylight-saving transitions are handled explicitly.

## Dashboard

The dashboard is a single embedded HTML/CSS/JavaScript page using a vendored D3 7.9.0 bundle. It makes no runtime request to a CDN, font service, analytics service, or other third party. The HTTP surface is read-only:

```text
GET /
GET /api/v1/dashboard
GET /health
GET /ready
```

`/health` is a process liveness probe. `/ready` additionally verifies that the dashboard can read SQLite; Docker uses this readiness route for the dashboard healthcheck.

The browser receives a server-computed view model rather than raw SQLite rows. The Go analysis layer:

- converts UTC observations into `Europe/Warsaw` local days;
- computes the typical profile over an inclusive analysis range independent of the selected observation day, defaulting to the latest 56 calendar days and clamping to shorter available history;
- reduces each contributing day into 15-minute medians before calculating the cross-day median and 50%/80% percentile intervals;
- renders the 80% interval as a subtle outer corridor and the 50% interval as a stronger inner corridor behind each visible median only when at least three days contribute;
- keeps legitimate zeroes while preserving missing groups, source errors, and collection gaps as unavailable data;
- reports the number of contributing days for every aggregate bucket;
- marks a past day complete only when distinct poll slots cover at least 90% of its 23-, 24-, or 25-hour local day;
- returns a 15-minute daily profile for every discovered service group while keeping missing buckets as gaps;
- computes an optional arithmetic sum only when every selected group has a value in the same bucket or poll.

The page creates one independent toggle for every discovered raw service-group ID. `BASEN` and `SAUNA` receive localized labels; an unknown future ID remains visible unchanged and requires no release. Any combination, including no active lines, is valid. The optional `Σ` line is an arithmetic sum, not a unique-visitor count because the upstream groups may overlap. Calendar sparklines use a five-sample triangular smoothing window for readability without crossing data gaps; selected-day charts retain raw poll cadence.

Query state is bookmarkable with canonical kebab-case `month`, `cohort`, `selected-date`, `analysis-start`, `analysis-end`, repeated `group`, and optional `show-sum=1` parameters. The calendar controls only the raw observation day; cohort and inclusive analysis dates control only the typical profile. Supported cohorts are `weekday`, `weekend`, `all`, and `mon` through `sun`. JSON responses use `Cache-Control: no-store`; the page refreshes once a minute while visible and retains the last successful view across a transient refresh failure.

## Health

Docker calls the binary's `health` command without opening an HTTP port. It checks SQLite integrity and verifies that the polling loop recorded any outcome recently:

```sh
docker compose ps
docker compose run --rm --no-deps collector health
docker compose exec dashboard /octopus dashboard-health
```

After a successful source response, the allowed age is `2 × POLL_INTERVAL + HTTP_TIMEOUT`. During source failures, the health command derives the current exponential backoff from recent poll outcomes and extends that window through the next scheduled attempt. Health therefore represents collector/database liveness, not source availability; upstream failures remain visible in the stored outcomes and structured container logs rather than causing pointless restart loops.

## Export

Export a coverage-preserving CSV while the collector is running:

```sh
docker compose run --rm --no-deps collector export > octopus-occupancy.csv
```

The export left-joins polls to normalized counts. Missing groups and errors therefore remain visible as rows with empty count columns instead of disappearing from later averages.

The columns are:

```text
poll_id,observed_at_utc,outcome,http_status,duration_ms,location_name,service_group,people_count,error
```

For trustworthy charts, filter to valid count rows, convert `observed_at_utc` to `Europe/Warsaw`, and report sample coverage alongside averages, medians, or percentiles. Do not treat `missing_group`, errors, or absent samples as zero occupancy.

## Local development

The project requires Go 1.26 or newer.

```sh
go test ./...
go vet ./...
go build -o octopus ./cmd/octopus
```

Run against a temporary local database:

```sh
DATABASE_PATH=./data/octopus.sqlite POLL_INTERVAL=5m ./octopus run
```

Serve the dashboard against that database in a second terminal:

```sh
DATABASE_PATH=./data/octopus.sqlite POLL_INTERVAL=5m \
  DASHBOARD_LISTEN_ADDR=127.0.0.1:8080 ./octopus dashboard
```

Use `Ctrl-C` or send `SIGTERM` for graceful shutdown. Other commands are `health`, `dashboard-health`, `export`, and `version`.

## Scope

This version includes collection, embedded migrations, SQLite persistence, health, structured logs, export, and a publicly reachable read-only multi-group occupancy dashboard. It does not include user accounts, mutations, predictions, alerts, registry publishing, deployment automation, or a backup subsystem.
