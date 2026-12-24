package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/arcopscloud/arcops-mcp/pkg/authctx"
	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/arcopscloud/arcops-mcp/pkg/docs"
	"github.com/arcopscloud/arcops-mcp/pkg/ratelimit"
	"github.com/arcopscloud/arcops-mcp/pkg/tools"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName      = "arcops-mcp"
	serverVersion   = "1.0.0"
	maxRequestBytes = 16 * 1024 * 1024 // 16 MiB (handles base64 of up to 10 MiB zip)
)

func envFloat(key string, fallback float64) float64 {
	if v := os.Getenv(key); v != "" {
		if f, err := strconv.ParseFloat(v, 64); err == nil && f > 0 {
			return f
		}
	}
	return fallback
}

func newHandler(gw *client.Gateway, docFetcher *docs.Fetcher, limiter *ratelimit.Limiter) http.Handler {
	mcpServer := mcp.NewServer(&mcp.Implementation{
		Name:    serverName,
		Version: serverVersion,
	}, nil)
	tools.RegisterAll(mcpServer, gw, docFetcher)

	streamHandler := mcp.NewStreamableHTTPHandler(func(_ *http.Request) *mcp.Server {
		return mcpServer
	}, &mcp.StreamableHTTPOptions{
		Stateless: true,
	})

	mux := http.NewServeMux()
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok","service":"arcops-mcp"}`))
	})

	mcpChain := limiter.Middleware(maxRequestBytes, authctx.Middleware(streamHandler))
	mux.Handle("/mcp", mcpChain)
	mux.Handle("/mcp/", mcpChain)

	return mux
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8084"
	}

	// -healthcheck flag for scratch Docker container health probes
	for _, arg := range os.Args[1:] {
		if arg == "-healthcheck" || arg == "--healthcheck" {
			c := &http.Client{Timeout: 2 * time.Second}
			resp, err := c.Get("http://127.0.0.1:" + port + "/healthz")
			if err != nil || resp.StatusCode != http.StatusOK {
				os.Exit(1)
			}
			os.Exit(0)
		}
	}

	apiBaseURL := os.Getenv("API_BASE_URL")
	if apiBaseURL == "" {
		apiBaseURL = "http://gateway:8000"
	}
	docsBaseURL := os.Getenv("DOCS_BASE_URL")
	if docsBaseURL == "" {
		docsBaseURL = "https://arcopscloud.in"
	}

	rps := envFloat("MCP_RATE_LIMIT_RPS", 60)
	burst := envFloat("MCP_RATE_LIMIT_BURST", 120)

	gw := client.NewGateway(apiBaseURL)
	docFetcher := docs.NewFetcher(docsBaseURL)
	limiter := ratelimit.New(rps, burst)

	srv := &http.Server{
		Addr:              ":" + port,
		Handler:           newHandler(gw, docFetcher, limiter),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go func() {
		log.Printf("[arcops-mcp] listening on :%s (gateway=%s, docs=%s, ingress=%.0f rps / %.0f burst)",
			port, apiBaseURL, docsBaseURL, rps, burst)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[arcops-mcp] server error: %v", err)
		}
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
	<-sigCh

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(ctx)
}

