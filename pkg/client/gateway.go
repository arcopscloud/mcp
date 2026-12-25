package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/arcopscloud/arcops-mcp/pkg/authctx"
)

const (
	// MaxResponseBytes caps tool payloads so agents never blow up their context window.
	MaxResponseBytes = 32 * 1024
	truncationNotice = "\n... [truncated at 32 KiB; narrow your query or add LIMIT]"
)

// ErrMissingAPIKey is returned when a tool requiring auth is called without a key.
var ErrMissingAPIKey = errors.New("missing ArcOps API key: set X-API-Key (sbx_... or admin_...) in your MCP server headers")

// Gateway is a thin, stateless HTTP client forwarding requests to gateway:8000.
type Gateway struct {
	baseURL       string
	publicBaseURL string
	http          *http.Client
}

// PublicBaseURL returns the externally reachable ArcOps API gateway origin.
func (g *Gateway) PublicBaseURL() string {
	return g.publicBaseURL
}

// NewGateway creates a pooled HTTP client targeting baseURL (e.g. http://gateway:8000).
func NewGateway(baseURL string) *Gateway {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		baseURL = "http://gateway:8000"
	}
	pub := strings.TrimRight(strings.TrimSpace(os.Getenv("PUBLIC_API_BASE_URL")), "/")
	if pub == "" {
		if strings.HasPrefix(baseURL, "https://") ||
			strings.HasPrefix(baseURL, "http://localhost") ||
			strings.HasPrefix(baseURL, "http://127.0.0.1") {
			pub = baseURL
		} else {
			pub = "https://api.arcopscloud.in"
		}
	}
	transport := &http.Transport{
		DialContext: (&net.Dialer{
			Timeout:   5 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		MaxIdleConns:        200,
		MaxIdleConnsPerHost: 100,
		IdleConnTimeout:     90 * time.Second,
	}
	return &Gateway{
		baseURL:       baseURL,
		publicBaseURL: pub,
		http: &http.Client{
			Transport: transport,
			Timeout:   30 * time.Second,
		},
	}
}

// DoJSON sends an HTTP request with optional JSON body and returns the capped response body.
func (g *Gateway) DoJSON(ctx context.Context, method, path string, body any, requireAuth bool, extraHeaders map[string]string) (string, error) {
	apiKey := authctx.APIKeyFromContext(ctx)
	if requireAuth && apiKey == "" {
		return "", ErrMissingAPIKey
	}

	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return "", fmt.Errorf("encode request: %w", err)
		}
		reqBody = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, g.baseURL+path, reqBody)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if apiKey != "" {
		req.Header.Set("X-API-Key", apiKey)
	}
	if byodb := authctx.BYODBDSNFromContext(ctx); byodb != "" {
		req.Header.Set("X-BYODB-DSN", byodb)
	}
	for k, v := range extraHeaders {
		req.Header.Set(k, v)
	}

	return g.execute(req)
}

// DoConnectRPC calls a DBMux ConnectRPC JSON endpoint on the gateway.
func (g *Gateway) DoConnectRPC(ctx context.Context, rpcPath string, payload any) (string, error) {
	return g.DoJSON(ctx, http.MethodPost, rpcPath, payload, true, map[string]string{
		"Connect-Protocol-Version": "1",
	})
}

// DeployZip sends a multipart zip upload to Frontedge (/api/frontedge/deploy-zip).
func (g *Gateway) DeployZip(ctx context.Context, projectName string, zipBytes []byte) (string, error) {
	apiKey := authctx.APIKeyFromContext(ctx)
	if apiKey == "" {
		return "", ErrMissingAPIKey
	}

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	if projectName != "" {
		if err := mw.WriteField("project_name", projectName); err != nil {
			return "", fmt.Errorf("write project_name: %w", err)
		}
	}
	fw, err := mw.CreateFormFile("file", "bundle.zip")
	if err != nil {
		return "", fmt.Errorf("create zip form field: %w", err)
	}
	if _, err := fw.Write(zipBytes); err != nil {
		return "", fmt.Errorf("write zip bytes: %w", err)
	}
	if err := mw.Close(); err != nil {
		return "", fmt.Errorf("finalize multipart form: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, g.baseURL+"/api/frontedge/deploy-zip", &buf)
	if err != nil {
		return "", fmt.Errorf("build deploy request: %w", err)
	}
	req.Header.Set("Content-Type", mw.FormDataContentType())
	req.Header.Set("X-API-Key", apiKey)

	return g.execute(req)
}

func (g *Gateway) execute(req *http.Request) (string, error) {
	resp, err := g.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("gateway request failed: %w", err)
	}
	defer resp.Body.Close()

	// Read up to MaxResponseBytes + 1 to detect truncation without unbounded memory growth.
	limited := io.LimitReader(resp.Body, MaxResponseBytes+1)
	raw, err := io.ReadAll(limited)
	if err != nil {
		return "", fmt.Errorf("read gateway response: %w", err)
	}

	truncated := len(raw) > MaxResponseBytes
	if truncated {
		raw = raw[:MaxResponseBytes]
	}
	text := strings.TrimSpace(string(raw))

	if resp.StatusCode >= 400 {
		if text == "" {
			text = http.StatusText(resp.StatusCode)
		}
		return "", fmt.Errorf("gateway HTTP %d: %s", resp.StatusCode, text)
	}

	if truncated {
		return text + truncationNotice, nil
	}
	return text, nil
}

