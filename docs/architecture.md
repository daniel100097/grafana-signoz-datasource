# Architecture and compatibility

```mermaid
flowchart LR
  UI[Grafana panels / Explore] --> G[Grafana server]
  A[Grafana Alerting] --> G
  G --> P[SigNoz Go plugin]
  P -->|SIGNOZ-API-KEY| S[SigNoz HTTP API]
  S --> P
  P -->|Grafana data frames| G
```

## Components

- `src/`: React editors and `DataSourceWithBackend`. Grafana supplies React, RxJS, and SDK libraries at runtime; these are externalized from the approximately 16 KiB plugin module.
- `pkg/plugin/settings.go`, `client.go`: validated settings, SDK HTTP/TLS client, credential-safe failures, bounded reads, and redirect rejection.
- `pkg/plugin/query.go`: builder/raw request validation, effective intervals, and backend macros.
- `pkg/plugin/frames.go`: v5 time-series, scalar, raw record, and trace conversion. Series are sorted and deduplicated into alert-compatible wide frames. Nullable values remain null; JSON numbers preserve nanosecond timestamps until conversion.
- `pkg/plugin/datasource.go`: lifecycle, at most four concurrent target queries per request, health checks, trace lookup, and a read-only metadata resource allowlist.
- `tests/fixture/`: synthetic API server. `tests/integration/` exercises the compiled binary through Grafana. `tests/e2e/` exercises Chromium against Grafana.

## Frontend tooling

The `packageManager` field pins pnpm; every automated install uses `--frozen-lockfile`. Vite 7 uses Rollup to produce the AMD module required by Grafana, preserves the entry's named `plugin` export, and externalizes Grafana, React, and RxJS. Its asset plugin watches and copies release metadata, the logo, documentation, and the bundled dashboard. `emptyOutDir: false` keeps the Go binaries intact when rebuilding the frontend. `pnpm dev` runs Vite's build watcher; Grafana remains the host application.

Oxlint runs type-aware correctness, suspicious, pedantic, and performance rules as errors, rejects warnings, and reports unused suppression directives. Oxfmt owns formatting, including JSON, YAML, and Markdown. Both run in Docker and CI, alongside TypeScript strict checks and tests.

The lint configuration retains narrow compatibility allowances for Grafana's `Select`, `AsyncSelect`, and legacy variable-editor registration. Callback parameters follow Grafana's mutable SDK types, so the rule requiring recursively readonly parameter types is disabled. Void-returning arrow callbacks are allowed, and JSX components have larger line limits than ordinary functions. Unsafe API access and promise checks remain enabled.

## API contract

The implementation follows the Grafana backend datasource tutorial and SigNoz v5 schemas. It unwraps the actual response envelope `status → data → data → results`, rather than expecting legacy v3 `result[].series` responses.

| Capability                       | SigNoz endpoint                           |
| -------------------------------- | ----------------------------------------- |
| Queries and authenticated health | `POST /api/v5/query_range`                |
| Trace waterfall                  | `POST /api/v4/traces/{traceID}/waterfall` |
| Attribute discovery              | `GET /api/v1/fields/keys`                 |
| Metric discovery                 | `GET /api/v2/metrics`                     |
| Variable attribute values        | `GET /api/v1/fields/values`               |

Live compatibility was checked against v0.141.1 using bounded queries. No writes were sent to SigNoz, and no production telemetry was stored as fixtures or screenshots. The fixture tests deterministic content and errors independently; it is not a replacement for live checks.

Sources:

- [Grafana backend datasource tutorial](https://grafana.com/developers/plugin-tools/tutorials/build-a-data-source-backend-plugin)
- [SigNoz metrics API](https://signoz.io/docs/metrics-management/query-range-api/)
- [SigNoz OpenAPI specification](https://signoz.io/api/api-reference-openapi/latest/)
- [SigNoz v0.141.1 request/response definitions](https://github.com/SigNoz/signoz/tree/v0.141.1/pkg/types/querybuildertypes/querybuildertypesv5)

## Troubleshooting

| Symptom                      | Check                                                                                                        |
| ---------------------------- | ------------------------------------------------------------------------------------------------------------ |
| Plugin missing               | Install under its exact ID, allow this unsigned ID, and check binary architecture and executable permissions |
| HTTP 401                     | Replace an invalid/expired API key; use the application/query URL                                            |
| HTTP 403                     | Grant the service account telemetry read permissions                                                         |
| HTTP 404 or HTML             | Correct the base URL/proxy path; check v5 availability; do not use the collector port                        |
| Redirect rejected            | Configure the final URL directly                                                                             |
| TLS/connect failure          | Check Grafana's network access and install a custom CA if needed                                             |
| Timeout / size limit         | Narrow the range, reduce rows/group cardinality, or adjust datasource settings                               |
| Empty charts                 | Confirm names and time range in SigNoz; try `vector(1)` to isolate connectivity                              |
| Incomplete records/traces    | Inspect notices; use a fixed range and cursor, or the full trace UI in SigNoz                                |
| Alert differs from dashboard | Remove dashboard variables and use numeric time-series results; check No Data behavior                       |
| Local URL refuses connection | Docker may be remote; use the daemon host or the provided Compose test network                               |

The demo password is fixed for repeatable tests. Deploy the plugin into an existing secured Grafana instance for normal use; the development Compose stack is not a production Grafana deployment.
