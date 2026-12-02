// 中文说明：验证会话标注和导出预估 API 的成功、参数错误与不存在会话响应。
package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codex-chronicle.local/internal/store"
)

func productivityFixture(t *testing.T) (*Server, http.Handler, string) {
	t.Helper()
	root := t.TempDir()
	content := "{\"timestamp\":\"2026-11-01T00:00:00Z\",\"type\":\"session_meta\",\"payload\":{\"id\":\"productivity-session\",\"cwd\":\"/fixture/project\"}}\n" +
		"{\"timestamp\":\"2026-11-01T00:01:00Z\",\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"导出需要验证的用户问题\"}]}}\n" +
		"{\"timestamp\":\"2026-11-01T00:02:00Z\",\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"assistant\",\"content\":[{\"type\":\"output_text\",\"text\":\"合成回答内容\"}]}}\n" +
		"{\"timestamp\":\"2026-11-01T00:03:00Z\",\"type\":\"event_msg\",\"payload\":{\"type\":\"tool_call\",\"name\":\"fixture-tool\",\"text\":\"合成技术证据\"}}\n"
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	server := NewServerWithStore(root, archive)
	t.Cleanup(func() { server.Close(); _ = archive.Close() })
	ids := apiConversationIDs(t, server.Handler())
	if len(ids) != 1 {
		t.Fatalf("expected one synthetic conversation, found %d", len(ids))
	}
	return server, workspaceTestHandler(server), ids[0]
}

func productivityRequest(t *testing.T, handler http.Handler, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest(method, path, strings.NewReader(body)))
	return response
}

func TestConversationAnnotationAPI(t *testing.T) {
	_, handler, id := productivityFixture(t)
	path := "/api/v1/conversations/" + id + "/annotation"
	for _, test := range []struct {
		name       string
		body       string
		wantStatus int
	}{
		{name: "成功保存和回读", body: `{"expected_updated_at":"","favorite":true,"tags":["发布","常用"],"note":"稍后复查"}`, wantStatus: http.StatusOK},
		{name: "非法标签参数", body: `{"expected_updated_at":"","favorite":true,"tags":["` + strings.Repeat("标", 41) + `"]}`, wantStatus: http.StatusBadRequest},
		{name: "非法 JSON", body: `{`, wantStatus: http.StatusBadRequest},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := productivityRequest(t, handler, http.MethodPut, path, test.body)
			if response.Code != test.wantStatus {
				t.Fatalf("status=%d body=%s; want %d", response.Code, response.Body.String(), test.wantStatus)
			}
		})
	}
	read := productivityRequest(t, handler, http.MethodGet, path, "")
	var response struct {
		Annotation struct {
			Favorite bool     `json:"favorite"`
			Tags     []string `json:"tags"`
			Note     string   `json:"note"`
		} `json:"annotation"`
	}
	if read.Code != http.StatusOK || json.Unmarshal(read.Body.Bytes(), &response) != nil || !response.Annotation.Favorite || response.Annotation.Note != "稍后复查" || len(response.Annotation.Tags) != 2 {
		t.Fatalf("annotation read failed: %d %s", read.Code, read.Body.String())
	}
	missing := productivityRequest(t, handler, http.MethodPut, "/api/v1/conversations/absent/annotation", `{"favorite":true}`)
	if missing.Code != http.StatusNotFound {
		t.Fatalf("missing conversation status=%d body=%s", missing.Code, missing.Body.String())
	}
	filtered := productivityRequest(t, handler, http.MethodGet, "/api/v1/conversations?favorite=true&tag=%E5%8F%91%E5%B8%83&cwd=project&from=2026-11-01", "")
	if filtered.Code != http.StatusOK || !strings.Contains(filtered.Body.String(), id) {
		t.Fatalf("combined annotation filter failed: %d %s", filtered.Code, filtered.Body.String())
	}
	badFilter := productivityRequest(t, handler, http.MethodGet, "/api/v1/conversations?favorite=yes", "")
	if badFilter.Code != http.StatusBadRequest {
		t.Fatalf("invalid favorite query status=%d", badFilter.Code)
	}
	fullText := productivityRequest(t, handler, http.MethodGet, "/api/v1/search?q=%E9%AA%8C%E8%AF%81&conversation_favorite=true&conversation_tag=%E5%8F%91%E5%B8%83&conversation_cwd=project&conversation_from=2026-11-01", "")
	if fullText.Code != http.StatusOK || !strings.Contains(fullText.Body.String(), id) {
		t.Fatalf("full-text and annotation filters did not compose: %d %s", fullText.Code, fullText.Body.String())
	}
	filterHandler, marked, unmarked := annotationFilterFixture(t)
	filtered = productivityRequest(t, filterHandler, http.MethodGet, "/api/v1/conversations?favorite=true&tag=%E5%9B%9E%E5%BD%92", "")
	if filtered.Code != http.StatusOK || !strings.Contains(filtered.Body.String(), marked) || strings.Contains(filtered.Body.String(), unmarked) {
		t.Fatalf("组合标注筛选未排除未标注会话: marked=%v unmarked=%v body=%s", strings.Contains(filtered.Body.String(), marked), strings.Contains(filtered.Body.String(), unmarked), filtered.Body.String())
	}
}

func TestConversationAnnotationRejectsStalePageAndNotifiesWorkspace(t *testing.T) {
	_, handler, id := productivityFixture(t)
	path := "/api/v1/conversations/" + id + "/annotation"
	read := productivityRequest(t, handler, http.MethodGet, path, "")
	var initial struct {
		Annotation store.ConversationAnnotation `json:"annotation"`
	}
	if err := json.Unmarshal(read.Body.Bytes(), &initial); err != nil {
		t.Fatal(err)
	}
	stateBefore := productivityRequest(t, handler, http.MethodGet, "/api/v1/view-state", "")
	save := func(version, note string, favorite bool) *httptest.ResponseRecorder {
		body, _ := json.Marshal(map[string]any{"expected_updated_at": version, "favorite": favorite, "tags": []string{}, "note": note})
		return productivityRequest(t, handler, http.MethodPut, path, string(body))
	}
	a := save(initial.Annotation.UpdatedAt, "页面甲的新备注", false)
	if a.Code != http.StatusOK {
		t.Fatalf("首次保存失败: %d %s", a.Code, a.Body)
	}
	b := save(initial.Annotation.UpdatedAt, "旧草稿", true)
	if b.Code != http.StatusConflict {
		t.Fatalf("旧页面保存必须报冲突: %d %s", b.Code, b.Body)
	}
	latest := productivityRequest(t, handler, http.MethodGet, path, "")
	if !strings.Contains(latest.Body.String(), "页面甲的新备注") {
		t.Fatalf("新备注被覆盖: %s", latest.Body)
	}
	var before, after struct {
		Revision   uint64 `json:"annotation_revision"`
		Generation uint64 `json:"write_generation"`
	}
	_ = json.Unmarshal(stateBefore.Body.Bytes(), &before)
	_ = json.Unmarshal(productivityRequest(t, handler, http.MethodGet, "/api/v1/view-state", "").Body.Bytes(), &after)
	if after.Revision <= before.Revision || after.Generation != before.Generation {
		t.Fatalf("标注须触发专用刷新而不改变源操作代次: before=%+v after=%+v", before, after)
	}
	missing := productivityRequest(t, handler, http.MethodPut, path, `{"favorite":true,"tags":[],"note":"不带版本"}`)
	if missing.Code != http.StatusPreconditionRequired {
		t.Fatalf("缺少版本必须拒绝: %d %s", missing.Code, missing.Body)
	}
	var saved struct {
		Annotation store.ConversationAnnotation `json:"annotation"`
	}
	_ = json.Unmarshal(a.Body.Bytes(), &saved)
	cleared := save(saved.Annotation.UpdatedAt, "", false)
	if cleared.Code != http.StatusOK {
		t.Fatalf("清空标注失败: %d %s", cleared.Code, cleared.Body)
	}
	var empty struct {
		Annotation store.ConversationAnnotation `json:"annotation"`
	}
	_ = json.Unmarshal(productivityRequest(t, handler, http.MethodGet, path, "").Body.Bytes(), &empty)
	if empty.Annotation.UpdatedAt == "" {
		t.Fatal("清空后仍应保留版本以拦截旧草稿")
	}
	if result := save(empty.Annotation.UpdatedAt, "清空后继续编辑", false); result.Code != http.StatusOK {
		t.Fatalf("清空后无法继续保存: %d %s", result.Code, result.Body)
	}
}

func annotationFilterFixture(t *testing.T) (http.Handler, string, string) {
	t.Helper()
	root := t.TempDir()
	for _, item := range []struct {
		name string
		id   string
	}{
		{name: "rollout-a.jsonl", id: "filter-marked"},
		{name: "rollout-b.jsonl", id: "filter-unmarked"},
	} {
		content := "{\"timestamp\":\"2026-11-01T00:00:00Z\",\"type\":\"session_meta\",\"payload\":{\"id\":\"" + item.id + "\",\"cwd\":\"/fixture/project\"}}\n" +
			"{\"timestamp\":\"2026-11-01T00:01:00Z\",\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"筛选测试\"}]}}\n"
		if err := os.WriteFile(filepath.Join(root, item.name), []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	archive, err := store.Open(t.Context(), filepath.Join(t.TempDir(), "archive.db"))
	if err != nil {
		t.Fatal(err)
	}
	server := NewServerWithStore(root, archive)
	t.Cleanup(func() { server.Close(); _ = archive.Close() })
	ids := apiConversationIDs(t, server.Handler())
	if len(ids) != 2 {
		t.Fatalf("期望两个筛选测试会话，实际 %d", len(ids))
	}
	handler := workspaceTestHandler(server)
	put := productivityRequest(t, handler, http.MethodPut, "/api/v1/conversations/"+ids[0]+"/annotation", `{"expected_updated_at":"","favorite":true,"tags":["回归"],"note":""}`)
	if put.Code != http.StatusOK {
		t.Fatalf("写入筛选测试标注失败: %d %s", put.Code, put.Body.String())
	}
	return handler, ids[0], ids[1]
}

func TestConversationAnnotationAPIInitializesArchiveForWorkspaceWithoutArchiveDB(t *testing.T) {
	root := t.TempDir()
	server := NewServerWithStore(root, nil)
	defer server.CloseWorkspaceStores()
	defer server.Close()
	if err := server.configureWorkspaceStore(t.Context(), filepath.Join(t.TempDir(), "workspaces.json")); err != nil {
		t.Fatal(err)
	}
	workspaceRoot := t.TempDir()
	content := "{\"type\":\"session_meta\",\"payload\":{\"id\":\"workspace-annotation\"}}\n" +
		"{\"type\":\"response_item\",\"payload\":{\"type\":\"message\",\"role\":\"user\",\"content\":[{\"type\":\"input_text\",\"text\":\"工作区标注\"}]}}\n"
	if err := os.WriteFile(filepath.Join(workspaceRoot, "rollout.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	body, err := json.Marshal(map[string]string{"root": workspaceRoot})
	if err != nil {
		t.Fatal(err)
	}
	handler := workspaceTestHandler(server)
	added := productivityRequest(t, handler, http.MethodPost, "/api/v1/workspaces", string(body))
	if added.Code != http.StatusCreated {
		t.Fatalf("新增工作区失败: status=%d body=%s", added.Code, added.Body.String())
	}
	var result struct {
		Workspace struct {
			ID        string `json:"id"`
			ArchiveDB string `json:"archive_db"`
		} `json:"workspace"`
	}
	if err := json.Unmarshal(added.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	if result.Workspace.ID == "" || result.Workspace.ArchiveDB == "" {
		t.Fatalf("新增工作区未分配 archive.db: %s", added.Body.String())
	}
	if _, err := os.Stat(result.Workspace.ArchiveDB); err != nil {
		t.Fatalf("新增工作区未创建 archive.db: %v", err)
	}
	selected := productivityRequest(t, handler, http.MethodPost, "/api/v1/workspaces/"+result.Workspace.ID+"/select", "")
	if selected.Code != http.StatusOK {
		t.Fatalf("切换工作区失败: status=%d body=%s", selected.Code, selected.Body.String())
	}
	ids := apiConversationIDs(t, handler)
	if len(ids) != 1 {
		t.Fatalf("期望一个工作区会话，实际 %d", len(ids))
	}
	path := "/api/v1/conversations/" + ids[0] + "/annotation"
	put := productivityRequest(t, handler, http.MethodPut, path, `{"expected_updated_at":"","favorite":true,"tags":["工作区"],"note":"保留"}`)
	if put.Code != http.StatusOK {
		t.Fatalf("新增工作区不能保存标注: status=%d body=%s", put.Code, put.Body.String())
	}
	read := productivityRequest(t, handler, http.MethodGet, path, "")
	if read.Code != http.StatusOK || !strings.Contains(read.Body.String(), "工作区") {
		t.Fatalf("新增工作区不能读取标注: status=%d body=%s", read.Code, read.Body.String())
	}
	batch := apiJSON(t, handler, http.MethodGet, "/api/v1/conversation-annotations?ids="+ids[0], "")
	if batch.Code != http.StatusOK || !strings.Contains(batch.Body.String(), ids[0]) {
		t.Fatalf("新增工作区批量读取标注失败: status=%d body=%s", batch.Code, batch.Body.String())
	}
}

func TestConversationExportPreviewAPI(t *testing.T) {
	_, handler, id := productivityFixture(t)
	path := "/api/v1/conversations/export/preview"
	success := productivityRequest(t, handler, http.MethodPost, path, `{"conversation_ids":["`+id+`"],"format":"markdown","include_technical":false}`)
	var preview struct {
		Format        string `json:"format"`
		EntryCount    int    `json:"entry_count"`
		EstimatedSize int64  `json:"estimated_bytes"`
		Items         []struct {
			ID    string `json:"conversation_id"`
			Count int    `json:"entry_count"`
		} `json:"items"`
	}
	if success.Code != http.StatusOK || json.Unmarshal(success.Body.Bytes(), &preview) != nil || preview.Format != "markdown" || preview.EntryCount < 1 || preview.EstimatedSize <= 0 || len(preview.Items) != 1 || preview.Items[0].ID != id {
		t.Fatalf("valid export preview failed: %d %s", success.Code, success.Body.String())
	}
	technical := productivityRequest(t, handler, http.MethodPost, path, `{"conversation_ids":["`+id+`"],"format":"html","include_technical":true}`)
	var technicalPreview struct {
		Format     string `json:"format"`
		EntryCount int    `json:"entry_count"`
	}
	if technical.Code != http.StatusOK || json.Unmarshal(technical.Body.Bytes(), &technicalPreview) != nil || technicalPreview.Format != "html" || technicalPreview.EntryCount < preview.EntryCount {
		t.Fatalf("technical HTML preview failed: %d %s", technical.Code, technical.Body.String())
	}
	for _, test := range []struct {
		name string
		body string
		want int
	}{
		{name: "非法格式", body: `{"conversation_ids":["` + id + `"],"format":"pdf"}`, want: http.StatusBadRequest},
		{name: "非法空列表", body: `{"conversation_ids":[],"format":"markdown"}`, want: http.StatusBadRequest},
		{name: "不存在会话", body: `{"conversation_ids":["missing-session"],"format":"markdown"}`, want: http.StatusNotFound},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := productivityRequest(t, handler, http.MethodPost, path, test.body)
			if response.Code != test.want {
				t.Fatalf("status=%d body=%s; want %d", response.Code, response.Body.String(), test.want)
			}
		})
	}
}

func TestConversationTagsAPIListsSavedWorkspaceTags(t *testing.T) {
	_, handler, id := productivityFixture(t)
	saved := productivityRequest(t, handler, http.MethodPut, "/api/v1/conversations/"+id+"/annotation", `{"expected_updated_at":"","favorite":false,"tags":["论文书写"],"note":""}`)
	if saved.Code != http.StatusOK {
		t.Fatal(saved.Body.String())
	}
	for _, test := range []struct {
		method, path string
		status       int
	}{
		{http.MethodGet, "/api/v1/conversation-tags?q=论文", http.StatusOK},
		{http.MethodGet, "/api/v1/conversation-tags?limit=invalid", http.StatusBadRequest},
		{http.MethodPost, "/api/v1/conversation-tags", http.StatusMethodNotAllowed},
	} {
		r := productivityRequest(t, handler, test.method, test.path, "")
		if r.Code != test.status {
			t.Fatalf("%s: %d %s", test.path, r.Code, r.Body.String())
		}
		if r.Code == 200 && !strings.Contains(r.Body.String(), "论文书写") {
			t.Fatal(r.Body.String())
		}
	}
}
