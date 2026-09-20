package plugin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

type Query struct {
	Mode       string  `json:"mode"`
	Signal     string  `json:"signal"`
	Format     string  `json:"format"`
	Expression string  `json:"expression"`
	RawQuery   string  `json:"rawQuery"`
	TraceID    string  `json:"traceId"`
	Legend     string  `json:"legend"`
	Step       int     `json:"step"`
	Hide       bool    `json:"hide"`
	Builder    Builder `json:"builder"`
}

type Builder struct {
	Metric           string   `json:"metric"`
	Aggregation      string   `json:"aggregation"`
	TimeAggregation  string   `json:"timeAggregation"`
	SpaceAggregation string   `json:"spaceAggregation"`
	Temporality      string   `json:"temporality"`
	Filter           string   `json:"filter"`
	GroupBy          []string `json:"groupBy"`
	SelectFields     []string `json:"selectFields"`
	Order            string   `json:"order"`
	Limit            int      `json:"limit"`
	Offset           int      `json:"offset"`
	Cursor           string   `json:"cursor"`
}

var traceIDPattern = regexp.MustCompile(`^[a-fA-F0-9]{32}$`)
var macroPattern = regexp.MustCompile(`\$__(?:from_ns|to_ns|interval_ms|interval_s|rate_interval|range_ms|range_s|interval|range|from|to)\b`)
var timeFilterPattern = regexp.MustCompile(`\$__timeFilter\(([a-zA-Z_][a-zA-Z0-9_.]*)\)`)
var timeIntervalPattern = regexp.MustCompile(`\$__timeInterval\(([a-zA-Z_][a-zA-Z0-9_.]*)\)`)

func parseQuery(bq backend.DataQuery) (Query, error) {
	q := Query{Mode: "promql", Signal: "metrics"}
	if len(bq.JSON) > 1<<20 {
		return q, fmt.Errorf("query exceeds the 1 MiB request limit")
	}
	if err := json.Unmarshal(bq.JSON, &q); err != nil {
		return q, fmt.Errorf("invalid query JSON: %w", err)
	}
	if q.Mode == "" {
		q.Mode = "promql"
	}
	if q.Signal == "" {
		q.Signal = "metrics"
	}
	if q.Format == "" {
		switch {
		case q.Mode == "trace":
			q.Format = "trace"
		case q.Mode == "sql" || q.Signal == "traces":
			q.Format = "table"
		case q.Signal == "logs":
			q.Format = "logs"
		default:
			q.Format = "time_series"
		}
	}
	if q.Signal != "metrics" && q.Signal != "logs" && q.Signal != "traces" {
		return q, fmt.Errorf("signal must be metrics, logs, or traces")
	}
	if q.Format != "time_series" && q.Format != "table" && q.Format != "logs" && q.Format != "trace" {
		return q, fmt.Errorf("unsupported result format %q", q.Format)
	}
	return q, nil
}

func buildRequest(q Query, bq backend.DataQuery, settings Settings) (map[string]any, error) {
	if !bq.TimeRange.To.After(bq.TimeRange.From) {
		return nil, fmt.Errorf("query end must be after start")
	}
	if bq.TimeRange.From.UnixMilli() < 0 {
		return nil, fmt.Errorf("query start must be after the Unix epoch")
	}
	step := queryStep(q, bq, settings)
	if q.Step < 0 {
		return nil, fmt.Errorf("step must not be negative")
	}
	requestType := "time_series"
	if q.Format == "table" {
		requestType = "scalar"
	}
	if q.Format == "logs" || q.Format == "trace" {
		requestType = "raw"
	}
	var body map[string]any
	if q.Mode == "raw" {
		dec := json.NewDecoder(strings.NewReader(q.RawQuery))
		dec.UseNumber()
		if err := dec.Decode(&body); err != nil || body == nil || !json.Valid([]byte(q.RawQuery)) {
			return nil, fmt.Errorf("raw query must be a valid v5 query_range JSON object")
		}
		if rt, ok := body["requestType"].(string); ok {
			requestType = rt
		}
	} else {
		spec := map[string]any{"name": "A", "disabled": false}
		typ := ""
		switch q.Mode {
		case "promql":
			if strings.TrimSpace(q.Expression) == "" {
				return nil, fmt.Errorf("enter a PromQL expression")
			}
			if q.Format != "time_series" && q.Format != "table" {
				return nil, fmt.Errorf("PromQL supports time series or table results")
			}
			typ = "promql"
			spec["query"] = q.Expression
			spec["step"] = step
		case "sql":
			if strings.TrimSpace(q.Expression) == "" {
				return nil, fmt.Errorf("enter a SQL query")
			}
			typ = "clickhouse_sql"
			spec["query"] = q.Expression
		case "builder":
			typ = "builder_query"
			spec["signal"] = q.Signal
			spec["stepInterval"] = step
			limit := q.Builder.Limit
			if limit == 0 {
				limit = settings.DefaultLimit
			}
			if limit < 1 || limit > 10000 || q.Builder.Offset < 0 {
				return nil, fmt.Errorf("row limit must be between 1 and 10000, and offset must not be negative")
			}
			spec["limit"] = limit
			if q.Builder.Offset > 0 {
				spec["offset"] = q.Builder.Offset
			}
			if q.Builder.Cursor != "" {
				spec["cursor"] = q.Builder.Cursor
			}
			if q.Builder.Filter != "" {
				spec["filter"] = map[string]any{"expression": q.Builder.Filter}
			}
			if len(q.Builder.GroupBy) > 0 {
				spec["groupBy"] = fieldKeys(q.Builder.GroupBy)
			}
			if len(q.Builder.SelectFields) > 0 {
				spec["selectFields"] = fieldKeys(q.Builder.SelectFields)
			}
			if q.Signal == "metrics" {
				if q.Builder.Metric == "" {
					return nil, fmt.Errorf("enter a metric name")
				}
				if requestType == "raw" {
					return nil, fmt.Errorf("metrics require time series or table results")
				}
				ta := q.Builder.TimeAggregation
				if ta == "" {
					ta = "avg"
				}
				sa := q.Builder.SpaceAggregation
				if sa == "" {
					sa = "sum"
				}
				temporality := q.Builder.Temporality
				if temporality == "" {
					temporality = "Unspecified"
				}
				spec["aggregations"] = []any{map[string]any{"metricName": q.Builder.Metric, "timeAggregation": ta, "spaceAggregation": sa, "temporality": temporality}}
			} else if requestType == "time_series" || (requestType == "scalar" && q.Builder.Aggregation != "") {
				agg := q.Builder.Aggregation
				if agg == "" {
					agg = "count()"
				}
				spec["aggregations"] = []any{map[string]any{"expression": agg}}
			} else {
				requestType = "raw"
				direction := q.Builder.Order
				if direction == "" {
					direction = "desc"
				}
				if direction != "asc" && direction != "desc" {
					return nil, fmt.Errorf("order must be asc or desc")
				}
				spec["order"] = []any{map[string]any{"key": map[string]any{"name": "timestamp"}, "direction": direction}}
			}
		default:
			return nil, fmt.Errorf("unsupported query mode %q", q.Mode)
		}
		body = map[string]any{"compositeQuery": map[string]any{"queries": []any{map[string]any{"type": typ, "spec": spec}}}}
	}
	if requestType != "time_series" && requestType != "scalar" && requestType != "raw" && requestType != "trace" {
		return nil, fmt.Errorf("supported request types are time_series, scalar, raw, and trace")
	}
	composite, ok := body["compositeQuery"].(map[string]any)
	if !ok {
		return nil, fmt.Errorf("raw query needs compositeQuery.queries")
	}
	queries, ok := composite["queries"].([]any)
	if !ok || len(queries) == 0 || len(queries) > 26 {
		return nil, fmt.Errorf("compositeQuery.queries must contain 1 to 26 queries")
	}
	for _, item := range queries {
		envelope, ok := item.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("each composite query must be an object")
		}
		spec, ok := envelope["spec"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("each composite query needs a spec")
		}
		switch envelope["type"] {
		case "promql":
			if _, exists := spec["step"]; !exists {
				spec["step"] = step
			}
		case "builder_query", "builder_sub_query", "builder_trace_operator":
			if _, exists := spec["stepInterval"]; !exists {
				spec["stepInterval"] = step
			}
			if _, exists := spec["limit"]; !exists {
				spec["limit"] = settings.DefaultLimit
			}
		}
	}
	body["start"] = bq.TimeRange.From.UnixMilli()
	body["end"] = bq.TimeRange.To.UnixMilli()
	body["requestType"] = requestType
	return expandMacros(body, bq, step).(map[string]any), nil
}

func fieldKeys(names []string) []any {
	out := make([]any, 0, len(names))
	for _, name := range names {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, map[string]any{"name": name})
		}
	}
	return out
}

func queryStep(q Query, bq backend.DataQuery, settings Settings) int {
	step := max(settings.MinStep, int(math.Ceil(bq.Interval.Seconds())), q.Step, 1)
	if bq.MaxDataPoints > 0 {
		step = max(step, int(math.Ceil(bq.TimeRange.Duration().Seconds()/float64(bq.MaxDataPoints))))
	}
	return step
}

func expandMacros(value any, bq backend.DataQuery, step int) any {
	switch v := value.(type) {
	case map[string]any:
		for k, item := range v {
			v[k] = expandMacros(item, bq, step)
		}
		return v
	case []any:
		for i, item := range v {
			v[i] = expandMacros(item, bq, step)
		}
		return v
	case string:
		ms := bq.TimeRange.Duration().Milliseconds()
		number := func(v int64) string { return strconv.FormatInt(v, 10) }
		macros := map[string]string{"$__from": number(bq.TimeRange.From.UnixMilli()), "$__to": number(bq.TimeRange.To.UnixMilli()), "$__from_ns": number(bq.TimeRange.From.UnixNano()), "$__to_ns": number(bq.TimeRange.To.UnixNano()), "$__interval": fmt.Sprintf("%ds", step), "$__interval_ms": strconv.Itoa(step * 1000), "$__interval_s": strconv.Itoa(step), "$__rate_interval": fmt.Sprintf("%ds", max(step*4, 60)), "$__range": fmt.Sprintf("%dms", ms), "$__range_ms": number(ms), "$__range_s": number(ms / 1000)}
		v = timeFilterPattern.ReplaceAllString(v, "($1 >= fromUnixTimestamp64Milli("+macros["$__from"]+") AND $1 <= fromUnixTimestamp64Milli("+macros["$__to"]+"))")
		v = timeIntervalPattern.ReplaceAllString(v, fmt.Sprintf("toStartOfInterval($1, INTERVAL %d SECOND)", step))
		return macroPattern.ReplaceAllStringFunc(v, func(s string) string { return macros[s] })
	default:
		return value
	}
}

func decodeJSON(buf []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(buf))
	dec.UseNumber()
	return dec.Decode(dst)
}

func healthQuery() backend.DataQuery {
	now := time.Now().UTC()
	return backend.DataQuery{RefID: "health", JSON: json.RawMessage(`{"mode":"promql","expression":"vector(1)"}`), TimeRange: backend.TimeRange{From: now.Add(-time.Minute), To: now}, Interval: time.Minute, MaxDataPoints: 2}
}
