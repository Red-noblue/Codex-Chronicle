// 中文说明：复用阅读器有效历史投影，在进程内有界缓存元数据，超长正文按 UTF-8 字节分段且保留原始记录定位。
package mcp

import (
	"context"
	"fmt"

	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/domain"
	"codex-chronicle.local/internal/reader"
)

func (s *service) session(ctx context.Context, report domain.InventoryReport, args arguments, base map[string]any, cursor pageCursor) (map[string]any, error) {
	var target *domain.ConversationSummary
	for i := range report.Conversations {
		if report.Conversations[i].ID == args.SessionID {
			target = &report.Conversations[i]
			break
		}
	}
	if target == nil {
		return nil, fmt.Errorf("SESSION_NOT_FOUND: 绑定工作区内没有这个会话")
	}
	sources := []reader.Source{}
	for _, file := range report.Files {
		if file.Kind != domain.AssetKindJSONL || file.Rollout == nil {
			continue
		}
		path, err := application.ResolveReadOnlyPath(s.root, file.RelativePath)
		if err != nil {
			continue
		}
		sources = append(sources, reader.Source{Relative: file.RelativePath, Path: path, ID: file.Rollout.SourceID})
	}
	plan := reader.BuildPlanForSource(ctx, sources, target.RolloutPaths, "")
	if !plan.Complete {
		return nil, fmt.Errorf("HISTORY_INCOMPLETE: 会话历史不完整，请在 Chronicle 中检查来源")
	}
	stamp := reader.Stamp(plan)
	s.mu.Lock()
	projection := s.projections[stamp]
	s.mu.Unlock()
	if projection == nil {
		var err error
		projection, err = reader.BuildProjection(ctx, plan, nil)
		if err != nil {
			return nil, err
		}
		s.mu.Lock()
		if s.projections[stamp] == nil {
			if len(s.projectionOrder) >= 8 {
				delete(s.projections, s.projectionOrder[0])
				s.projectionOrder = s.projectionOrder[1:]
			}
			s.projectionOrder = append(s.projectionOrder, stamp)
			s.projections[stamp] = projection
		}
		s.mu.Unlock()
	}
	plan.Projection = projection
	var position reader.Position
	var err error
	if cursor.Position != "" {
		position, err = reader.DecodePosition(cursor.Position)
		if err != nil {
			return nil, fmt.Errorf("CURSOR_INVALID: %w", err)
		}
	}
	page, err := reader.ReadPage(ctx, plan, position, 1, nil, true)
	if err != nil {
		return nil, fmt.Errorf("SOURCE_CHANGED: %w", err)
	}
	if !page.Complete || page.SourceChanged {
		return nil, fmt.Errorf("SOURCE_CHANGED: 历史来源已变化或无法完整验证，请重新开始读取")
	}
	budget := s.budget(args)
	if len(page.Items) == 0 {
		base["items"] = []any{}
		cursor.Position = page.Next
		return s.finish(base, cursor, page.HasMore, budget)
	}
	event := page.Items[0]
	text := reader.SearchableText(event)
	if cursor.TextOffset > len(text) {
		return nil, fmt.Errorf("CURSOR_INVALID: 正文分段位置无效")
	}
	remaining := text[cursor.TextOffset:]
	item := map[string]any{"role": event.Role, "text": "", "text_offset": cursor.TextOffset, "has_more_parts": false, "source": domain.EventReference{Path: event.RelativePath, Start: event.StartOffset, End: event.EndOffset, Line: event.Line}}
	base["items"] = []any{item}
	base["has_more"] = true
	base["next_cursor"] = "0000000000000000000000"
	low, high := 0, len(remaining)
	for low < high {
		mid := (low + high + 1) / 2
		item["text"] = prefixUTF8(remaining, mid)
		if s.resultSize(base) <= budget {
			low = mid
		} else {
			high = mid - 1
		}
	}
	part := prefixUTF8(remaining, low)
	if len(remaining) > 0 && len(part) == 0 {
		return nil, fmt.Errorf("BUDGET_TOO_SMALL: 返回上限不足以容纳正文及定位，请提高 max_bytes")
	}
	item["text"] = part
	moreParts := len(part) < len(remaining)
	item["has_more_parts"] = moreParts
	more := moreParts || page.HasMore
	if moreParts {
		cursor.TextOffset += len(part)
	} else {
		cursor.TextOffset = 0
		cursor.Position = page.Next
	}
	delete(base, "next_cursor")
	return s.finish(base, cursor, more, budget)
}
