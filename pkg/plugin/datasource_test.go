package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
)

func testDatasource(t *testing.T, handler http.HandlerFunc) *Datasource {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	settings, _ := json.Marshal(Settings{URL: server.URL, Timeout: 5, MinStep: 15, DefaultLimit: 1000, MaxResponseMB: 1})
	instance, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{UID: "signoz", Type: "daniel100097-signoz-datasource", JSONData: settings, DecryptedSecureJSONData: map[string]string{"apiKey": "test-secret"}})
	if err != nil {
		t.Fatal(err)
	}
	d := instance.(*Datasource)
	t.Cleanup(d.Dispose)
	return d
}

func TestAuthenticatedHealthAndQuery(t *testing.T) {
	d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v5/query_range" || r.Header.Get("SIGNOZ-API-KEY") != "test-secret" {
			t.Error("wrong endpoint/authentication")
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, timeSeriesResponse)
	})
	health, err := d.CheckHealth(context.Background(), &backend.CheckHealthRequest{})
	if err != nil || health.Status != backend.HealthStatusOk {
		t.Fatal(health, err)
	}
	queries := []backend.DataQuery{testDataQuery(`{"expression":"up"}`), testDataQuery(`{"mode":"bad"}`), testDataQuery(`{"hide":true}`)}
	queries[1].RefID = "bad"
	queries[2].RefID = "hidden"
	r, err := d.QueryData(context.Background(), &backend.QueryDataRequest{Queries: queries})
	if err != nil {
		t.Fatal(err)
	}
	if r.Responses["B"].Error != nil || r.Responses["bad"].Error == nil || len(r.Responses["hidden"].Frames) != 0 {
		t.Fatal(r)
	}
}

func TestErrorsAndResponseLimit(t *testing.T) {
	for _, code := range []int{401, 403, 404, 429, 500, 302} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(code)
				fmt.Fprint(w, `{"error":"test-secret"}`)
			})
			result := d.query(context.Background(), testDataQuery(`{"expression":"up"}`))
			if result.Error == nil || strings.Contains(result.Error.Error(), "test-secret") {
				t.Fatal(result)
			}
		})
	}
	d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, strings.Repeat("x", (1<<20)+1)) })
	if err := d.query(context.Background(), testDataQuery(`{"expression":"up"}`)).Error; err == nil || !strings.Contains(err.Error(), "size limit") {
		t.Fatal(err)
	}
}

func TestRedirectDoesNotLeakKey(t *testing.T) {
	var called atomic.Bool
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called.Store(true) }))
	defer target.Close()
	d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, target.URL, 302) })
	if d.query(context.Background(), testDataQuery(`{"expression":"up"}`)).Error == nil || called.Load() {
		t.Fatal("redirect followed")
	}
}

func TestCancellation(t *testing.T) {
	d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(200 * time.Millisecond):
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := d.query(ctx, testDataQuery(`{"expression":"up"}`)).Error; err == nil {
		t.Fatal("query ignored cancellation")
	}
}

func TestSettingsValidation(t *testing.T) {
	for _, u := range []string{"", "file:///etc/passwd", "https://user:pass@example.com", "https://example.com?key=secret", "https://example.com/#fragment"} {
		b, _ := json.Marshal(map[string]any{"url": u})
		if _, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{JSONData: b, DecryptedSecureJSONData: map[string]string{"apiKey": "key"}}); err == nil {
			t.Fatal("accepted URL", u)
		}
	}
	if _, err := NewDatasource(context.Background(), backend.DataSourceInstanceSettings{URL: "https://example.com"}); err == nil {
		t.Fatal("accepted missing API key")
	}
}

type resourceSender struct{ response *backend.CallResourceResponse }

func (s *resourceSender) Send(r *backend.CallResourceResponse) error { s.response = r; return nil }

func TestMetadataResourceAllowlist(t *testing.T) {
	d := testDatasource(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/fields/values" || r.URL.Query().Get("limit") != "1000" {
			t.Error("wrong metadata request")
		}
		fmt.Fprint(w, `{"status":"success","data":{"values":["checkout"]}}`)
	})
	for _, path := range []string{"https://evil.example", "../user", "fields/values"} {
		s := &resourceSender{}
		err := d.CallResource(context.Background(), &backend.CallResourceRequest{Method: "GET", Path: path, URL: "http://localhost/fields/values?signal=logs&name=service.name&limit=999999"}, s)
		if err != nil {
			t.Fatal(err)
		}
		if path == "fields/values" && s.response.Status != 200 {
			t.Fatal(s.response)
		}
		if path != "fields/values" && s.response.Status != 404 {
			t.Fatal(s.response)
		}
	}
}
