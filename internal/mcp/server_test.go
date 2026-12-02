// 中文说明：通过官方 SDK 客户端验证新旧协议、只读工具、严格 Schema、完整分页、中文分段与来源失效边界。
package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/compat"
	"codex-chronicle.local/internal/store"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func testService(t *testing.T, count int, text string) (*service, string, string) {
	t.Helper()
	root := t.TempDir()
	var content strings.Builder
	content.WriteString(`{"timestamp":"2026-11-01T09:00:00Z","type":"session_meta","payload":{"id":"mcp-session","cwd":"/fixture/project","model":"gpt-test"}}` + "\n")
	for i := 0; i < count; i++ {
		b, _ := json.Marshal(map[string]any{"timestamp": "2026-11-01T09:01:00Z", "type": "response_item", "payload": map[string]any{"type": "message", "role": "user", "content": []any{map[string]string{"type": "input_text", "text": fmt.Sprintf("%s %d", text, i)}}}})
		content.Write(b)
		content.WriteByte('\n')
	}
	if err := os.WriteFile(filepath.Join(root, "rollout.jsonl"), []byte(content.String()), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "archive.db")
	archive, err := store.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	report, err := application.NewScanner().Scan(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = archive.SyncInventory(t.Context(), report); err != nil {
		t.Fatal(err)
	}
	if _, err = archive.BuildSearchIndex(t.Context(), report, nil); err != nil {
		t.Fatal(err)
	}
	if err = archive.Close(); err != nil {
		t.Fatal(err)
	}
	s, err := newService(t.Context(), root, path, "test-version", defaultMaxBytes, "")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.archive.Close() })
	return s, root, compat.StableConversationID("mcp-session")
}

func sdkSession(t *testing.T, s *service, version string) *sdk.ClientSession {
	t.Helper()
	serverTransport, clientTransport := sdk.NewInMemoryTransports()
	server, err := s.sdkServer().Connect(t.Context(), serverTransport, nil)
	if err != nil {
		t.Fatal(err)
	}
	client, err := sdk.NewClient(&sdk.Implementation{Name: "chronicle-regression", Version: "1"}, nil).Connect(t.Context(), clientTransport, &sdk.ClientSessionOptions{ProtocolVersion: version})
	if err != nil {
		_ = server.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = client.Close(); _ = server.Close() })
	return client
}

func TestSDKProtocolsSchemasAndReadOnlyTools(t *testing.T) {
	for _, version := range []string{legacyProtocolVersion, modernProtocolVersion} {
		t.Run(version, func(t *testing.T) {
			s, _, _ := testService(t, 1, "MCP 合成检索关键词")
			client := sdkSession(t, s, version)
			list, err := client.ListTools(t.Context(), nil)
			if err != nil {
				t.Fatal(err)
			}
			if len(list.Tools) != 4 {
				t.Fatalf("只读工具数量错误: %d", len(list.Tools))
			}
			for _, tool := range list.Tools {
				if tool.Annotations == nil || !tool.Annotations.ReadOnlyHint {
					t.Fatalf("缺少只读说明: %+v", tool)
				}
				b, _ := json.Marshal(tool.InputSchema)
				if strings.Contains(string(b), `"required":null`) {
					t.Fatal("Schema 的 required 不能是 null")
				}
			}
			for _, test := range []struct {
				name string
				args map[string]any
			}{
				{"search_sessions", map[string]any{"query": "MCP", "model": 42}}, {"get_session", map[string]any{"session_id": "x", "cursor": 42}},
				{"list_projects", map[string]any{"limit": 1.2}}, {"get_stats", map[string]any{"unexpected": true}}, {"delete_session", map[string]any{}},
			} {
				result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: test.name, Arguments: test.args})
				if err == nil && !result.IsError {
					t.Fatalf("错误参数或写工具被接受: %s %+v", test.name, test.args)
				}
			}
			result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "search_sessions", Arguments: map[string]any{"query": "MCP"}})
			if err != nil || result.IsError || result.StructuredContent == nil {
				t.Fatalf("有效搜索失败: %+v err=%v", result, err)
			}
		})
	}
}

func TestSessionChunksPreserveUTF8AndStrictBudget(t *testing.T) {
	body := strings.Repeat("中文🙂", 400)
	s, _, id := testService(t, 1, body)
	s.maxBytes = 1024
	client := sdkSession(t, s, modernProtocolVersion)
	cursor := ""
	var joined strings.Builder
	parts := 0
	for {
		result, err := client.CallTool(t.Context(), &sdk.CallToolParams{Name: "get_session", Arguments: map[string]any{"session_id": id, "cursor": cursor, "max_bytes": 2048}})
		if err != nil || result.IsError {
			encoded, _ := json.Marshal(result)
			t.Fatalf("续读失败: %s err=%v", encoded, err)
		}
		b, _ := json.Marshal(result)
		if len(b) > 1024 {
			t.Fatalf("返回超过服务端上限: %d", len(b))
		}
		raw, _ := json.Marshal(result.StructuredContent)
		var page struct {
			Items []struct {
				Text string `json:"text"`
				Role string `json:"role"`
			} `json:"items"`
			More bool   `json:"has_more"`
			Next string `json:"next_cursor"`
		}
		if err = json.Unmarshal(raw, &page); err != nil {
			t.Fatal(err)
		}
		for _, item := range page.Items {
			if !utf8.ValidString(item.Text) {
				t.Fatal("中文被截断")
			}
			if item.Role == "user" {
				joined.WriteString(item.Text)
			}
		}
		parts++
		if parts > 1000 {
			t.Fatal("游标未取得进展")
		}
		if !page.More {
			break
		}
		if page.Next == "" || page.Next == cursor {
			t.Fatal("缺少可续读游标")
		}
		cursor = page.Next
	}
	if parts < 2 || joined.String() != body+" 0" {
		t.Fatalf("完整内容未还原: parts=%d bytes=%d want=%d", parts, joined.Len(), len(body)+2)
	}
}

func TestSearchPagesBeyondOldLimitAndBindCursor(t *testing.T) {
	s, root, id := testService(t, 605, "分页检索关键词")
	cursor := ""
	seen := map[string]bool{}
	firstCursor := ""
	for page := 0; page < 200; page++ {
		value, err := s.call(t.Context(), "search_sessions", arguments{Query: "分页检索关键词", Limit: 30, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		if s.resultSize(value) > s.maxBytes {
			t.Fatal("搜索结果超限")
		}
		b, _ := json.Marshal(value["items"])
		var hits []struct {
			Start int64 `json:"start"`
		}
		_ = json.Unmarshal(b, &hits)
		for _, hit := range hits {
			key := fmt.Sprint(hit.Start)
			if seen[key] {
				t.Fatalf("重复命中: %s", key)
			}
			seen[key] = true
		}
		if value["has_more"] != true {
			break
		}
		cursor, _ = value["next_cursor"].(string)
		if firstCursor == "" {
			firstCursor = cursor
		}
		if cursor == "" {
			t.Fatal("缺失游标")
		}
	}
	if len(seen) != 605 {
		t.Fatalf("分页遗漏: %d / 605", len(seen))
	}
	if _, err := s.call(t.Context(), "get_session", arguments{SessionID: id, Cursor: firstCursor}); err == nil || !strings.Contains(err.Error(), "CURSOR_SCOPE_MISMATCH") {
		t.Fatalf("跨工具游标未拒绝: %v", err)
	}
	f, err := os.OpenFile(filepath.Join(root, "rollout.jsonl"), os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("{}\n")
	_ = f.Close()
	if _, err = s.call(t.Context(), "search_sessions", arguments{Query: "分页检索关键词", Cursor: firstCursor}); err == nil || !strings.Contains(err.Error(), "SOURCE_CHANGED") {
		t.Fatalf("来源变化仍接受旧游标: %v", err)
	}
}

func TestCancellationAndUnavailableCatalog(t *testing.T) {
	s, _, _ := testService(t, 1, "只读")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := s.call(ctx, "get_stats", arguments{}); err != context.Canceled {
		t.Fatalf("取消未生效: %v", err)
	}
	missing := filepath.Join(t.TempDir(), "missing.db")
	if _, err := newService(t.Context(), t.TempDir(), missing, "test", defaultMaxBytes, ""); err == nil {
		t.Fatal("不存在的数据库被自动创建")
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("只读启动创建了数据库")
	}
}
