# SigNoz Grafana datasource implementation

Build a standalone Grafana datasource with a Go backend that calls the SigNoz HTTP API directly. Support metrics, logs, and traces without requiring direct ClickHouse access. Use the provided production instance only for bounded, read-only verification; never commit credentials or captured production telemetry.

## Deliverables and milestones

1. Establish the plugin structure, pinned build dependencies, API compatibility notes, and local development commands. Commit the scaffold.
2. Implement secure datasource configuration, authenticated health checks, query construction, backend macros, bounded concurrent execution, and conversion of SigNoz responses into Grafana time series, tables, logs, and traces. Include meaningful Go tests and commit the backend.
3. Implement Grafana configuration and query editors for PromQL, SigNoz builder queries, SQL through the SigNoz API, raw API requests, and trace lookup. Add dashboard variables, query interpolation, and frontend tests. Commit the frontend.
4. Provide Docker Compose with Grafana, a deterministic SigNoz API fixture, provisioned datasource and dashboard, automated integration checks, and browser smoke tests. Test the compiled plugin through Grafana, including authentication failures and alert-compatible frames. Commit the test environment.
5. Run narrowly bounded checks against the supplied production SigNoz server, adapt verified compatibility details, document installation/provisioning/query examples/limitations, and finish with passing checks and frequent focused commits.

## Design and verification

- Follow Grafana's backend datasource tutorial and use the official Go plugin SDK and DataSourceWithBackend frontend contract.
- Target the current SigNoz query API, choosing compatibility behavior from official documentation and the supplied server's observed responses.
- Keep API keys in Grafana secureJsonData; use a backend-only HTTP client with timeouts, TLS verification, bounded response sizes, cancellation, and credential-safe error handling.
- Test response conversion and query construction independently, then exercise the real plugin binary through containerized Grafana. Keep fixture tests explicitly separate from live-server verification.
- Include reproducible builds, CI, release packaging, an example dashboard, and operator documentation. Unsigned local development requires Grafana's explicit plugin allowlist; publishing a signed release requires the owner's signing credentials.

## Sources

- https://grafana.com/developers/plugin-tools/tutorials/build-a-data-source-backend-plugin
- https://signoz.io/docs/metrics-management/query-range-api/
- https://github.com/SigNoz/signoz

## Owner and build-tool correction — 2026-09-20

1. Rename the Grafana plugin ID to `daniel100097-signoz-datasource`, the Go module to `github.com/daniel100097/grafana-signoz-datasource`, and author/repository metadata to the user's GitHub identity. Update provisioning, tests, Docker paths, docs, and generated packages consistently.
2. Replace npm with a pinned pnpm version and frozen pnpm lockfile across local development, Docker, browser tests, and CI.
3. Replace webpack with Vite if its output can meet Grafana's AMD plugin-loader contract. Use a supported Vite/Rollup build path and verify the actual bundle in Grafana rather than substituting a standalone web app.
4. Add strict Oxlint checks with warnings treated as failures, replace Prettier with Oxfmt, and enforce the checks consistently through local commands, Docker, and CI.
5. Rebuild and test with Docker Compose on Grafana 12.3 and 13.2, refresh the configured local live datasource, and recreate the release package with the corrected ID. Preserve the ignored production connection credentials and keep existing query behavior.
6. Commit the rename, build migration, and verified handoff as focused milestones.
