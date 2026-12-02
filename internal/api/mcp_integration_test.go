// 中文说明：验证配置绑定当前工作区、就绪检查真实调用 MCP，以及导出诊断不泄漏路径、正文或凭据。
package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestMCPIntegrationConfigCheckAndSanitizedDiagnostics(t *testing.T) {
	server, handler, _ := productivityFixture(t)
	server.SetVersion("mcp-test-version")
	server.SetMCPCommand("/fixed/desktop-launcher")
	synced := apiJSON(t, handler, http.MethodPost, "/api/v1/catalog/sync", "")
	if synced.Code != http.StatusOK {
		t.Fatal(synced.Body.String())
	}
	config := apiJSON(t, handler, http.MethodGet, "/api/v1/integrations/mcp", "")
	if config.Code != http.StatusOK || strings.Contains(config.Body.String(), "--address") {
		t.Fatalf("生成配置不正确: %d %s", config.Code, config.Body)
	}
	var configuration struct {
		Root   string `json:"root"`
		Config struct {
			Servers map[string]struct {
				Command string   `json:"command"`
				Args    []string `json:"args"`
			} `json:"mcpServers"`
		} `json:"config"`
	}
	if err := json.Unmarshal(config.Body.Bytes(), &configuration); err != nil {
		t.Fatal(err)
	}
	workspaceID := server.currentWorkspace().Definition.ID
	profile, ok := configuration.Config.Servers["codex-chronicle-"+workspaceID]
	if !ok || configuration.Root != server.currentRoot() || profile.Command != "/fixed/desktop-launcher" || len(configuration.Config.Servers) != 1 || len(profile.Args) < 2 || profile.Args[len(profile.Args)-2] != "--workspace-id" || profile.Args[len(profile.Args)-1] != workspaceID {
		t.Fatalf("配置名称和参数必须绑定同一工作区: %s", config.Body)
	}
	for _, path := range []string{"/api/v1/integrations/mcp/check", "/api/v1/integrations/mcp/diagnostics"} {
		method := http.MethodPost
		if strings.HasSuffix(path, "diagnostics") {
			method = http.MethodGet
		}
		response := apiJSON(t, handler, method, path, "")
		var result struct {
			Ready       bool     `json:"ready"`
			Protocols   []string `json:"protocols"`
			Tools       []string `json:"tools"`
			WorkspaceID string   `json:"workspace_id"`
		}
		if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.Ready || len(result.Protocols) != 2 || len(result.Tools) != 4 || result.WorkspaceID != server.currentWorkspace().Definition.ID {
			t.Fatalf("自检失败: %d %s", response.Code, response.Body)
		}
		for _, private := range []string{server.currentRoot(), server.currentWorkspace().Archive.Path(), "导出需要验证的用户问题", "archive.db", "control_token", "Bearer"} {
			if strings.Contains(response.Body.String(), private) {
				t.Fatalf("诊断泄漏隐私字段: %s", private)
			}
		}
		if strings.HasSuffix(path, "diagnostics") && response.Header().Get("Content-Disposition") == "" {
			t.Fatal("诊断缺少下载文件名")
		}
	}
}

func TestMCPIntegrationDoesNotCreateUnscannedCatalog(t *testing.T) {
	_, handler, _ := productivityFixture(t)
	response := apiJSON(t, handler, http.MethodPost, "/api/v1/integrations/mcp/check", "")
	var result struct {
		Ready bool   `json:"ready"`
		Error string `json:"error"`
	}
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Ready || result.Error == "" {
		t.Fatalf("未扫描目录不应报就绪: %s", response.Body)
	}
	wrong := apiJSON(t, handler, http.MethodGet, "/api/v1/integrations/mcp/check", "")
	if wrong.Code != http.StatusMethodNotAllowed {
		t.Fatal("错误方法未拒绝")
	}
}
