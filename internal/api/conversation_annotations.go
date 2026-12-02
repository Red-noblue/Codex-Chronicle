// 中文说明：提供会话收藏、标签和备注 API，并将筛选限制在当前工作区的 archive.db。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/domain"
	"codex-chronicle.local/internal/reader"
	"codex-chronicle.local/internal/store"
)

func (s *Server) conversationAnnotationsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	archive := s.currentWorkspace().Archive
	if archive == nil {
		writeError(w, http.StatusServiceUnavailable, "尚未配置独立 archive.db")
		return
	}
	values := r.URL.Query()["ids"]
	if len(values) != 1 || strings.TrimSpace(values[0]) == "" {
		writeError(w, http.StatusBadRequest, "ids 参数不能为空")
		return
	}
	ids := strings.Split(values[0], ",")
	if len(ids) > 200 {
		writeError(w, http.StatusBadRequest, "一次最多读取 200 个会话标注")
		return
	}
	seen := make(map[string]bool, len(ids))
	unique := make([]string, 0, len(ids))
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || len(id) > 512 || strings.ContainsAny(id, "\r\n") {
			writeError(w, http.StatusBadRequest, "ids 参数包含无效会话 ID")
			return
		}
		if !seen[id] {
			seen[id] = true
			unique = append(unique, id)
		}
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(r, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(w, reportErr.status, reportErr.message)
		return
	}
	currentIDs := make([]string, 0, len(unique))
	for _, id := range unique {
		if reportContainsConversation(report.report.Conversations, id) {
			currentIDs = append(currentIDs, id)
		}
	}
	annotations, err := archive.ConversationAnnotations(r.Context(), report.report.Root, currentIDs)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	items := make(map[string]store.ConversationAnnotation, len(unique))
	for _, id := range unique {
		if item, ok := annotations[id]; ok {
			items[id] = item
		} else {
			items[id] = store.ConversationAnnotation{ConversationID: id, Tags: []string{}}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"read_only": true, "items": items})
}

func (s *Server) conversationAnnotationHandler(w http.ResponseWriter, r *http.Request, encodedID string) {
	id, err := url.PathUnescape(encodedID)
	if err != nil || strings.TrimSpace(id) == "" || strings.ContainsAny(id, "/\\\r\n") {
		writeError(w, http.StatusBadRequest, "对话 ID 无效")
		return
	}
	archive := s.currentWorkspace().Archive
	if archive == nil {
		writeError(w, http.StatusServiceUnavailable, "尚未配置独立 archive.db")
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodPut {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET 或 PUT")
		return
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(r, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(w, reportErr.status, reportErr.message)
		return
	}
	if !reportContainsConversation(report.report.Conversations, id) {
		writeError(w, http.StatusNotFound, "未找到该对话")
		return
	}
	if r.Method == http.MethodGet {
		items, err := archive.ConversationAnnotations(r.Context(), report.report.Root, []string{id})
		if err != nil {
			writeError(w, http.StatusInternalServerError, err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"read_only": true, "annotation": items[id]})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input struct {
		ExpectedUpdatedAt *string  `json:"expected_updated_at"`
		Favorite          bool     `json:"favorite"`
		Tags              []string `json:"tags"`
		Note              string   `json:"note"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "收藏、标签或备注参数无效: "+err.Error())
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "请求只能包含一个 JSON 对象")
		return
	}
	if input.ExpectedUpdatedAt == nil {
		writeJSON(w, http.StatusPreconditionRequired, map[string]any{"code": "annotation_precondition_required", "error": "请刷新页面并读取最新标注后再保存"})
		return
	}
	item, err := archive.SaveConversationAnnotationIfUnchanged(r.Context(), report.report.Root, id, input.Favorite, input.Note, input.Tags, *input.ExpectedUpdatedAt)
	if errors.Is(err, store.ErrAnnotationConflict) {
		writeJSON(w, http.StatusConflict, map[string]any{"code": "annotation_conflict", "error": err.Error()})
		return
	}
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.views.publish(s.currentWorkspace().Definition.ID, "annotations_changed")
	writeJSON(w, http.StatusOK, map[string]any{"read_only": true, "persisted_to": "archive.db", "annotation": item})
}

func reportContainsConversation(items []domain.ConversationSummary, id string) bool {
	for _, item := range items {
		if item.ID == id {
			return true
		}
	}
	return false
}

func (s *Server) annotationFilterIDs(ctx context.Context, root string, conversations []domain.ConversationSummary, filter conversationFilter) (map[string]bool, error) {
	ids := make([]string, 0, len(conversations))
	for _, conversation := range conversations {
		ids = append(ids, conversation.ID)
	}
	archive := s.currentWorkspace().Archive
	if filter.Tag == "" && filter.Favorite == nil {
		matched := make(map[string]bool, len(ids))
		for _, id := range ids {
			matched[id] = true
		}
		return matched, nil
	}
	if archive == nil {
		return nil, fmt.Errorf("收藏和标签筛选需要配置独立 archive.db")
	}
	return archive.FilterConversationAnnotationIDs(ctx, root, ids, filter.Tag, filter.Favorite)
}

func (s *Server) conversationExportPreviewHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeError(w, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var input struct {
		ConversationIDs  []string `json:"conversation_ids"`
		Format           string   `json:"format"`
		IncludeTechnical bool     `json:"include_technical"`
	}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&input); err != nil {
		writeError(w, http.StatusBadRequest, "导出参数无效: "+err.Error())
		return
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		writeError(w, http.StatusBadRequest, "请求只能包含一个 JSON 对象")
		return
	}
	if len(input.ConversationIDs) == 0 || len(input.ConversationIDs) > 20 {
		writeError(w, http.StatusBadRequest, "请选择 1 到 20 个会话")
		return
	}
	if input.Format != "markdown" && input.Format != "html" {
		writeError(w, http.StatusBadRequest, "导出格式必须是 markdown 或 html")
		return
	}
	seen := make(map[string]bool, len(input.ConversationIDs))
	for _, id := range input.ConversationIDs {
		if strings.TrimSpace(id) == "" || seen[id] {
			writeError(w, http.StatusBadRequest, "会话 ID 不能为空或重复")
			return
		}
		seen[id] = true
	}
	report, reportErr := s.readOnlyReportWithOptionsAndFreshness(r, application.ScanOptions{}, true)
	if reportErr.status != 0 {
		writeError(w, reportErr.status, reportErr.message)
		return
	}
	byID := make(map[string]domain.ConversationSummary, len(report.report.Conversations))
	for _, item := range report.report.Conversations {
		byID[item.ID] = item
	}
	for _, id := range input.ConversationIDs {
		if _, ok := byID[id]; !ok {
			writeError(w, http.StatusNotFound, "所选会话已不存在或不属于当前工作区")
			return
		}
	}
	var cache reader.ProjectionCache
	if archive := s.currentWorkspace().Archive; archive != nil {
		cache = archive
	}
	items := make([]map[string]any, 0, len(input.ConversationIDs))
	entryTotal := 0
	textBytes := int64(0)
	estimatedBytes := int64(0)
	for _, id := range input.ConversationIDs {
		conversation := byID[id]
		plan, err := buildConversationReaderPlan(r.Context(), report.report, conversation)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		projection, err := reader.DefaultManager.Wait(r.Context(), plan, cache)
		if err != nil {
			writeError(w, http.StatusConflict, err.Error())
			return
		}
		plan.Projection = projection
		position := reader.Position{}
		count := 0
		conversationEstimate := int64(0)
		for {
			page, err := reader.ReadPage(r.Context(), plan, position, 80, nil, true)
			if err != nil || page.Pending || page.SourceChanged || !page.Complete {
				if err == nil {
					err = fmt.Errorf("会话历史不完整或在导出预估期间发生变化")
				}
				writeError(w, http.StatusConflict, err.Error())
				return
			}
			for _, event := range page.Items {
				if !input.IncludeTechnical && (event.Role != "user" && event.Role != "assistant" || event.Kind == "injected_context") {
					continue
				}
				count++
				textBytes += int64(len(event.Text))
				conversationEstimate += int64(len(event.Text) + 96)
			}
			if !page.HasMore || page.Next == "" {
				break
			}
			position, err = reader.DecodePosition(page.Next)
			if err != nil {
				writeError(w, http.StatusConflict, err.Error())
				return
			}
		}
		entryTotal += count
		estimatedBytes += conversationEstimate
		items = append(items, map[string]any{"conversation_id": id, "title": conversation.Title, "entry_count": count})
	}
	if input.Format == "html" {
		estimatedBytes = estimatedBytes*2 + 6_000 + int64(len(items))*512
	} else {
		estimatedBytes += int64(len(items)) * 128
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"read_only": true, "format": input.Format, "include_technical": input.IncludeTechnical,
		"items": items, "entry_count": entryTotal, "source_text_bytes": textBytes,
		"estimated_bytes": estimatedBytes, "estimate_is_approximate": true,
	})
}

func buildConversationReaderPlan(ctx context.Context, report domain.InventoryReport, target domain.ConversationSummary) (reader.Plan, error) {
	sources := make([]reader.Source, 0)
	for _, file := range report.Files {
		if file.Kind != domain.AssetKindJSONL || file.Rollout == nil {
			continue
		}
		path, err := application.ResolveReadOnlyPath(report.Root, file.RelativePath)
		if err == nil {
			sources = append(sources, reader.Source{Relative: file.RelativePath, Path: path, ID: file.Rollout.SourceID})
		}
	}
	plan := reader.BuildPlan(ctx, sources, target.RolloutPaths)
	if !plan.Complete || len(plan.Segments) == 0 {
		return reader.Plan{}, fmt.Errorf("会话没有完整且可读取的 reader 历史")
	}
	return plan, nil
}

// conversationTagsHandler 返回当前工作区已有标签；不扫描源目录、不修改标注。
func (s *Server) conversationTagsHandler(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	query := strings.TrimSpace(r.URL.Query().Get("q"))
	if len([]rune(query)) > 40 || strings.ContainsAny(query, "\r\n\x00") {
		writeError(w, http.StatusBadRequest, "标签关键词无效或超过 40 个字符")
		return
	}
	limit, err := parseOptionalPositiveInt(r.URL.Query().Get("limit"), 20, 100)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	archive := s.currentWorkspace().Archive
	if archive == nil {
		writeError(w, http.StatusServiceUnavailable, "尚未配置独立 archive.db")
		return
	}
	tags, more, err := archive.ConversationTags(r.Context(), s.currentRoot(), query, limit)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "读取已有标签失败")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tags": tags, "has_more": more, "read_only": true})
}
