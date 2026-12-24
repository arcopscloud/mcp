package tools

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/arcopscloud/arcops-mcp/pkg/client"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const maxZipBytes = 10 * 1024 * 1024 // 10 MiB decoded

type deployZipInput struct {
	ProjectName string `json:"project_name" jsonschema:"Project slug/name (e.g. my-landing-page)"`
	ZipBase64   string `json:"zip_base64" jsonschema:"Base64-encoded ZIP archive of the static build output (max 10 MiB decoded)"`
}

func registerFrontedgeTools(s *mcp.Server, gw *client.Gateway) {
	// 10. arcops_projects_list
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_projects_list",
		Description: "List deployed Frontedge projects and their live URLs for the authenticated tenant.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, _ emptyInput) (*mcp.CallToolResult, any, error) {
		out, err := gw.DoJSON(ctx, http.MethodGet, "/api/projects", nil, true, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})

	// 11. arcops_deploy_zip
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_deploy_zip",
		Description: "Deploy a base64-encoded static site ZIP bundle directly to Frontedge Edge CDN and return its live HTTPS URL.",
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deployZipInput) (*mcp.CallToolResult, any, error) {
		encoded := strings.TrimSpace(in.ZipBase64)
		if encoded == "" {
			return nil, nil, fmt.Errorf("zip_base64 is required")
		}
		raw, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return nil, nil, fmt.Errorf("invalid zip_base64: %w", err)
		}
		if len(raw) == 0 {
			return nil, nil, fmt.Errorf("zip_base64 decoded to empty archive")
		}
		if len(raw) > maxZipBytes {
			return nil, nil, fmt.Errorf("decoded zip exceeds 10 MiB limit (%d bytes)", len(raw))
		}
		out, err := gw.DeployZip(ctx, strings.TrimSpace(in.ProjectName), raw)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})
}

