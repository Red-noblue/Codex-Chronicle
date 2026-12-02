// 中文说明：验证 MCP 只读连接能读取已提交快照，但不能建库、迁移或写入主库及搜索库。
package store

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"testing"

	"codex-chronicle.local/internal/application"
)

func TestReadOnlyInventorySeesLiveWALAndRejectsWrites(t *testing.T) {
	root := t.TempDir()
	source := filepath.Join(root, "rollout.jsonl")
	content := []byte("{\"type\":\"session_meta\",\"payload\":{\"id\":\"readonly-fixture\",\"model\":\"model-a\"}}\n")
	if err := os.WriteFile(source, content, 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "archive.db")
	writer, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer writer.Close()
	report, err := application.NewScanner().Scan(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = writer.SyncInventory(t.Context(), report); err != nil {
		t.Fatal(err)
	}
	if _, err = writer.BuildSearchIndex(t.Context(), report, nil); err != nil {
		t.Fatal(err)
	}
	original := map[string][]byte{}
	for _, p := range []string{source, path, path + ".search.db"} {
		original[p], err = os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
	}
	ro, err := OpenReadOnly(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	got, err := ro.ReadInventory(t.Context(), root)
	if err != nil || len(got.Conversations) != 1 || got.Conversations[0].ID != report.Conversations[0].ID || len(got.Conversations[0].RolloutPaths) != 1 {
		t.Fatalf("只读快照不一致: %+v err=%v", got, err)
	}
	for _, db := range []struct {
		name    string
		execute func() error
	}{
		{"主库", func() error {
			_, err := ro.db.ExecContext(t.Context(), "UPDATE conversations SET title='越界修改'")
			return err
		}},
		{"搜索库", func() error { _, err := ro.index.db.ExecContext(t.Context(), "DELETE FROM files"); return err }},
	} {
		if err := db.execute(); err == nil {
			t.Fatalf("%s 只读连接允许写入", db.name)
		}
	}
	if _, err = ro.ReadInventory(t.Context(), t.TempDir()); err == nil {
		t.Fatal("错误工作区被当成空结果")
	}
	if err = ro.Close(); err != nil {
		t.Fatal(err)
	}
	for p, before := range original {
		after, err := os.ReadFile(p)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatalf("只读查询修改文件: %s err=%v", p, err)
		}
	}
}

func TestReadOnlyNeverCreatesOrMigratesDatabase(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.db")
	if _, err := OpenReadOnly(context.Background(), missing); err == nil {
		t.Fatal("缺库未报错")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("创建了缺失数据库")
	}
	for _, version := range []int{1, SupportedSchemaVersion() + 1} {
		path := filepath.Join(t.TempDir(), "archive.db")
		db, err := Open(t.Context(), path)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = db.db.ExecContext(t.Context(), "DELETE FROM schema_migrations"); err != nil {
			t.Fatal(err)
		}
		if _, err = db.db.ExecContext(t.Context(), "INSERT INTO schema_migrations(version,applied_at) VALUES(?, 'fixture')", version); err != nil {
			t.Fatal(err)
		}
		_ = db.Close()
		before, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if ro, err := OpenReadOnly(t.Context(), path); err == nil {
			_ = ro.Close()
			t.Fatalf("不兼容 schema 被接受: %d", version)
		}
		after, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(before, after) {
			t.Fatal("只读打开执行了迁移")
		}
	}
}
