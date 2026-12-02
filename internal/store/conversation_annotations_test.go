// 中文说明：验证收藏、标签和备注只写入 archive.db，支持组合筛选并在会话暂时消失时保留。
package store

import (
	"context"
	"errors"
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

func TestConversationAnnotationConcurrentConnectionsRejectSameOldVersion(t *testing.T) {
	database := filepath.Join(t.TempDir(), "archive.db")
	first, err := Open(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer first.Close()
	second, err := Open(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer second.Close()
	root := t.TempDir()
	initial, err := first.SaveConversationAnnotation(t.Context(), root, "c1", false, "原备注", nil)
	if err != nil {
		t.Fatal(err)
	}
	start := make(chan struct{})
	results := make(chan error, 2)
	for index, database := range []*Store{first, second} {
		go func() {
			<-start
			_, err := database.SaveConversationAnnotationIfUnchanged(t.Context(), root, "c1", true, []string{"页面甲", "页面乙"}[index], nil, initial.UpdatedAt)
			results <- err
		}()
	}
	close(start)
	successes, conflicts := 0, 0
	for range 2 {
		err := <-results
		if err == nil {
			successes++
		} else if errors.Is(err, ErrAnnotationConflict) {
			conflicts++
		} else {
			t.Fatalf("并发保存出现非冲突错误: %v", err)
		}
	}
	if successes != 1 || conflicts != 1 {
		t.Fatalf("同一版本只允许一次成功: successes=%d conflicts=%d", successes, conflicts)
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

func TestScannerKeepsConversationIDWhenRolloutReturns(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	rollout := filepath.Join(root, "rollout.jsonl")
	content := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-restore\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"input_text\":\"恢复会话 ID\"}]}}\n"
	if err := os.WriteFile(rollout, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	scanner := application.NewScanner()
	initial, err := scanner.Scan(ctx, root)
	if err != nil || len(initial.Conversations) != 1 {
		t.Fatalf("初次扫描合成会话失败: count=%d err=%v", len(initial.Conversations), err)
	}
	if err := os.Remove(rollout); err != nil {
		t.Fatal(err)
	}
	if _, err := scanner.Scan(ctx, root); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(rollout, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := scanner.Scan(ctx, root)
	if err != nil || len(restored.Conversations) != 1 {
		t.Fatalf("恢复后的合成会话扫描失败: count=%d err=%v", len(restored.Conversations), err)
	}
	if restored.Conversations[0].ID != initial.Conversations[0].ID {
		t.Fatalf("同一 rollout 恢复后会话 ID 改变: before=%q after=%q", initial.Conversations[0].ID, restored.Conversations[0].ID)
	}
}

func TestSyncInventoryRetainsAnnotationsUntilConversationReturns(t *testing.T) {
	ctx := context.Background()
	root := t.TempDir()
	rollout := filepath.Join(root, "rollout.jsonl")
	content := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-cleanup\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"input_text\":\"派生标注恢复\"}]}}\n"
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
	want := ConversationAnnotation{ConversationID: id, Favorite: true, Note: "恢复后仍保留", Tags: []string{"发布", "常用"}}
	if _, err := archive.SaveConversationAnnotation(ctx, root, id, want.Favorite, want.Note, []string{"发布", "常用"}); err != nil {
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
	if err := os.WriteFile(rollout, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := scanner.Scan(ctx, root)
	if err != nil || len(restored.Conversations) != 1 || restored.Conversations[0].ID != id {
		t.Fatalf("恢复后会话 ID 不稳定: conversations=%+v err=%v", restored.Conversations, err)
	}
	if _, err := archive.SyncInventory(ctx, restored); err != nil {
		t.Fatal(err)
	}
	items, err := archive.ConversationAnnotations(ctx, root, []string{id})
	if err != nil || !items[id].Favorite || items[id].Note != want.Note || !reflect.DeepEqual(items[id].Tags, want.Tags) {
		t.Fatalf("会话恢复后标注未保留: item=%+v want=%+v err=%v", items[id], want, err)
	}
}

func TestRemoveConversationDerivedRetainsAnnotationsUntilConversationReturns(t *testing.T) {
	ctx := t.Context()
	root := t.TempDir()
	path := filepath.Join(root, "rollout.jsonl")
	body := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-delete\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"派生数据恢复\"}]}}\n"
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
	want := ConversationAnnotation{ConversationID: id, Favorite: true, Note: "恢复后仍保留", Tags: []string{"发布", "常用"}}
	if _, err := archive.SaveConversationAnnotation(ctx, root, id, want.Favorite, want.Note, []string{"发布", "常用"}); err != nil {
		t.Fatal(err)
	}
	if err := archive.RemoveConversationDerived(ctx, root, id); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	restored, err := application.NewScanner().Scan(ctx, root)
	if err != nil || len(restored.Conversations) != 1 || restored.Conversations[0].ID != id {
		t.Fatalf("恢复后会话 ID 不稳定: conversations=%+v err=%v", restored.Conversations, err)
	}
	if _, err := archive.SyncInventory(ctx, restored); err != nil {
		t.Fatal(err)
	}
	items, err := archive.ConversationAnnotations(ctx, root, []string{id})
	if err != nil || !items[id].Favorite || items[id].Note != want.Note || !reflect.DeepEqual(items[id].Tags, want.Tags) {
		t.Fatalf("派生数据移除路径恢复后标注未保留: item=%+v want=%+v err=%v", items[id], want, err)
	}
}

func TestConversationTagsReuseWorkspaceCatalog(t *testing.T) {
	archive, err := Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	for _, item := range []struct {
		root, id string
		tags     []string
	}{
		{"/a", "1", []string{"论文书写", "Review", "100%"}}, {"/a", "2", []string{"论文书写", "review"}}, {"/b", "3", []string{"其他工作区"}},
	} {
		if _, err := archive.SaveConversationAnnotation(t.Context(), item.root, item.id, false, "", item.tags); err != nil {
			t.Fatal(err)
		}
	}
	tags, more, err := archive.ConversationTags(t.Context(), "/a", "论文", 20)
	if err != nil || more || len(tags) != 1 || tags[0].Name != "论文书写" || tags[0].Count != 2 {
		t.Fatalf("tags=%+v more=%v err=%v", tags, more, err)
	}
	tags, more, err = archive.ConversationTags(t.Context(), "/a", "", 1)
	if err != nil || !more || len(tags) != 1 {
		t.Fatalf("分页失败: %+v %v %v", tags, more, err)
	}
	tags, _, err = archive.ConversationTags(t.Context(), "/a", "%", 20)
	if err != nil || len(tags) != 1 || tags[0].Name != "100%" {
		t.Fatalf("通配符应作为文字: %+v %v", tags, err)
	}
	tags, _, err = archive.ConversationTags(t.Context(), "/b", "", 20)
	if err != nil || len(tags) != 1 || tags[0].Name != "其他工作区" {
		t.Fatalf("工作区泄漏: %+v %v", tags, err)
	}
}

func TestSaveConversationAnnotationReusesExistingTagSpelling(t *testing.T) {
	archive, err := Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	if _, err = archive.SaveConversationAnnotation(t.Context(), "/a", "1", false, "", []string{"Review"}); err != nil {
		t.Fatal(err)
	}
	saved, err := archive.SaveConversationAnnotation(t.Context(), "/a", "2", false, "", []string{"review"})
	if err != nil || len(saved.Tags) != 1 || saved.Tags[0] != "Review" {
		t.Fatalf("同名标签未复用: %+v %v", saved, err)
	}
}
