# Query guide

All queries use Grafana's selected time range. Click **Run query** or use Ctrl/Cmd/Shift+Enter in the editor. Query Inspector shows returned fields, API execution statistics, warnings, and any pagination cursor.

## Metrics

```promql
sum by (service_name) (rate(signoz_calls_total[$__rate_interval]))
```

Metric and label names depend on your instrumentation; inspect their names in SigNoz. `vector(1)` is a connection check that does not read telemetry.

For the builder, choose **metrics**, enter a metric such as `system.cpu.utilization`, set temporal aggregation to `avg`, spatial aggregation to `avg`, and group by `host.name`. Counters commonly use temporal `rate` or `increase`; histogram percentiles use spatial `p90`, `p95`, or `p99`. Choose your collector's temporality when known.

Legends support `{{service.name}}`, `{{host.name}}`, and `{{query}}`. Labels stay attached to numeric fields even with a custom legend.

## Logs

Choose **Query builder → logs → Logs**. Example filters:

```text
service.name = 'checkout' AND severity_text = 'ERROR'
service.name IN ['checkout', 'inventory']
trace_id = '0123456789abcdef0123456789abcdef'
```

The log frame contains time, body, normalized level, ID, trace/span IDs, and resource/record attributes. Expand a log to inspect its attributes and use its trace ID link to open the waterfall in Explore.

To graph log volume, choose **Time series**, aggregation `count()`, group by `service.name`. Use **Table** with an aggregation for grouped totals; leave the aggregation empty for individual records. A notice appears when more records are available.

## Traces

Choose **Query builder → traces → Table** to search spans. Filter by `service.name = 'checkout'` and select columns such as `timestamp`, `name`, `trace_id`, and `duration_nano`. Trace IDs link to Explore trace lookup. Aggregate spans into a time series with `count()`, `avg(duration_nano)`, or the percentile aggregation supported by your SigNoz installation.

Choose **Trace ID** and enter a 32-character hexadecimal trace ID to fetch its waterfall across the complete trace. The trace frame includes span/parent IDs, service and operation names, start time and duration in milliseconds, status, attributes, and events. Missing or collapsed spans are surfaced as a notice.

## SQL

SQL runs through SigNoz's API using the same authentication. The plugin never opens a database connection. Table names vary with SigNoz schema versions; use SQL that works in your installation.

```sql
SELECT 1 AS value
```

A bounded log table on installations using the `logs_v2` schema:

```sql
SELECT timestamp, body, severity_text, trace_id
FROM signoz_logs.distributed_logs_v2
WHERE timestamp >= $__from_ns AND timestamp <= $__to_ns
ORDER BY timestamp DESC
LIMIT 100
```

For `DateTime`/`DateTime64` columns, use `$__timeFilter(timestamp)` instead of numeric comparisons. For SQL time series, return a DateTime time column and numeric value column(s) expected by SigNoz. A verified constant example is `SELECT fromUnixTimestamp64Milli($__from) AS ts, toFloat64(1) AS value`. Cast small integer constants explicitly: SigNoz v0.141.1's time-series converter can omit UInt8/UInt16 values. The plugin converts the v5 time-series response, not arbitrary SQL rows, into Grafana time series.

## Time macros

Macros expand in the backend, including inside raw JSON string values, so alert evaluation does not depend on browser code.

| Macro                             | Expansion                                         |
| --------------------------------- | ------------------------------------------------- |
| `$__from`, `$__to`                | Epoch milliseconds                                |
| `$__from_ns`, `$__to_ns`          | Epoch nanoseconds                                 |
| `$__interval`                     | Effective step as a duration, e.g. `30s`          |
| `$__interval_s`, `$__interval_ms` | Effective step as a number                        |
| `$__rate_interval`                | At least four effective steps, minimum 60 seconds |
| `$__range`                        | Time-range duration, e.g. `300000ms`              |
| `$__range_s`, `$__range_ms`       | Time-range duration as a number                   |
| `$__timeFilter(column)`           | Inclusive `DateTime64` range comparisons          |
| `$__timeInterval(column)`         | `toStartOfInterval(column, INTERVAL n SECOND)`    |

The effective step is the maximum of the datasource minimum, the query's minimum, Grafana's interval, and the interval needed to respect `maxDataPoints`, rounded up to whole seconds. Column macros accept a simple or dotted identifier, not arbitrary SQL expressions. In raw requests, an explicit `step`/`stepInterval` is preserved; omit it to use the effective step. The rate interval is a heuristic; adjust it for your metric collection interval when needed.

## Raw v5 JSON and formulas

Paste the request body from SigNoz's query inspector. The plugin replaces `start` and `end`, fills omitted steps and builder limits, and expands macros. Composite query names are independent of Grafana's outer refId. A logs error-fraction example:

```json
{
  "requestType": "time_series",
  "compositeQuery": {
    "queries": [
      {
        "type": "builder_query",
        "spec": {
          "name": "A",
          "signal": "logs",
          "aggregations": [{ "expression": "count()" }],
          "filter": { "expression": "severity_text = 'ERROR'" },
          "disabled": true
        }
      },
      {
        "type": "builder_query",
        "spec": {
          "name": "B",
          "signal": "logs",
          "aggregations": [{ "expression": "count()" }],
          "disabled": true
        }
      },
      {
        "type": "builder_formula",
        "spec": { "name": "F1", "expression": "A / B", "disabled": false }
      }
    ]
  }
}
```

Use `requestType: "time_series"`, `"scalar"`, `"raw"`, or `"trace"`. Streaming/distribution responses are not supported. Select the matching Grafana result format, particularly **Logs** for raw log rows and **Trace** for a single trace's raw spans. Advanced features depend on your SigNoz server's capabilities and permissions.

## Dashboard variables

Add a **Query** variable using this datasource:

- **Attribute values:** choose a signal, attribute (for example `service.name`), and context (`resource`, `attribute`, or `scope`). Metrics may need a metric name. Select refresh **On time range change** when relevant.
- **SQL query:** return one column, or `__text` and `__value` columns for separate display/query values. Bound the SQL query with `LIMIT`.

A builder filter for multi-select variable `service`:

```text
service.name IN [${service:sqlstring}]
```

Do not add extra quotes around `:sqlstring`; the formatter supplies them. PromQL multi-select variables should use regex matchers such as `metric{service_name=~"${service:regex}"}`. Raw requests must first be valid JSON, with variables inside string values. The plugin parses and re-serializes JSON to keep embedded quotes valid. Explicit Grafana variable formats override the field's default formatting.

## Annotations and alerting

For annotations, choose this datasource in dashboard annotation settings and use a logs query or SQL table with a timestamp and text column. Use Grafana's annotation field mappings to select **Time** and **Line** for logs, or the corresponding SQL columns.

For alerts, use a numeric time-series query, add a **Reduce** expression such as Last or Mean, then a threshold. Execution and time macros run entirely in the Go backend. Dashboard variables are unavailable to the alert scheduler; use explicit values. Missing values are null and may result in Grafana's No Data state according to the rule configuration.
