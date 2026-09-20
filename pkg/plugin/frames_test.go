package plugin

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/data"
)

const timeSeriesResponse = `{"status":"success","data":{"type":"time_series","meta":{"rowsScanned":12},"data":{"results":[{"queryName":"A","aggregations":[{"index":0,"meta":{"unit":"ms"},"series":[{"labels":[{"key":{"name":"service.name"},"value":"checkout"}],"values":[{"timestamp":1700000020000,"value":"NaN"},{"timestamp":1700000000000,"value":1},{"timestamp":1700000010000,"value":"2.5"},{"timestamp":1700000000000,"value":3}]}]}]}]}}}`

func TestTimeSeriesFrames(t *testing.T) {
	frames, err := convertResponse([]byte(timeSeriesResponse), Query{Legend: "{{service.name}} {{query}}"}, "B", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(frames) != 1 || frames[0].Rows() != 3 {
		t.Fatal("wrong frame count/rows")
	}
	f := frames[0]
	if f.RefID != "B" || f.Name != "checkout A" || f.Meta.Type != data.FrameTypeTimeSeriesWide {
		t.Fatal(f)
	}
	if f.Fields[1].Labels["service.name"] != "checkout" || f.Fields[1].Config.Unit != "ms" {
		t.Fatal(f.Fields[1])
	}
	if *f.Fields[1].At(0).(*float64) != 3 || f.Fields[1].At(2).(*float64) != nil {
		t.Fatal("deduplication/non-finite handling")
	}
	if !f.Fields[0].At(0).(time.Time).Before(f.Fields[0].At(1).(time.Time)) {
		t.Fatal("timestamps unsorted")
	}
	if _, err := json.Marshal(f); err != nil {
		t.Fatal(err)
	}
}

func TestScalarAndRawTables(t *testing.T) {
	if field := typedField("count", "int64", []any{json.Number("3"), nil}); field.Type() != data.FieldTypeNullableFloat64 {
		t.Fatal("numeric schema hint must preserve numeric values")
	}
	buf := `{"data":{"type":"scalar","data":{"results":[{"queryName":"A","columns":[{"name":"service"},{"name":"value"},{"name":"enabled"}],"data":[["checkout",2,true],[null,null,false]]}]}}}`
	frames, err := convertResponse([]byte(buf), Query{Format: "table"}, "A", "")
	if err != nil {
		t.Fatal(err)
	}
	if frames[0].Fields[1].Type() != data.FieldTypeNullableFloat64 || frames[0].Fields[2].Type() != data.FieldTypeNullableBool {
		t.Fatal("incorrect column types")
	}
	if frames[0].Fields[0].At(1).(*string) != nil {
		t.Fatal("null should stay null")
	}
	bad := `{"data":{"type":"scalar","data":{"results":[{"columns":[{"name":"x"}],"data":[[1,2]]}]}}}`
	if _, err := convertResponse([]byte(bad), Query{}, "A", ""); err == nil {
		t.Fatal("accepted ragged table")
	}
	row := result{Rows: []rawRow{{Data: map[string]any{"b": true, "a": json.Number("1")}}, {Data: map[string]any{"a": "mixed"}}}}
	f, err := rowsFrame(row)
	if err != nil || f.Fields[0].Name != "a" || f.Fields[0].Type() != data.FieldTypeNullableString {
		t.Fatal("unstable schema or mixed type failure")
	}
}

func TestLogsPreservePrecisionAndCorrelation(t *testing.T) {
	buf := `{"data":{"type":"raw","data":{"results":[{"queryName":"A","nextCursor":"next","rows":[{"data":{"timestamp":1700000000123456789,"body":"request failed","severity_number":17,"trace_id":"01234567890123456789012345678901","span_id":"1234567890123456","resources_string":{"service.name":"checkout"}}}]}]}}}`
	frames, err := convertResponse([]byte(buf), Query{Format: "logs"}, "L", "signoz")
	if err != nil {
		t.Fatal(err)
	}
	f := frames[0]
	if f.Fields[0].At(0).(time.Time).UnixNano() != 1700000000123456789 {
		t.Fatal("lost timestamp precision")
	}
	if f.Fields[2].At(0) != "error" || f.Meta.PreferredVisualization != data.VisTypeLogs {
		t.Fatal("wrong log schema")
	}
	if f.Fields[4].Config.Links[0].Internal.DatasourceUID != "signoz" {
		t.Fatal("missing trace link")
	}
	if len(f.Meta.Notices) == 0 {
		t.Fatal("pagination must not silently truncate")
	}
	if _, err := json.Marshal(f); err != nil {
		t.Fatal(err)
	}
}

func TestTraceFrames(t *testing.T) {
	rows := []rawRow{{Data: map[string]any{"trace_id": "abc", "span_id": "123", "parent_span_id": "0000000000000000", "name": "GET /", "time_unix": json.Number("1700000000000000000"), "duration_nano": json.Number("2500000"), "has_error": true, "resource": map[string]any{"service.name": "checkout"}, "attributes": map[string]any{"http.method": "GET"}}}}
	f, err := spansFrame("trace", rows)
	if err != nil {
		t.Fatal(err)
	}
	if f.Fields[2].At(0) != "" || f.Fields[3].At(0) != "checkout" || f.Fields[6].At(0) != 2.5 || f.Fields[10].At(0) != int64(2) {
		t.Fatal("incorrect trace conversion")
	}
	if f.Meta.PreferredVisualization != data.VisTypeTrace {
		t.Fatal(f.Meta)
	}
	rows[0].Data["events"] = []any{map[string]any{"name": "exception", "timeUnixNano": json.Number("1700000000001000000"), "attributeMap": map[string]any{"exception.type": "Error"}}}
	f, err = spansFrame("trace", rows)
	if err != nil {
		t.Fatal(err)
	}
	var events []map[string]any
	if err := json.Unmarshal(f.Fields[9].At(0).(json.RawMessage), &events); err != nil || len(events) != 1 {
		t.Fatal("missing span event", err)
	}
	if len(events[0]["fields"].([]any)) != 2 {
		t.Fatal("span event attributes were dropped")
	}
}

func TestEmptyAndInvalidResponses(t *testing.T) {
	frames, err := convertResponse([]byte(`{"data":{"type":"time_series","data":{"results":[]}}}`), Query{}, "A", "")
	if err != nil || len(frames) != 0 {
		t.Fatal("empty response must be valid")
	}
	for _, body := range []string{`{}`, `{"data":{"type":"future"}}`, `{"data":{"type":"raw","data":{"results":[{"rows":[{"data":{"body":"missing timestamp"}}]}]}}}`} {
		if _, err := convertResponse([]byte(body), Query{Format: "logs"}, "A", ""); err == nil {
			t.Fatal("accepted bad response", body)
		}
	}
	for _, value := range []string{"1700000000", "1700000000000", "1700000000000000", "1700000000000000000", "2023-11-14T22:13:20Z"} {
		ts, err := parseTime(value)
		if err != nil || ts.Unix() != 1700000000 {
			t.Fatal(value, ts, err)
		}
	}
}
