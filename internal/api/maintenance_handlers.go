// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/activity"
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/domain"
	maintenancepkg "codex-chronicle.local/internal/maintenance"
	"codex-chronicle.local/internal/platform"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

func (s *Server) maintenanceHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(request, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	offset, limit, paged, pageErr := parsePage(request)
	if pageErr != nil {
		writeError(writer, http.StatusBadRequest, pageErr.Error())
		return
	}
	query := request.URL.Query()
	category, eligibility, order, scope := query.Get("category"), query.Get("eligibility"), query.Get("sort"), query.Get("scope")
	if !maintenanceReportChoice(category, "temporary", "cache", "log", "sqlite_auxiliary", "repair_jsonl_tail", "orphan") ||
		!maintenanceReportChoice(eligibility, "eligible", "blocked") || !maintenanceReportChoice(order, "size", "path", "newest", "oldest") || !maintenanceReportChoice(scope, "ungrouped") {
		writeError(writer, http.StatusBadRequest, "维护分类、状态或排序不受支持")
		return
	}
	if !paged {
		offset, limit = 0, 0
	}
	directory := query.Get("directory")
	if directory != "" {
		if _, err := maintenancepkg.ResolveSelection(report.report, nil, []string{directory}); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
	}
	result := maintenancepkg.BuildReportWithOptions(report.report, maintenancepkg.ReportOptions{Offset: offset, Limit: limit, Query: query.Get("q"), Category: category, Eligibility: eligibility, Sort: order, Directory: directory, Scope: scope})
	writeJSON(writer, http.StatusOK, struct {
		maintenancepkg.Report
		WriteEnabled bool `json:"write_enabled"`
		Stale        bool `json:"stale"`
	}{result, s.maintenanceFixtureEnabledForRoot(report.report.Root), report.snapshot.Metadata.Stale})
}

func maintenanceReportChoice(value string, allowed ...string) bool {
	if value == "" {
		return true
	}
	for _, choice := range allowed {
		if value == choice {
			return true
		}
	}
	return false
}

type maintenancePreviewRequest struct {
	Paths       []string `json:"paths"`
	Directories []string `json:"directories"`
}

type maintenanceExecuteRequest struct {
	OperationID string `json:"operation_id"`
}

// maintenancePreviewHandler 生成维护/修复影响清单；它不会写源目录或项目控制面。
func (s *Server) maintenancePreviewHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	workspace := s.currentWorkspace()
	root := workspace.Definition.Root
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读 inventory 扫描根目录")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input maintenancePreviewRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "维护预览请求不是有效 JSON")
		return
	}
	report, err := s.scanner.ScanWithoutGraphs(request.Context(), root)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	selection, selectionErr := maintenancepkg.ResolveSelection(report, input.Paths, input.Directories)
	if selectionErr != nil {
		writeError(writer, http.StatusBadRequest, selectionErr.Error())
		return
	}
	if len(selection.Paths) == 0 {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": "所选范围没有可清理文件，受保护和状态异常的文件已保留", "selection": selection})
		return
	}
	activityReport, activityErr := s.probeMaintenanceActivity(request.Context(), report, selection.Paths)
	activityResponse := maintenanceActivityResponse(activityReport, len(selection.Directories) > 0)
	if activityErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": activityErr.Error(), "maintenance": maintenancepkg.BuildReportPage(report, 0, maintenancePageSize), "activity": activityResponse, "selection": selection})
		return
	}
	applyMaintenanceActivity(&report, activityReport)
	fixtureOnly := s.lifecycle != nil && s.lifecycle.Enabled && s.lifecycle.FixtureOnly && !pathHasCodexComponent(root)
	plan, planErr := maintenancepkg.BuildPlan(request.Context(), root, report, maintenancepkg.PlanOptions{SelectedPaths: selection.Paths, FixtureOnly: fixtureOnly})
	if planErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": planErr.Error(), "maintenance": maintenancepkg.BuildReportPage(report, 0, maintenancePageSize), "activity": activityResponse, "plan": plan, "selection": selection})
		return
	}
	if !plan.WriteEnabled {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": plan.BlockReason, "maintenance": maintenancepkg.BuildReportPage(report, 0, maintenancePageSize), "activity": activityResponse, "plan": plan, "selection": selection})
		return
	}
	s.maintenanceMu.Lock()
	s.maintenancePlans[plan.OperationID] = plan
	s.maintenanceMu.Unlock()
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "blocked": false, "maintenance": maintenancepkg.BuildReportPage(report, 0, maintenancePageSize), "activity": activityResponse, "plan": plan, "selection": selection})
}

// maintenanceActivityResponse 目录批量预览只返回异常证据摘要；完整文件指纹仍保留在计划中，执行门禁使用未裁剪的探测结果。
func maintenanceActivityResponse(report activity.Report, directorySelection bool) any {
	if !directorySelection {
		return report
	}
	blocked := 0
	results := make([]activity.AssetResult, 0)
	for _, result := range report.Results {
		if result.MutationBlocked || result.Status != domain.StatusStable {
			blocked++
			if len(results) < 20 {
				results = append(results, result)
			}
		}
	}
	return map[string]any{"root": report.Root, "target_count": len(report.Results), "blocked_count": blocked,
		"process_probe_available": report.ProcessProbeAvailable, "lock_probe_available": report.LockProbeAvailable,
		"results": results, "details_truncated": blocked > len(results)}
}

// maintenanceExecuteHandler 只执行已由同一 daemon 预览并缓存的 fixture 计划。
func (s *Server) maintenanceExecuteHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	workspace := s.currentWorkspace()
	root := workspace.Definition.Root
	if !s.maintenanceFixtureEnabledForRoot(root) {
		writeJSON(writer, http.StatusForbidden, map[string]any{"read_only": true, "blocked": true, "error": "维护写入仅允许显式 fixture 模式；真实 .codex 始终只读"})
		return
	}
	if strings.TrimSpace(root) == "" {
		writeError(writer, http.StatusServiceUnavailable, "尚未配置只读 inventory 扫描根目录")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input maintenanceExecuteRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil || !validMaintenanceOperationID(input.OperationID) {
		writeError(writer, http.StatusBadRequest, "维护执行必须提供有效 operation_id")
		return
	}
	s.maintenanceMu.Lock()
	plan, ok := s.maintenancePlans[input.OperationID]
	s.maintenanceMu.Unlock()
	if !ok {
		writeJSON(writer, http.StatusNotFound, map[string]any{"read_only": true, "blocked": true, "error": "维护计划不存在或已过期，请重新预览"})
		return
	}
	if filepath.Clean(plan.Root) != filepath.Clean(root) {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": "工作区已切换，维护计划不再适用于当前工作区，请重新预览"})
		return
	}
	s.trashProbeMu.Lock()
	defer s.trashProbeMu.Unlock()
	for _, asset := range plan.Assets {
		if asset.Action == maintenancepkg.ActionIsolate {
			if err := s.requireOperationDestinations(request.Context(), operationPreviewRequest{Trash: true}); err != nil {
				writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": err.Error()})
				return
			}
			break
		}
	}
	maintenanceBytes := int64(0)
	for _, asset := range plan.Assets {
		maintenanceBytes += asset.SizeBytes
	}
	if _, budgetErr := s.checkResourcesAdditional(request.Context(), 0, maintenanceBytes); budgetErr != nil {
		writeJSON(writer, http.StatusInsufficientStorage, map[string]any{"read_only": true, "blocked": true, "error": budgetErr.Error(), "plan": plan, "budget": s.inspectResources(request.Context())})
		return
	}
	report, err := s.scanner.ScanWithoutGraphs(request.Context(), root)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	paths := make([]string, 0, len(plan.Assets))
	for _, asset := range plan.Assets {
		paths = append(paths, asset.RelativePath)
	}
	activityReport, activityErr := s.probeMaintenanceActivity(request.Context(), report, paths)
	if activityErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": activityErr.Error(), "activity": activityReport, "plan": plan})
		return
	}
	applyMaintenanceActivity(&report, activityReport)
	for _, asset := range plan.Assets {
		for _, file := range report.Files {
			if file.RelativePath == asset.RelativePath && file.Status != domain.StatusStable && asset.Action == maintenancepkg.ActionIsolate {
				writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": fmt.Sprintf("候选 %s 活动状态为 %s，拒绝执行", asset.RelativePath, file.Status), "activity": activityReport, "plan": plan})
				return
			}
		}
	}
	trash, trashErr := s.maintenanceTrashProvider(request.Context(), root)
	if trashErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": trashErr.Error(), "activity": activityReport, "plan": plan})
		return
	}
	result, executeErr := maintenancepkg.Execute(request.Context(), plan, maintenancepkg.ExecuteOptions{JournalRoot: s.lifecycle.JournalRoot, TrashRoot: s.lifecycle.TrashRoot, Trash: trash, RegisterArtifact: s.cleanupArtifactRegistrar()})
	if result.JournalPath != "" {
		s.tasks.InvalidateInventory(root)
	}
	if executeErr != nil {
		status := http.StatusConflict
		if !result.NeedsReview {
			status = http.StatusInternalServerError
		}
		writeJSON(writer, status, map[string]any{"read_only": false, "blocked": result.NeedsReview, "error": executeErr.Error(), "activity": activityReport, "result": result, "plan": plan})
		return
	}
	s.maintenanceMu.Lock()
	delete(s.maintenancePlans, input.OperationID)
	s.maintenanceMu.Unlock()
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "blocked": false, "activity": activityReport, "result": result, "plan": plan})
}

// maintenanceRecoverHandler 根据持久化 journal 恢复未完成的 fixture 维护操作。
func (s *Server) maintenanceRecoverHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	if !s.maintenanceFixtureEnabled() || s.lifecycle == nil || strings.TrimSpace(s.lifecycle.JournalRoot) == "" {
		writeJSON(writer, http.StatusForbidden, map[string]any{"read_only": true, "blocked": true, "error": "维护恢复仅允许配置独立 JournalRoot 的 fixture 模式"})
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input maintenanceExecuteRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil || !validMaintenanceOperationID(input.OperationID) {
		writeError(writer, http.StatusBadRequest, "维护恢复必须提供有效 operation_id")
		return
	}
	root := s.currentRoot()
	trash, trashErr := s.maintenanceTrashProvider(request.Context(), root)
	if trashErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": trashErr.Error()})
		return
	}
	journalPath := filepath.Join(s.lifecycle.JournalRoot, input.OperationID+".journal.json")
	result, recoverErr := maintenancepkg.RecoverWithOptions(request.Context(), journalPath, maintenancepkg.RecoverOptions{Trash: trash, RegisterArtifact: s.cleanupArtifactRegistrar()})
	if recoverErr != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": false, "blocked": result.NeedsReview, "error": recoverErr.Error(), "result": result})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "blocked": false, "result": result})
}

func (s *Server) maintenanceFixtureEnabled() bool {
	return s.maintenanceFixtureEnabledForRoot(s.currentRoot())
}

func (s *Server) maintenanceFixtureEnabledForRoot(root string) bool {
	return s.lifecycle != nil && s.lifecycle.Enabled && s.lifecycle.FixtureOnly && !pathHasCodexComponent(root)
}

func (s *Server) maintenanceTrashProvider(ctx context.Context, sourceRoot string) (platform.TrashProvider, error) {
	if s.lifecycle == nil {
		return nil, fmt.Errorf("未配置维护生命周期")
	}
	if s.lifecycle.TrashProvider != nil {
		return s.lifecycle.TrashProvider, nil
	}
	if s.lifecycle.UseSystemTrash {
		return s.systemTrashProvider(ctx, sourceRoot)
	}
	return nil, nil
}

func (s *Server) probeMaintenanceActivity(ctx context.Context, report domain.InventoryReport, paths []string) (activity.Report, error) {
	allowed := make(map[string]domain.FileInventory, len(report.Files))
	for _, file := range report.Files {
		allowed[file.RelativePath] = file
	}
	targets := make([]activity.Target, 0, len(paths))
	for _, rawPath := range paths {
		path := filepath.ToSlash(filepath.Clean(filepath.FromSlash(strings.TrimSpace(rawPath))))
		file, ok := allowed[path]
		if !ok {
			return activity.Report{}, fmt.Errorf("维护路径必须来自当前 inventory：%s", path)
		}
		targets = append(targets, activity.Target{RelativePath: path, Kind: file.Kind})
	}
	options := activity.DefaultOptions()
	if s.lifecycle != nil && s.lifecycle.FixtureOnly {
		// 合成 fixture 不代表真实 Codex；没有 lsof 的平台仍允许回归文件变化和 lock 证据。
		options.Conservative = false
	}
	if s.lifecycle != nil && s.lifecycle.ActivityOptions != nil {
		options = *s.lifecycle.ActivityOptions
	}
	return activity.Probe(ctx, report.Root, targets, options)
}

func applyMaintenanceActivity(report *domain.InventoryReport, probe activity.Report) {
	statuses := make(map[string]domain.AssetStatus, len(probe.Results))
	for _, result := range probe.Results {
		statuses[result.RelativePath] = result.Status
	}
	for index := range report.Files {
		if status, ok := statuses[report.Files[index].RelativePath]; ok {
			report.Files[index].Status = status
			for _, result := range probe.Results {
				if result.RelativePath == report.Files[index].RelativePath && result.MutationBlocked && status == domain.StatusStable {
					report.Files[index].Status = domain.StatusBlockedForMutation
					break
				}
			}
		}
	}
}

func validMaintenanceOperationID(value string) bool {
	return len(value) == len("maintenance-")+32 && strings.HasPrefix(value, "maintenance-") && !strings.ContainsAny(value, `/\\.`)
}

// activityHandler 对整个扫描根或指定 conversation 的物理资产做一次短窗口只读探测。
// 探测结果只用于诊断和执行前复核，不会创建锁、探针文件或修改源目录。
func (s *Server) activityHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	report, reportErr := s.readOnlyReportWithoutGraphs(request)
	if reportErr.status != 0 {
		writeError(writer, reportErr.status, reportErr.message)
		return
	}
	targetFiles := report.report.Files
	conversationID := strings.TrimSpace(request.URL.Query().Get("conversation_id"))
	if conversationID != "" {
		_, assets, _, found := conversationAssets(report.report, conversationID)
		if !found {
			writeError(writer, http.StatusNotFound, "未找到指定对话")
			return
		}
		targetFiles = assets
	}
	if rawPaths, ok := request.URL.Query()["path"]; ok && len(rawPaths) > 0 {
		allowed := make(map[string]domain.FileInventory, len(report.report.Files))
		for _, file := range report.report.Files {
			allowed[file.RelativePath] = file
		}
		selected := make([]domain.FileInventory, 0, len(rawPaths))
		for _, rawPath := range rawPaths {
			file, exists := allowed[strings.TrimSpace(rawPath)]
			if !exists {
				writeError(writer, http.StatusBadRequest, "path 必须来自当前只读 inventory")
				return
			}
			selected = append(selected, file)
		}
		targetFiles = selected
	}
	interval, parseErr := parseOptionalPositiveInt(request.URL.Query().Get("interval_ms"), 250, 5000)
	if parseErr != nil {
		writeError(writer, http.StatusBadRequest, "interval_ms 参数无效")
		return
	}
	conservative := true
	if raw := strings.TrimSpace(request.URL.Query().Get("conservative")); raw != "" {
		parsed, err := strconv.ParseBool(raw)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "conservative 参数必须是 true 或 false")
			return
		}
		conservative = parsed
	}
	options := activity.DefaultOptions()
	options.Interval = time.Duration(interval) * time.Millisecond
	options.Conservative = conservative
	if raw := strings.TrimSpace(request.URL.Query().Get("process")); raw == "false" {
		options.DisableProcessProbe = true
	}
	windowValue := request.URL.Query().Get("windows")
	if strings.TrimSpace(windowValue) == "" {
		windowValue = request.URL.Query().Get("window_count")
	}
	windowCount, parseWindowErr := parseOptionalPositiveInt(windowValue, 1, 16)
	if parseWindowErr != nil {
		writeError(writer, http.StatusBadRequest, "windows 参数无效")
		return
	}
	targets := make([]activity.Target, 0, len(targetFiles))
	for _, file := range targetFiles {
		targets = append(targets, activity.Target{RelativePath: file.RelativePath, Kind: file.Kind})
	}
	probe, err := activity.ProbeWindows(request.Context(), report.report.Root, targets, options, windowCount)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	lifecycleBlocked := false
	readable := true
	for _, result := range probe.Results {
		lifecycleBlocked = lifecycleBlocked || result.MutationBlocked || result.Evidence.LifecycleBlocked
		readable = readable && result.Evidence.Readable
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only":             true,
		"root":                  report.report.Root,
		"conversation_id":       conversationID,
		"snapshot_status":       report.snapshot.Metadata.Status,
		"snapshot_stale":        report.snapshot.Metadata.Stale,
		"snapshot_generated_at": report.report.GeneratedAt,
		"readable":              readable,
		"lifecycle_blocked":     lifecycleBlocked,
		"activity":              probe,
	})
}
