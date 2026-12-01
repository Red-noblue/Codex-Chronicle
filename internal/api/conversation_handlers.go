// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/compat"
	copypkg "codex-chronicle.local/internal/copy"
	"codex-chronicle.local/internal/domain"
	projectpkg "codex-chronicle.local/internal/project"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

func (s *Server) conversationsHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	conversationFilter, filterErr := parseConversationFilter(request.URL.Query(), "")
	if filterErr != nil {
		writeError(writer, http.StatusBadRequest, filterErr.Error())
		return
	}
	fileSizes := fileSizeMap(report.report.Files)
	annotationIDs, annotationErr := s.annotationFilterIDs(request.Context(), report.report.Root, report.report.Conversations, conversationFilter)
	if annotationErr != nil {
		writeError(writer, http.StatusServiceUnavailable, annotationErr.Error())
		return
	}
	items := make([]domain.ConversationSummary, 0, len(report.report.Conversations))
	for _, conversation := range report.report.Conversations {
		if !annotationIDs[conversation.ID] || !conversationMatchesFilter(conversation, conversationFilter, fileSizes) {
			continue
		}
		items = append(items, conversation)
	}
	items = conversationListItems(items)
	allCount := len(items)
	offset, limit, _, pageErr := parsePage(request)
	if pageErr != nil {
		writeError(writer, http.StatusBadRequest, pageErr.Error())
		return
	}
	items = pageConversations(items, offset, limit)
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only":       true,
		"mode":            copypkg.LiveRead,
		"root":            report.report.Root,
		"generated_at":    report.report.GeneratedAt,
		"snapshot_status": report.snapshot.Metadata.Status,
		"stale":           report.snapshot.Metadata.Stale,
		"items":           items,
		"total":           allCount,
		"offset":          offset,
		"limit":           limit,
	})
}

func (s *Server) conversationDetailHandler(writer http.ResponseWriter, request *http.Request) {
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/conversations/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 2 && parts[1] == "annotation" {
		s.conversationAnnotationHandler(writer, request, parts[0])
		return
	}
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	if len(parts) == 2 && parts[1] == "asset-graph" {
		s.conversationAssetGraphHandler(writer, request, parts[0])
		return
	}
	if len(parts) >= 2 && parts[1] == "reader" {
		if len(parts) == 2 {
			s.conversationReaderHandler(writer, request, parts[0], false)
			return
		}
		if len(parts) == 3 && parts[2] == "search" {
			s.conversationReaderHandler(writer, request, parts[0], true)
			return
		}
		writeError(writer, http.StatusBadRequest, "阅读路径无效")
		return
	}
	if len(parts) == 2 && parts[1] == "events" {
		s.conversationEventsHandler(writer, request, parts[0])
		return
	}
	if len(parts) == 2 && parts[1] == "summary" {
		s.conversationSummaryHandler(writer, request, parts[0])
		return
	}
	if len(parts) == 2 && parts[1] == "project" {
		s.conversationProjectHandler(writer, request, parts[0])
		return
	}
	if len(parts) != 1 {
		writeError(writer, http.StatusBadRequest, "对话路径无效")
		return
	}
	encodedID := parts[0]
	conversationID, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(conversationID) == "" {
		writeError(writer, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	lightweight := strings.EqualFold(strings.TrimSpace(request.URL.Query().Get("graph")), "none")
	var report reportResult
	var reportErr reportError
	if lightweight {
		report, reportErr = s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	} else {
		report, reportErr = s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{IncludeAssetGraphs: true}, true)
	}
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	for _, conversation := range report.report.Conversations {
		if conversation.ID != conversationID {
			continue
		}
		if lightweight {
			conversation.AssetGraph = nil
		}
		assetPaths := append([]string{}, conversation.RolloutPaths...)
		assetPaths = append(assetPaths, conversation.RelatedAssetPaths...)
		files := make([]domain.FileInventory, 0, len(assetPaths))
		paths := make(map[string]struct{}, len(assetPaths))
		for _, path := range assetPaths {
			paths[path] = struct{}{}
		}
		for _, file := range report.report.Files {
			if _, ok := paths[file.RelativePath]; ok {
				files = append(files, file)
			}
		}
		if strings.EqualFold(strings.TrimSpace(request.URL.Query().Get("files")), "summary") {
			files = fileListItems(files)
		}
		if lightweight || strings.EqualFold(strings.TrimSpace(request.URL.Query().Get("conversation")), "summary") {
			conversation = conversationListItems([]domain.ConversationSummary{conversation})[0]
		}
		writeJSON(writer, http.StatusOK, map[string]any{
			"read_only": true, "mode": copypkg.LiveRead, "snapshot_status": report.snapshot.Metadata.Status, "stale": report.snapshot.Metadata.Stale, "conversation": conversation, "files": files,
		})
		return
	}
	writeError(writer, http.StatusNotFound, "未找到该对话")
}

// conversationAssetGraphHandler 按页返回 canonical 资产图；它只读扫描源目录，不改变图哈希和完整性判断。
func (s *Server) conversationAssetGraphHandler(writer http.ResponseWriter, request *http.Request, encodedID string) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	conversationID, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(conversationID) == "" {
		writeError(writer, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	var conversation *domain.ConversationSummary
	for index := range report.report.Conversations {
		if report.report.Conversations[index].ID == conversationID {
			conversation = &report.report.Conversations[index]
			break
		}
	}
	if conversation == nil {
		writeError(writer, http.StatusNotFound, "未找到该对话的资产图")
		return
	}
	fullGraph := application.BuildConversationAssetGraph(report.report.Root, report.report.Files, *conversation)
	nodeOffset, edgeOffset, limit, pageErr := parseAssetGraphPage(request)
	if pageErr != nil {
		writeError(writer, http.StatusBadRequest, pageErr.Error())
		return
	}
	graph := pageAssetGraph(fullGraph, nodeOffset, edgeOffset, limit)
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only":       true,
		"conversation_id": conversationID,
		"asset_graph":     graph,
		"node_total":      len(fullGraph.Nodes),
		"node_offset":     nodeOffset,
		"node_limit":      limit,
		"node_has_more":   nodeOffset+len(graph.Nodes) < len(fullGraph.Nodes),
		"edge_total":      len(fullGraph.Edges),
		"edge_offset":     edgeOffset,
		"edge_limit":      limit,
		"edge_has_more":   edgeOffset+len(graph.Edges) < len(fullGraph.Edges),
		"has_more":        nodeOffset+len(graph.Nodes) < len(fullGraph.Nodes) || edgeOffset+len(graph.Edges) < len(fullGraph.Edges),
	})
}

// conversationSummaryHandler 按需生成单个对话摘要；结果不写入源目录或 archive.db。
func (s *Server) conversationSummaryHandler(writer http.ResponseWriter, request *http.Request, encodedID string) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	conversationID, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(conversationID) == "" {
		writeError(writer, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	providerID := strings.TrimSpace(request.URL.Query().Get("provider"))
	maxEvents, parseErr := parseOptionalPositiveInt(request.URL.Query().Get("max_events"), 8, 50)
	if parseErr != nil {
		writeError(writer, http.StatusBadRequest, "max_events 参数无效")
		return
	}
	maxChars, parseErr := parseOptionalPositiveInt(request.URL.Query().Get("max_chars"), 1800, 12000)
	if parseErr != nil {
		writeError(writer, http.StatusBadRequest, "max_chars 参数无效")
		return
	}
	if s.summaryTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "摘要任务管理器未初始化")
		return
	}
	result, err := s.summaryTasks.GenerateNow(request.Context(), root, conversationID, providerID, maxEvents, maxChars)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "未找到指定对话") {
			status = http.StatusNotFound
		}
		writeError(writer, status, err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "persisted": false, "result": result})
}

// conversationProjectHandler 按需读取对话工作目录的项目元数据；不会读取或保存项目正文。
func (s *Server) conversationProjectHandler(writer http.ResponseWriter, request *http.Request, encodedID string) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	conversationID, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(conversationID) == "" {
		writeError(writer, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	reportResult, reportErr := s.readOnlyReportWithoutGraphs(request)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	var conversation *domain.ConversationSummary
	for index := range reportResult.report.Conversations {
		if reportResult.report.Conversations[index].ID == conversationID {
			conversation = &reportResult.report.Conversations[index]
			break
		}
	}
	if conversation == nil {
		writeError(writer, http.StatusNotFound, "未找到该对话")
		return
	}
	maxFiles, parseErr := parseOptionalPositiveInt(request.URL.Query().Get("max_files"), projectpkg.DefaultMaxFiles, 100000)
	if parseErr != nil {
		writeError(writer, http.StatusBadRequest, "max_files 参数无效")
		return
	}
	maxBytes, parseErr := parseOptionalInt64(request.URL.Query().Get("max_bytes"), projectpkg.DefaultMaxBytes)
	if parseErr != nil {
		writeError(writer, http.StatusBadRequest, "max_bytes 参数无效")
		return
	}
	projectReport, scanErr := projectpkg.Scan(request.Context(), conversation.ID, conversation.CWD, projectpkg.Options{MaxFiles: maxFiles, MaxBytes: maxBytes})
	if scanErr != nil {
		if errors.Is(scanErr, context.Canceled) {
			writeError(writer, http.StatusRequestTimeout, "项目扫描已取消")
			return
		}
		writeError(writer, http.StatusInternalServerError, scanErr.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "project": projectReport})
}

type summaryBatchRequest struct {
	ConversationIDs []string `json:"conversation_ids"`
	ProviderID      string   `json:"provider_id,omitempty"`
	MaxEvents       int      `json:"max_events,omitempty"`
	MaxChars        int      `json:"max_chars,omitempty"`
}

// summariesHandler 创建批量摘要任务；任务只保留在当前 daemon 内存中。
func (s *Server) summariesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	if s.summaryTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "摘要任务管理器未初始化")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input summaryBatchRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "批量摘要请求不是有效 JSON")
		return
	}
	task, err := s.summaryTasks.Start(root, input.ConversationIDs, input.ProviderID, input.MaxEvents, input.MaxChars)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "persisted": false, "task": task})
}

// summaryTaskHandler 返回批量摘要任务、SSE 进度或取消请求。
func (s *Server) summaryTaskHandler(writer http.ResponseWriter, request *http.Request) {
	if s.summaryTasks == nil {
		writeError(writer, http.StatusServiceUnavailable, "摘要任务管理器未初始化")
		return
	}
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/summaries/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) == 0 || strings.TrimSpace(parts[0]) == "" || strings.ContainsAny(parts[0], `/\\.`) {
		writeError(writer, http.StatusBadRequest, "摘要任务 ID 无效")
		return
	}
	id := parts[0]
	if existing, ok := s.summaryTasks.Get(id); !ok || existing.Root != "" && existing.Root != s.currentRoot() {
		writeError(writer, http.StatusNotFound, "当前工作区没有此任务")
		return
	}
	if len(parts) > 1 && parts[1] == "events" {
		if request.Method != http.MethodGet {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
			return
		}
		s.summaryTaskEventsHandler(writer, request, id)
		return
	}
	if len(parts) > 1 && parts[1] == "cancel" {
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		if !s.summaryTasks.Cancel(id) {
			writeError(writer, http.StatusNotFound, "摘要任务不存在")
			return
		}
		writeJSON(writer, http.StatusAccepted, map[string]any{"read_only": true, "cancel_requested": true, "task_id": id})
		return
	}
	if len(parts) != 1 || request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	task, ok := s.summaryTasks.Get(id)
	if !ok {
		writeError(writer, http.StatusNotFound, "摘要任务不存在")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "persisted": false, "task": task})
}

func (s *Server) summaryTaskEventsHandler(writer http.ResponseWriter, request *http.Request, id string) {
	if _, ok := s.summaryTasks.Get(id); !ok {
		writeError(writer, http.StatusNotFound, "摘要任务不存在")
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
		task, exists := s.summaryTasks.Get(id)
		if !exists {
			return
		}
		data, err := json.Marshal(map[string]any{"read_only": true, "persisted": false, "task": task})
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

// conversationEventsHandler 返回一个逻辑对话的事件窗口；正文仍可通过原始字节范围按需展开。
func (s *Server) conversationEventsHandler(writer http.ResponseWriter, request *http.Request, encodedID string) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	conversationID, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(conversationID) == "" {
		writeError(writer, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	var conversation *domain.ConversationSummary
	for index := range report.report.Conversations {
		if report.report.Conversations[index].ID == conversationID {
			conversation = &report.report.Conversations[index]
			break
		}
	}
	if conversation == nil {
		writeError(writer, http.StatusNotFound, "未找到该对话")
		return
	}
	offset, limit, _, pageErr := parsePage(request)
	if pageErr != nil {
		writeError(writer, http.StatusBadRequest, pageErr.Error())
		return
	}
	if limit > 500 {
		limit = 500
	}
	items := make([]domain.ConversationEvent, 0, limit)
	total := 0
	readErrors := make([]string, 0)
	pendingLines := uint64(0)
	invalidJSONLines := uint64(0)
	sourceChanged := false
	for _, relative := range conversation.RolloutPaths {
		path, resolveErr := application.ResolveReadOnlyPath(report.report.Root, relative)
		if resolveErr != nil {
			readErrors = append(readErrors, relative+": "+resolveErr.Error())
			continue
		}
		remainingOffset := offset - total
		if remainingOffset < 0 {
			remainingOffset = 0
		}
		remainingLimit := limit - len(items)
		if remainingLimit <= 0 {
			remainingLimit = 1
		}
		before, beforeErr := os.Lstat(path)
		fileItems, fileTotal, scan, readErr := compat.ReadRolloutEventsPath(request.Context(), path, remainingOffset, remainingLimit)
		if readErr != nil {
			readErrors = append(readErrors, relative+": "+readErr.Error())
			continue
		}
		pendingLines += scan.PendingLines
		invalidJSONLines += scan.InvalidJSONLines
		if after, afterErr := os.Lstat(path); beforeErr != nil || afterErr != nil || !os.SameFile(before, after) || before.Size() != after.Size() || !before.ModTime().Equal(after.ModTime()) {
			sourceChanged = true
		}
		total += fileTotal
		if len(items) < limit {
			items = append(items, fileItems...)
		}
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": true, "mode": copypkg.LiveRead, "conversation_id": conversationID, "items": items,
		"total": total, "offset": offset, "limit": limit, "errors": readErrors,
		"pending_jsonl_lines": pendingLines, "invalid_json_lines": invalidJSONLines, "source_changed_during_read": sourceChanged,
		"snapshot_status": report.snapshot.Metadata.Status, "stale": report.snapshot.Metadata.Stale,
	})
}
