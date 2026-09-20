package plugin

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/grafana/grafana-plugin-sdk-go/backend"
	"github.com/grafana/grafana-plugin-sdk-go/backend/httpclient"
)

type Settings struct {
	URL           string `json:"url"`
	Timeout       int    `json:"timeout"`
	MinStep       int    `json:"minStep"`
	DefaultLimit  int    `json:"defaultLimit"`
	MaxResponseMB int    `json:"maxResponseMB"`
}

func newClient(ctx context.Context, instance backend.DataSourceInstanceSettings) (*apiClient, Settings, error) {
	s := Settings{Timeout: 30, MinStep: 15, DefaultLimit: 1000, MaxResponseMB: 32}
	if len(instance.JSONData) > 0 {
		if err := json.Unmarshal(instance.JSONData, &s); err != nil {
			return nil, s, fmt.Errorf("invalid datasource settings")
		}
	}
	if s.URL == "" {
		s.URL = instance.URL
	}
	s.URL = strings.TrimRight(strings.TrimSpace(s.URL), "/")
	u, err := url.Parse(s.URL)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") || u.User != nil || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return nil, s, fmt.Errorf("SigNoz URL must be an http(s) base URL without credentials, query parameters, or a fragment")
	}
	if s.Timeout < 1 || s.Timeout > 300 {
		return nil, s, fmt.Errorf("timeout must be between 1 and 300 seconds")
	}
	if s.MinStep < 1 || s.MinStep > 3600 {
		return nil, s, fmt.Errorf("minimum step must be between 1 and 3600 seconds")
	}
	if s.DefaultLimit < 1 || s.DefaultLimit > 10000 {
		return nil, s, fmt.Errorf("default row limit must be between 1 and 10000")
	}
	if s.MaxResponseMB < 1 || s.MaxResponseMB > 128 {
		return nil, s, fmt.Errorf("maximum response size must be between 1 and 128 MiB")
	}
	key := strings.TrimSpace(instance.DecryptedSecureJSONData["apiKey"])
	if key == "" {
		return nil, s, fmt.Errorf("a SigNoz API key is required")
	}
	if strings.ContainsAny(key, "\r\n") {
		return nil, s, fmt.Errorf("invalid API key")
	}
	opts, err := instance.HTTPClientOptions(ctx)
	if err != nil {
		return nil, s, fmt.Errorf("invalid HTTP/TLS settings: %w", err)
	}
	if opts.Timeouts == nil {
		defaults := httpclient.DefaultTimeoutOptions
		opts.Timeouts = &defaults
	}
	opts.Timeouts.Timeout = time.Duration(s.Timeout) * time.Second
	hc, err := httpclient.New(opts)
	if err != nil {
		return nil, s, fmt.Errorf("create HTTP client: %w", err)
	}
	// Never forward the SigNoz key to a redirect destination, even on the same host.
	hc.CheckRedirect = func(_ *http.Request, _ []*http.Request) error { return http.ErrUseLastResponse }
	return &apiClient{baseURL: s.URL, key: key, http: hc, maxBytes: int64(s.MaxResponseMB) << 20}, s, nil
}
