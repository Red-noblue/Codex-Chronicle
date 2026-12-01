// 中文说明：验证批量会话标注 API 只展示当前文件 inventory 中存在的会话。
package api

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/store"
)

func TestConversationAnnotationsAPIHidesAnnotationWhenRolloutDisappears(t *testing.T) {
	root := t.TempDir()
	rollout := filepath.Join(root, "rollout.jsonl")
	content := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-api\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"input_text\":\"当前 inventory 标注读取\"}]}}\n"
	if err := os.WriteFile(rollout, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := store.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	report, err := application.NewScanner().Scan(t.Context(), root)
	if err != nil || len(report.Conversations) != 1 {
		t.Fatalf("标注 API 测试会话扫描失败: count=%d err=%v", len(report.Conversations), err)
	}
	if _, err := archive.SyncInventory(t.Context(), report); err != nil {
		t.Fatal(err)
	}
	id := report.Conversations[0].ID
	if _, err := archive.SaveConversationAnnotation(t.Context(), root, id, true, "暂时不要展示", []string{"暂存"}); err != nil {
		t.Fatal(err)
	}
	server := NewServerWithStore(root, archive)
	defer server.Close()
	if err := os.Remove(rollout); err != nil {
		t.Fatal(err)
	}

	response := apiJSON(t, server.Handler(), http.MethodGet, "/api/v1/conversation-annotations?ids="+id, "")
	if response.Code != http.StatusOK {
		t.Fatalf("批量标注 API 状态错误: status=%d body=%s", response.Code, response.Body)
	}
	var result struct {
		Items map[string]store.ConversationAnnotation `json:"items"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	item := result.Items[id]
	if item.ConversationID != id || item.Favorite || item.Note != "" || len(item.Tags) != 0 {
		t.Fatalf("rollout 已从当前 inventory 消失，但批量 API 泄漏旧标注: %+v", item)
	}
}
