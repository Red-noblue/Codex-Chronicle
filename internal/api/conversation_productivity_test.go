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
		{name: "成功保存和回读", body: `{"favorite":true,"tags":["发布","常用"],"note":"稍后复查"}`, wantStatus: http.StatusOK},
		{name: "非法标签参数", body: `{"favorite":true,"tags":["` + strings.Repeat("标", 41) + `"]}`, wantStatus: http.StatusBadRequest},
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
