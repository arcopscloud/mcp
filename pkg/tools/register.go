package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/arcopscloud/arcops-mcp/pkg/docs"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type emptyInput struct{}

type docsInput struct {
	Topic string `json:"topic" jsonschema:"Doc topic: llms, docs, arcauth, dbmux, buckstream, frontedge, paperplane, ts, python, go, or java"`
}

func textResult(text string) *mcp.CallToolResult {
	return &mcp.CallToolResult{
		Content: []mcp.Content{
			&mcp.TextContent{Text: text},
		},
	}
}

// RegisterAll registers all 11 lean ArcOps MCP tools onto s.
func RegisterAll(s *mcp.Server, gw *client.Gateway, docFetcher *docs.Fetcher) {
	// 1. arcops_health
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_health",
		Description: "Check ArcOps gateway health and connectivity (no API key required).",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		out, err := gw.DoJSON(ctx, "GET", "/health", nil, false, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 2. arcops_get_docs
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_get_docs",
		Description: fmt.Sprintf("Fetch live ArcOps documentation markdown and its exact URL. Valid topics: %s.", strings.Join(docs.ValidTopics(), ", ")),
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in docsInput) (*mcp.CallToolResult, any, error) {
		body, url, err := docFetcher.Get(ctx, in.Topic)
		if err != nil {
			return nil, nil, err
		}
		return textResult(fmt.Sprintf("Source: %s\n\n%s", url, body)), nil, nil
	})

	registerDBTools(s, gw)
	registerStorageTools(s, gw)
	registerFrontedgeTools(s, gw)
}

