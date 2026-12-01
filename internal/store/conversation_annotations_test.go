// 中文说明：验证收藏、标签和备注只写入 archive.db，支持组合筛选并随会话派生数据清理。
package store

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"codex-chronicle.local/internal/application"
)

func TestConversationAnnotationsSaveReadFilterAndWorkspaceIsolation(t *testing.T) {
	ctx := context.Background()
	archive, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	root := filepath.Join(t.TempDir(), "codex-home")
	item, err := archive.SaveConversationAnnotation(ctx, root, "conversation-a", true, "保留这个会话", []string{"发布", "常用", "发布"})
	if err != nil {
		t.Fatal(err)
	}
	if !item.Favorite || item.Note != "保留这个会话" || !reflect.DeepEqual(item.Tags, []string{"发布", "常用"}) {
		t.Fatalf("unexpected saved annotation: %+v", item)
	}
	items, err := archive.ConversationAnnotations(ctx, root, []string{"conversation-a", "conversation-b"})
	if err != nil {
		t.Fatal(err)
	}
	if !items["conversation-a"].Favorite || items["conversation-b"].Favorite || !reflect.DeepEqual(items["conversation-b"].Tags, []string{}) {
		t.Fatalf("unexpected annotation read: %+v", items)
	}
	favorite := true
	filtered, err := archive.FilterConversationAnnotationIDs(ctx, root, []string{"conversation-a", "conversation-b"}, "发布", &favorite)
	if err != nil || !reflect.DeepEqual(filtered, map[string]bool{"conversation-a": true}) {
		t.Fatalf("combined favorite/tag filter mismatch: ids=%v err=%v", filtered, err)
	}
	filtered, err = archive.FilterConversationAnnotationIDs(ctx, root+"-other", []string{"conversation-a", "conversation-b"}, "发布", &favorite)
	if err != nil || len(filtered) != 0 {
		t.Fatalf("annotation leaked across workspace roots: ids=%v err=%v", filtered, err)
	}
	if _, err := archive.SaveConversationAnnotation(ctx, root, "conversation-a", false, "", nil); err != nil {
		t.Fatal(err)
	}
	items, err = archive.ConversationAnnotations(ctx, root, []string{"conversation-a"})
	if err != nil || items["conversation-a"].Favorite || items["conversation-a"].Note != "" || len(items["conversation-a"].Tags) != 0 {
		t.Fatalf("clearing annotation left derived values: item=%+v err=%v", items["conversation-a"], err)
	}
}

func TestConversationAnnotationsRejectInvalidTagsAndNotes(t *testing.T) {
	for _, test := range []struct {
		name string
		tags []string
		note string
	}{
		{name: "超过标签长度", tags: []string{strings.Repeat("标", 41)}},
		{name: "备注超过上限", note: strings.Repeat("n", 10_001)},
	} {
		t.Run(test.name, func(t *testing.T) {
			archive, err := Open(t.Context(), ":memory:")
			if err != nil {
				t.Fatal(err)
			}
			defer archive.Close()
			if _, err := archive.SaveConversationAnnotation(t.Context(), filepath.Join(t.TempDir(), "root"), "conversation-a", false, test.note, test.tags); err == nil {
				t.Fatal("invalid annotation was accepted")
			}
		})
	}
}

func TestSyncInventoryRemovesAnnotationsForDisappearedConversations(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	rollout := filepath.Join(root, "rollout.jsonl")
	content := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-cleanup\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"input_text\":\"派生标注清理\"}]}}\n"
	if err := os.WriteFile(rollout, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	scanner := application.NewScanner()
	report, err := scanner.Scan(ctx, root)
	if err != nil || len(report.Conversations) != 1 {
		t.Fatalf("synthetic conversation scan failed: count=%d err=%v", len(report.Conversations), err)
	}
	if _, err := archive.SyncInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	id := report.Conversations[0].ID
	if _, err := archive.SaveConversationAnnotation(ctx, root, id, true, "note", []string{"tag"}); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(rollout); err != nil {
		t.Fatal(err)
	}
	updated, err := scanner.Scan(ctx, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := archive.SyncInventory(ctx, updated); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := archive.db.QueryRowContext(ctx, `SELECT count(*) FROM conversation_annotations WHERE conversation_id=?`, id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan annotation remained after derived conversation removal: count=%d err=%v", count, err)
	}
	if err := archive.db.QueryRowContext(ctx, `SELECT count(*) FROM conversation_tags WHERE conversation_id=?`, id).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orphan tags remained after derived conversation removal: count=%d err=%v", count, err)
	}
}

func TestRemoveConversationDerivedRemovesAnnotationAndTags(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "rollout.jsonl")
	body := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-delete\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"派生数据删除\"}]}}\n"
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	report, err := application.NewScanner().Scan(ctx, root)
	if err != nil || len(report.Conversations) != 1 {
		t.Fatalf("synthetic conversation unavailable: conversations=%d err=%v", len(report.Conversations), err)
	}
	id := report.Conversations[0].ID
	if _, err := archive.SyncInventory(ctx, report); err != nil {
		t.Fatal(err)
	}
	if _, err := archive.SaveConversationAnnotation(ctx, root, id, true, "note", []string{"tag"}); err != nil {
		t.Fatal(err)
	}
	if err := archive.RemoveConversationDerived(ctx, root, id); err != nil {
		t.Fatal(err)
	}
	var annotations, tags int
	if err := archive.db.QueryRowContext(ctx, `SELECT count(*) FROM conversation_annotations WHERE conversation_id=?`, id).Scan(&annotations); err != nil {
		t.Fatal(err)
	}
	if err := archive.db.QueryRowContext(ctx, `SELECT count(*) FROM conversation_tags WHERE conversation_id=?`, id).Scan(&tags); err != nil {
		t.Fatal(err)
	}
	if annotations != 0 || tags != 0 {
		t.Fatalf("deleted conversation left annotations/tags: %d/%d", annotations, tags)
	}
}
