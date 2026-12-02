// 中文说明：生成固定工作区的本机 MCP 配置，执行只读自检并导出不含正文和凭据的 JSON 诊断。
package api

import (
	"net/http"
	"os"

	"codex-chronicle.local/internal/mcp"
)

// SetMCPCommand 由启动入口注入稳定的已安装启动器；开发服务默认使用当前后端可执行文件。
func (s *Server) SetMCPCommand(command string) { s.mcpCommand = command }

func (s *Server) mcpIntegrationHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	view := s.currentWorkspace()
	database := ""
	if view.Archive != nil {
		database = view.Archive.Path()
	}
	switch r.URL.Path {
	case "/api/v1/integrations/mcp":
		if r.Method != http.MethodGet {
			writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
			return
		}
		command := s.mcpCommand
		if command == "" {
			command, _ = os.Executable()
		}
		config := map[string]any{"mcpServers": map[string]any{"codex-chronicle-" + view.Definition.ID: map[string]any{"command": command, "args": []string{"mcp", "--scan-root", view.Definition.Root, "--archive-db", database, "--workspace-id", view.Definition.ID}}}}
		writeJSON(w, http.StatusOK, map[string]any{"read_only": true, "workspace_id": view.Definition.ID, "workspace_name": view.Definition.Name, "root": view.Definition.Root, "archive_db": database, "config": config, "configured": command != "" && database != "" && database != ":memory:"})
	case "/api/v1/integrations/mcp/check", "/api/v1/integrations/mcp/diagnostics":
		diagnostic := r.URL.Path == "/api/v1/integrations/mcp/diagnostics"
		if diagnostic && r.Method != http.MethodGet || !diagnostic && r.Method != http.MethodPost {
			writeError(w, http.StatusMethodNotAllowed, "请求方法不支持")
			return
		}
		result := mcp.Check(r.Context(), view.Definition.Root, database, s.version, view.Definition.ID)
		if diagnostic {
			w.Header().Set("Content-Disposition", `attachment; filename="Codex-Chronicle-MCP-diagnostics.json"`)
			w.Header().Set("X-Content-Type-Options", "nosniff")
		}
		writeJSON(w, http.StatusOK, result)
	default:
		writeError(w, http.StatusNotFound, "未找到 MCP 接口")
	}
}
