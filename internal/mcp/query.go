// 中文说明：四类 MCP 业务查询只使用已扫描库存和只读来源，统一筛选、分页、来源版本与返回预算。
package mcp

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/domain"
)

func (s *service) snapshot(ctx context.Context) (domain.InventoryReport, string, error) {
	report, err := s.archive.ReadInventory(ctx, s.root)
	if err != nil {
		return report, "", err
	}
	versions := []any{report}
	for _, file := range report.Files {
		if err := ctx.Err(); err != nil {
			return report, "", err
		}
		path, err := application.ResolveReadOnlyPath(s.root, file.RelativePath)
		if err != nil {
			versions = append(versions, []any{file.RelativePath, "missing"})
			continue
		}
		info, err := os.Stat(path)
		if err != nil {
			versions = append(versions, []any{file.RelativePath, "missing"})
			continue
		}
		versions = append(versions, []any{file.RelativePath, info.Size(), info.ModTime().UnixNano()})
	}
	return report, digest(versions), nil
}

func matches(c domain.ConversationSummary, args arguments) bool {
	if args.Status != "" && string(c.Status) != args.Status {
		return false
	}
	if args.Model != "" && application.AnalyticsModelName(c.Model) != args.Model {
		return false
	}
	if args.CWD != "" && application.AnalyticsProjectName(c.CWD) != application.AnalyticsProjectName(args.CWD) {
		return false
	}
	stamp := c.UpdatedAt
	if stamp.IsZero() {
		stamp = c.StartedAt
	}
	if args.From != "" && (stamp.IsZero() || stamp.UTC().Format("2006-01-02") < args.From) {
		return false
	}
	if args.To != "" && (stamp.IsZero() || stamp.UTC().Format("2006-01-02") > args.To) {
		return false
	}
	return true
}

func (s *service) call(ctx context.Context, name string, args arguments) (map[string]any, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	for _, date := range []string{args.From, args.To} {
		if date != "" {
			if _, err := time.Parse("2006-01-02", date); err != nil {
				return nil, fmt.Errorf("INVALID_DATE: 日期必须是有效的 YYYY-MM-DD")
			}
		}
	}
	if args.From != "" && args.To != "" && args.From > args.To {
		return nil, fmt.Errorf("INVALID_DATE: 开始日期不能晚于结束日期")
	}
	report, revision, err := s.snapshot(ctx)
	if err != nil {
		return nil, err
	}
	cursor, err := s.cursor(name, args, revision)
	if err != nil {
		return nil, err
	}
	base := map[string]any{"read_only": true, "snapshot": revision, "workspace_id": s.workspaceID}

	if name == "get_session" {
		return s.session(ctx, report, args, base, cursor)
	}
	scoped := report
	scoped.Conversations = []domain.ConversationSummary{}
	paths := map[string]bool{}
	for _, c := range report.Conversations {
		if matches(c, args) {
			scoped.Conversations = append(scoped.Conversations, c)
			for _, p := range append(append([]string{}, c.RolloutPaths...), c.RelatedAssetPaths...) {
				paths[p] = true
			}
		}
	}
	scoped.Files = []domain.FileInventory{}
	for _, file := range report.Files {
		if paths[file.RelativePath] {
			scoped.Files = append(scoped.Files, file)
		}
	}
	limit := args.Limit
	if limit == 0 {
		limit = 20
	}
	if limit < 1 || limit > 100 {
		return nil, fmt.Errorf("INVALID_LIMIT: limit 必须在 1 到 100 之间")
	}
	budget := s.budget(args)
	switch name {
	case "search_sessions":
		if strings.TrimSpace(args.Query) == "" {
			return nil, fmt.Errorf("INVALID_QUERY: query 不能为空")
		}
		byPath := map[string]string{}
		for _, c := range scoped.Conversations {
			for _, p := range c.RolloutPaths {
				byPath[p] = c.ID
			}
		}
		skipped := 0
		filter := func(hit domain.SearchHit) (domain.SearchHit, bool, error) {
			if _, ok := byPath[hit.RelativePath]; !ok {
				return hit, false, nil
			}
			if skipped < cursor.Offset {
				skipped++
				return hit, false, nil
			}
			return hit, true, nil
		}
		var hits []domain.SearchHit
		if s.archive.HasReadSearchIndex() {
			hits, err = s.archive.SearchWithFilesFiltered(ctx, s.root, args.Query, limit+1, scoped.Files, filter)
		} else {
			names := []string{}
			for p := range byPath {
				names = append(names, p)
			}
			sort.Strings(names)
			hits, err = application.SearchJSONLFilesFiltered(ctx, s.root, names, args.Query, limit+1, false, filter)
		}
		if err != nil {
			return nil, err
		}
		for i := range hits {
			hits[i].ConversationID = byPath[hits[i].RelativePath]
		}
		items := []domain.SearchHit{}
		base["items"] = items
		base["has_more"] = len(hits) > 0
		base["next_cursor"] = "0000000000000000000000"
		for _, hit := range hits {
			if len(items) >= limit {
				break
			}
			trial := append(items, hit)
			base["items"] = trial
			if s.resultSize(base) > budget {
				break
			}
			items = trial
		}
		if len(hits) > 0 && len(items) == 0 {
			return nil, fmt.Errorf("BUDGET_TOO_SMALL: 单条搜索结果超过返回上限，请提高 max_bytes")
		}
		base["items"] = items
		delete(base, "next_cursor")
		cursor.Offset += len(items)
		return s.finish(base, cursor, len(items) < len(hits), budget)
	case "list_projects", "get_stats":
		stats := application.BuildAnalytics(scoped)
		var rows []any
		if name == "list_projects" {
			for _, row := range stats.Projects {
				rows = append(rows, row)
			}
		} else {
			base["summary"] = map[string]any{"conversation_count": stats.ConversationCount, "message_count": stats.MessageCount, "turn_count": stats.TurnCount, "token_usage": stats.TokenUsage, "total_bytes": stats.TotalBytes, "associated_bytes": stats.AssociatedBytes, "generated_at": report.GeneratedAt.UTC().Format(time.RFC3339Nano), "time_basis": "conversation_updated_at", "timezone": "UTC"}
			// 大排行和时间序列使用统一页游标；汇总始终是整个筛选范围，不能把当前页误当总体。
			for _, p := range stats.Daily {
				rows = append(rows, map[string]any{"kind": "daily", "value": p})
			}
			for _, p := range stats.Models {
				rows = append(rows, map[string]any{"kind": "model", "value": p})
			}
			for _, p := range stats.Projects {
				rows = append(rows, map[string]any{"kind": "project", "value": p})
			}
		}
		base["total"] = len(rows)
		items := []any{}
		base["items"] = items
		base["has_more"] = cursor.Offset < len(rows)
		base["next_cursor"] = "0000000000000000000000"
		for i := cursor.Offset; i < len(rows) && len(items) < limit; i++ {
			trial := append(items, rows[i])
			base["items"] = trial
			if s.resultSize(base) > budget {
				break
			}
			items = trial
		}
		if cursor.Offset < len(rows) && len(items) == 0 {
			return nil, fmt.Errorf("BUDGET_TOO_SMALL: 单项统计超过返回上限，请提高 max_bytes")
		}
		base["items"] = items
		delete(base, "next_cursor")
		cursor.Offset += len(items)
		return s.finish(base, cursor, cursor.Offset < len(rows), budget)
	default:
		return nil, fmt.Errorf("TOOL_NOT_ALLOWED: 不允许调用工具 %s", name)
	}
}
