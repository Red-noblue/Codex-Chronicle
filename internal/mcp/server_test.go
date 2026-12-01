// 中文说明：验证 MCP legacy 握手、工具只读白名单、参数校验和合成会话读写路径。
package mcp

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codex-chronicle.local/internal/api"
	"codex-chronicle.local/internal/store"
)

func testService(t *testing.T) (*service, string) {
	t.Helper()
	root := t.TempDir()
	content := strings.Join([]string{
		`{"timestamp":"2026-11-01T09:00:00Z","type":"session_meta","payload":{"id":"mcp-session","cwd":"/fixture/project","model":"gpt-test"}}`,
		`{"timestamp":"2026-11-01T09:01:00Z","type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"MCP 合成检索关键词"}]}}`,
		`{"timestamp":"2026-11-01T09:02:00Z","type":"response_item","payload":{"type":"message","role":"assistant","content":[{"type":"output_text","text":"仅用于 MCP 验收的回答"}]}}`,
	}, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(root, "rollout-mcp.jsonl"), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	archive, err := store.Open(context.Background(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	server := api.NewServerWithStore(root, archive)
	t.Cleanup(func() { server.Close(); _ = archive.Close() })
	return &service{handler: server.Handler(), maxBytes: defaultMaxBytes}, root
}

func TestInitializeAndToolsListExposeReadOnlySurface(t *testing.T) {
	s, _ := testService(t)
	response, reply := s.handle(rpcMessage{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "initialize", Params: json.RawMessage(`{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"test","version":"1"}}`)})
	if !reply || response.Error != nil {
		t.Fatalf("握手失败: %+v", response)
	}
	response, reply = s.handle(rpcMessage{JSONRPC: "2.0", ID: json.RawMessage(`2`), Method: "tools/list"})
	if !reply || response.Error != nil {
		t.Fatalf("工具列表失败: %+v", response)
	}
	tools := response.Result.(map[string]any)["tools"].([]map[string]any)
	if len(tools) != 4 {
		t.Fatalf("工具数量=%d", len(tools))
	}
	for _, tool := range tools {
		name := tool["name"].(string)
		if strings.Contains(name, "delete") || strings.Contains(name, "archive") || strings.Contains(name, "restore") || strings.Contains(name, "cleanup") {
			t.Fatalf("暴露了写工具: %s", name)
		}
	}
}

func TestModernPerRequestMetadataIsAcceptedWithoutInitialize(t *testing.T) {
	s, _ := testService(t)
	response, reply := s.handle(rpcMessage{JSONRPC: "2.0", ID: json.RawMessage(`1`), Method: "tools/list", Meta: map[string]any{
		"io.modelcontextprotocol/protocolVersion":    modernProtocolVersion,
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
	}})
	if !reply || response.Error != nil {
		t.Fatalf("现代 MCP 请求失败: %+v", response)
	}
}

func TestReadOnlyToolsAndInvalidArguments(t *testing.T) {
	s, _ := testService(t)
	text, err := s.call("search_sessions", map[string]any{"query": "MCP 合成检索关键词"})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "MCP") {
		t.Fatalf("搜索结果缺少命中: %s", text)
	}
	list, _, err := s.request("/api/v1/conversations?limit=10")
	if err != nil {
		t.Fatal(err)
	}
	items := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("会话数量=%d", len(items))
	}
	id := items[0].(map[string]any)["id"].(string)
	text, err = s.call("get_session", map[string]any{"session_id": id})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "MCP") {
		t.Fatalf("会话结果缺少正文: %s", text)
	}
	if _, err = s.call("list_projects", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.call("get_stats", map[string]any{}); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		args map[string]any
	}{
		{"search_sessions", map[string]any{}}, {"search_sessions", map[string]any{"query": ""}},
		{"get_session", map[string]any{}}, {"get_stats", map[string]any{"unexpected": true}},
	} {
		if _, err := s.call(test.name, test.args); err == nil {
			t.Fatalf("错误参数未拒绝: %s", test.name)
		}
	}
	if _, err := s.call("delete_session", map[string]any{}); err == nil {
		t.Fatal("未知写工具未拒绝")
	}
	s.maxBytes = 1024
	limited, err := s.call("get_session", map[string]any{"session_id": id, "max_bytes": float64(1024)})
	if err != nil {
		t.Fatal(err)
	}
	var limitedObject map[string]any
	if err := json.Unmarshal([]byte(limited), &limitedObject); err != nil {
		t.Fatalf("截断结果必须是有效 JSON: %v", err)
	}
	if limitedObject["truncated"] != true || limitedObject["truncated_at"] == "" {
		t.Fatalf("缺少截断位置标记: %s", limited)
	}
}
