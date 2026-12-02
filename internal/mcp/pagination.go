// 中文说明：维护有界、短时、绑定查询和快照的随机游标，并对最终 MCP 工具结果计算真实编码字节数。
package mcp

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"time"
	"unicode/utf8"
)

type pageCursor struct {
	Query      string
	Revision   string
	Offset     int
	Position   string
	TextOffset int
	Expires    time.Time
}

func digest(value any) string {
	b, _ := json.Marshal(value)
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:16])
}

func (s *service) cursor(name string, args arguments, revision string) (pageCursor, error) {
	raw := args.Cursor
	args.Cursor = ""
	args.MaxBytes = 0
	args.Limit = 0
	query := digest([]any{s.root, name, args})
	if raw == "" {
		return pageCursor{Query: query, Revision: revision}, nil
	}
	s.mu.Lock()
	c, ok := s.cursors[raw]
	s.mu.Unlock()
	if !ok || time.Now().After(c.Expires) {
		return c, fmt.Errorf("CURSOR_EXPIRED: 游标已过期或服务已重启，请从第一页重新读取")
	}
	if c.Query != query {
		return c, fmt.Errorf("CURSOR_SCOPE_MISMATCH: 游标不属于当前工具、工作区或筛选条件")
	}
	if c.Revision != revision {
		return c, fmt.Errorf("SOURCE_CHANGED: 工作区或来源已变化，请从第一页重新读取")
	}
	return c, nil
}

func (s *service) publishCursor(c pageCursor) string {
	token := make([]byte, 16)
	if _, err := rand.Read(token); err != nil {
		return ""
	}
	key := base64.RawURLEncoding.EncodeToString(token)
	c.Expires = time.Now().Add(15 * time.Minute)
	s.mu.Lock()
	defer s.mu.Unlock()
	for key, old := range s.cursors {
		if time.Now().After(old.Expires) {
			delete(s.cursors, key)
		}
	}
	if len(s.cursors) >= 512 {
		var oldest string
		var stamp time.Time
		for key, old := range s.cursors {
			if oldest == "" || old.Expires.Before(stamp) {
				oldest = key
				stamp = old.Expires
			}
		}
		delete(s.cursors, oldest)
	}
	s.cursors[key] = c
	return key
}

func (s *service) resultSize(value map[string]any) int {
	b, _ := json.Marshal(value)
	// 新协议由 SDK 补入 resultType 与服务身份；预算必须把这些真实字段一并计入。
	result := map[string]any{"_meta": map[string]any{"io.modelcontextprotocol/serverInfo": map[string]string{"name": "codex-chronicle", "version": s.version}}, "resultType": "complete", "content": []map[string]string{{"type": "text", "text": string(b)}}, "structuredContent": json.RawMessage(b)}
	encoded, _ := json.Marshal(result)
	return len(encoded)
}

func (s *service) budget(args arguments) int {
	if args.MaxBytes > 0 && args.MaxBytes < s.maxBytes {
		return args.MaxBytes
	}
	return s.maxBytes
}

func (s *service) finish(value map[string]any, cursor pageCursor, more bool, budget int) (map[string]any, error) {
	value["has_more"] = more
	if more {
		value["next_cursor"] = "0000000000000000000000"
	}
	if s.resultSize(value) > budget {
		return nil, fmt.Errorf("BUDGET_TOO_SMALL: 当前返回上限不足以容纳完整元数据，请提高 max_bytes")
	}
	if more {
		token := s.publishCursor(cursor)
		if token == "" {
			return nil, fmt.Errorf("CURSOR_UNAVAILABLE: 无法创建续读游标，请重试")
		}
		value["next_cursor"] = token
	}
	return value, nil
}

func prefixUTF8(value string, n int) string {
	if n >= len(value) {
		return value
	}
	if n < 0 {
		n = 0
	}
	for n > 0 && !utf8.RuneStart(value[n]) {
		n--
	}
	return value[:n]
}
