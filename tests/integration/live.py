"""Small, read-only live compatibility checks; never prints or saves telemetry."""
import os
from smoke import Grafana, field


def run():
    grafana = Grafana(os.environ.get("GRAFANA_LIVE_URL", "http://localhost:3301"), "signoz-live")
    health = grafana.request("GET", "/api/datasources/uid/signoz-live/health")
    assert health["status"] == "OK"
    print("PASS: live SigNoz authenticated health check through Grafana")
    metadata = grafana.request("GET", "/api/datasources/uid/signoz-live/resources/metrics")
    metrics = metadata.get("data", {}).get("metrics", [])
    metric = metrics[0] if metrics else {"metricName": "signoz_calls_total", "temporality": "Unspecified"}
    results = grafana.query([
        {"mode": "promql", "expression": "vector(1)"},
        {"mode": "sql", "format": "table", "expression": "SELECT 1 AS value"},
        {"mode": "builder", "signal": "logs", "format": "logs", "builder": {"limit": 1}},
        {"mode": "builder", "signal": "traces", "format": "table", "builder": {"limit": 1}},
        {"mode": "builder", "signal": "logs", "format": "time_series", "builder": {"aggregation": "count()", "limit": 1}},
        {"mode": "builder", "signal": "metrics", "format": "time_series", "builder": {"metric": metric["metricName"], "temporality": metric.get("temporality", "Unspecified"), "timeAggregation": "avg", "spaceAggregation": "sum", "limit": 1}},
        {"mode": "sql", "format": "time_series", "expression": "SELECT fromUnixTimestamp64Milli($__from) AS ts, toFloat64(1) AS value"},
    ], seconds=60)
    for ref, result in results.items():
        assert not result.get("error"), f"live query {ref} failed (inspect local Grafana for details)"
        print(f"PASS: live query {ref}: {len(result.get('frames', []))} frame(s), telemetry withheld")
    assert field(results["1"]["frames"][0], "value") == [1]
    assert results["6"].get("frames"), "SQL time series should contain the constant sample"
    traces = results["3"].get("frames", [])
    if traces and traces[0]["schema"]["fields"]:
        ids = field(traces[0], "trace_id")
        if ids:
            trace = grafana.query([{"mode": "trace", "traceId": ids[0]}], seconds=60)
            assert not trace["0"].get("error"), "live trace lookup failed"
            assert trace["0"].get("frames"), "live trace lookup returned no frame"
            print("PASS: live trace waterfall conversion; telemetry withheld")
    response = grafana.request("GET", "/api/datasources/uid/signoz-live/resources/fields/values?signal=logs&name=service.name&fieldContext=resource&fieldDataType=string")
    assert "data" in response
    print("PASS: live attribute values endpoint; values withheld")
    print("Live checks completed without modifying SigNoz.")


if __name__ == "__main__":
    run()
