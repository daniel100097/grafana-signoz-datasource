"""Exercise the compiled datasource through Grafana, never the fixture directly."""
import base64
import json
import os
import time
import urllib.error
import urllib.request

PLUGIN_ID = "daniel100097-signoz-datasource"


class Grafana:
    def __init__(self, url=None, uid="signoz-demo"):
        self.url = url or os.environ.get("GRAFANA_URL", "http://localhost:3300")
        self.uid = uid

    def request(self, method, path, body=None, expected=200):
        credentials = f"{os.environ.get('GRAFANA_USER', 'admin')}:{os.environ.get('GRAFANA_PASSWORD', 'admin')}"
        req = urllib.request.Request(self.url + path, data=json.dumps(body).encode() if body is not None else None, method=method, headers={"Authorization": "Basic " + base64.b64encode(credentials.encode()).decode(), "Content-Type": "application/json"})
        try:
            with urllib.request.urlopen(req, timeout=60) as response:
                code, data = response.status, json.load(response)
        except urllib.error.HTTPError as error:
            code, data = error.code, json.load(error)
        assert code == expected, f"{method} {path}: expected HTTP {expected}, got {code}"
        return data

    def query(self, queries, expected=200, seconds=300):
        end = int(time.time() * 1000)
        targets = [{"refId": str(i), "datasource": {"type": PLUGIN_ID, "uid": self.uid}, "intervalMs": 60000, "maxDataPoints": 100, **query} for i, query in enumerate(queries)]
        return self.request("POST", "/api/ds/query", {"from": str(end - seconds * 1000), "to": str(end), "queries": targets}, expected=expected)["results"]


def field(frame, name):
    index = next(i for i, value in enumerate(frame["schema"]["fields"]) if value["name"] == name)
    return frame["data"]["values"][index]


def run():
    grafana = Grafana()
    health = grafana.request("GET", "/api/datasources/uid/signoz-demo/health")
    assert health["status"] == "OK"
    source = grafana.request("GET", "/api/datasources/uid/signoz-demo")
    assert source["secureJsonFields"]["apiKey"] and "fixture-key-for-local-tests" not in json.dumps(source)
    print("PASS: authenticated health check and encrypted API key")

    results = grafana.query([
        {"mode": "promql", "expression": "vector(1)"},
        {"mode": "builder", "signal": "metrics", "format": "time_series", "builder": {"metric": "system.cpu.utilization"}},
        {"mode": "builder", "signal": "logs", "format": "logs", "builder": {"limit": 2}},
        {"mode": "builder", "signal": "traces", "format": "table", "builder": {"limit": 2}},
        {"mode": "sql", "format": "table", "expression": "SELECT 1 AS value"},
        {"mode": "raw", "rawQuery": json.dumps({"requestType": "time_series", "compositeQuery": {"queries": [{"type": "promql", "spec": {"name": "A", "query": "vector(1)"}}]}})},
        {"mode": "trace", "traceId": "0123456789abcdef0123456789abcdef"},
    ])
    for ref, result in results.items():
        assert not result.get("error"), f"query {ref} failed"
        assert result.get("frames"), f"query {ref} returned no frames"
    metric = results["0"]["frames"][0]
    assert metric["schema"]["meta"]["type"] == "timeseries-wide"
    assert field(metric, "Time") == sorted(field(metric, "Time"))
    assert all(v == 1 for v in metric["data"]["values"][1])
    logs = results["2"]["frames"][0]
    assert logs["schema"]["meta"]["preferredVisualisationType"] == "logs"
    assert field(logs, "Line") == ["Order completed", "Inventory lookup failed"]
    assert field(logs, "level") == ["info", "error"]
    trace_field = next(f for f in logs["schema"]["fields"] if f["name"] == "traceID")
    assert trace_field["config"]["links"][0]["internal"]["datasourceUid"] == "signoz-demo"
    assert field(results["4"]["frames"][0], "value") == [1]
    trace = results["6"]["frames"][0]
    assert trace["schema"]["meta"]["preferredVisualisationType"] == "trace"
    assert field(trace, "duration") == [25, 15]
    print("PASS: PromQL, metrics builder, logs, traces, SQL, raw JSON, and trace waterfall")

    resource = grafana.request("GET", "/api/datasources/uid/signoz-demo/resources/fields/values?signal=logs&name=service.name&fieldContext=resource")
    assert resource["data"]["values"]["stringValues"] == ["checkout", "inventory"]
    variable = grafana.query([{"mode": "sql", "format": "table", "expression": "SELECT service AS __text, service AS __value"}])
    assert field(variable["0"]["frames"][0], "__value") == ["checkout", "inventory"]
    print("PASS: attribute metadata and SQL variable queries")
    metrics = grafana.request("GET", "/api/datasources/uid/signoz-demo/resources/metrics?searchText=cpu")
    assert metrics["data"]["metrics"][0]["metricName"] == "system.cpu.utilization"
    print("PASS: metric discovery")

    errors = grafana.query([{"mode": "promql", "expression": "invalid_query"}, {"mode": "promql", "expression": "vector(1)"}], expected=400)
    assert errors["0"].get("error") and not errors["1"].get("error")
    assert grafana.query([{"mode": "trace", "traceId": "../../api/v1/user"}], expected=400)["0"].get("error")
    print("PASS: validation and per-query errors preserve successful queries")

    uid = "signoz-invalid-key"
    grafana.request("POST", "/api/datasources", {"uid": uid, "name": "SigNoz invalid key test", "type": PLUGIN_ID, "access": "proxy", "jsonData": {"url": "http://signoz-fixture:8080"}, "secureJsonData": {"apiKey": "invalid"}})
    try:
        invalid = grafana.request("GET", f"/api/datasources/uid/{uid}/health", expected=400)
        assert invalid["status"] == "ERROR" and "API key" in invalid["message"]
    finally:
        grafana.request("DELETE", f"/api/datasources/uid/{uid}")
    print("PASS: Save & Test rejects an invalid API key")

    result = grafana.query([
        {"refId": "A", "mode": "promql", "expression": "vector(1)"},
        {"refId": "B", "datasource": {"type": "__expr__", "uid": "__expr__"}, "type": "reduce", "expression": "A", "reducer": "last", "conditions": [{"type": "query", "evaluator": {"type": "gt", "params": [0]}, "operator": {"type": "and"}, "query": {"params": ["A"]}, "reducer": {"type": "last", "params": []}}]},
    ])
    assert result["B"].get("frames") and not result["B"].get("error")
    print("PASS: Grafana server-side alert expression reduces plugin time series")
    print("All container integration checks passed.")


if __name__ == "__main__":
    run()
