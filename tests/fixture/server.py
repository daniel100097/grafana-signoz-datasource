"""Deterministic SigNoz v5 contract fixture. Contains no production telemetry."""
import json
import os
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from urllib.parse import urlparse

TRACE_ID = "0123456789abcdef0123456789abcdef"


class Handler(BaseHTTPRequestHandler):
    def log_message(self, *_):
        pass  # Never log request headers or payloads.

    def respond(self, status, body):
        payload = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    def authorized(self):
        key = self.headers.get("SIGNOZ-API-KEY")
        if key == "forbidden":
            self.respond(403, {"error": "forbidden"})
            return False
        if key != os.environ.get("FIXTURE_API_KEY", "fixture-key-for-local-tests"):
            self.respond(401, {"error": "invalid API key"})
            return False
        return True

    def do_GET(self):
        path = urlparse(self.path).path
        if path == "/api/v1/health":
            return self.respond(200, {"status": "ok"})
        if not self.authorized():
            return
        if path == "/api/v1/version":
            return self.respond(200, {"version": "fixture-v0.141.1"})
        if path == "/api/v2/metrics":
            return self.respond(200, {"status": "success", "data": {"metrics": [{"metricName": "system.cpu.utilization", "description": "Synthetic CPU usage", "type": "Gauge", "temporality": "Unspecified"}]}})
        if path == "/api/v1/fields/values":
            return self.respond(200, {"status": "success", "data": {"values": {"stringValues": ["checkout", "inventory"], "numberValues": [], "boolValues": []}, "complete": True}})
        if path == "/api/v1/fields/keys":
            return self.respond(200, {"status": "success", "data": {"keys": {"resource": [{"name": "service.name", "fieldContext": "resource", "fieldDataType": "string"}]}, "complete": True}})
        self.respond(404, {"error": "unknown fixture endpoint"})

    def do_POST(self):
        if not self.authorized():
            return
        try:
            body = json.loads(self.rfile.read(int(self.headers.get("Content-Length", 0))))
            path = urlparse(self.path).path
            if path == f"/api/v4/traces/{TRACE_ID}/waterfall":
                now = int(datetime.now(timezone.utc).timestamp() * 1000)
                return self.respond(200, {"status": "success", "data": {"spans": self.spans(now), "hasMore": False, "hasMissingSpans": False}})
            if path != "/api/v5/query_range":
                return self.respond(404, {"error": "unknown fixture endpoint"})
            assert isinstance(body["start"], int) and body["end"] > body["start"], "invalid time range"
            rt = body["requestType"]
            assert rt in ["time_series", "scalar", "raw", "trace"], "invalid requestType"
            queries = body["compositeQuery"]["queries"]
            assert queries, "queries are required"
            results = []
            for query in queries:
                spec = query["spec"]
                if spec.get("disabled"):
                    continue
                assert query["type"] in ["promql", "builder_query", "builder_formula", "clickhouse_sql"], "unknown query type"
                if query["type"] == "builder_query":
                    assert spec["signal"] in ["logs", "traces", "metrics"]
                    assert 0 < spec.get("limit", 1000) <= 10000
                if "invalid_query" in spec.get("query", ""):
                    return self.respond(400, {"error": "invalid query syntax"})
                name = spec.get("name", "A")
                if rt == "time_series":
                    values = [{"timestamp": body["start"] + i * (body["end"] - body["start"]) // 5, "value": 1 if spec.get("query") == "vector(1)" else 20 + i * 3} for i in range(6)]
                    results.append({"queryName": name, "aggregations": [{"index": 0, "alias": "", "meta": {}, "series": [{"labels": [{"key": {"name": "service.name"}, "value": "checkout"}], "values": values}]}]})
                elif rt == "scalar":
                    if "__text" in spec.get("query", ""):
                        results.append({"queryName": name, "columns": [{"name": "__text"}, {"name": "__value"}], "data": [["Checkout", "checkout"], ["Inventory", "inventory"]]})
                    else:
                        results.append({"queryName": name, "columns": [{"name": "value", "columnType": "aggregation"}], "data": [[1]]})
                else:
                    if spec.get("signal") == "traces":
                        rows = [{"data": span} for span in self.spans(body["end"] - 1000)]
                    else:
                        rows = [{"data": {"timestamp": (body["end"] - 1000 * (i + 1)) * 1000000 + 123456, "id": f"log-{i}", "body": ["Order completed", "Inventory lookup failed"][i], "severity_text": ["INFO", "ERROR"][i], "trace_id": TRACE_ID, "span_id": "1234567890abcdef", "resources_string": {"service.name": "checkout"}, "attributes_string": {"request_id": f"request-{i}"}}} for i in range(2)]
                    results.append({"queryName": name, "rows": rows[:spec.get("limit", 1000)], "nextCursor": ""})
            self.respond(200, {"status": "success", "data": {"type": rt, "meta": {"rowsScanned": 12, "bytesScanned": 1024, "durationMs": 2}, "data": {"results": results}}})
        except (AssertionError, ValueError, KeyError, TypeError) as err:
            self.respond(400, {"error": f"fixture contract violation: {err}"})

    @staticmethod
    def spans(timestamp):
        return [{"trace_id": TRACE_ID, "span_id": span_id, "parent_span_id": parent, "name": name, "time_unix": timestamp * 1000000 + offset, "duration_nano": duration, "resource": {"service.name": service}, "attributes": {"http.method": "GET"}, "status_code": 0, "events": []} for span_id, parent, name, service, offset, duration in [
            ("1234567890abcdef", "", "GET /orders", "checkout", 0, 25000000),
            ("abcdef1234567890", "1234567890abcdef", "GET /stock", "inventory", 2000000, 15000000),
        ]]


if __name__ == "__main__":
    ThreadingHTTPServer(("0.0.0.0", 8080), Handler).serve_forever()
