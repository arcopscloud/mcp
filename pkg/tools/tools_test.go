package tools_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/arcopscloud/arcops-mcp/pkg/authctx"
	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/arcopscloud/arcops-mcp/pkg/docs"
	"github.com/arcopscloud/arcops-mcp/pkg/ratelimit"
	"github.com/arcopscloud/arcops-mcp/pkg/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func setupTestMCP(t *testing.T, gwHandler, docsHandler http.HandlerFunc) (*mcp.ClientSession, func()) {
	t.Helper()
	gwSrv := httptest.NewServer(gwHandler)
	docsSrv := httptest.NewServer(docsHandler)

	srv := mcp.NewServer(&mcp.Implementation{Name: "arcops-mcp-test", Version: "1.0.0"}, nil)
	tools.RegisterAll(srv, client.NewGateway(gwSrv.URL), docs.NewFetcher(docsSrv.URL))

	t1, t2 := mcp.NewInMemoryTransports()
	ctx := context.Background()
	ss, err := srv.Connect(ctx, t1, nil)
	if err != nil {
		t.Fatalf("server connect: %v", err)
	}
	c := mcp.NewClient(&mcp.Implementation{Name: "test-client", Version: "1.0.0"}, nil)
	cs, err := c.Connect(ctx, t2, nil)
	if err != nil {
		t.Fatalf("client connect: %v", err)
	}
	cleanup := func() {
		_ = cs.Close()
		_ = ss.Close()
		gwSrv.Close()
		docsSrv.Close()
	}
	return cs, cleanup
}

func TestListAll11Tools(t *testing.T) {
	cs, cleanup := setupTestMCP(t,
		func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{"ok":true}`)) },
		func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("# doc")) },
	)
	defer cleanup()

	res, err := cs.ListTools(context.Background(), nil)
	if err != nil {
		t.Fatalf("ListTools: %v", err)
	}
	if len(res.Tools) != 11 {
		t.Fatalf("expected 11 tools, got %d", len(res.Tools))
	}
}

func TestAuthHeaderExtraction(t *testing.T) {
	cases := []struct {
		header string
		val    string
		want   string
	}{
		{"X-API-Key", "admin_abc.123", "admin_abc.123"},
		{"X-Sandbox-Key", "sbx_abc.123", "sbx_abc.123"},
		{"apikey", "anon_abc.123", "anon_abc.123"},
		{"Authorization", "Bearer sbx_xyz.999", "sbx_xyz.999"},
	}
	for _, tc := range cases {
		h := http.Header{}
		h.Set(tc.header, tc.val)
		if got := authctx.ExtractAPIKey(h); got != tc.want {
			t.Fatalf("%s: got %q want %q", tc.header, got, tc.want)
		}
	}
}

func TestStreamableHTTP_AuthForwardingErrorsAndTruncation(t *testing.T) {
	var hits atomic.Int32
	gwSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		switch r.URL.Path {
		case "/health":
			_, _ = w.Write([]byte(`{"status":"ok"}`))
		case "/rpc/dbmux.v1.Postgres/Query":
			if r.Header.Get("X-API-Key") != "sbx_tenant.sig" {
				http.Error(w, "invalid key", http.StatusUnauthorized)
				return
			}
			if r.Header.Get("Connect-Protocol-Version") != "1" {
				http.Error(w, "missing connect header", http.StatusBadRequest)
				return
			}
			var body map[string]any
			_ = json.NewDecoder(r.Body).Decode(&body)
			if body["query"] == "BIG" {
				_, _ = w.Write([]byte(strings.Repeat("x", client.MaxResponseBytes+500)))
				return
			}
			if body["query"] == "RATE" {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			_, _ = w.Write([]byte(`{"rows":[{"id":1}]}`))
		case "/api/frontedge/deploy-zip":
			if err := r.ParseMultipartForm(4 << 20); err != nil {
				http.Error(w, err.Error(), http.StatusBadRequest)
				return
			}
			f, _, err := r.FormFile("file")
			if err != nil {
				http.Error(w, "missing file", http.StatusBadRequest)
				return
			}
			defer f.Close()
			data, _ := io.ReadAll(f)
			_, _ = w.Write([]byte(`{"project":"` + r.FormValue("project_name") + `","bytes":` + string(rune('0'+len(data))) + `}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer gwSrv.Close()

	var docHits atomic.Int32
	docsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		docHits.Add(1)
		if r.URL.Path == "/ts-docs.md" {
			_, _ = w.Write([]byte("# ArcOps TS SDK"))
			return
		}
		http.NotFound(w, r)
	}))
	defer docsSrv.Close()

	mcpSrv := mcp.NewServer(&mcp.Implementation{Name: "arcops-mcp", Version: "1.0.0"}, nil)
	tools.RegisterAll(mcpSrv, client.NewGateway(gwSrv.URL), docs.NewFetcher(docsSrv.URL))
	streamH := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server { return mcpSrv }, &mcp.StreamableHTTPOptions{Stateless: true})
	httpSrv := httptest.NewServer(authctx.Middleware(streamH))
	defer httpSrv.Close()

	callMCP := func(apiKey, toolName string, args map[string]any) *mcp.CallToolResult {
		t.Helper()
		hc := &http.Client{Transport: headerRT{apiKey: apiKey, base: http.DefaultTransport}}
		c := mcp.NewClient(&mcp.Implementation{Name: "it", Version: "1.0.0"}, nil)
		cs, err := c.Connect(context.Background(), &mcp.StreamableClientTransport{
			Endpoint:   httpSrv.URL,
			HTTPClient: hc,
		}, nil)
		if err != nil {
			t.Fatalf("connect: %v", err)
		}
		defer cs.Close()
		res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: toolName, Arguments: args})
		if err != nil {
			t.Fatalf("CallTool %s: %v", toolName, err)
		}
		return res
	}

	// 1. Missing key fails fast without hitting gateway
	before := hits.Load()
	res := callMCP("", "arcops_db_query", map[string]any{"query": "SELECT 1"})
	if !res.IsError {
		t.Fatalf("expected error when API key is missing")
	}
	if hits.Load() != before {
		t.Fatalf("expected gateway NOT to be called when key is missing")
	}

	// 2. Valid key forwards X-API-Key & Connect-Protocol-Version
	res = callMCP("sbx_tenant.sig", "arcops_db_query", map[string]any{"query": "SELECT 1"})
	if res.IsError {
		t.Fatalf("unexpected tool error: %+v", res.Content)
	}

	// 3. Large response truncated at 32 KiB
	res = callMCP("sbx_tenant.sig", "arcops_db_query", map[string]any{"query": "BIG"})
	txt := res.Content[0].(*mcp.TextContent).Text
	if !strings.Contains(txt, "truncated at 32 KiB") {
		t.Fatalf("expected truncation notice, got len=%d", len(txt))
	}

	// 4. Upstream 429 surfaced as IsError
	res = callMCP("sbx_tenant.sig", "arcops_db_query", map[string]any{"query": "RATE"})
	if !res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "HTTP 429") {
		t.Fatalf("expected HTTP 429 tool error, got %+v", res)
	}

	// 5. Docs fetch + caching + unknown topic error
	res = callMCP("", "arcops_get_docs", map[string]any{"topic": "ts"})
	if res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "# ArcOps TS SDK") {
		t.Fatalf("unexpected docs result: %+v", res)
	}
	_ = callMCP("", "arcops_get_docs", map[string]any{"topic": "ts"})
	if docHits.Load() != 1 {
		t.Fatalf("expected cached docs (1 fetch), got %d", docHits.Load())
	}
	res = callMCP("", "arcops_get_docs", map[string]any{"topic": "nope"})
	if !res.IsError {
		t.Fatalf("expected error on unknown docs topic")
	}

	// 6. Deploy zip multipart encoding
	b64 := base64.StdEncoding.EncodeToString([]byte("PK123"))
	res = callMCP("sbx_tenant.sig", "arcops_deploy_zip", map[string]any{
		"project_name": "demo-app",
		"zip_base64":   b64,
	})
	if res.IsError || !strings.Contains(res.Content[0].(*mcp.TextContent).Text, "demo-app") {
		t.Fatalf("unexpected deploy result: %+v", res)
	}
}

func TestIngressRateLimiter(t *testing.T) {
	lim := ratelimit.New(1, 2)
	h := lim.Middleware(1024, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	for i := 0; i < 2; i++ {
		rec := httptest.NewRecorder()
		req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
		req.Header.Set("X-API-Key", "sbx_same.key")
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("req %d: expected 200, got %d", i, rec.Code)
		}
	}
	rec := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	req.Header.Set("X-API-Key", "sbx_same.key")
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on 3rd burst req, got %d", rec.Code)
	}
	if rec.Header().Get("Retry-After") != "1" {
		t.Fatalf("expected Retry-After: 1 header")
	}
}

type headerRT struct {
	apiKey string
	base   http.RoundTripper
}

func (h headerRT) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	if h.apiKey != "" {
		r.Header.Set("X-API-Key", h.apiKey)
	}
	return h.base.RoundTrip(r)
}

