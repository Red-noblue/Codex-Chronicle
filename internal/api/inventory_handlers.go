// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/compat"
	copypkg "codex-chronicle.local/internal/copy"
	"codex-chronicle.local/internal/domain"
	maintenancepkg "codex-chronicle.local/internal/maintenance"
	"net/http"
	"strings"
)

func (s *Server) inventoryHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	workspace := s.currentWorkspace()
	root := workspace.Definition.Root
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	refreshRequested, refreshErr := parseOptionalBool(request.URL.Query().Get("refresh"))
	if refreshErr != nil {
		writeError(writer, http.StatusBadRequest, "refresh 参数必须是 true 或 false")
		return
	}
	var snapshot application.InventorySnapshot
	if refreshRequested {
		task := s.tasks.StartInventoryWithOptions(root, application.ScanOptions{})
		current, found, err := s.tasks.Snapshot(request.Context(), root, true)
		if err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
		if !found {
			writeJSON(writer, http.StatusAccepted, map[string]any{
				"read_only": true, "root": root, "snapshot_status": "missing", "stale": false,
				"refresh_requested": true, "scan_task_id": task.ID, "task": task,
			})
			return
		}
		snapshot = current
		snapshot.Metadata.RefreshRequested = true
		snapshot.Metadata.ScanTaskID = task.ID
	} else {
		result, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
		if reportErr.status != 0 {
			writeError(writer, reportErr.status, reportErr.message)
			return
		}
		snapshot = result.snapshot
	}
	report := snapshot.Report
	analytics := application.BuildAnalytics(report)
	adapter := compat.ResolveInventory(report, s.registry)
	maintenanceSource := report
	allFileSizes := fileSizeMap(report.Files)
	report.Files = filterFiles(report.Files, request.URL.Query().Get("q"), request.URL.Query().Get("status"))
	fileTotal := len(report.Files)
	conversationTotal := len(report.Conversations)
	conversationFilter, filterErr := parseConversationFilter(request.URL.Query(), "conversation_")
	if filterErr != nil {
		writeError(writer, http.StatusBadRequest, filterErr.Error())
		return
	}
	filteredConversations := make([]domain.ConversationSummary, 0, conversationTotal)
	annotationIDs, annotationErr := s.annotationFilterIDs(request.Context(), report.Root, report.Conversations, conversationFilter)
	if annotationErr != nil {
		writeError(writer, http.StatusServiceUnavailable, annotationErr.Error())
		return
	}
	for _, conversation := range report.Conversations {
		if annotationIDs[conversation.ID] && conversationMatchesFilter(conversation, conversationFilter, allFileSizes) {
			filteredConversations = append(filteredConversations, conversation)
		}
	}
	filteredConversations = conversationListItems(filteredConversations)
	conversationTotal = len(filteredConversations)
	offset, limit, paged, pageErr := parsePage(request)
	if pageErr != nil {
		writeError(writer, http.StatusBadRequest, pageErr.Error())
		return
	}
	var maintenance maintenancepkg.Report
	if paged {
		maintenance = maintenancepkg.BuildReportPage(maintenanceSource, 0, maintenancePageSize)
		report.Files = pageFiles(report.Files, offset, limit)
		filteredConversations = pageConversations(filteredConversations, offset, limit)
	} else {
		maintenance = maintenancepkg.BuildReport(maintenanceSource)
	}
	response := map[string]any{
		"schema_version":          report.SchemaVersion,
		"mode":                    copypkg.LiveRead,
		"root":                    report.Root,
		"read_only":               report.ReadOnly,
		"generated_at":            report.GeneratedAt,
		"files":                   report.Files,
		"conversations":           filteredConversations,
		"errors":                  report.Errors,
		"file_total":              fileTotal,
		"file_offset":             offset,
		"file_limit":              limit,
		"conversation_total":      conversationTotal,
		"analytics":               analytics,
		"maintenance":             maintenance,
		"adapter":                 adapter,
		"snapshot_status":         snapshot.Metadata.Status,
		"stale":                   snapshot.Metadata.Stale,
		"scan_task_id":            snapshot.Metadata.ScanTaskID,
		"last_successful_scan_at": snapshot.Metadata.LastSuccessfulScanAt,
		"refresh_requested":       snapshot.Metadata.RefreshRequested,
	}
	if snapshot.Metadata.FreshnessCheckError != "" {
		response["freshness_check_error"] = snapshot.Metadata.FreshnessCheckError
	}
	writeJSON(writer, http.StatusOK, response)
	return
}

// inventoryRefreshHandler 启动指定工作区的后台增量扫描；已有扫描任务会被复用。
func (s *Server) inventoryRefreshHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读扫描根目录")
		return
	}
	task := s.tasks.StartInventoryWithOptions(root, application.ScanOptions{})
	snapshot, found, err := s.tasks.Snapshot(request.Context(), root, false)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	metadata := snapshot.Metadata
	metadata.RefreshRequested = true
	metadata.ScanTaskID = task.ID
	response := map[string]any{"read_only": true, "root": root, "task": task, "snapshot_status": metadata.Status, "stale": metadata.Stale, "refresh_requested": true, "scan_task_id": metadata.ScanTaskID}
	if found {
		response["generated_at"] = snapshot.Report.GeneratedAt
		response["last_successful_scan_at"] = metadata.LastSuccessfulScanAt
	}
	writeJSON(writer, http.StatusAccepted, response)
}

func (s *Server) analyticsHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	filter, err := parseConversationFilter(request.URL.Query(), "")
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	all := application.BuildAnalytics(report.report)
	result := all
	filtered := filter != (conversationFilter{})
	if filtered {
		scoped := report.report
		scoped.Conversations = make([]domain.ConversationSummary, 0)
		scoped.Files = make([]domain.FileInventory, 0)
		paths := make(map[string]struct{})
		fileSizes := fileSizeMap(report.report.Files)
		for _, conversation := range report.report.Conversations {
			if !conversationMatchesFilter(conversation, filter, fileSizes) {
				continue
			}
			scoped.Conversations = append(scoped.Conversations, conversation)
			for _, path := range append(append([]string{}, conversation.RolloutPaths...), conversation.RelatedAssetPaths...) {
				paths[path] = struct{}{}
			}
		}
		for _, file := range report.report.Files {
			if _, exists := paths[file.RelativePath]; exists {
				scoped.Files = append(scoped.Files, file)
			}
		}
		result = application.BuildAnalytics(scoped)
	}
	from, to := "", ""
	if len(all.Daily) > 0 {
		from, to = all.Daily[0].Date, all.Daily[len(all.Daily)-1].Date
	}
	dated := 0
	for _, point := range result.Daily {
		dated += point.Conversations
	}
	writeJSON(writer, http.StatusOK, struct {
		application.AnalyticsReport
		Filtered                 bool   `json:"filtered"`
		Stale                    bool   `json:"stale"`
		SnapshotStatus           string `json:"snapshot_status"`
		SourceFileCount          int    `json:"source_file_count"`
		SourceTotalBytes         int64  `json:"source_total_bytes"`
		AvailableFrom            string `json:"available_from"`
		AvailableTo              string `json:"available_to"`
		UndatedConversationCount int    `json:"undated_conversation_count"`
	}{
		AnalyticsReport: result, Filtered: filtered,
		Stale: report.snapshot.Metadata.Stale, SnapshotStatus: report.snapshot.Metadata.Status,
		SourceFileCount: all.FileCount, SourceTotalBytes: all.TotalBytes,
		AvailableFrom: from, AvailableTo: to, UndatedConversationCount: result.ConversationCount - dated,
	})
}
