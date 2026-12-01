// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/domain"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

type reportError struct {
	status  int
	message string
}

type reportResult struct {
	report   domain.InventoryReport
	snapshot application.InventorySnapshot
}

func (s *Server) readOnlyReport(request *http.Request) (reportResult, reportError) {
	return s.readOnlyReportWithOptions(request, application.ScanOptions{IncludeAssetGraphs: true})
}

func (s *Server) readOnlyReportWithoutGraphs(request *http.Request) (reportResult, reportError) {
	return s.readOnlyReportWithOptions(request, application.ScanOptions{})
}

func (s *Server) readOnlyReportWithOptions(request *http.Request, options application.ScanOptions) (reportResult, reportError) {
	return s.readOnlyReportWithOptionsAndFreshness(request, options, false)
}

func (s *Server) readOnlyReportWithOptionsAndFreshness(request *http.Request, options application.ScanOptions, checkFreshness bool) (reportResult, reportError) {
	root := s.currentRoot()
	if strings.TrimSpace(root) == "" {
		return reportResult{}, reportError{http.StatusServiceUnavailable, "尚未配置只读扫描根目录"}
	}
	snapshot, err := s.tasks.ReadReport(request.Context(), root, options, checkFreshness)
	if err != nil {
		return reportResult{}, reportError{http.StatusBadRequest, err.Error()}
	}
	return reportResult{report: snapshot.Report, snapshot: snapshot}, reportError{}
}

type conversationFilter struct {
	Query          string
	Status         string
	CWD            string
	Model          string
	ModelExact     bool
	CWDExact       bool
	From           time.Time
	To             time.Time
	MinTokens      int64
	MaxTokens      int64
	MinBytes       int64
	MaxBytes       int64
	HasDiagnostics *bool
	NeedsAttention bool
	Favorite       *bool
	Tag            string
}

func parseConversationFilter(values url.Values, prefix string) (conversationFilter, error) {
	filter := conversationFilter{
		Query: strings.TrimSpace(values.Get(prefix + "q")), Status: strings.TrimSpace(values.Get(prefix + "status")),
		CWD: strings.TrimSpace(values.Get(prefix + "cwd")), Model: strings.TrimSpace(values.Get(prefix + "model")),
	}
	var err error
	for name, target := range map[string]*bool{"model_exact": &filter.ModelExact, "cwd_exact": &filter.CWDExact} {
		if raw := strings.TrimSpace(values.Get(prefix + name)); raw != "" {
			*target, err = strconv.ParseBool(raw)
			if err != nil {
				return filter, fmt.Errorf("%s 参数必须是 true 或 false", name)
			}
		}
	}
	if raw := strings.TrimSpace(values.Get(prefix + "from")); raw != "" {
		filter.From, err = parseFilterTime(raw, false)
		if err != nil {
			return filter, fmt.Errorf("from 参数无效: %w", err)
		}
	}
	if raw := strings.TrimSpace(values.Get(prefix + "to")); raw != "" {
		filter.To, err = parseFilterTime(raw, true)
		if err != nil {
			return filter, fmt.Errorf("to 参数无效: %w", err)
		}
	}
	if !filter.From.IsZero() && !filter.To.IsZero() && filter.From.After(filter.To) {
		return filter, fmt.Errorf("开始日期不能晚于结束日期")
	}
	filter.MinTokens, err = parseOptionalInt64(values.Get(prefix+"min_tokens"), 0)
	if err != nil {
		return filter, fmt.Errorf("min_tokens 参数无效")
	}
	filter.MaxTokens, err = parseOptionalInt64(values.Get(prefix+"max_tokens"), 0)
	if err != nil {
		return filter, fmt.Errorf("max_tokens 参数无效")
	}
	filter.MinBytes, err = parseOptionalInt64(values.Get(prefix+"min_bytes"), 0)
	if err != nil {
		return filter, fmt.Errorf("min_bytes 参数无效")
	}
	filter.MaxBytes, err = parseOptionalInt64(values.Get(prefix+"max_bytes"), 0)
	if err != nil {
		return filter, fmt.Errorf("max_bytes 参数无效")
	}
	if filter.MaxTokens > 0 && filter.MinTokens > filter.MaxTokens || filter.MaxBytes > 0 && filter.MinBytes > filter.MaxBytes {
		return filter, fmt.Errorf("筛选范围下限不能大于上限")
	}
	if raw := strings.TrimSpace(values.Get(prefix + "has_diagnostics")); raw != "" {
		value, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return filter, fmt.Errorf("has_diagnostics 参数必须是 true 或 false")
		}
		filter.HasDiagnostics = &value
	}
	if raw := strings.TrimSpace(values.Get(prefix + "attention")); raw != "" {
		filter.NeedsAttention, err = strconv.ParseBool(raw)
		if err != nil {
			return filter, fmt.Errorf("attention 参数必须是 true 或 false")
		}
	}
	if raw := strings.TrimSpace(values.Get(prefix + "favorite")); raw != "" {
		value, parseErr := strconv.ParseBool(raw)
		if parseErr != nil {
			return filter, fmt.Errorf("favorite 参数必须是 true 或 false")
		}
		filter.Favorite = &value
	}
	filter.Tag = strings.TrimSpace(values.Get(prefix + "tag"))
	if len([]rune(filter.Tag)) > 40 || strings.ContainsAny(filter.Tag, "\r\n\x00") {
		return filter, fmt.Errorf("tag 参数无效或超过 40 个字符")
	}
	return filter, nil
}

func parseFilterTime(value string, endOfDay bool) (time.Time, error) {
	if parsed, err := time.Parse(time.RFC3339Nano, value); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, err
	}
	if endOfDay {
		return parsed.Add(24*time.Hour - time.Nanosecond).UTC(), nil
	}
	return parsed.UTC(), nil
}

func parseOptionalInt64(value string, fallback int64) (int64, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseInt(value, 10, 64)
	if err != nil || parsed < 0 {
		return 0, fmt.Errorf("必须是非负整数")
	}
	return parsed, nil
}

func fileSizeMap(files []domain.FileInventory) map[string]int64 {
	result := make(map[string]int64, len(files))
	for _, file := range files {
		result[file.RelativePath] = file.SizeBytes
	}
	return result
}

func conversationMatches(conversation domain.ConversationSummary, query, status, cwd string) bool {
	return conversationMatchesFilter(conversation, conversationFilter{Query: query, Status: status, CWD: cwd}, nil)
}

func conversationMatchesFilter(conversation domain.ConversationSummary, filter conversationFilter, fileSizes map[string]int64) bool {
	// 待处理队列在分页前筛选，避免遗漏尚未载入会话库的非稳定或带诊断会话。
	if filter.NeedsAttention && conversation.Status == domain.StatusStable && len(conversation.Diagnostics) == 0 {
		return false
	}
	if filter.Status != "" && string(conversation.Status) != filter.Status {
		return false
	}
	if filter.CWD != "" {
		if filter.CWDExact {
			if application.AnalyticsProjectName(conversation.CWD) != filter.CWD {
				return false
			}
		} else if !strings.Contains(strings.ToLower(conversation.CWD), strings.ToLower(filter.CWD)) {
			return false
		}
	}
	if filter.Model != "" {
		if filter.ModelExact {
			if application.AnalyticsModelName(conversation.Model) != filter.Model {
				return false
			}
		} else if !strings.Contains(strings.ToLower(strings.Join([]string{conversation.Model, conversation.ModelProvider}, " ")), strings.ToLower(filter.Model)) {
			return false
		}
	}
	stamp := conversation.UpdatedAt
	if stamp.IsZero() {
		stamp = conversation.StartedAt
	}
	if !filter.From.IsZero() && (stamp.IsZero() || stamp.Before(filter.From)) {
		return false
	}
	if !filter.To.IsZero() && (stamp.IsZero() || stamp.After(filter.To)) {
		return false
	}
	tokens := conversation.TokenUsage.TotalTokens
	if filter.MinTokens > 0 && tokens < filter.MinTokens || filter.MaxTokens > 0 && tokens > filter.MaxTokens {
		return false
	}
	bytes := int64(0)
	seen := make(map[string]struct{})
	for _, path := range append(append([]string{}, conversation.RolloutPaths...), conversation.RelatedAssetPaths...) {
		if _, ok := seen[path]; ok {
			continue
		}
		seen[path] = struct{}{}
		bytes += fileSizes[path]
	}
	if filter.MinBytes > 0 && bytes < filter.MinBytes || filter.MaxBytes > 0 && bytes > filter.MaxBytes {
		return false
	}
	if filter.HasDiagnostics != nil && (len(conversation.Diagnostics) > 0) != *filter.HasDiagnostics {
		return false
	}
	if filter.Query == "" {
		return true
	}
	haystack := strings.ToLower(strings.Join([]string{
		conversation.ID, conversation.SourceID, conversation.Title,
		conversation.FirstUserText, conversation.CWD, conversation.Model,
		conversation.ModelProvider, conversation.CLIVersion,
		strings.Join(append(append([]string{}, conversation.RolloutPaths...), conversation.RelatedAssetPaths...), " "),
	}, "\n"))
	return strings.Contains(haystack, strings.ToLower(filter.Query))
}

func filterFiles(files []domain.FileInventory, query, status string) []domain.FileInventory {
	query = strings.ToLower(strings.TrimSpace(query))
	status = strings.TrimSpace(status)
	filtered := make([]domain.FileInventory, 0, len(files))
	for _, file := range files {
		if status != "" && string(file.Status) != status {
			continue
		}
		if query != "" && !strings.Contains(strings.ToLower(file.RelativePath), query) {
			continue
		}
		filtered = append(filtered, file)
	}
	return filtered
}

// conversationListItems 生成轻量列表投影；完整资产图和 SQLite 关系只在详情或影响预览中返回。
func conversationListItems(items []domain.ConversationSummary) []domain.ConversationSummary {
	result := make([]domain.ConversationSummary, len(items))
	for index, item := range items {
		item.Title = truncateListText(item.Title, 240)
		item.FirstUserText = truncateListText(item.FirstUserText, 2000)
		item.Relationships = nil
		item.AssetGraph = nil
		result[index] = item
	}
	return result
}

// fileListItems 生成关联文件的轻量投影；正文解析和 SQLite 关系只在按需读取时返回。
func fileListItems(items []domain.FileInventory) []domain.FileInventory {
	result := make([]domain.FileInventory, len(items))
	for index, item := range items {
		item.Activity = nil
		item.JSONL = nil
		item.Rollout = nil
		item.SessionIndex = nil
		item.SQLite = nil
		result[index] = item
	}
	return result
}

func truncateListText(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}
	return string(runes[:maxRunes]) + "..."
}

const maintenancePageSize = 30

func parseAssetGraphPage(request *http.Request) (nodeOffset, edgeOffset, limit int, err error) {
	values := request.URL.Query()
	legacyOffset := values.Get("offset")
	nodeOffset, err = parseOptionalNonNegativeInt(firstQueryValue(values.Get("node_offset"), legacyOffset), 0, 100000000)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("node_offset 参数无效")
	}
	edgeOffset, err = parseOptionalNonNegativeInt(firstQueryValue(values.Get("edge_offset"), legacyOffset), 0, 100000000)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("edge_offset 参数无效")
	}
	limit, err = parseOptionalPositiveInt(values.Get("limit"), 200, 500)
	if err != nil {
		return 0, 0, 0, fmt.Errorf("limit 参数无效")
	}
	return nodeOffset, edgeOffset, limit, nil
}

func firstQueryValue(value, fallback string) string {
	if strings.TrimSpace(value) != "" {
		return value
	}
	return fallback
}

func pageAssetGraph(graph domain.ConversationAssetGraph, nodeOffset, edgeOffset, limit int) domain.ConversationAssetGraph {
	graph.Nodes = pageGraphItems(graph.Nodes, nodeOffset, limit)
	graph.Edges = pageGraphItems(graph.Edges, edgeOffset, limit)
	return graph
}

func pageGraphItems[T any](items []T, offset, limit int) []T {
	if offset >= len(items) {
		return []T{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

func parsePage(request *http.Request) (offset, limit int, paged bool, err error) {
	values := request.URL.Query()
	paged = values.Has("offset") || values.Has("limit")
	offset = 0
	limit = 200
	if values.Has("offset") {
		offset, err = parseOptionalNonNegativeInt(values.Get("offset"), 0, 100000000)
		if err != nil {
			return 0, 0, paged, err
		}
	}
	if values.Has("limit") {
		limit, err = parseOptionalPositiveInt(values.Get("limit"), 200, 1000)
		if err != nil {
			return 0, 0, paged, err
		}
	}
	return offset, limit, paged, nil
}

func pageFiles(files []domain.FileInventory, offset, limit int) []domain.FileInventory {
	if offset >= len(files) {
		return []domain.FileInventory{}
	}
	end := offset + limit
	if end > len(files) {
		end = len(files)
	}
	return files[offset:end]
}

func pageConversations(items []domain.ConversationSummary, offset, limit int) []domain.ConversationSummary {
	if offset >= len(items) {
		return []domain.ConversationSummary{}
	}
	end := offset + limit
	if end > len(items) {
		end = len(items)
	}
	return items[offset:end]
}

func parseOptionalNonNegativeInt(value string, fallback, max int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 || parsed > max {
		return 0, fmt.Errorf("参数必须是 0-%d 的整数", max)
	}
	return parsed, nil
}

func parseOptionalPositiveInt(value string, fallback, max int) (int, error) {
	if strings.TrimSpace(value) == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed <= 0 || parsed > max {
		return 0, fmt.Errorf("参数必须是 1-%d 的整数", max)
	}
	return parsed, nil
}

func parseOptionalBool(value string) (bool, error) {
	if strings.TrimSpace(value) == "" {
		return false, nil
	}
	parsed, err := strconv.ParseBool(strings.TrimSpace(value))
	if err != nil {
		return false, err
	}
	return parsed, nil
}
