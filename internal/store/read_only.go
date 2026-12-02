// 中文说明：为 MCP 提供不建库、不迁移、不维护索引的只读连接与同一事务内的工作区库存快照。
package store

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"codex-chronicle.local/internal/domain"
	"codex-chronicle.local/internal/sqliteguard"
	"github.com/klauspost/compress/zstd"
)

func openExistingReadOnly(ctx context.Context, path string) (*sql.DB, error) {
	info, err := os.Lstat(path)
	if err != nil || info == nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("需要已有的普通数据库文件，请先打开 Chronicle 完成扫描")
	}
	dsn, _, err := sqliteguard.LiveReadOnlyDSN(path, 1000)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	if _, err = db.ExecContext(ctx, "PRAGMA query_only=ON"); err != nil {
		_ = db.Close()
		return nil, err
	}
	return db, nil
}

// OpenReadOnly 只打开已完成迁移的 Chronicle 数据库；SQLite 同时提供只读 URI 与 query_only 双重写入约束。
func OpenReadOnly(ctx context.Context, path string) (*Store, error) {
	abs, err := filepath.Abs(path)
	if err != nil || path == "" || path == ":memory:" {
		return nil, fmt.Errorf("MCP 需要已有 archive.db 的路径")
	}
	db, err := openExistingReadOnly(ctx, abs)
	if err != nil {
		return nil, err
	}
	fail := func(err error) (*Store, error) { _ = db.Close(); return nil, err }
	version, _, err := readMigrationVersion(ctx, db)
	if err != nil {
		return fail(err)
	}
	if version != currentSchemaVersion {
		return fail(fmt.Errorf("索引库版本为 %d，需要 %d；请先用 Chronicle 完成升级或扫描", version, currentSchemaVersion))
	}
	s := &Store{db: db, path: abs}
	indexPath := abs + ".search.db"
	if _, err := os.Lstat(indexPath); os.IsNotExist(err) {
		return s, nil
	}
	indexDB, err := openExistingReadOnly(ctx, indexPath)
	if err != nil {
		return fail(err)
	}
	var indexVersion int
	if err := indexDB.QueryRowContext(ctx, "PRAGMA user_version").Scan(&indexVersion); err != nil || indexVersion != searchProjectionVersion {
		_ = indexDB.Close()
		// 搜索加速库不是读取目录的前提；不兼容时仅使用经目录限定的原文搜索。
		return s, nil
	}
	decoder, err := zstd.NewReader(nil, zstd.WithDecoderConcurrency(1), zstd.WithDecoderMaxMemory(maxDecodedSearchText))
	if err != nil {
		_ = indexDB.Close()
		return fail(err)
	}
	s.index = &searchIndex{db: indexDB, path: indexPath, decoder: decoder}
	return s, nil
}

func (s *Store) HasReadSearchIndex() bool { return s != nil && s.index != nil }

// ReadInventory 在只读事务中读取一个已扫描工作区；不会把错误数据库或未扫描范围伪装成空结果。
func (s *Store) ReadInventory(ctx context.Context, root string) (domain.InventoryReport, error) {
	report := domain.InventoryReport{SchemaVersion: 1, Root: root, ReadOnly: true, Files: []domain.FileInventory{}, Conversations: []domain.ConversationSummary{}}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return report, err
	}
	defer tx.Rollback()
	workspaceID := stableID("workspace", root)
	var generated string
	if err := tx.QueryRowContext(ctx, "SELECT completed_at FROM scan_runs WHERE workspace_id=? ORDER BY completed_at DESC LIMIT 1", workspaceID).Scan(&generated); err != nil {
		return report, fmt.Errorf("当前工作区尚无扫描快照，请先在 Chronicle 中读取该目录: %w", err)
	}
	report.GeneratedAt, err = time.Parse(time.RFC3339Nano, generated)
	if err != nil {
		return report, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT relative_path,kind,size_bytes,mod_time_ns,status,COALESCE(content_sha256,'') FROM assets WHERE workspace_id=? ORDER BY relative_path`, workspaceID)
	if err != nil {
		return report, err
	}
	fileByPath := map[string]int{}
	for rows.Next() {
		var file domain.FileInventory
		var mtime int64
		var hash string
		if err := rows.Scan(&file.RelativePath, &file.Kind, &file.SizeBytes, &mtime, &file.Status, &hash); err != nil {
			_ = rows.Close()
			return report, err
		}
		file.ModTime = time.Unix(0, mtime).UTC()
		if file.Kind == domain.AssetKindJSONL {
			file.JSONL = &domain.JSONLScanSummary{ContentSHA256: hash}
		}
		fileByPath[file.RelativePath] = len(report.Files)
		report.Files = append(report.Files, file)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return report, err
	}
	_ = rows.Close()
	rows, err = tx.QueryContext(ctx, `SELECT id,COALESCE(source_id,''),COALESCE(title,''),COALESCE(first_user_text,''),COALESCE(cwd,''),COALESCE(model,''),COALESCE(started_at,''),COALESCE(updated_at,''),user_messages,assistant_messages,turn_count,input_tokens,cached_input_tokens,output_tokens,reasoning_output_tokens,total_tokens,status FROM conversations WHERE workspace_id=? ORDER BY id`, workspaceID)
	if err != nil {
		return report, err
	}
	conversationByID := map[string]int{}
	for rows.Next() {
		var c domain.ConversationSummary
		var started, updated string
		if err := rows.Scan(&c.ID, &c.SourceID, &c.Title, &c.FirstUserText, &c.CWD, &c.Model, &started, &updated, &c.UserMessages, &c.AssistantMessages, &c.TurnCount, &c.TokenUsage.InputTokens, &c.TokenUsage.CachedInputTokens, &c.TokenUsage.OutputTokens, &c.TokenUsage.ReasoningOutputTokens, &c.TokenUsage.TotalTokens, &c.Status); err != nil {
			_ = rows.Close()
			return report, err
		}
		if started != "" {
			c.StartedAt, err = time.Parse(time.RFC3339Nano, started)
			if err != nil {
				_ = rows.Close()
				return report, err
			}
		}
		if updated != "" {
			c.UpdatedAt, err = time.Parse(time.RFC3339Nano, updated)
			if err != nil {
				_ = rows.Close()
				return report, err
			}
		}
		c.RolloutPaths = []string{}
		conversationByID[c.ID] = len(report.Conversations)
		report.Conversations = append(report.Conversations, c)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return report, err
	}
	_ = rows.Close()
	rows, err = tx.QueryContext(ctx, `SELECT ca.conversation_id,a.relative_path FROM conversation_assets ca JOIN assets a ON a.id=ca.asset_id WHERE a.workspace_id=? ORDER BY ca.conversation_id,a.relative_path`, workspaceID)
	if err != nil {
		return report, err
	}
	for rows.Next() {
		var id, path string
		if err := rows.Scan(&id, &path); err != nil {
			_ = rows.Close()
			return report, err
		}
		ci, cok := conversationByID[id]
		fi, fok := fileByPath[path]
		if !cok || !fok {
			continue
		}
		c, file := &report.Conversations[ci], &report.Files[fi]
		if file.Kind == domain.AssetKindJSONL {
			c.RolloutPaths = append(c.RolloutPaths, path)
			file.Rollout = &domain.RolloutSummary{SourceID: c.SourceID}
		} else {
			c.RelatedAssetPaths = append(c.RelatedAssetPaths, path)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return report, err
	}
	_ = rows.Close()
	return report, tx.Commit()
}
