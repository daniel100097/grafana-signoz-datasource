package plugin

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

type queryEnvelope struct {
	Data queryResult `json:"data"`
}
type queryResult struct {
	Type string `json:"type"`
	Data struct {
		Results []result `json:"results"`
	} `json:"data"`
	Meta    map[string]any `json:"meta"`
	Warning *struct {
		Message  string `json:"message"`
		Warnings []struct {
			Message string `json:"message"`
		} `json:"warnings"`
	} `json:"warning"`
}
type result struct {
	QueryName    string        `json:"queryName"`
	Aggregations []aggregation `json:"aggregations"`
	Columns      []column      `json:"columns"`
	Data         [][]any       `json:"data"`
	Rows         []rawRow      `json:"rows"`
	NextCursor   string        `json:"nextCursor"`
}
type column struct {
	Name       string `json:"name"`
	DataType   string `json:"fieldDataType"`
	ColumnType string `json:"columnType"`
}
type aggregation struct {
	Alias string `json:"alias"`
	Index int    `json:"index"`
	Meta  struct {
		Unit string `json:"unit"`
	} `json:"meta"`
	Series []series `json:"series"`
}
type series struct {
	Labels []struct {
		Key struct {
			Name string `json:"name"`
		} `json:"key"`
		Value any `json:"value"`
	} `json:"labels"`
	Values []struct {
		Timestamp int64 `json:"timestamp"`
		Value     any   `json:"value"`
		Partial   bool  `json:"partial"`
	} `json:"values"`
}
type rawRow struct {
	Timestamp any            `json:"timestamp"`
	Data      map[string]any `json:"data"`
}

func convertResponse(buf []byte, q Query, refID, uid string) (data.Frames, error) {
	var envelope queryEnvelope
	if err := decodeJSON(buf, &envelope); err != nil {
		return nil, fmt.Errorf("decode SigNoz response: %w", err)
	}
	response := envelope.Data
	if response.Type == "" {
		return nil, fmt.Errorf("SigNoz returned an unexpected query response (missing result type)")
	}
	if response.Type != "time_series" && response.Type != "scalar" && response.Type != "raw" && response.Type != "trace" {
		return nil, fmt.Errorf("unsupported SigNoz result type %q", response.Type)
	}
	frames := data.Frames{}
	for _, r := range response.Data.Results {
		switch response.Type {
		case "time_series":
			frames = append(frames, timeSeriesFrames(r, q)...)
		case "scalar":
			f, err := scalarFrame(r)
			if err != nil {
				return nil, err
			}
			frames = append(frames, f)
		case "raw", "trace":
			var f *data.Frame
			var err error
			switch q.Format {
			case "logs":
				f, err = logsFrame(r)
			case "trace":
				f, err = spansFrame(r.QueryName, r.Rows)
			default:
				f, err = rowsFrame(r)
			}
			if err != nil {
				return nil, err
			}
			if r.NextCursor != "" {
				if f.Meta == nil {
					f.Meta = &data.FrameMeta{}
				}
				f.Meta.Custom = map[string]any{"nextCursor": r.NextCursor}
				f.AppendNotices(data.Notice{Severity: data.NoticeSeverityWarning, Text: "More rows are available. Narrow the time range, increase the row limit, or use the nextCursor from Query Inspector."})
			}
			frames = append(frames, f)
		default:
			return nil, fmt.Errorf("unsupported SigNoz result type %q", response.Type)
		}
	}
	for _, frame := range frames {
		frame.RefID = refID
		if frame.Meta == nil {
			frame.Meta = &data.FrameMeta{}
		}
		for _, k := range []string{"rowsScanned", "bytesScanned", "durationMs"} {
			if v, ok := numeric(response.Meta[k]); ok {
				frame.Meta.Stats = append(frame.Meta.Stats, data.QueryStat{FieldConfig: data.FieldConfig{DisplayName: k}, Value: v})
			}
		}
		if response.Warning != nil {
			if response.Warning.Message != "" {
				frame.AppendNotices(data.Notice{Severity: data.NoticeSeverityWarning, Text: response.Warning.Message})
			}
			for _, warning := range response.Warning.Warnings {
				frame.AppendNotices(data.Notice{Severity: data.NoticeSeverityWarning, Text: warning.Message})
			}
		}
		addTraceLinks(frame, uid)
	}
	return frames, nil
}

func timeSeriesFrames(r result, q Query) data.Frames {
	frames := data.Frames{}
	for _, agg := range r.Aggregations {
		for _, s := range agg.Series {
			labels := data.Labels{}
			for _, label := range s.Labels {
				labels[label.Key.Name] = textValue(label.Value)
			}
			name := agg.Alias
			if name == "" {
				name = r.QueryName
			}
			if name == "" {
				name = "value"
			}
			if len(r.Aggregations) > 1 && agg.Alias == "" {
				name = fmt.Sprintf("%s_%d", name, agg.Index)
			}
			if q.Legend != "" {
				name = q.Legend
				for key, val := range labels {
					name = strings.ReplaceAll(name, "{{"+key+"}}", val)
				}
				name = strings.ReplaceAll(name, "{{query}}", r.QueryName)
			}
			// Sorting and deduplication ensure valid wide frames for Grafana Alerting.
			points := make(map[int64]*float64, len(s.Values))
			partial := false
			for _, p := range s.Values {
				var value *float64
				if v, ok := numeric(p.Value); ok {
					value = &v
				}
				points[p.Timestamp] = value
				partial = partial || p.Partial
			}
			timestamps := make([]int64, 0, len(points))
			for ts := range points {
				timestamps = append(timestamps, ts)
			}
			sort.Slice(timestamps, func(i, j int) bool { return timestamps[i] < timestamps[j] })
			times := make([]time.Time, len(timestamps))
			values := make([]*float64, len(timestamps))
			for i, ts := range timestamps {
				times[i] = time.UnixMilli(ts).UTC()
				values[i] = points[ts]
			}
			field := data.NewField(name, labels, values)
			field.Config = &data.FieldConfig{Unit: grafanaUnit(agg.Meta.Unit)}
			if q.Legend != "" {
				field.Config.DisplayNameFromDS = name
			}
			frame := data.NewFrame(name, data.NewField("Time", nil, times), field)
			frame.Meta = &data.FrameMeta{Type: data.FrameTypeTimeSeriesWide, PreferredVisualization: data.VisTypeGraph}
			if partial {
				frame.AppendNotices(data.Notice{Severity: data.NoticeSeverityInfo, Text: "The series includes a partial aggregation interval at a time-range boundary."})
			}
			frames = append(frames, frame)
		}
	}
	return frames
}

func scalarFrame(r result) (*data.Frame, error) {
	frame := data.NewFrame(r.QueryName)
	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	for i, col := range r.Columns {
		values := make([]any, len(r.Data))
		for j, row := range r.Data {
			if len(row) != len(r.Columns) {
				return nil, fmt.Errorf("SigNoz table row has %d values for %d columns", len(row), len(r.Columns))
			}
			values[j] = row[i]
		}
		frame.Fields = append(frame.Fields, typedField(col.Name, col.DataType, values))
	}
	return frame, nil
}

func rowsFrame(r result) (*data.Frame, error) {
	keys := map[string]bool{}
	for _, row := range r.Rows {
		for k := range row.Data {
			keys[k] = true
		}
	}
	names := make([]string, 0, len(keys))
	for k := range keys {
		names = append(names, k)
	}
	sort.Strings(names)
	frame := data.NewFrame(r.QueryName)
	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTable}
	for _, key := range names {
		values := make([]any, len(r.Rows))
		for i, row := range r.Rows {
			values[i] = row.Data[key]
		}
		frame.Fields = append(frame.Fields, typedField(key, "", values))
	}
	return frame, nil
}

func typedField(name, hint string, values []any) *data.Field {
	kind := hint
	switch kind {
	case "float64", "int64":
		kind = "number"
	case "boolean":
		kind = "bool"
	}
	for _, v := range values {
		if v == nil {
			continue
		}
		candidate := "string"
		switch v.(type) {
		case json.Number, float64:
			candidate = "number"
		case bool:
			candidate = "bool"
		}
		if kind == "" {
			kind = candidate
		} else if kind != candidate {
			kind = "string"
			break
		}
	}
	if strings.EqualFold(name, "timestamp") || strings.EqualFold(name, "time") || name == "ts" {
		ts := make([]*time.Time, len(values))
		valid := true
		for i, v := range values {
			if v == nil {
				continue
			}
			t, err := parseTime(v)
			if err != nil {
				valid = false
				break
			}
			ts[i] = &t
		}
		if valid {
			return data.NewField(name, nil, ts)
		}
	}
	switch kind {
	case "number", "float64", "int64":
		out := make([]*float64, len(values))
		for i, v := range values {
			if n, ok := numeric(v); ok {
				out[i] = &n
			}
		}
		return data.NewField(name, nil, out)
	case "bool", "boolean":
		out := make([]*bool, len(values))
		for i, v := range values {
			if b, ok := v.(bool); ok {
				out[i] = &b
			}
		}
		return data.NewField(name, nil, out)
	default:
		out := make([]*string, len(values))
		for i, v := range values {
			if v != nil {
				s := textValue(v)
				out[i] = &s
			}
		}
		return data.NewField(name, nil, out)
	}
}

func logsFrame(r result) (*data.Frame, error) {
	n := len(r.Rows)
	times := make([]time.Time, n)
	lines := make([]string, n)
	levels := make([]string, n)
	ids := make([]string, n)
	traces := make([]string, n)
	spans := make([]string, n)
	labels := make([]json.RawMessage, n)
	for i, row := range r.Rows {
		t, err := rowTime(row)
		if err != nil {
			return nil, fmt.Errorf("invalid log timestamp: %w", err)
		}
		times[i] = t
		lines[i] = textValue(row.Data["body"])
		levels[i] = logLevel(row.Data)
		ids[i] = textValue(row.Data["id"])
		traces[i] = textValue(row.Data["trace_id"])
		spans[i] = textValue(row.Data["span_id"])
		attrs := map[string]any{}
		for _, key := range []string{"resources_string", "resource", "attributes_string", "attributes_number", "attributes_bool", "attributes", "scope_string"} {
			if m, ok := row.Data[key].(map[string]any); ok {
				for k, v := range m {
					attrs[k] = v
				}
			}
		}
		if traces[i] == "" {
			traces[i] = textValue(attrs["trace_id"])
		}
		if spans[i] == "" {
			spans[i] = textValue(attrs["span_id"])
		}
		labels[i], _ = json.Marshal(attrs)
	}
	frame := data.NewFrame(r.QueryName, data.NewField("Time", nil, times), data.NewField("Line", nil, lines), data.NewField("level", nil, levels), data.NewField("id", nil, ids), data.NewField("traceID", nil, traces), data.NewField("spanID", nil, spans), data.NewField("labels", nil, labels))
	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeLogs}
	return frame, nil
}

func spansFrame(name string, rows []rawRow) (*data.Frame, error) {
	n := len(rows)
	traces := make([]string, n)
	spans := make([]string, n)
	parents := make([]string, n)
	services := make([]string, n)
	names := make([]string, n)
	starts := make([]float64, n)
	durations := make([]float64, n)
	tags := make([]json.RawMessage, n)
	serviceTags := make([]json.RawMessage, n)
	logs := make([]json.RawMessage, n)
	status := make([]int64, n)
	for i, row := range rows {
		m := row.Data
		traces[i] = textValue(m["trace_id"])
		spans[i] = textValue(m["span_id"])
		parents[i] = textValue(m["parent_span_id"])
		if parents[i] == "0000000000000000" {
			parents[i] = ""
		}
		names[i] = textValue(m["name"])
		t, err := rowTime(row)
		if err != nil {
			return nil, fmt.Errorf("invalid span timestamp: %w", err)
		}
		starts[i] = float64(t.UnixNano()) / 1e6
		dur, _ := numeric(m["duration_nano"])
		durations[i] = dur / 1e6
		resource, _ := m["resource"].(map[string]any)
		services[i] = textValue(resource["service.name"])
		if services[i] == "" {
			services[i] = textValue(m["service_name"])
		}
		attrs, _ := m["attributes"].(map[string]any)
		tags[i] = keyValues(attrs)
		serviceTags[i] = keyValues(resource)
		statusValue, _ := numeric(m["status_code"])
		status[i] = int64(statusValue)
		if bad, ok := m["has_error"].(bool); ok && bad {
			status[i] = 2
		}
		events := []map[string]any{}
		if raw, ok := m["events"].([]any); ok {
			for _, item := range raw {
				if e, ok := item.(map[string]any); ok {
					ts, err := parseTime(firstValue(e, "timestamp", "time_unix_nano", "timeUnixNano"))
					if err == nil {
						fields, _ := firstValue(e, "attributeMap", "attributes").(map[string]any)
						if fields == nil {
							fields = map[string]any{}
						}
						fields["message"] = e["name"]
						events = append(events, map[string]any{"timestamp": float64(ts.UnixNano()) / 1e6, "fields": json.RawMessage(keyValues(fields))})
					}
				}
			}
		}
		logs[i], _ = json.Marshal(events)
	}
	frame := data.NewFrame(name, data.NewField("traceID", nil, traces), data.NewField("spanID", nil, spans), data.NewField("parentSpanID", nil, parents), data.NewField("serviceName", nil, services), data.NewField("operationName", nil, names), data.NewField("startTime", nil, starts), data.NewField("duration", nil, durations), data.NewField("tags", nil, tags), data.NewField("serviceTags", nil, serviceTags), data.NewField("logs", nil, logs), data.NewField("statusCode", nil, status))
	frame.Meta = &data.FrameMeta{PreferredVisualization: data.VisTypeTrace}
	return frame, nil
}

func keyValues(m map[string]any) json.RawMessage {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	items := make([]map[string]any, 0, len(m))
	for _, k := range keys {
		items = append(items, map[string]any{"key": k, "value": m[k]})
	}
	b, _ := json.Marshal(items)
	return b
}

func addTraceLinks(frame *data.Frame, uid string) {
	if uid == "" || (frame.Meta != nil && frame.Meta.PreferredVisualization == data.VisTypeTrace) {
		return
	}
	for _, f := range frame.Fields {
		if f.Name == "traceID" || f.Name == "trace_id" {
			if f.Config == nil {
				f.Config = &data.FieldConfig{}
			}
			f.Config.Links = []data.DataLink{{Title: "View trace", URL: "", Internal: &data.InternalDataLink{DatasourceUID: uid, Query: map[string]any{"mode": "trace", "traceId": "${__value.raw}", "format": "trace", "signal": "traces"}}}}
		}
	}
}

func rowTime(row rawRow) (time.Time, error) {
	if row.Timestamp != nil {
		if t, err := parseTime(row.Timestamp); err == nil {
			return t, nil
		}
	}
	return parseTime(firstValue(row.Data, "timestamp", "time_unix", "startTime"))
}
func firstValue(m map[string]any, keys ...string) any {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			return v
		}
	}
	return nil
}
func parseTime(v any) (time.Time, error) {
	s := textValue(v)
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t.UTC(), nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}, fmt.Errorf("expected RFC3339 or Unix timestamp")
	}
	switch {
	case n >= 1e17:
		return time.Unix(0, n).UTC(), nil
	case n >= 1e14:
		return time.UnixMicro(n).UTC(), nil
	case n >= 1e11:
		return time.UnixMilli(n).UTC(), nil
	default:
		return time.Unix(n, 0).UTC(), nil
	}
}
func numeric(v any) (float64, bool) {
	var f float64
	var err error
	switch x := v.(type) {
	case json.Number:
		f, err = x.Float64()
	case float64:
		f = x
	case string:
		f, err = strconv.ParseFloat(x, 64)
	default:
		return 0, false
	}
	return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
}
func textValue(v any) string {
	if v == nil {
		return ""
	}
	if s, ok := v.(string); ok {
		return s
	}
	if n, ok := v.(json.Number); ok {
		return n.String()
	}
	b, _ := json.Marshal(v)
	return string(b)
}
func logLevel(m map[string]any) string {
	s := strings.ToLower(textValue(m["severity_text"]))
	switch {
	case strings.HasPrefix(s, "trace"):
		return "trace"
	case strings.HasPrefix(s, "debug"):
		return "debug"
	case strings.HasPrefix(s, "info"):
		return "info"
	case strings.HasPrefix(s, "warn"):
		return "warn"
	case strings.HasPrefix(s, "err"):
		return "error"
	case strings.HasPrefix(s, "fatal") || s == "critical":
		return "critical"
	}
	n, _ := numeric(m["severity_number"])
	switch {
	case n >= 21:
		return "critical"
	case n >= 17:
		return "error"
	case n >= 13:
		return "warn"
	case n >= 9:
		return "info"
	case n >= 5:
		return "debug"
	case n >= 1:
		return "trace"
	default:
		return "unknown"
	}
}
func grafanaUnit(unit string) string {
	switch unit {
	case "ns":
		return "ns"
	case "ms":
		return "ms"
	case "s":
		return "s"
	case "By", "bytes":
		return "bytes"
	case "%":
		return "percent"
	default:
		return ""
	}
}
