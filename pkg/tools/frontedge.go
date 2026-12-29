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

type deployGitHubInput struct {
	Repo          string `json:"repo" jsonschema:"GitHub repository in owner/name format (e.g. octocat/my-app)"`
	RootDirectory string `json:"root_directory,omitempty" jsonschema:"Optional subdirectory containing the app (e.g. apps/web)"`
	EnvVars       string `json:"env_vars,omitempty" jsonschema:"Optional KEY=VALUE lines for build/runtime environment variables"`
	InstallationID int64 `json:"installation_id,omitempty" jsonschema:"Optional GitHub App installation ID (omit to auto-resolve your connected installation)"`
}

func registerFrontedgeTools(s *mcp.Server, gw *client.Gateway) {
	// 10. arcops_projects_list
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_projects_list",
		Description: "List deployed Frontedge projects and their live URLs for the authenticated tenant.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "List Projects",
			ReadOnlyHint:    true,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  true,
			OpenWorldHint:   boolPtr(false),
		},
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
		Annotations: &mcp.ToolAnnotations{
			Title:           "Deploy Static ZIP",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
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

	// 12. arcops_deploy_github
	mcp.AddTool(s, &mcp.Tool{
		Name:        "arcops_deploy_github",
		Description: "Import and deploy a connected GitHub repository (owner/name) via Frontedge. Works directly from browser-based agents (v0, Bolt, Lovable) with no base64 ZIP needed; automatically swaps sbx_ sandbox access to a clean public anon_ key on deploy.",
		Annotations: &mcp.ToolAnnotations{
			Title:           "Deploy GitHub Repo",
			ReadOnlyHint:    false,
			DestructiveHint: boolPtr(false),
			IdempotentHint:  false,
			OpenWorldHint:   boolPtr(true),
		},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, in deployGitHubInput) (*mcp.CallToolResult, any, error) {
		repo := strings.TrimSpace(in.Repo)
		if repo == "" {
			return nil, nil, fmt.Errorf("repo is required (owner/name)")
		}
		payload := map[string]any{
			"repo":   repo,
			"deploy": true,
		}
		if dir := strings.TrimSpace(in.RootDirectory); dir != "" {
			payload["root_directory"] = dir
		}
		if env := strings.TrimSpace(in.EnvVars); env != "" {
			payload["env_vars"] = env
		}
		if in.InstallationID > 0 {
			payload["installation_id"] = in.InstallationID
		}
		out, err := gw.DoJSON(ctx, http.MethodPost, "/api/projects", payload, true, nil)
		if err != nil {
			return nil, nil, err
		}
		return textResult(out), nil, nil
	})
}

