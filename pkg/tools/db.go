package tools

import (
	"context"
	"fmt"
	"strings"

	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type dbSQLInput struct {
	Query      string   `json:"query" jsonschema:"SQL statement to execute on the tenant Postgres database"`
	Params     []string `json:"params,omitempty" jsonschema:"Optional positional parameters ($1, $2, ...)"`
	ProviderID string   `json:"provider_id,omitempty" jsonschema:"Optional DBMux provider ID (omit for default tenant Postgres)"`
}

type kvGetInput struct {
	Key        string `json:"key" jsonschema:"Key name to read from tenant Valkey/KV"`
	ProviderID string `json:"provider_id,omitempty" jsonschema:"Optional DBMux provider ID"`
}

type kvSetInput struct {
	Key        string `json:"key" jsonschema:"Key name to write in tenant Valkey/KV"`
	Value      string `json:"value" jsonschema:"String value to store"`
	TTLSeconds int64  `json:"ttl_seconds,omitempty" jsonschema:"Optional expiration TTL in seconds (0 = no expiry)"`
	ProviderID string `json:"provider_id,omitempty" jsonschema:"Optional DBMux provider ID"`
}

func registerDBTools(s *mcp.Server, gw *client.Gateway) {
	// 3. arcops_db_query
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_db_query",
		Description: "Run a read-only SQL SELECT query against the authenticated tenant Postgres database via DBMux (isolated sandbox DB when using an sbx_ key).",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Query Postgres",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dbSQLInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, nil, fmt.Errorf("query is required")
		}
		payload := map[string]any{"query": in.Query}
		if len(in.Params) > 0 {
			payload["params"] = in.Params
		}
		if in.ProviderID != "" {
			payload["provider_id"] = in.ProviderID
		}
		out, err := gw.DoConnectRPC(ctx, "/rpc/dbmux.v1.Postgres/Query", payload)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 4. arcops_db_exec
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_db_exec",
		Description: "Execute a SQL DDL/DML statement (CREATE TABLE, INSERT, UPDATE, DELETE) on the tenant Postgres database via DBMux. With an sbx_ key, this runs inside an isolated sandbox database and cannot affect production.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Execute SQL",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in dbSQLInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Query) == "" {
			return nil, nil, fmt.Errorf("query is required")
		}
		payload := map[string]any{"query": in.Query}
		if len(in.Params) > 0 {
			payload["params"] = in.Params
		}
		if in.ProviderID != "" {
			payload["provider_id"] = in.ProviderID
		}
		out, err := gw.DoConnectRPC(ctx, "/rpc/dbmux.v1.Postgres/Exec", payload)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 5. arcops_kv_get
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_kv_get",
		Description: "Get a value by key from the tenant Valkey/KV store via DBMux.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Get KV Value",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in kvGetInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Key) == "" {
			return nil, nil, fmt.Errorf("key is required")
		}
		payload := map[string]any{"key": in.Key}
		if in.ProviderID != "" {
			payload["provider_id"] = in.ProviderID
		}
		out, err := gw.DoConnectRPC(ctx, "/rpc/dbmux.v1.KV/Get", payload)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 6. arcops_kv_set
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_kv_set",
		Description: "Set a key/value pair (with optional TTL in seconds) in the tenant Valkey/KV store via DBMux (isolated with an sbx_ key).",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Set KV Value",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in kvSetInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Key) == "" {
			return nil, nil, fmt.Errorf("key is required")
		}
		payload := map[string]any{
			"key":   in.Key,
			"value": in.Value,
		}
		if in.TTLSeconds > 0 {
			payload["ttl_seconds"] = in.TTLSeconds
		}
		if in.ProviderID != "" {
			payload["provider_id"] = in.ProviderID
		}
		out, err := gw.DoConnectRPC(ctx, "/rpc/dbmux.v1.KV/Set", payload)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})
}

