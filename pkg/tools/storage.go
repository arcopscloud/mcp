package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func absolutizeStorageURLs(raw, publicBaseURL string) string {
	var parsed map[string]any
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return raw
	}
	changed := false
	base := strings.TrimRight(publicBaseURL, "/")
	for _, field := range []string{"upload_url", "url"} {
		v, ok := parsed[field].(string)
		if !ok || !strings.HasPrefix(v, "/") {
			continue
		}
		if strings.HasPrefix(v, "/api/storage/") {
			parsed[field] = base + v
		} else {
			parsed[field] = base + "/api/storage" + v
		}
		changed = true
	}
	if !changed {
		return raw
	}
	out, err := json.Marshal(parsed)
	if err != nil {
		return raw
	}
	return string(out)
}

type storageListInput struct {
	Prefix string `json:"prefix,omitempty" jsonschema:"Optional object key prefix filter"`
}

type storageUploadIntentInput struct {
	Filename    string `json:"filename" jsonschema:"Target file name (e.g. avatar.png)"`
	ContentType string `json:"content_type,omitempty" jsonschema:"MIME type (e.g. image/png)"`
	SizeBytes   int64  `json:"size_bytes" jsonschema:"File size in bytes (used to route <=5MB proxy vs >5MB direct S3 PUT)"`
}

type storageDeleteInput struct {
	Key string `json:"key" jsonschema:"Object key to delete inside the tenant storage folder"`
}

func registerStorageTools(s *mcp.Server, gw *client.Gateway) {
	// 7. arcops_storage_list
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_storage_list",
		Description: "List objects stored in the tenant's BuckStream uploads folder.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "List Storage Objects",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in storageListInput) (*mcp.CallToolResult, any, error) {
		path := "/api/storage/api/list"
		if p := strings.TrimSpace(in.Prefix); p != "" {
			path += "?prefix=" + url.QueryEscape(p)
		}
		out, err := gw.DoJSON(ctx, http.MethodGet, path, nil, true, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 8. arcops_storage_upload_intent
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_storage_upload_intent",
		Description: "Request a BuckStream upload URL (auto-routes <=5MB proxy upload vs >5MB direct S3 presigned PUT).",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Create Upload URL",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in storageUploadIntentInput) (*mcp.CallToolResult, any, error) {
		if strings.TrimSpace(in.Filename) == "" {
			return nil, nil, fmt.Errorf("filename is required")
		}
		if in.SizeBytes < 0 {
			return nil, nil, fmt.Errorf("size_bytes must be >= 0")
		}
		payload := map[string]any{
			"filename":     in.Filename,
			"content_type": in.ContentType,
			"size":         in.SizeBytes,
		}
		out, err := gw.DoJSON(ctx, http.MethodPost, "/api/storage/api/upload-intent", payload, true, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(absolutizeStorageURLs(out, gw.PublicBaseURL())), nil, nil
	})

	// 9. arcops_storage_delete
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_storage_delete",
		Description: "Delete an object from the tenant's BuckStream uploads folder.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Delete Storage Object",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(true),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in storageDeleteInput) (*mcp.CallToolResult, any, error) {
		key := strings.TrimSpace(in.Key)
		if key == "" {
			return nil, nil, fmt.Errorf("key is required")
		}
		path := "/api/storage/api/delete?key=" + url.QueryEscape(key)
		out, err := gw.DoJSON(ctx, http.MethodDelete, path, nil, true, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})
}

