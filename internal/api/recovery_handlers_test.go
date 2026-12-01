// 中文说明：验证维护恢复和本地归档续接的 HTTP 安全门禁、参数校验与缺失材料响应。
package api

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"codex-chronicle.local/internal/compat"
)

func TestMaintenanceRecoverHandlerRejectsInvalidRecoveryRequests(t *testing.T) {
	for _, test := range []struct {
		name       string
		method     string
		body       string
		writable   bool
		wantStatus int
		wantError  string
	}{
		{name: "只允许 POST", method: http.MethodGet, wantStatus: http.StatusMethodNotAllowed, wantError: "只支持 POST"},
		{name: "默认只读禁止恢复", method: http.MethodPost, body: `{}`, wantStatus: http.StatusForbidden, wantError: "仅允许配置独立 JournalRoot"},
		{name: "无效 JSON", method: http.MethodPost, body: `{`, writable: true, wantStatus: http.StatusBadRequest, wantError: "有效 operation_id"},
		{name: "非法操作标识", method: http.MethodPost, body: `{"operation_id":"../escape"}`, writable: true, wantStatus: http.StatusBadRequest, wantError: "有效 operation_id"},
		{name: "journal 缺失保留冲突响应", method: http.MethodPost, body: `{"operation_id":"maintenance-0123456789abcdef0123456789abcdef"}`, writable: true, wantStatus: http.StatusConflict},
	} {
		t.Run(test.name, func(t *testing.T) {
			var lifecycle *LifecycleOptions
			if test.writable {
				lifecycle = &LifecycleOptions{Enabled: true, FixtureOnly: true, Descriptor: compat.SyntheticFixtureDescriptor(), JournalRoot: t.TempDir()}
			}
			server := NewServerWithOptions(t.TempDir(), nil, lifecycle)
			defer server.Close()
			request := httptest.NewRequest(test.method, "/api/v1/maintenance/recover", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			server.maintenanceRecoverHandler(response, request)
			if response.Code != test.wantStatus || test.wantError != "" && !strings.Contains(response.Body.String(), test.wantError) {
				t.Fatalf("status=%d body=%s; want status=%d and error containing %q", response.Code, response.Body.String(), test.wantStatus, test.wantError)
			}
		})
	}
}

func TestLocalArchiveRestoreRecoveryExecuteFailsClosed(t *testing.T) {
	for _, test := range []struct {
		name        string
		body        string
		journalRoot string
		writable    bool
		wantStatus  int
		wantError   string
	}{
		{name: "默认只读禁止续接", body: `{}`, wantStatus: http.StatusForbidden, wantError: "默认只读"},
		{name: "无效 JSON", body: `{`, writable: true, wantStatus: http.StatusBadRequest, wantError: "有效 JSON"},
		{name: "非法恢复标识", body: `{"restore_operation_id":"../escape"}`, writable: true, wantStatus: http.StatusBadRequest, wantError: "ID 无效"},
		{name: "JournalRoot 位于 Codex 目录", body: `{"restore_operation_id":"restore-test-123"}`, journalRoot: ".codex/journals", writable: true, wantStatus: http.StatusConflict, wantError: "不能位于 .codex"},
		{name: "journal 缺失", body: `{"restore_operation_id":"restore-test-123"}`, writable: true, wantStatus: http.StatusNotFound, wantError: "未找到安全的待恢复 journal"},
	} {
		t.Run(test.name, func(t *testing.T) {
			var lifecycle *LifecycleOptions
			if test.writable {
				journalRoot := t.TempDir()
				if test.journalRoot != "" {
					journalRoot = ".codex/journals"
				}
				lifecycle = &LifecycleOptions{Enabled: true, FixtureOnly: true, Descriptor: compat.SyntheticFixtureDescriptor(), JournalRoot: journalRoot}
			}
			server := NewServerWithOptions(t.TempDir(), nil, lifecycle)
			defer server.Close()
			request := httptest.NewRequest(http.MethodPost, "/api/v1/archives/local/restore/recovery", strings.NewReader(test.body))
			response := httptest.NewRecorder()
			server.localArchiveRestoreRecoveryExecute(response, request)
			if response.Code != test.wantStatus || test.wantError != "" && !strings.Contains(response.Body.String(), test.wantError) {
				t.Fatalf("status=%d body=%s; want status=%d and error containing %q", response.Code, response.Body.String(), test.wantStatus, test.wantError)
			}
		})
	}
}
