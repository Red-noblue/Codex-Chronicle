// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/activity"
	copypkg "codex-chronicle.local/internal/copy"
	"codex-chronicle.local/internal/domain"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"time"
)

func (s *Server) scanTaskHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	task := s.tasks.StartInventory(root)
	writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "task": task})
}

type copyPreviewRequest struct {
	SourceRoot                   string             `json:"source_root,omitempty"`
	DestinationRoot              string             `json:"destination_root"`
	ChunkBytes                   int64              `json:"chunk_bytes,omitempty"`
	ExcludePaths                 []string           `json:"exclude_paths,omitempty"`
	AllowUnavailableProcessProbe bool               `json:"allow_unavailable_process_probe,omitempty"`
	Marker                       copypkg.MarkerSpec `json:"marker,omitempty"`
}

type copyVerifyRequest struct {
	Root string `json:"root"`
}

// copyHandler 提供稳定副本的只读计划和异步验证入口；源 .codex 永远不在此接口写入。
func (s *Server) copyHandler(writer http.ResponseWriter, request *http.Request) {
	if request.URL.Path != "/api/v1/copies" {
		writeError(writer, http.StatusNotFound, "副本入口路径无效")
		return
	}
	if request.Method == http.MethodGet {
		root := s.currentRoot()
		s.setCopyPlanRoot(root)
		available := strings.EqualFold(filepath.Base(filepath.Clean(root)), ".codex")
		preparedTasks := []copypkg.TaskSnapshot{}
		if s.copyTasks != nil {
			for _, task := range s.copyTasks.ListPrepared() {
				if task.SourceRoot == root {
					preparedTasks = append(preparedTasks, task)
				}
			}
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "available": available, "source_root": root, "task_api": "/api/v1/copies/", "prepared_tasks": preparedTasks})
		return
	}
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET 或 POST")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 128<<10)
	var input copyPreviewRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "稳定副本预览请求不是有效 JSON")
		return
	}
	root := s.currentRoot()
	s.setCopyPlanRoot(root)
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置 .codex 扫描根目录")
		return
	}
	if !strings.EqualFold(filepath.Base(filepath.Clean(root)), ".codex") {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": "稳定副本制作要求当前工作区根目录名为 .codex"})
		return
	}
	if strings.TrimSpace(input.SourceRoot) != "" && !samePath(root, input.SourceRoot) {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": "稳定副本源目录必须是当前工作区 .codex 根目录"})
		return
	}
	if strings.TrimSpace(input.DestinationRoot) == "" {
		writeError(writer, http.StatusBadRequest, "必须提供副本目标目录")
		return
	}
	var activityOptions *activity.Options
	if s.lifecycle != nil && s.lifecycle.ActivityOptions != nil {
		options := *s.lifecycle.ActivityOptions
		activityOptions = &options
	}
	if err := s.validateWorkspaceDestination(input.DestinationRoot); err != nil {
		scopeError(writer, "workspace_mismatch", err.Error())
		return
	}
	task := s.copyTasks.StartPrepare(copypkg.CopyRequest{SourceRoot: root, DestinationRoot: input.DestinationRoot, ChunkBytes: input.ChunkBytes, Marker: input.Marker, ExcludePaths: input.ExcludePaths, AllowUnavailableProcessProbe: input.AllowUnavailableProcessProbe, ActivityOptions: activityOptions})
	writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "source_read_only": true, "blocked": false, "task": task})
}

type liveCopyRequest struct {
	SourceRoot      string   `json:"source_root,omitempty"`
	DestinationRoot string   `json:"destination_root"`
	ExcludePaths    []string `json:"exclude_paths,omitempty"`
}

// liveCopyHandler 提供 Codex 运行期间的资产级活动副本入口；它不会把活动 writer 当成全局错误。
func (s *Server) liveCopyHandler(writer http.ResponseWriter, request *http.Request) {
	if s.liveCopyTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "活动副本任务管理器未初始化")
		return
	}
	if request.URL.Path != "/api/v1/live-copies" {
		writeError(writer, http.StatusNotFound, "活动副本入口路径无效")
		return
	}
	if request.Method == http.MethodGet {
		root := s.currentRoot()
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "available": strings.EqualFold(filepath.Base(filepath.Clean(root)), ".codex"), "mode": copypkg.LiveBestEffort, "source_root": root, "task_api": "/api/v1/live-copies/"})
		return
	}
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET 或 POST")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 128<<10)
	var input liveCopyRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "活动副本请求不是有效 JSON")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" || !strings.EqualFold(filepath.Base(filepath.Clean(root)), ".codex") {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "活动副本要求当前工作区根目录名为 .codex"})
		return
	}
	if strings.TrimSpace(input.SourceRoot) != "" && !samePath(root, input.SourceRoot) {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "活动副本源目录必须是当前工作区 .codex 根目录"})
		return
	}
	if strings.TrimSpace(input.DestinationRoot) == "" {
		writeError(writer, http.StatusBadRequest, "必须提供活动副本目标目录")
		return
	}
	var activityOptions *activity.Options
	if s.lifecycle != nil && s.lifecycle.ActivityOptions != nil {
		options := *s.lifecycle.ActivityOptions
		activityOptions = &options
	}
	if err := s.validateWorkspaceDestination(input.DestinationRoot); err != nil {
		scopeError(writer, "workspace_mismatch", err.Error())
		return
	}
	task := s.liveCopyTasks.StartPrepare(copypkg.LiveSnapshotRequest{SourceRoot: root, DestinationRoot: input.DestinationRoot, ExcludePaths: input.ExcludePaths, ActivityOptions: activityOptions})
	writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "source_read_only": true, "blocked": false, "mode": copypkg.LiveBestEffort, "task": task})
}

// liveCopyTaskHandler 读取、取消和确认活动副本任务；活动资产会在结果中保留 queued/partial 证据。
func (s *Server) liveCopyTaskHandler(writer http.ResponseWriter, request *http.Request) {
	if s.liveCopyTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "活动副本任务管理器未初始化")
		return
	}
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/live-copies/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		writeError(writer, http.StatusBadRequest, "活动副本任务 ID 不能为空")
		return
	}
	id := parts[0]
	if existing, ok := s.liveCopyTasks.Get(id); !ok || existing.SourceRoot != "" && existing.SourceRoot != s.currentRoot() {
		writeError(writer, http.StatusNotFound, "当前工作区没有此任务")
		return
	}
	if len(parts) == 1 {
		if request.Method != http.MethodGet {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
			return
		}
		task, ok := s.liveCopyTasks.Get(id)
		if !ok {
			writeError(writer, http.StatusNotFound, "活动副本任务不存在")
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "mode": copypkg.LiveBestEffort, "task": task})
		return
	}
	if len(parts) != 2 || request.Method != http.MethodPost {
		writeError(writer, http.StatusBadRequest, "活动副本任务操作路径无效")
		return
	}
	switch parts[1] {
	case "cancel":
		if !s.liveCopyTasks.Cancel(id) {
			writeError(writer, http.StatusNotFound, "活动副本任务不存在")
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "source_read_only": true, "cancel_requested": true, "task_id": id})
	case "execute":
		task, err := s.liveCopyTasks.StartExecute(id, copypkg.ExecuteOptions{RegisterArtifact: s.cleanupArtifactRegistrar()})
		if err != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "mode": copypkg.LiveBestEffort, "task": task})
	default:
		writeError(writer, http.StatusNotFound, "未知活动副本任务操作")
	}
}

// copyTaskHandler 读取、取消和确认稳定副本任务；execute 只接受已完成的 prepare 任务。
func (s *Server) copyTaskHandler(writer http.ResponseWriter, request *http.Request) {
	if s.copyTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "副本任务管理器未初始化")
		return
	}
	s.setCopyPlanRoot(s.currentRoot())
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/copies/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		writeError(writer, http.StatusBadRequest, "副本任务 ID 不能为空")
		return
	}
	id := parts[0]
	if existing, ok := s.copyTasks.Get(id); !ok || existing.SourceRoot != "" && existing.SourceRoot != s.currentRoot() {
		writeError(writer, http.StatusNotFound, "当前工作区没有此任务")
		return
	}
	if len(parts) == 1 {
		if request.Method != http.MethodGet {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
			return
		}
		task, ok := s.copyTasks.Get(id)
		if !ok {
			writeError(writer, http.StatusNotFound, "副本任务不存在")
			return
		}
		if strings.TrimSpace(task.SourceRoot) != "" && strings.TrimSpace(s.currentRoot()) != "" && !samePath(task.SourceRoot, s.currentRoot()) {
			writeError(writer, http.StatusNotFound, "副本任务属于其他工作区")
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "task": task})
		return
	}
	if len(parts) != 2 {
		writeError(writer, http.StatusBadRequest, "副本任务操作路径无效")
		return
	}
	switch parts[1] {
	case "cancel":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		if !s.copyTasks.Cancel(id) {
			writeError(writer, http.StatusNotFound, "副本任务不存在")
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "cancel_requested": true, "task_id": id})
	case "execute":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
		var input struct {
			ChunkBytes int64 `json:"chunk_bytes,omitempty"`
		}
		if request.Body != nil && request.ContentLength != 0 {
			if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
				writeError(writer, http.StatusBadRequest, "副本执行请求不是有效 JSON")
				return
			}
		}
		prepared, exists := s.copyTasks.Get(id)
		if !exists {
			writeError(writer, http.StatusNotFound, "副本任务不存在")
			return
		}
		if strings.TrimSpace(prepared.SourceRoot) != "" && strings.TrimSpace(s.currentRoot()) != "" && !samePath(prepared.SourceRoot, s.currentRoot()) {
			writeError(writer, http.StatusNotFound, "副本任务属于其他工作区")
			return
		}
		if prepared.Plan != nil {
			if _, budgetErr := s.checkResourcesAdditional(request.Context(), 0, prepared.Plan.TotalBytes); budgetErr != nil {
				writeJSON(writer, http.StatusInsufficientStorage, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": budgetErr.Error(), "resource_budget": s.inspectResources(request.Context())})
				return
			}
		}
		task, err := s.copyTasks.StartExecute(id, copypkg.ExecuteOptions{ChunkBytes: input.ChunkBytes, RegisterArtifact: s.cleanupArtifactRegistrar()})
		if err != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "task": task})
	default:
		writeError(writer, http.StatusNotFound, "未知副本任务操作")
	}
}

func (s *Server) setCopyPlanRoot(root string) {
	if s == nil || s.copyTasks == nil || strings.TrimSpace(root) == "" {
		return
	}
	s.copyTasks.SetPlanRoot(copyPlanRootForWorkspace(root))
}

func copyPlanRootForWorkspace(root string) string {
	return filepath.Join(filepath.Dir(filepath.Clean(root)), ".codex-chronicle-copy-plans")
}

// copyVerifyHandler 在目标副本上异步执行完整 manifest 和哈希验证。
func (s *Server) copyVerifyHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
	var input copyVerifyRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil || strings.TrimSpace(input.Root) == "" {
		writeError(writer, http.StatusBadRequest, "副本验证请求必须包含 root")
		return
	}
	task := s.copyTasks.StartVerify(input.Root)
	writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "source_read_only": true, "task": task})
}

func (s *Server) taskHandler(writer http.ResponseWriter, request *http.Request) {
	if s.tasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "任务管理器未初始化")
		return
	}
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/tasks/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" {
		writeError(writer, http.StatusBadRequest, "任务 ID 不能为空")
		return
	}
	id := parts[0]
	if existing, ok := s.tasks.Get(id); !ok || existing.Root != "" && existing.Root != s.currentRoot() {
		writeError(writer, http.StatusNotFound, "当前工作区没有此任务")
		return
	}
	if len(parts) > 1 && parts[1] == "events" {
		if request.Method != http.MethodGet {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
			return
		}
		s.taskEventsHandler(writer, request, id)
		return
	}
	if len(parts) > 1 && parts[1] == "cancel" {
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		if !s.tasks.Cancel(id) {
			writeError(writer, http.StatusNotFound, "任务不存在")
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "cancel_requested": true, "task_id": id})
		return
	}
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	task, ok := s.tasks.Get(id)
	if !ok {
		writeError(writer, http.StatusNotFound, "任务不存在")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "task": task})
}

func (s *Server) taskEventsHandler(writer http.ResponseWriter, request *http.Request, id string) {
	if _, ok := s.tasks.Get(id); !ok {
		writeError(writer, http.StatusNotFound, "任务不存在")
		return
	}
	flusher, ok := writer.(http.Flusher)
	if !ok {
		writeError(writer, http.StatusInternalServerError, "当前服务器不支持 SSE")
		return
	}
	writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("X-Accel-Buffering", "no")
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		task, exists := s.tasks.Get(id)
		if !exists {
			return
		}
		data, err := json.Marshal(map[string]any{"read_only": true, "task": task})
		if err != nil {
			return
		}
		_, _ = fmt.Fprintf(writer, "event: snapshot\ndata: %s\n\n", data)
		flusher.Flush()
		if task.Status == domain.TaskCompleted || task.Status == domain.TaskFailed || task.Status == domain.TaskCancelled {
			return
		}
		select {
		case <-request.Context().Done():
			return
		case <-ticker.C:
		}
	}
}
