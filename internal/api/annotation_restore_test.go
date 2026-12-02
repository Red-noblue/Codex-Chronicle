// 中文说明：使用临时合成会话走完整归档、删除、恢复 HTTP 流程，验证标注、筛选、重启持久化与工作区隔离。
package api

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"codex-chronicle.local/internal/activity"
	"codex-chronicle.local/internal/compat"
	"codex-chronicle.local/internal/lifecycle"
	"codex-chronicle.local/internal/operation"
	"codex-chronicle.local/internal/store"
)

func TestAnnotationsSurviveArchiveRestoreAndRestart(t *testing.T) {
	for _, trash := range []bool{true, false} {
		name := "归档后永久删除合成源文件"
		if trash {
			name = "归档并移至隔离回收站"
		}
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			path := filepath.Join(root, "rollout.jsonl")
			content := []byte("{\"type\":\"session_meta\",\"payload\":{\"id\":\"annotation-lifecycle\"}}\n{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"标注恢复全链路\"}]}}\n")
			if err := os.WriteFile(path, content, 0o600); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, "session_index.jsonl"), []byte("{\"id\":\"annotation-lifecycle\"}\n"), 0o600); err != nil {
				t.Fatal(err)
			}
			databasePath := filepath.Join(t.TempDir(), "archive.db")
			archive, err := store.Open(t.Context(), databasePath)
			if err != nil {
				t.Fatal(err)
			}
			options := &LifecycleOptions{Enabled: true, FixtureOnly: true, Descriptor: compat.SyntheticFixtureDescriptor(),
				ArchiveRoot: filepath.Join(t.TempDir(), "archives"), JournalRoot: filepath.Join(t.TempDir(), "journals"), TrashRoot: filepath.Join(t.TempDir(), "trash"),
				ActivityOptions: &activity.Options{Interval: time.Millisecond, DisableProcessProbe: true, Conservative: false}}
			options.ControlPlaneMutation, err = compat.NewSyntheticSQLiteMutation(filepath.Join(options.JournalRoot, "snapshots"))
			if err != nil {
				t.Fatal(err)
			}
			server := NewServerWithOptions(root, archive, options)
			t.Cleanup(func() { server.Close(); _ = archive.Close() })
			handler := workspaceTestHandler(server)
			id := compat.StableConversationID("annotation-lifecycle")
			annotationPath := "/api/v1/conversations/" + id + "/annotation"
			// API 将标签按名称排序返回，比较完整内容而非用户输入顺序。
			want := store.ConversationAnnotation{ConversationID: id, Favorite: true, Note: "恢复后继续复查", Tags: []string{"待审查", "论文书写"}}
			saved := apiJSON(t, handler, http.MethodPut, annotationPath, `{"expected_updated_at":"","favorite":true,"note":"恢复后继续复查","tags":["论文书写","待审查"]}`)
			if saved.Code != http.StatusOK {
				t.Fatalf("保存标注失败: %d %s", saved.Code, saved.Body)
			}
			body, _ := json.Marshal(map[string]any{"conversation_id": id, "archive": true, "archive_local": true, "trash": trash, "permanent_delete": !trash})
			deleted := executeReviewedAPI(t, handler, "/api/v1/operations/execute", string(body))
			var deletion struct {
				Result operation.SagaResult `json:"result"`
			}
			if deleted.Code != http.StatusOK || json.Unmarshal(deleted.Body.Bytes(), &deletion) != nil || deletion.Result.Phase != lifecycle.PhaseCommitted {
				t.Fatalf("归档删除失败: %d %s", deleted.Code, deleted.Body)
			}
			entry, err := lifecycle.LoadJournal(t.Context(), deletion.Result.JournalPath)
			if err != nil || entry.ArchivePath == "" || (trash && len(entry.Receipts) == 0) {
				t.Fatalf("归档或回收站回执缺失: entry=%+v err=%v", entry, err)
			}
			if _, err := os.Stat(path); !os.IsNotExist(err) {
				t.Fatalf("源文件未从合成工作区移除: %v", err)
			}
			if response := apiJSON(t, handler, http.MethodPost, "/api/v1/catalog/sync", ""); response.Code != http.StatusOK {
				t.Fatalf("删除后同步失败: %s", response.Body)
			}
			missing := apiJSON(t, handler, http.MethodGet, annotationPath, "")
			filteredPath := "/api/v1/conversations?favorite=true&tag=" + url.QueryEscape("论文书写")
			if missing.Code != http.StatusNotFound || len(apiConversationIDs(t, handler)) != 0 {
				t.Fatalf("删除后的会话或标注仍显示: status=%d body=%s", missing.Code, missing.Body)
			}
			preview := executionJSON(t, handler, "/api/v1/archives/local/restore/preview", localArchiveRestoreRequest{ArchivePath: entry.ArchivePath, TargetRoot: root, SourceOperationID: entry.OperationID})
			var restore struct {
				ID string `json:"restore_operation_id"`
			}
			if preview.Code != http.StatusOK || json.Unmarshal(preview.Body.Bytes(), &restore) != nil || restore.ID == "" {
				t.Fatalf("恢复预览失败: %d %s", preview.Code, preview.Body)
			}
			result := executionJSON(t, handler, "/api/v1/archives/local/restore/execute", localArchiveRestoreRequest{RestoreOperationID: restore.ID})
			if result.Code != http.StatusOK {
				t.Fatalf("恢复执行失败: %d %s", result.Code, result.Body)
			}
			if restored, err := os.ReadFile(path); err != nil || !reflect.DeepEqual(restored, content) {
				t.Fatalf("恢复后的源文件内容不一致: err=%v", err)
			}
			assertAnnotation := func(stage string) {
				t.Helper()
				response := apiJSON(t, handler, http.MethodGet, annotationPath, "")
				var actual struct {
					Annotation store.ConversationAnnotation `json:"annotation"`
				}
				if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &actual) != nil || actual.Annotation.ConversationID != want.ConversationID || actual.Annotation.Favorite != want.Favorite || actual.Annotation.Note != want.Note || !reflect.DeepEqual(actual.Annotation.Tags, want.Tags) {
					t.Fatalf("%s 标注不一致: %d %s", stage, response.Code, response.Body)
				}
				filtered := apiJSON(t, handler, http.MethodGet, filteredPath, "")
				var list struct {
					Items []struct {
						ID string `json:"id"`
					} `json:"items"`
				}
				if filtered.Code != http.StatusOK || json.Unmarshal(filtered.Body.Bytes(), &list) != nil || len(list.Items) != 1 || list.Items[0].ID != id {
					t.Fatalf("%s 收藏与标签组合筛选未恢复: %s", stage, filtered.Body)
				}
			}
			assertAnnotation("恢复后")
			server.Close()
			if err := archive.Close(); err != nil {
				t.Fatal(err)
			}
			archive, err = store.Open(t.Context(), databasePath)
			if err != nil {
				t.Fatal(err)
			}
			server = NewServerWithOptions(root, archive, options)
			handler = workspaceTestHandler(server)
			assertAnnotation("服务与数据库重开后")
			otherRoot := t.TempDir()
			if err := os.WriteFile(filepath.Join(otherRoot, "rollout.jsonl"), content, 0o600); err != nil {
				t.Fatal(err)
			}
			other := NewServerWithStore(otherRoot, archive)
			defer other.Close()
			response := apiJSON(t, other.Handler(), http.MethodGet, annotationPath, "")
			var isolated struct {
				Annotation store.ConversationAnnotation `json:"annotation"`
			}
			if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &isolated) != nil || isolated.Annotation.Favorite || isolated.Annotation.Note != "" || len(isolated.Annotation.Tags) != 0 {
				t.Fatalf("同 ID 的其他工作区串入标注: %d %s", response.Code, response.Body)
			}
		})
	}
}
