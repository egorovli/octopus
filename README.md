# Octopus occupancy collector

A small private collector for the aggregate occupancy feed used by [Park Wodny Octopus](https://octopus.suchylas.pl/). It polls the source JSON directly, keeps the complete successful response in SQLite, and normalizes every returned service group for later analysis.

The collector deliberately does not scrape the WordPress page, expose a network port, or turn a missing group into zero. See the [source analysis](docs/research/2026-08-09-octopus-occupancy-source-analysis.md) for the observed endpoint contract and its limitations.

## Run with Docker Compose

Requirements:

- Docker with Compose support;
- outbound HTTPS access to `api.octopus.suchylas.pl` on TCP port `8443`.

Start the service:

```sh
docker compose up --build -d
docker compose logs -f collector
```

The image runs as a non-root user with a read-only root filesystem. SQLite is the only persistent state and lives in the named `octopus-data` volume at `/data/octopus.sqlite`. No host port is opened.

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

## Health

Docker calls the binary's `health` command without opening an HTTP port. It checks SQLite integrity and verifies that the polling loop recorded any outcome recently:

```sh
docker compose ps
docker compose run --rm --no-deps collector health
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

Use `Ctrl-C` or send `SIGTERM` for graceful shutdown. Other commands are `health`, `export`, and `version`.

## Scope

Version 1 intentionally contains only collection, embedded migrations, persistence, health, structured logs, and export. It does not include a dashboard, inbound API, registry publishing, deployment automation, or backup subsystem.
