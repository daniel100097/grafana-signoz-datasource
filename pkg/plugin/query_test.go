package plugin

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func testDataQuery(model string) backend.DataQuery {
	return backend.DataQuery{RefID: "B", JSON: json.RawMessage(model), TimeRange: backend.TimeRange{From: time.UnixMilli(1700000000000), To: time.UnixMilli(1700000300000)}, Interval: 10 * time.Second, MaxDataPoints: 100}
}

var testSettings = Settings{MinStep: 15, DefaultLimit: 1000}

func TestBuildRequest(t *testing.T) {
	tests := []struct{ name, model, queryType, requestType string }{
		{"promql", `{"expression":"rate(http_requests_total[$__rate_interval])"}`, "promql", "time_series"},
		{"sql", `{"mode":"sql","expression":"SELECT 1"}`, "clickhouse_sql", "scalar"},
		{"logs", `{"mode":"builder","signal":"logs"}`, "builder_query", "raw"},
		{"traces", `{"mode":"builder","signal":"traces"}`, "builder_query", "raw"},
		{"log metric", `{"mode":"builder","signal":"logs","format":"time_series"}`, "builder_query", "time_series"},
		{"metric", `{"mode":"builder","builder":{"metric":"system.cpu.utilization"}}`, "builder_query", "time_series"},
		{"aggregate table", `{"mode":"builder","signal":"logs","format":"table","builder":{"aggregation":"count()"}}`, "builder_query", "scalar"},
		{"raw", `{"mode":"raw","rawQuery":"{\"start\":1,\"end\":2,\"requestType\":\"scalar\",\"compositeQuery\":{\"queries\":[{\"type\":\"clickhouse_sql\",\"spec\":{\"name\":\"A\",\"query\":\"SELECT 1\"}}]}}"}`, "clickhouse_sql", "scalar"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			bq := testDataQuery(test.model)
			q, err := parseQuery(bq)
			if err != nil {
				t.Fatal(err)
			}
			body, err := buildRequest(q, bq, testSettings)
			if err != nil {
				t.Fatal(err)
			}
			if body["start"] != bq.TimeRange.From.UnixMilli() || body["end"] != bq.TimeRange.To.UnixMilli() {
				t.Fatal("Grafana time range must override the pasted range")
			}
			if body["requestType"] != test.requestType {
				t.Fatalf("requestType = %v", body["requestType"])
			}
			envelope := body["compositeQuery"].(map[string]any)["queries"].([]any)[0].(map[string]any)
			if envelope["type"] != test.queryType {
				t.Fatal(envelope)
			}
		})
	}
}

func TestInvalidQueries(t *testing.T) {
	for _, model := range []string{`{`, `{"mode":"wrong"}`, `{"expression":""}`, `{"mode":"builder","signal":"metrics"}`, `{"mode":"builder","signal":"logs","builder":{"limit":10001}}`, `{"mode":"builder","signal":"logs","builder":{"offset":-1}}`, `{"signal":"secret"}`, `{"expression":"up","step":-2}`, `{"expression":"up","format":"logs"}`, `{"mode":"raw","rawQuery":"null"}`, `{"mode":"raw","rawQuery":"{\"requestType\":\"raw_stream\"}"}`, `{"mode":"raw","rawQuery":"{}"}`} {
		bq := testDataQuery(model)
		q, err := parseQuery(bq)
		if err == nil {
			_, err = buildRequest(q, bq, testSettings)
		}
		if err == nil {
			t.Fatalf("accepted invalid query: %s", model)
		}
	}
	bq := testDataQuery(`{"expression":"up"}`)
	bq.TimeRange.To = bq.TimeRange.From
	q, _ := parseQuery(bq)
	if _, err := buildRequest(q, bq, testSettings); err == nil {
		t.Fatal("accepted empty time range")
	}
}

func TestMacrosAndIntervals(t *testing.T) {
	bq := testDataQuery(`{}`)
	bq.MaxDataPoints = 2
	if step := queryStep(Query{}, bq, testSettings); step != 150 {
		t.Fatalf("step = %d", step)
	}
	got := expandMacros(`$__interval $__interval_ms $__interval_s $__rate_interval $__from_ns $__to $__range_s $__timeFilter(timestamp) $__timeInterval(timestamp) $service`, bq, 15).(string)
	want := "15s 15000 15 60s 1700000000000000000 1700000300000 300 (timestamp >= fromUnixTimestamp64Milli(1700000000000) AND timestamp <= fromUnixTimestamp64Milli(1700000300000)) toStartOfInterval(timestamp, INTERVAL 15 SECOND) $service"
	if got != want {
		t.Fatalf("macros:\n%s", got)
	}
	v := map[string]any{"spec": []any{map[string]any{"query": "$__interval"}}, "other": "a\"b"}
	buf, _ := json.Marshal(expandMacros(v, bq, 15))
	if !json.Valid(buf) || strings.Contains(string(buf), "$__interval") {
		t.Fatal(string(buf))
	}
}
