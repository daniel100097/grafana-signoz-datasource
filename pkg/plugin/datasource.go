package plugin

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"sync"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/instancemgmt"
	"github.com/grafana/grafana-plugin-sdk-go/data"
)

var (
	_ backend.QueryDataHandler      = (*Datasource)(nil)
	_ backend.CheckHealthHandler    = (*Datasource)(nil)
	_ backend.CallResourceHandler   = (*Datasource)(nil)
	_ instancemgmt.InstanceDisposer = (*Datasource)(nil)
)

type Datasource struct {
	client   *apiClient
	settings Settings
	uid      string
}

func NewDatasource(ctx context.Context, instance backend.DataSourceInstanceSettings) (instancemgmt.Instance, error) {
	client, settings, err := newClient(ctx, instance)
	if err != nil {
		return nil, err
	}
	return &Datasource{client: client, settings: settings, uid: instance.UID}, nil
}
func (d *Datasource) Dispose() { d.client.http.CloseIdleConnections() }

func (d *Datasource) QueryData(ctx context.Context, req *backend.QueryDataRequest) (*backend.QueryDataResponse, error) {
	response := backend.NewQueryDataResponse()
	var mu sync.Mutex
	var wg sync.WaitGroup
	semaphore := make(chan struct{}, 4)
	for _, q := range req.Queries {
		wg.Add(1)
		go func(q backend.DataQuery) {
			defer wg.Done()
			var r backend.DataResponse
			select {
			case semaphore <- struct{}{}:
				r = d.query(ctx, q)
				<-semaphore
			case <-ctx.Done():
				r.Error = ctx.Err()
				r.Status = backend.StatusTimeout
			}
			mu.Lock()
			response.Responses[q.RefID] = r
			mu.Unlock()
		}(q)
	}
	wg.Wait()
	return response, nil
}

func (d *Datasource) query(ctx context.Context, bq backend.DataQuery) backend.DataResponse {
	q, err := parseQuery(bq)
	if err != nil {
		return queryError(err, true)
	}
	if q.Hide {
		return backend.DataResponse{Frames: data.Frames{}}
	}
	if q.Mode == "trace" {
		return d.trace(ctx, q, bq.RefID)
	}
	body, err := buildRequest(q, bq, d.settings)
	if err != nil {
		return queryError(err, true)
	}
	buf, err := d.client.request(ctx, http.MethodPost, "/api/v5/query_range", body)
	if err != nil {
		return queryError(err, false)
	}
	frames, err := convertResponse(buf, q, bq.RefID, d.uid)
	if err != nil {
		return queryError(err, false)
	}
	return backend.DataResponse{Frames: frames}
}

func (d *Datasource) trace(ctx context.Context, q Query, refID string) backend.DataResponse {
	if !traceIDPattern.MatchString(q.TraceID) {
		return queryError(fmt.Errorf("trace ID must contain exactly 32 hexadecimal characters"), true)
	}
	buf, err := d.client.request(ctx, http.MethodPost, "/api/v4/traces/"+strings.ToLower(q.TraceID)+"/waterfall", map[string]any{"uncollapsedSpans": []string{}})
	if err != nil {
		return queryError(err, false)
	}
	var response struct {
		Data struct {
			Spans           []map[string]any `json:"spans"`
			HasMore         bool             `json:"hasMore"`
			HasMissingSpans bool             `json:"hasMissingSpans"`
		} `json:"data"`
	}
	if err := decodeJSON(buf, &response); err != nil {
		return queryError(fmt.Errorf("invalid SigNoz trace response"), false)
	}
	rows := make([]rawRow, len(response.Data.Spans))
	for i, span := range response.Data.Spans {
		rows[i] = rawRow{Data: span}
	}
	frame, err := spansFrame(q.TraceID, rows)
	if err != nil {
		return queryError(err, false)
	}
	frame.RefID = refID
	if response.Data.HasMore || response.Data.HasMissingSpans {
		frame.AppendNotices(data.Notice{Severity: data.NoticeSeverityWarning, Text: "SigNoz returned an incomplete trace (missing or collapsed spans). Open the trace in SigNoz for its complete waterfall."})
	}
	return backend.DataResponse{Frames: data.Frames{frame}}
}

func queryError(err error, invalid bool) backend.DataResponse {
	status := backend.StatusBadGateway
	if invalid {
		status = backend.StatusBadRequest
	}
	var apiErr *apiError
	if errors.As(err, &apiErr) {
		status = backend.Status(apiErr.status)
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		status = backend.StatusTimeout
	}
	return backend.DataResponse{Error: err, Status: status}
}

func (d *Datasource) CheckHealth(ctx context.Context, _ *backend.CheckHealthRequest) (*backend.CheckHealthResult, error) {
	r := d.query(ctx, healthQuery())
	if r.Error != nil {
		return &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: r.Error.Error()}, nil
	}
	if len(r.Frames) == 0 || r.Frames[0].Rows() == 0 {
		return &backend.CheckHealthResult{Status: backend.HealthStatusError, Message: "SigNoz health query returned no data"}, nil
	}
	return &backend.CheckHealthResult{Status: backend.HealthStatusOk, Message: "Successfully authenticated with SigNoz and queried the v5 API"}, nil
}

// Only explicitly supported read-only metadata endpoints are exposed to browsers.
func (d *Datasource) CallResource(ctx context.Context, req *backend.CallResourceRequest, sender backend.CallResourceResponseSender) error {
	send := func(code int, body any) error {
		buf, _ := json.Marshal(body)
		return sender.Send(&backend.CallResourceResponse{Status: code, Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: buf})
	}
	if req.Method != http.MethodGet {
		return send(405, map[string]string{"message": "only GET is supported"})
	}
	path := strings.Trim(req.Path, "/")
	if path != "fields/keys" && path != "fields/values" && path != "metrics" {
		return send(404, map[string]string{"message": "unknown resource"})
	}
	u, err := url.Parse(req.URL)
	if err != nil {
		return send(400, map[string]string{"message": "invalid resource URL"})
	}
	params := url.Values{}
	for _, key := range []string{"signal", "source", "startUnixMilli", "endUnixMilli", "fieldContext", "fieldDataType", "metricName", "metricNamespace", "searchText", "name", "existingQuery"} {
		if v := u.Query().Get(key); v != "" {
			params.Set(key, v)
		}
	}
	params.Set("limit", "1000")
	endpoint := "/api/v1/" + path
	if path == "metrics" {
		endpoint = "/api/v2/metrics"
		params = url.Values{"limit": {"100"}}
		for _, key := range []string{"start", "end", "searchText", "source"} {
			if v := u.Query().Get(key); v != "" {
				params.Set(key, v)
			}
		}
	}
	buf, err := d.client.request(ctx, http.MethodGet, endpoint+"?"+params.Encode(), nil)
	if err != nil {
		var apiErr *apiError
		code := 502
		if errors.As(err, &apiErr) {
			code = apiErr.status
		}
		return send(code, map[string]string{"message": err.Error()})
	}
	return sender.Send(&backend.CallResourceResponse{Status: 200, Headers: map[string][]string{"Content-Type": {"application/json"}}, Body: buf})
}
