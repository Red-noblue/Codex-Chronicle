// 中文说明：提供 Codex Chronicle 的 MCP 只读 stdio 服务；仅允许检索、读取和统计四类工具。
package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"

	"codex-chronicle.local/internal/api"
	"codex-chronicle.local/internal/store"
)

const legacyProtocolVersion = "2025-11-25"
const modernProtocolVersion = "2026-07-28"
const defaultMaxBytes = 24 * 1024

type rpcMessage struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method,omitempty"`
	Params  json.RawMessage `json:"params,omitempty"`
	Meta    map[string]any  `json:"_meta,omitempty"`
}
type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}
type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type service struct {
	handler     http.Handler
	maxBytes    int
	version     string
	initialized bool
}

// Run 解析 mcp 子命令参数并服务一条 newline-delimited JSON-RPC stdio 流。
func Run(args []string, in io.Reader, out io.Writer, errOut io.Writer) error {
	return RunWithVersion(args, in, out, errOut, "0.0.0-dev")
}

// RunWithVersion 启动 MCP 服务并把构建版本写入 serverInfo。
func RunWithVersion(args []string, in io.Reader, out io.Writer, errOut io.Writer, serverVersion string) error {
	flags := flag.NewFlagSet("mcp", flag.ContinueOnError)
	flags.SetOutput(errOut)
	root := flags.String("scan-root", "", "只读 Codex 会话目录")
	archivePath := flags.String("archive-db", "", "已有 Chronicle archive.db；用于复用目录和搜索 catalog")
	maxBytes := flags.Int("max-bytes", defaultMaxBytes, "单次工具返回内容上限")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if strings.TrimSpace(*root) == "" {
		return errors.New("mcp 必须指定 --scan-root")
	}
	if *maxBytes < 1024 || *maxBytes > 2<<20 {
		return errors.New("--max-bytes 必须在 1024 到 2097152 之间")
	}
	ctx := context.Background()
	var archive *store.Store
	var err error
	if strings.TrimSpace(*archivePath) != "" {
		archive, err = store.Open(ctx, *archivePath)
	} else {
		archive, err = store.Open(ctx, ":memory:")
	}
	if err != nil {
		return err
	}
	server := api.NewServerWithStore(*root, archive)
	defer server.Close()
	defer archive.Close()
	s := &service{handler: server.Handler(), maxBytes: *maxBytes, version: serverVersion}
	return s.serve(in, out)
}

func (s *service) serve(input io.Reader, output io.Writer) error {
	scanner := bufio.NewScanner(input)
	scanner.Buffer(make([]byte, 4096), 4<<20)
	encoder := json.NewEncoder(output)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		var request rpcMessage
		if err := json.Unmarshal([]byte(line), &request); err != nil {
			_ = encoder.Encode(rpcResponse{JSONRPC: "2.0", Error: &rpcError{Code: -32700, Message: "Parse error"}})
			continue
		}
		response, reply := s.handle(request)
		if !reply {
			continue
		}
		if err := encoder.Encode(response); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func (s *service) handle(request rpcMessage) (rpcResponse, bool) {
	response := rpcResponse{JSONRPC: "2.0", ID: request.ID}
	if request.JSONRPC != "2.0" {
		response.Error = &rpcError{Code: -32600, Message: "JSON-RPC 版本无效"}
		return response, request.ID != nil
	}
	if strings.HasPrefix(request.Method, "notifications/") {
		return response, false
	}
	if request.Method == "server/discover" {
		response.Result = map[string]any{"supportedVersions": []string{modernProtocolVersion, legacyProtocolVersion}}
		return response, true
	}
	if request.Method == "tools/list" || request.Method == "tools/call" {
		if version, ok := request.Meta["io.modelcontextprotocol/protocolVersion"].(string); ok {
			if version != modernProtocolVersion {
				response.Error = &rpcError{Code: -32022, Message: "Unsupported protocol version", Data: map[string]any{"supported": []string{modernProtocolVersion, legacyProtocolVersion}, "requested": version}}
				return response, true
			}
			if _, ok := request.Meta["io.modelcontextprotocol/clientCapabilities"].(map[string]any); !ok {
				response.Error = &rpcError{Code: -32602, Message: "缺少 MCP clientCapabilities"}
				return response, true
			}
		} else if !s.initialized {
			response.Error = &rpcError{Code: -32602, Message: "MCP 请求需要 initialize，或携带 2026-07-28 请求元数据"}
			return response, true
		}
	}
	switch request.Method {
	case "initialize":
		var params struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
			ClientInfo      map[string]any `json:"clientInfo"`
		}
		if len(request.Params) == 0 || json.Unmarshal(request.Params, &params) != nil || params.ProtocolVersion == "" || params.Capabilities == nil || params.ClientInfo == nil {
			response.Error = &rpcError{Code: -32602, Message: "initialize 参数缺少 protocolVersion、capabilities 或 clientInfo"}
			return response, true
		}
		version := params.ProtocolVersion
		if version != legacyProtocolVersion && version != modernProtocolVersion {
			response.Error = &rpcError{Code: -32602, Message: "Unsupported protocol version", Data: map[string]any{"supported": []string{legacyProtocolVersion, modernProtocolVersion}, "requested": version}}
			return response, true
		}
		s.initialized = true
		serverVersion := s.version
		if serverVersion == "" {
			serverVersion = "0.0.0-dev"
		}
		response.Result = map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "codex-chronicle", "version": serverVersion}}
		return response, true
	case "tools/list":
		response.Result = map[string]any{"resultType": "complete", "tools": toolDefinitions()}
		return response, true
	case "tools/call":
		var call struct {
			Name      string         `json:"name"`
			Arguments map[string]any `json:"arguments"`
		}
		if err := json.Unmarshal(request.Params, &call); err != nil || strings.TrimSpace(call.Name) == "" {
			response.Error = &rpcError{Code: -32602, Message: "tools/call 参数无效"}
			return response, true
		}
		result, err := s.call(call.Name, call.Arguments)
		if err != nil {
			response.Error = &rpcError{Code: -32602, Message: err.Error()}
			return response, true
		}
		response.Result = map[string]any{"resultType": "complete", "content": []map[string]string{{"type": "text", "text": result}}, "isError": false}
		return response, true
	default:
		response.Error = &rpcError{Code: -32601, Message: "未知方法"}
		return response, true
	}
}

func toolDefinitions() []map[string]any {
	object := func(properties map[string]any, required []string) map[string]any {
		return map[string]any{"type": "object", "properties": properties, "required": required, "additionalProperties": false}
	}
	return []map[string]any{
		{"name": "search_sessions", "description": "在已建立的只读会话 catalog 和正文索引中搜索会话。", "inputSchema": object(map[string]any{"query": map[string]string{"type": "string"}, "limit": map[string]string{"type": "integer"}, "status": map[string]string{"type": "string"}, "cwd": map[string]string{"type": "string"}, "model": map[string]string{"type": "string"}, "from": map[string]string{"type": "string"}, "to": map[string]string{"type": "string"}}, []string{"query"})},
		{"name": "get_session", "description": "按会话 ID 分段读取只读历史，返回内容有长度上限。", "inputSchema": object(map[string]any{"session_id": map[string]string{"type": "string"}, "cursor": map[string]string{"type": "string"}, "max_bytes": map[string]string{"type": "integer"}}, []string{"session_id"})},
		{"name": "list_projects", "description": "列出 catalog 中的项目及其会话数量。", "inputSchema": object(map[string]any{"limit": map[string]string{"type": "integer"}}, nil)},
		{"name": "get_stats", "description": "读取现有 catalog 的统计和趋势，不触发额外全量扫描。", "inputSchema": object(map[string]any{}, nil)},
	}
}

func (s *service) call(name string, args map[string]any) (string, error) {
	if args == nil {
		args = map[string]any{}
	}
	switch name {
	case "search_sessions":
		if err := validateArgs(args, "query", "limit", "status", "cwd", "model", "from", "to"); err != nil {
			return "", err
		}
		return s.search(args)
	case "get_session":
		if err := validateArgs(args, "session_id", "cursor", "max_bytes"); err != nil {
			return "", err
		}
		return s.session(args)
	case "list_projects":
		if err := validateArgs(args, "limit"); err != nil {
			return "", err
		}
		return s.projects(args)
	case "get_stats":
		if err := validateArgs(args); err != nil {
			return "", err
		}
		return s.stats(args)
	default:
		return "", fmt.Errorf("不允许调用工具：%s", name)
	}
}

func validateArgs(args map[string]any, allowed ...string) error {
	set := make(map[string]struct{}, len(allowed))
	for _, name := range allowed {
		set[name] = struct{}{}
	}
	for name := range args {
		if _, ok := set[name]; !ok {
			return fmt.Errorf("不支持参数：%s", name)
		}
	}
	return nil
}

func numberArg(args map[string]any, key string, fallback, max int) (int, error) {
	value, ok := args[key]
	if !ok {
		return fallback, nil
	}
	f, ok := value.(float64)
	if !ok || f != float64(int(f)) || int(f) < 1 || int(f) > max {
		return 0, fmt.Errorf("%s 必须是 1 到 %d 的整数", key, max)
	}
	return int(f), nil
}

func (s *service) request(path string) (map[string]any, int, error) {
	recorder := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	s.handler.ServeHTTP(recorder, req)
	if recorder.Code < 200 || recorder.Code >= 300 {
		return nil, recorder.Code, fmt.Errorf("读取 Chronicle API 失败（HTTP %d）：%s", recorder.Code, strings.TrimSpace(recorder.Body.String()))
	}
	var value map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &value); err != nil {
		return nil, recorder.Code, err
	}
	return value, recorder.Code, nil
}

func (s *service) bounded(value any, max int, marker string) string {
	b, _ := json.Marshal(value)
	if len(b) <= max {
		return string(b)
	}
	limit := max - 160
	if limit < 1 {
		limit = 1
	}
	preview := string(b[:limit])
	truncated := map[string]any{"truncated": true, "truncated_at": marker, "original_bytes": len(b), "preview": preview}
	result, _ := json.Marshal(truncated)
	return string(result)
}

func (s *service) search(args map[string]any) (string, error) {
	query, ok := args["query"].(string)
	if !ok || strings.TrimSpace(query) == "" {
		return "", errors.New("query 必须是非空字符串")
	}
	limit, err := numberArg(args, "limit", 50, 500)
	if err != nil {
		return "", err
	}
	values := url.Values{"q": []string{query}, "limit": []string{fmt.Sprint(limit)}}
	for _, key := range []string{"status", "cwd", "model", "from", "to"} {
		if value, ok := args[key].(string); ok && strings.TrimSpace(value) != "" {
			values.Set("conversation_"+key, value)
		}
	}
	value, _, err := s.request("/api/v1/search?" + values.Encode())
	if err != nil {
		return "", err
	}
	return s.bounded(map[string]any{"read_only": true, "tool": "search_sessions", "truncated": false, "truncated_at": "", "result": value}, s.maxBytes, "search_sessions.result"), nil
}

func (s *service) projects(args map[string]any) (string, error) {
	limit, err := numberArg(args, "limit", 100, 500)
	if err != nil {
		return "", err
	}
	stats, _, err := s.request("/api/v1/analytics")
	if err != nil {
		return "", err
	}
	rows, _ := stats["projects"].([]any)
	if len(rows) > limit {
		rows = rows[:limit]
	}
	return s.bounded(map[string]any{"read_only": true, "projects": rows, "count": len(rows), "truncated": false, "truncated_at": ""}, s.maxBytes, "list_projects.projects"), nil
}

func (s *service) stats(args map[string]any) (string, error) {
	if len(args) > 0 {
		return "", errors.New("get_stats 不接受参数")
	}
	value, _, err := s.request("/api/v1/analytics")
	if err != nil {
		return "", err
	}
	return s.bounded(map[string]any{"read_only": true, "stats": value, "truncated": false, "truncated_at": ""}, s.maxBytes, "get_stats.stats"), nil
}

func (s *service) session(args map[string]any) (string, error) {
	id, ok := args["session_id"].(string)
	if !ok || strings.TrimSpace(id) == "" {
		return "", errors.New("session_id 必须是非空字符串")
	}
	max := s.maxBytes
	if raw, exists := args["max_bytes"]; exists {
		value, ok := raw.(float64)
		if !ok || value != float64(int(value)) || int(value) < 1024 || int(value) > 2<<20 {
			return "", errors.New("max_bytes 必须在 1024 到 2097152 之间")
		}
		max = int(value)
	}
	item, _, err := s.request("/api/v1/conversations/" + url.PathEscape(id) + "?graph=none&conversation=summary")
	if err != nil {
		return "", err
	}
	query := "/api/v1/conversations/" + url.PathEscape(id) + "/reader?full=true"
	if cursor, ok := args["cursor"].(string); ok && cursor != "" {
		query += "&cursor=" + url.QueryEscape(cursor)
	}
	page, _, err := s.request(query)
	if err != nil {
		return "", err
	}
	truncated, _ := page["has_more"].(bool)
	truncatedAt, _ := page["next_cursor"].(string)
	return s.bounded(map[string]any{"read_only": true, "session": item, "page": page, "truncated": truncated, "truncated_at": truncatedAt}, max, "get_session.page"), nil
}
