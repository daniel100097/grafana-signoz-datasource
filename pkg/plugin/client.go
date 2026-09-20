package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

type apiClient struct {
	baseURL  string
	key      string
	http     *http.Client
	maxBytes int64
}

type apiError struct {
	status  int
	message string
}

func (e *apiError) Error() string { return e.message }

func (c *apiClient) request(ctx context.Context, method, path string, body any) ([]byte, error) {
	var payload []byte
	var err error
	if body != nil {
		payload, err = json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode SigNoz request: %w", err)
		}
	}
	if len(payload) > 1<<20 {
		return nil, fmt.Errorf("query exceeds the 1 MiB request limit")
	}
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+path, bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("could not create SigNoz request")
	}
	req.Header.Set("SIGNOZ-API-KEY", c.key)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return nil, fmt.Errorf("SigNoz request timed out; narrow the time range or increase the datasource timeout")
		}
		// Transport errors may contain proxy credentials or URLs. Do not expose them.
		return nil, fmt.Errorf("could not connect to SigNoz; check the URL, network access, and TLS settings")
	}
	defer resp.Body.Close()
	buf, err := io.ReadAll(io.LimitReader(resp.Body, c.maxBytes+1))
	if err != nil {
		return nil, fmt.Errorf("could not read SigNoz response")
	}
	if int64(len(buf)) > c.maxBytes {
		return nil, fmt.Errorf("SigNoz response exceeds the configured size limit; narrow the query")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		message := fmt.Sprintf("SigNoz returned HTTP %d", resp.StatusCode)
		switch resp.StatusCode {
		case 401:
			message += "; API key is invalid or expired"
		case 403:
			message += "; API key lacks permission to query this telemetry"
		case 404:
			message += "; check the base URL and that SigNoz supports the v5 query API"
		case 429:
			message += "; rate limited, reduce query frequency"
		default:
			if resp.StatusCode >= 300 && resp.StatusCode < 400 {
				message += "; redirects are disabled, configure the final SigNoz URL"
			} else if detail := errorDetail(buf); detail != "" {
				message += ": " + c.redact(detail)
			}
		}
		return nil, &apiError{status: resp.StatusCode, message: message}
	}
	if !json.Valid(buf) {
		return nil, fmt.Errorf("SigNoz returned a non-JSON response; check the API base URL")
	}
	var envelope struct {
		Status string `json:"status"`
	}
	_ = json.Unmarshal(buf, &envelope)
	if envelope.Status == "error" {
		return nil, &apiError{status: 502, message: "SigNoz query failed: " + c.redact(errorDetail(buf))}
	}
	return buf, nil
}

func errorDetail(buf []byte) string {
	var obj map[string]any
	if json.Unmarshal(buf, &obj) != nil {
		return ""
	}
	for _, key := range []string{"error", "message", "errorMessage"} {
		if s, ok := obj[key].(string); ok {
			return s
		}
		if nested, ok := obj[key].(map[string]any); ok {
			if s, ok := nested["message"].(string); ok {
				return s
			}
		}
	}
	return ""
}

func (c *apiClient) redact(s string) string {
	if c.key != "" {
		s = strings.ReplaceAll(s, c.key, "[redacted]")
	}
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > 1000 {
		s = s[:1000] + "…"
	}
	return s
}
