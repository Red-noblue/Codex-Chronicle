// 中文说明：将收藏、标签和备注保存在 Chronicle 的 archive.db，由 API 按当前 inventory 限定读取会话。
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var ErrConversationNotFound = errors.New("当前工作区不存在该会话")
var ErrAnnotationConflict = errors.New("此会话的标注已在其他页面修改，请读取最新标注后再保存")

type ConversationAnnotation struct {
	ConversationID string   `json:"conversation_id"`
	Favorite       bool     `json:"favorite"`
	Tags           []string `json:"tags"`
	Note           string   `json:"note"`
	UpdatedAt      string   `json:"updated_at,omitempty"`
}

func NormalizeConversationTags(tags []string) ([]string, error) {
	if len(tags) > 40 {
		return nil, fmt.Errorf("标签最多 40 个")
	}
	result := make([]string, 0, len(tags))
	seen := make(map[string]struct{}, len(tags))
	for _, raw := range tags {
		tag := strings.TrimSpace(raw)
		if tag == "" {
			continue
		}
		if !utf8.ValidString(tag) || utf8.RuneCountInString(tag) > 40 || strings.IndexFunc(tag, unicode.IsControl) >= 0 {
			return nil, fmt.Errorf("标签长度不能超过 40 个字符，也不能包含控制字符")
		}
		key := strings.ToLower(tag)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, tag)
	}
	if len(result) > 20 {
		return nil, fmt.Errorf("每个会话最多保存 20 个不同标签")
	}
	return result, nil
}

func (s *Store) SaveConversationAnnotation(ctx context.Context, root, id string, favorite bool, note string, tags []string) (ConversationAnnotation, error) {
	return s.saveConversationAnnotation(ctx, root, id, favorite, note, tags, nil)
}

// SaveConversationAnnotationIfUnchanged 在同一写事务内核对读取版本，避免其他页面的旧草稿覆盖已提交标注。
func (s *Store) SaveConversationAnnotationIfUnchanged(ctx context.Context, root, id string, favorite bool, note string, tags []string, expectedUpdatedAt string) (ConversationAnnotation, error) {
	return s.saveConversationAnnotation(ctx, root, id, favorite, note, tags, &expectedUpdatedAt)
}

func (s *Store) saveConversationAnnotation(ctx context.Context, root, id string, favorite bool, note string, tags []string, expectedUpdatedAt *string) (ConversationAnnotation, error) {
	if s == nil || s.db == nil {
		return ConversationAnnotation{}, fmt.Errorf("archive.db 未初始化")
	}
	if strings.TrimSpace(root) == "" || strings.TrimSpace(id) == "" {
		return ConversationAnnotation{}, fmt.Errorf("工作区根目录和会话 ID 不能为空")
	}
	if !utf8.ValidString(note) || len(note) > 10_000 {
		return ConversationAnnotation{}, fmt.Errorf("备注不能超过 10000 字节")
	}
	normalized, err := NormalizeConversationTags(tags)
	if err != nil {
		return ConversationAnnotation{}, err
	}
	workspaceID := stableID("workspace", root)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ConversationAnnotation{}, fmt.Errorf("开始保存会话标注事务失败: %w", err)
	}
	defer tx.Rollback()
	// 先取得数据库写锁，再核对版本与标签，跨连接的并发保存也不能同时通过旧版本检查。
	now := time.Now().UTC().Format(time.RFC3339Nano)
	if _, err := tx.ExecContext(ctx, `INSERT INTO workspaces(id, root_path, adapter_id, created_at, updated_at)
		VALUES(?, ?, 'generic-jsonl-readonly', ?, ?)
		ON CONFLICT(root_path) DO UPDATE SET updated_at=excluded.updated_at`, workspaceID, root, now, now); err != nil {
		return ConversationAnnotation{}, fmt.Errorf("确保会话标注工作区失败: %w", err)
	}
	if expectedUpdatedAt != nil {
		var current string
		err := tx.QueryRowContext(ctx, `SELECT updated_at FROM conversation_annotations WHERE workspace_id=? AND conversation_id=?`, workspaceID, id).Scan(&current)
		if err != nil && err != sql.ErrNoRows {
			return ConversationAnnotation{}, fmt.Errorf("核对标注版本失败: %w", err)
		}
		if current != *expectedUpdatedAt {
			return ConversationAnnotation{}, ErrAnnotationConflict
		}
		if now == current {
			now = time.Now().UTC().Add(time.Nanosecond).Format(time.RFC3339Nano)
		}
	}
	// 同名标签复用工作区中已有写法，避免并发页面或尚未完成联想时生成大小写副本。
	for index, tag := range normalized {
		var existing string
		err := tx.QueryRowContext(ctx, `SELECT tag FROM conversation_tags WHERE workspace_id=? AND tag=? COLLATE NOCASE ORDER BY rowid LIMIT 1`, workspaceID, tag).Scan(&existing)
		if err == nil {
			normalized[index] = existing
		} else if err != sql.ErrNoRows {
			return ConversationAnnotation{}, fmt.Errorf("复用已有标签失败: %w", err)
		}
	}

	if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_annotations(workspace_id, conversation_id, favorite, note, updated_at)
		VALUES(?, ?, ?, ?, ?) ON CONFLICT(workspace_id, conversation_id) DO UPDATE SET
		favorite=excluded.favorite, note=excluded.note, updated_at=excluded.updated_at`, workspaceID, id, favorite, note, now); err != nil {
		return ConversationAnnotation{}, fmt.Errorf("保存会话标注失败: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM conversation_tags WHERE workspace_id=? AND conversation_id=?`, workspaceID, id); err != nil {
		return ConversationAnnotation{}, fmt.Errorf("更新会话标签失败: %w", err)
	}
	for _, tag := range normalized {
		if _, err := tx.ExecContext(ctx, `INSERT INTO conversation_tags(workspace_id, conversation_id, tag) VALUES(?, ?, ?)`, workspaceID, id, tag); err != nil {
			return ConversationAnnotation{}, fmt.Errorf("保存会话标签失败: %w", err)
		}
	}
	// 清空内容仍保留版本，防止清空前打开的旧页面再次写回历史标注。
	if err := tx.Commit(); err != nil {
		return ConversationAnnotation{}, fmt.Errorf("提交会话标注失败: %w", err)
	}
	return ConversationAnnotation{ConversationID: id, Favorite: favorite, Tags: normalized, Note: note, UpdatedAt: now}, nil
}

func (s *Store) ConversationAnnotations(ctx context.Context, root string, ids []string) (map[string]ConversationAnnotation, error) {
	if s == nil || s.db == nil {
		return nil, fmt.Errorf("archive.db 未初始化")
	}
	if len(ids) > 200 {
		return nil, fmt.Errorf("一次最多读取 200 个会话标注")
	}
	result := make(map[string]ConversationAnnotation, len(ids))
	for _, id := range ids {
		result[id] = ConversationAnnotation{ConversationID: id, Tags: []string{}}
	}
	if len(ids) == 0 {
		return result, nil
	}
	workspaceID := stableID("workspace", root)
	query := `SELECT conversation_id, favorite, note, updated_at FROM conversation_annotations WHERE workspace_id=? AND conversation_id IN (` + annotationPlaceholders(len(ids)) + `)`
	args := make([]any, 0, len(ids)+1)
	args = append(args, workspaceID)
	for _, id := range ids {
		args = append(args, id)
	}
	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("读取会话标注失败: %w", err)
	}
	for rows.Next() {
		var item ConversationAnnotation
		var favorite int
		if err := rows.Scan(&item.ConversationID, &favorite, &item.Note, &item.UpdatedAt); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("读取会话标注字段失败: %w", err)
		}
		item.Favorite = favorite != 0
		item.Tags = []string{}
		result[item.ConversationID] = item
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return nil, fmt.Errorf("遍历会话标注失败: %w", err)
	}
	if err := rows.Close(); err != nil {
		return nil, fmt.Errorf("关闭会话标注查询失败: %w", err)
	}
	tagQuery := `SELECT conversation_id, tag FROM conversation_tags WHERE workspace_id=? AND conversation_id IN (` + annotationPlaceholders(len(ids)) + `) ORDER BY tag COLLATE NOCASE`
	tagArgs := make([]any, 0, len(ids)+1)
	tagArgs = append(tagArgs, workspaceID)
	for _, id := range ids {
		tagArgs = append(tagArgs, id)
	}
	tagRows, err := s.db.QueryContext(ctx, tagQuery, tagArgs...)
	if err != nil {
		return nil, fmt.Errorf("读取会话标签失败: %w", err)
	}
	for tagRows.Next() {
		var id, tag string
		if err := tagRows.Scan(&id, &tag); err != nil {
			_ = tagRows.Close()
			return nil, fmt.Errorf("读取会话标签字段失败: %w", err)
		}
		item := result[id]
		item.Tags = append(item.Tags, tag)
		result[id] = item
	}
	if err := tagRows.Err(); err != nil {
		_ = tagRows.Close()
		return nil, fmt.Errorf("遍历会话标签失败: %w", err)
	}
	if err := tagRows.Close(); err != nil {
		return nil, fmt.Errorf("关闭会话标签查询失败: %w", err)
	}
	return result, nil
}

func (s *Store) FilterConversationAnnotationIDs(ctx context.Context, root string, ids []string, tag string, favorite *bool) (map[string]bool, error) {
	matched := make(map[string]bool, len(ids))
	if len(ids) == 0 {
		return matched, nil
	}
	if tag == "" && favorite == nil {
		for _, id := range ids {
			matched[id] = true
		}
		return matched, nil
	}
	workspaceID := stableID("workspace", root)
	for start := 0; start < len(ids); start += 500 {
		end := min(start+500, len(ids))
		batch := ids[start:end]
		query := `SELECT candidate.id FROM (SELECT column1 AS id FROM (VALUES ` + valueRows(len(batch)) + `)) AS candidate
			LEFT JOIN conversation_annotations a ON a.workspace_id=? AND a.conversation_id=candidate.id WHERE 1=1`
		args := make([]any, 0, len(batch)+4)
		for _, id := range batch {
			args = append(args, id)
		}
		args = append(args, workspaceID)
		if favorite != nil {
			if *favorite {
				query += ` AND COALESCE(a.favorite, 0)=1`
			} else {
				query += ` AND COALESCE(a.favorite, 0)=0`
			}
		}
		if tag != "" {
			query += ` AND EXISTS(SELECT 1 FROM conversation_tags t WHERE t.workspace_id=? AND t.conversation_id=candidate.id AND t.tag=? COLLATE NOCASE)`
			args = append(args, workspaceID, tag)
		}
		rows, err := s.db.QueryContext(ctx, query, args...)
		if err != nil {
			return nil, fmt.Errorf("按收藏和标签筛选会话失败: %w", err)
		}
		for rows.Next() {
			var id string
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("读取筛选会话 ID 失败: %w", err)
			}
			matched[id] = true
		}
		if err := rows.Err(); err != nil {
			_ = rows.Close()
			return nil, fmt.Errorf("遍历筛选会话失败: %w", err)
		}
		if err := rows.Close(); err != nil {
			return nil, fmt.Errorf("关闭筛选会话查询失败: %w", err)
		}
	}
	return matched, nil
}

func valueRows(count int) string {
	rows := make([]string, count)
	for i := range rows {
		rows[i] = "(?)"
	}
	return strings.Join(rows, ",")
}

func annotationPlaceholders(count int) string {
	items := make([]string, count)
	for i := range items {
		items[i] = "?"
	}
	return strings.Join(items, ",")
}

// ConversationTag 是当前工作区已有标签及关联会话数，不创建新标签表。
type ConversationTag struct {
	Name  string `json:"name"`
	Count int    `json:"count"`
}

// ConversationTags 只查询独立 catalog，关键词按文字匹配，不将 % 或 _ 当通配符。
func (s *Store) ConversationTags(ctx context.Context, root, query string, limit int) ([]ConversationTag, bool, error) {
	if limit < 1 || limit > 100 {
		return nil, false, fmt.Errorf("标签数量上限必须为 1 到 100")
	}
	rows, err := s.db.QueryContext(ctx, `SELECT MIN(tag), COUNT(DISTINCT conversation_id)
 FROM conversation_tags WHERE workspace_id=? AND instr(lower(tag), lower(?))>0
 GROUP BY tag COLLATE NOCASE ORDER BY (lower(tag)=lower(?)) DESC, COUNT(DISTINCT conversation_id) DESC, tag COLLATE NOCASE LIMIT ?`, stableID("workspace", root), query, query, limit+1)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()
	tags := make([]ConversationTag, 0)
	for rows.Next() {
		var tag ConversationTag
		if err := rows.Scan(&tag.Name, &tag.Count); err != nil {
			return nil, false, err
		}
		tags = append(tags, tag)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}
	more := len(tags) > limit
	if more {
		tags = tags[:limit]
	}
	return tags, more, nil
}
