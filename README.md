<img src="https://raw.githubusercontent.com/daniel100097/grafana-signoz-datasource/master/src/img/logo.svg" width="64" height="64" alt="SigNoz datasource logo">

# SigNoz datasource for Grafana

Query **metrics, logs, and traces directly through the SigNoz API** from Grafana dashboards, Explore, and Grafana Alerting. A Go backend keeps API keys out of browser requests. No direct ClickHouse access is needed.

## Features

- PromQL, a structured metrics/logs/traces query builder, ClickHouse SQL through SigNoz, and advanced v5 JSON requests including formulas.
- Grafana time series, typed tables, logs with severity and attributes, and trace waterfalls with parent/child relationships and span events.
- Log-to-trace and span-table-to-trace links within Explore.
- Dashboard variables from attribute values or SQL, multi-value interpolation, legend templates, and annotation queries.
- Backend time macros and numeric frames suitable for Grafana Alerting.
- Encrypted API key configuration, authenticated Save & Test, TLS/custom CA support, timeouts, cancellation, response-size limits, and per-query error isolation.
- Reproducible Docker builds, a synthetic API fixture, a provisioned dashboard, integration/browser tests, CI, and installable ZIP packaging.

**Requirements:** Grafana 12.3+ and SigNoz with `POST /api/v5/query_range`. Trace ID lookup also needs `POST /api/v4/traces/{traceID}/waterfall`. The live API contract was verified on SigNoz **v0.141.1**. Older v3-only SigNoz servers are not supported.

## Try it with Docker

```bash
docker compose up --build -d --wait
```

Open **http://localhost:3300**, log in with **admin / admin**, and skip the initial password change for this local test environment. Open **Dashboards → SigNoz → SigNoz overview** or **Explore → SigNoz Demo**.

The default stack uses explicitly synthetic telemetry from a strict SigNoz API fixture. It does not start or modify a real SigNoz installation. Grafana is bound to the Docker host's loopback interface; if your Docker daemon is remote, open the URL on that host or use a tunnel. Use `GRAFANA_PORT` to change the port.

## Connect your SigNoz server

In an installed Grafana instance, add the **SigNoz** datasource, enter the SigNoz application URL and a read-only service account API key, then click **Save & test**. Use the application/query API port (normally 8080 for self-hosted SigNoz), not the OTLP ingestion ports. Include a reverse proxy's base path when applicable.

For the separate local live-test instance:

```bash
# Create .env only if you do not already have one.
cp .env.example .env
chmod 600 .env
# Edit SIGNOZ_URL and SIGNOZ_API_KEY in .env.
docker compose --profile live up --build -d --wait grafana-live
```

Open **http://localhost:3301** with **admin / admin**, then **Explore → SigNoz Live**. `.env` is ignored by Git and excluded from Docker builds. The live profile provisions the key into Grafana's encrypted `secureJsonData`; it never includes it in the plugin bundle. These Compose instances are local development environments with disposable Grafana state and fixed test credentials.

The backend sends `SIGNOZ-API-KEY` to SigNoz. It checks authentication by executing a small `vector(1)` query; a successful public health endpoint alone is insufficient. Redirects are rejected to avoid forwarding credentials to another destination.

### Provisioning

```yaml
apiVersion: 1
datasources:
  - name: SigNoz
    uid: signoz
    type: daniel100097-signoz-datasource
    access: proxy
    jsonData:
      url: $SIGNOZ_URL
      timeout: 30 # seconds; 1–300
      minStep: 15 # seconds; 1–3600
      defaultLimit: 1000 # records; 1–10000
      maxResponseMB: 32 # MiB; 1–128
    secureJsonData:
      apiKey: $SIGNOZ_API_KEY
```

Use the `$VARIABLE` form shown above for Grafana provisioning, particularly when a secret contains `$`. For a private CA, set `jsonData.tlsAuthWithCACert: true` and `secureJsonData.tlsCACert` to a PEM certificate. TLS verification is on by default.

## Queries

| Type            | Use                                                                        |
| --------------- | -------------------------------------------------------------------------- |
| PromQL          | Metrics, for example `sum(rate(signoz_calls_total[$__rate_interval]))`     |
| Query builder   | Choose a signal, filters, aggregations, grouping, ordering, and row limits |
| ClickHouse SQL  | Run SQL through SigNoz; supports Grafana time macros                       |
| Raw SigNoz JSON | Paste a v5 request; Grafana supplies the time range                        |
| Trace ID        | Fetch a trace waterfall using its 32-character hexadecimal ID              |

See [query examples and macros](docs/queries.md) for metric aggregation, logs, traces, SQL, formulas, variables, annotations, and alerts. The included dashboard can be imported from the datasource's **Dashboards** tab.

## Build and install

For a local build, install Node.js 22.12+ (22.22+ recommended), Corepack, and Go 1.26.5+. The repository pins pnpm 10.34.5 in `package.json`:

```bash
corepack enable               # selects the pinned pnpm version
make build                    # frontend and Linux amd64 backend
make backend GOARCH=arm64      # also build Linux arm64
make package                  # release/daniel100097-signoz-datasource-0.1.0.zip
```

`go` can download the version declared in `go.mod` automatically. The Docker build needs only Docker and Compose and runs checks and unit tests as part of the build. `pnpm dev` watches frontend sources and metadata; rebuild and restart the container to load changed plugin files. `go run github.com/magefile/mage -v build:linux` is also available through the Grafana SDK's Mage targets.

Vite 7 builds `dist/module.js` as an AMD module with Grafana and React supplied by Grafana's plugin loader. The build copies the plugin manifest, logo, dashboard, and documentation, substitutes release metadata, and preserves existing Go executables in `dist`. Development uses Vite's build watcher because Grafana hosts the plugin.

`pnpm lint` runs type-aware Oxlint with correctness, suspicious, pedantic, and performance rules as errors and rejects warnings. `pnpm format` applies Oxfmt; `pnpm format:check` verifies formatting. `pnpm check` runs all frontend checks. Docker and CI enforce these checks with the frozen pnpm lockfile.

Extract the release ZIP into Grafana's plugins directory, preserving its `daniel100097-signoz-datasource/` directory and executable permissions. This is an **unsigned** plugin. For private installation, set:

```ini
[plugins]
allow_loading_unsigned_plugins = daniel100097-signoz-datasource
```

Or set `GF_PLUGINS_ALLOW_LOADING_UNSIGNED_PLUGINS=daniel100097-signoz-datasource`, then restart Grafana. A public or privately signed distribution requires your Grafana signing credentials; no signature or marketplace publication is implied by these build scripts. The packaging workflow builds Linux amd64/arm64, macOS amd64/arm64, and Windows amd64 executables.

## Tests

```bash
make check                                              # race tests, vet, strict lint, types, tests, Oxfmt
docker compose up --build -d --wait
docker compose --profile test run --rm integration      # real Grafana ↔ plugin ↔ API fixture
docker compose --profile test run --rm browser          # Chromium UI tests in Docker
make live                                               # bounded read-only checks against .env server
```

Live checks read a one-minute window, at most one log and one span in the initial searches, and a trace waterfall if a span is available. They print pass/fail and frame counts, never telemetry values or credentials. Fixture and unit tests require no production credentials. CI tests Grafana 12.3.11 and 13.2.2; live checks are deliberately opt-in.

`docker compose --profile live down` stops the local instances. Removing containers discards their Grafana state. The browser dependency cache can be removed with `docker compose --profile test down -v`.

## Behavior and limits

- Query results are bounded by timeout and maximum response size. Builder record limits default to 1,000 and max out at 10,000; raw JSON and SQL authors must specify appropriate limits themselves.
- A paginated response includes a visible notice and `meta.custom.nextCursor`. Use the editor's cursor option with an unchanged absolute time range to request another page. Pages are not silently fetched without a limit.
- Trace lookup uses SigNoz's waterfall endpoint independently of the dashboard range. SigNoz may collapse large traces; the plugin reports an incomplete-trace notice when the API indicates this.
- Dashboard auto-refresh is supported. Streaming/live tail, historical v3 API fallback, and direct ClickHouse connections are not implemented.
- Grafana alert rules must use explicit queries without dashboard template variables. Time macros run in the backend and work in alerts. Prefer time-series numeric results for alert conditions.
- SQL is sent to the API as entered. SigNoz's permissions and ClickHouse configuration enforce access; the plugin is not a SQL authorization layer. Use a key with only the permissions your dashboard users should have.
- Empty results remain empty; missing and non-finite numeric values become null. Times are UTC internally, and log nanosecond precision is retained by the backend.

See [architecture and compatibility](docs/architecture.md) for implementation details and troubleshooting.

## License

Apache-2.0. This community datasource is not an official Grafana Labs or SigNoz product.
