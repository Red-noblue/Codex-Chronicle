// 中文说明：提供不返回会话正文的接入自检，使用官方客户端验证新旧协议、工具列表与只读统计调用。
package mcp

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

type CheckResult struct {
	Ready              bool      `json:"ready"`
	CheckedAt          time.Time `json:"checked_at"`
	ServerVersion      string    `json:"server_version"`
	WorkspaceID        string    `json:"workspace_id,omitempty"`
	Protocols          []string  `json:"protocols"`
	Tools              []string  `json:"tools"`
	SearchAcceleration bool      `json:"search_acceleration"`
	DurationMS         int64     `json:"duration_ms"`
	ErrorCode          string    `json:"error_code,omitempty"`
	Error              string    `json:"error,omitempty"`
}

// Check 的结果不包含路径、参数、检索关键词或历史正文，可直接用于用户主动导出的诊断。
func Check(ctx context.Context, root, database, version, workspaceID string) (result CheckResult) {
	start := time.Now()
	result.CheckedAt = start.UTC()
	result.ServerVersion = version
	result.WorkspaceID = workspaceID
	result.Protocols = []string{}
	result.Tools = []string{}
	defer func() { result.DurationMS = time.Since(start).Milliseconds() }()
	fail := func(err error) CheckResult {
		result.ErrorCode = "CHECK_FAILED"
		result.Error = "检查未完成，请重新检查；持续失败时可导出诊断。"
		// 底层错误可能包含路径或异常索引值，诊断仅使用已知类别与固定说明。
		code, _, _ := strings.Cut(err.Error(), ":")
		switch code {
		case "CATALOG_NOT_READY":
			result.ErrorCode, result.Error = code, "索引库暂时不可读，请先在 Chronicle 中打开工作区并完成扫描。"
		case "WORKSPACE_NOT_READY":
			result.ErrorCode, result.Error = code, "工作区索引尚未准备好或无法读取，请在 Chronicle 中重新准备索引。"
		case "WORKSPACE_INVALID":
			result.ErrorCode, result.Error = code, "工作区编号无效，请重新生成 MCP 配置。"
		case "TOOLS_MISMATCH":
			result.ErrorCode, result.Error = code, "只读工具列表不符，请检查 Chronicle 版本。"
		case "QUERY_FAILED":
			result.ErrorCode, result.Error = code, "只读查询未通过，请检查工作区索引后重试。"
		}
		if errors.Is(err, context.DeadlineExceeded) {
			result.ErrorCode, result.Error = "CHECK_TIMEOUT", "检查超时，请稍后重试。"
		} else if errors.Is(err, context.Canceled) {
			result.ErrorCode, result.Error = "CHECK_CANCELED", "检查已取消，可重新检查。"
		}
		return result
	}
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	s, err := newService(ctx, root, database, version, defaultMaxBytes, workspaceID)
	if err != nil {
		return fail(err)
	}
	defer s.archive.Close()
	result.WorkspaceID = s.workspaceID
	result.SearchAcceleration = s.archive.HasReadSearchIndex()
	for _, protocol := range []string{legacyProtocolVersion, modernProtocolVersion} {
		st, ct := sdk.NewInMemoryTransports()
		server, err := s.sdkServer().Connect(ctx, st, nil)
		if err != nil {
			return fail(err)
		}
		client, err := sdk.NewClient(&sdk.Implementation{Name: "chronicle-self-check", Version: "1"}, nil).Connect(ctx, ct, &sdk.ClientSessionOptions{ProtocolVersion: protocol})
		if err != nil {
			_ = server.Close()
			return fail(err)
		}
		tools, err := client.ListTools(ctx, nil)
		if err == nil && len(tools.Tools) != 4 {
			err = fmt.Errorf("TOOLS_MISMATCH: 只读工具数量不符")
		}
		if err == nil {
			response, callErr := client.CallTool(ctx, &sdk.CallToolParams{Name: "get_stats", Arguments: map[string]any{"limit": 1}})
			err = callErr
			if err == nil && response.IsError {
				err = response.GetError()
				if err == nil {
					err = fmt.Errorf("QUERY_FAILED: MCP 统计查询失败")
				}
			}
		}
		_ = client.Close()
		_ = server.Close()
		if err != nil {
			return fail(err)
		}
		result.Protocols = append(result.Protocols, protocol)
		if len(result.Tools) == 0 {
			for _, tool := range tools.Tools {
				result.Tools = append(result.Tools, tool.Name)
			}
		}
	}
	result.Ready = true
	return result
}
