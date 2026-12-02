// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/activity"
	"codex-chronicle.local/internal/compat"
	"codex-chronicle.local/internal/domain"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type operationPreviewRequest struct {
	ConversationID   string `json:"conversation_id"`
	Archive          bool   `json:"archive"`
	ArchiveLocal     bool   `json:"archive_local"`
	ArchiveRemote    bool   `json:"archive_remote"`
	Encrypted        bool   `json:"encrypted"`
	ArchivePassword  string `json:"archive_password,omitempty"`
	Trash            bool   `json:"trash"`
	PermanentDelete  bool   `json:"permanent_delete"`
	ConfirmationCode string `json:"confirmation_code"`
}

// operationPreviewHandler 与批量预览共用缓存，执行确认只引用该计划，不重新构造目标。
func (s *Server) operationPreviewHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 1<<20)
	var input operationPreviewRequest
	if json.NewDecoder(request.Body).Decode(&input) != nil {
		writeError(writer, http.StatusBadRequest, "操作预览请求不是有效 JSON")
		return
	}
	response, err := s.buildBatchOperationPlans(request.Context(), batchOperationRequest{
		ConversationIDs: []string{input.ConversationID}, Archive: input.Archive, ArchiveLocal: input.ArchiveLocal, ArchiveRemote: input.ArchiveRemote, Encrypted: input.Encrypted, Trash: input.Trash, PermanentDelete: input.PermanentDelete,
	})
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	item := response.Items[0]
	for _, candidate := range response.Items {
		if candidate.ConversationID == input.ConversationID {
			item = candidate
			break
		}
	}
	status := http.StatusOK
	if response.Blocked {
		status = http.StatusConflict
	}
	writeJSON(writer, status, map[string]any{"read_only": true, "blocked": response.Blocked, "error": item.Error,
		"preview_id": response.PreviewID, "source_root": response.SourceRoot, "plan": item.Plan, "activity": item.Activity,
		"items": response.Items, "summary": response.Summary,
		"asset_graph": item.AssetGraph, "execution_scope": response.ExecutionScope, "restricted_preview": response.RestrictedPreview, "archive_preview": response.ArchivePreview})
}

// operationExecuteHandler 保留 URL 兼容，但必须提供服务端一次性确认凭据。
func (s *Server) operationExecuteHandler(writer http.ResponseWriter, request *http.Request) {
	s.confirmedExecutionHandler(writer, request)
}

func (s *Server) lifecycleDescriptor() compat.Descriptor {
	if s.lifecycle != nil && s.lifecycle.Enabled && s.lifecycle.FixtureOnly {
		if s.lifecycle.Descriptor.ID != "" {
			return s.lifecycle.Descriptor
		}
		return compat.SyntheticFixtureDescriptor()
	}
	return compat.GenericJSONLDescriptor()
}

func (s *Server) lifecycleWriteEnabled() bool {
	if s.lifecycle == nil || !s.lifecycle.Enabled || !s.lifecycle.FixtureOnly {
		return false
	}
	descriptor := s.lifecycleDescriptor()
	for _, capability := range []compat.Capability{
		compat.CapabilityRepair,
		compat.CapabilityArchiveExport,
		compat.CapabilityDelete,
		compat.CapabilityRestore,
		compat.CapabilityRebuildIndex,
	} {
		if descriptor.AllowsWrite(capability) {
			return true
		}
	}
	return false
}

func validateLifecycleDestinations(root string, options LifecycleOptions, input operationPreviewRequest) error {
	if strings.TrimSpace(options.JournalRoot) == "" {
		return fmt.Errorf("执行生命周期操作必须配置独立 JournalRoot")
	}
	destinations := make([]struct {
		label string
		path  string
	}, 0, 3)
	destinations = append(destinations, struct {
		label string
		path  string
	}{label: "journal", path: options.JournalRoot})
	if input.Archive && input.ArchiveLocal {
		if strings.TrimSpace(options.ArchiveRoot) == "" {
			return fmt.Errorf("选择归档时必须配置独立 ArchiveRoot")
		}
		destinations = append(destinations, struct {
			label string
			path  string
		}{label: "archive", path: options.ArchiveRoot})
	}
	if input.Trash {
		if options.TrashProvider == nil && !options.UseSystemTrash && strings.TrimSpace(options.TrashRoot) == "" {
			return fmt.Errorf("选择回收站时必须配置独立 TrashRoot")
		}
		if strings.TrimSpace(options.TrashRoot) != "" {
			destinations = append(destinations, struct {
				label string
				path  string
			}{label: "trash", path: options.TrashRoot})
		}
	}
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return fmt.Errorf("解析源根失败: %w", err)
	}
	absRoot = filepath.Clean(absRoot)
	if resolved, resolveErr := filepath.EvalSymlinks(absRoot); resolveErr == nil {
		absRoot = resolved
	}
	abs := make([]struct {
		label string
		path  string
	}, 0, len(destinations))
	for _, destination := range destinations {
		absDestination, absErr := canonicalLifecycleDestination(destination.path)
		if absErr != nil {
			return fmt.Errorf("解析 %s 目录失败: %w", destination.label, absErr)
		}
		absDestination = filepath.Clean(absDestination)
		if pathHasCodexComponent(absDestination) {
			return fmt.Errorf("%s 目录不能位于 .codex", destination.label)
		}
		if pathsOverlap(absRoot, absDestination) {
			return fmt.Errorf("%s 目录不能位于源根内或与源根重叠", destination.label)
		}
		for _, previous := range abs {
			if pathsOverlap(previous.path, absDestination) {
				return fmt.Errorf("%s 目录不能与 %s 目录重叠", destination.label, previous.label)
			}
		}
		abs = append(abs, struct {
			label string
			path  string
		}{label: destination.label, path: absDestination})
	}
	return nil
}

// canonicalLifecycleDestination 解析既有祖先，防止输出路径通过间接链接与源数据重叠。
func canonicalLifecycleDestination(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	current := filepath.Clean(absolute)
	var suffix []string
	for {
		if _, err := os.Lstat(current); err == nil {
			resolved, err := filepath.EvalSymlinks(current)
			if err != nil {
				return "", err
			}
			for i := len(suffix) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, suffix[i])
			}
			return resolved, nil
		} else if !os.IsNotExist(err) {
			return "", err
		}
		suffix = append(suffix, filepath.Base(current))
		parent := filepath.Dir(current)
		if parent == current {
			return "", fmt.Errorf("不能确定输出目录祖先")
		}
		current = parent
	}
}

func pathsOverlap(left, right string) bool {
	left = filepath.Clean(left)
	right = filepath.Clean(right)
	if left == right {
		return true
	}
	return pathWithin(left, right) || pathWithin(right, left)
}

func pathWithin(root, candidate string) bool {
	relative, err := filepath.Rel(root, candidate)
	if err != nil || relative == "." || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return false
	}
	return true
}

func conversationAssets(report domain.InventoryReport, conversationID string) (domain.ConversationSummary, []domain.FileInventory, map[string]int, bool) {
	var conversation domain.ConversationSummary
	found := false
	for _, candidate := range report.Conversations {
		if candidate.ID == conversationID {
			conversation = candidate
			found = true
			break
		}
	}
	if !found {
		return conversation, nil, nil, false
	}
	paths := make(map[string]struct{})
	for _, path := range append(append([]string{}, conversation.RolloutPaths...), conversation.RelatedAssetPaths...) {
		paths[path] = struct{}{}
	}
	assets := make([]domain.FileInventory, 0, len(paths))
	for _, file := range report.Files {
		if _, ok := paths[file.RelativePath]; ok {
			assets = append(assets, file)
		}
	}
	owners := make(map[string]int)
	for _, candidate := range report.Conversations {
		seen := make(map[string]struct{})
		for _, path := range append(append([]string{}, candidate.RolloutPaths...), candidate.RelatedAssetPaths...) {
			if _, ok := seen[path]; ok {
				continue
			}
			seen[path] = struct{}{}
			owners[path]++
		}
	}
	return conversation, assets, owners, true
}

// probeConversationActivity 在生成或执行生命周期计划前重新检查目标资产。
// 该探测不改变源目录；结果会绑定到本次响应，供用户审阅和后续门禁使用。
func (s *Server) probeConversationActivity(ctx context.Context, report domain.InventoryReport, conversation domain.ConversationSummary, assets []domain.FileInventory) (domain.ConversationSummary, []domain.FileInventory, activity.Report, error) {
	return s.probeConversationActivityWindows(ctx, report, conversation, assets, 1)
}

// probeConversationActivityWindows 对同一资产执行连续只读窗口探测，供暂存操作建立空闲证据。
func (s *Server) probeConversationActivityWindows(ctx context.Context, report domain.InventoryReport, conversation domain.ConversationSummary, assets []domain.FileInventory, windows int) (domain.ConversationSummary, []domain.FileInventory, activity.Report, error) {
	options := activity.DefaultOptions()
	if s.lifecycle != nil && s.lifecycle.FixtureOnly {
		// 合成 fixture 不代表真实 Codex；没有 lsof 的平台仍允许回归文件变化和 lock 证据。
		options.Conservative = false
	}
	if s.lifecycle != nil && s.lifecycle.ActivityOptions != nil {
		options = *s.lifecycle.ActivityOptions
	}
	targets := make([]activity.Target, 0, len(assets))
	seen := make(map[string]struct{}, len(assets))
	for _, file := range assets {
		if _, exists := seen[file.RelativePath]; exists {
			continue
		}
		seen[file.RelativePath] = struct{}{}
		targets = append(targets, activity.Target{RelativePath: file.RelativePath, Kind: file.Kind})
	}
	probe, err := activity.ProbeWindows(ctx, report.Root, targets, options, windows)
	if err != nil {
		return conversation, assets, probe, err
	}
	byPath := make(map[string]activity.AssetResult, len(probe.Results))
	for _, result := range probe.Results {
		byPath[result.RelativePath] = result
		activityStatus := result.Status
		if result.MutationBlocked && activityStatus == domain.StatusStable {
			activityStatus = domain.StatusBlockedForMutation
		}
		if result.Status != domain.StatusStable || result.MutationBlocked {
			conversation.Status = stricterActivityStatus(conversation.Status, activityStatus)
			conversation.Diagnostics = appendActivityDiagnostic(conversation.Diagnostics, result)
		}
	}
	for index := range assets {
		result, exists := byPath[assets[index].RelativePath]
		if !exists {
			continue
		}
		assets[index].Status = result.Status
		if result.MutationBlocked && assets[index].Status == domain.StatusStable {
			assets[index].Status = domain.StatusBlockedForMutation
		}
		assets[index].Activity = &result.Evidence
		if result.Error != "" {
			assets[index].Error = result.Error
		}
	}
	return conversation, assets, probe, nil
}

func appendActivityDiagnostic(values []domain.Diagnostic, result activity.AssetResult) []domain.Diagnostic {
	if len(values) >= 16 {
		return values
	}
	severity := domain.SeverityBlock
	if result.Status == domain.StatusStaleLock {
		severity = domain.SeverityWarning
	}
	message := "活动探测发现目标资产不适合生命周期写入"
	if result.Evidence.Reason != "" {
		message += "：" + result.Evidence.Reason
	}
	return append(values, domain.Diagnostic{
		Code:     "ACTIVITY_" + strings.ToUpper(string(result.Status)),
		Severity: severity,
		Message:  message,
		Evidence: result.RelativePath,
		ReadOnly: true,
	})
}

func stricterActivityStatus(left, right domain.AssetStatus) domain.AssetStatus {
	rank := map[domain.AssetStatus]int{
		domain.StatusStable: 0, domain.StatusSQLiteWALPresent: 1, domain.StatusWriterLockObserved: 2, domain.StatusStaleLock: 2,
		domain.StatusUnknown: 3, domain.StatusConflict: 4,
		domain.StatusActiveWriting: 5, domain.StatusGrowing: 5, domain.StatusPendingJSONLLine: 5, domain.StatusOpenByProcess: 5,
		domain.StatusSourceChangedDuringProbe: 5, domain.StatusBlockedForMutation: 6, domain.StatusUnsupported: 1,
	}
	if rank[right] > rank[left] {
		return right
	}
	return left
}

func pathHasCodexComponent(path string) bool {
	clean := filepath.Clean(path)
	for _, part := range strings.FieldsFunc(clean, func(r rune) bool { return r == '/' || r == '\\' }) {
		if strings.EqualFold(part, ".codex") {
			return true
		}
	}
	return false
}

// platformCapabilitiesHandler 返回当前运行时的平台能力；探测过程不会修改源目录或回收站。
