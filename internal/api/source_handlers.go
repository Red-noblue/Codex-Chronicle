// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/catalog"
	copypkg "codex-chronicle.local/internal/copy"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
)

func (s *Server) sourceRangeHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	start, err := parseNonNegativeInt(request.URL.Query().Get("start"), "start")
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	length, err := parseNonNegativeInt(request.URL.Query().Get("length"), "length")
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	path, err := application.ResolveReadOnlyPath(root, request.URL.Query().Get("path"))
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	before, beforeErr := os.Lstat(path)
	if beforeErr != nil {
		writeError(writer, http.StatusBadRequest, beforeErr.Error())
		return
	}
	chunk, err := catalog.ReadRange(request.Context(), path, start, length, catalog.DefaultMaxReadBytes)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	after, afterErr := os.Lstat(path)
	changed := afterErr != nil || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) || !os.SameFile(before, after)
	writer.Header().Set("X-Codex-Chronicle-Mode", copypkg.LiveRead)
	writer.Header().Set("X-Codex-Chronicle-Read-Only", "true")
	writer.Header().Set("X-Codex-Chronicle-Source-Changed", strconv.FormatBool(changed))
	if afterErr == nil {
		writer.Header().Set("X-Codex-Chronicle-Source-Size", strconv.FormatInt(after.Size(), 10))
	}
	writer.Header().Set("Content-Type", "application/octet-stream")
	writer.Header().Set("Content-Length", strconv.Itoa(len(chunk)))
	writer.WriteHeader(http.StatusOK)
	_, _ = writer.Write(chunk)
}

func (s *Server) catalogSyncHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	if _, budgetErr := s.checkResources(request.Context()); budgetErr != nil {
		writeJSON(writer, http.StatusInsufficientStorage, map[string]any{"read_only": true, "blocked": true, "error": budgetErr.Error(), "budget": s.inspectResources(request.Context())})
		return
	}
	workspace := s.currentWorkspace()
	root := workspace.Definition.Root
	archive := workspace.Archive
	if archive == nil {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置独立 archive.db")
		return
	}
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	report, err := s.scanner.Scan(request.Context(), root)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	result, err := archive.SyncInventory(request.Context(), report)
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"inventory": report,
		"sync":      result,
	})
}

func parseNonNegativeInt(value, name string) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return 0, fmt.Errorf("缺少 %s", name)
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("%s 必须是非负整数", name)
	}
	return parsed, nil
}

func writeError(writer http.ResponseWriter, status int, message string) {
	writeJSON(writer, status, map[string]any{
		"error":     message,
		"read_only": true,
	})
}

func writeJSON(writer http.ResponseWriter, status int, value any) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}
