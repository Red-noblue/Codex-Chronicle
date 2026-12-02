// 中文说明：验证自检失败时保留工作区和错误类别，同时避免将异常索引值带入诊断文件。
package mcp

import (
	"database/sql"
	"encoding/json"
	"strings"
	"testing"
)

func TestCheckFailureDoesNotExposeCatalogValues(t *testing.T) {
	s, root, _ := testService(t, 1, "仅用于隔离自检")
	db, err := sql.Open("sqlite", s.archive.Path())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	private := "private-diagnostic-value /用户/隐私目录 Bearer secret-value"
	if _, err := db.ExecContext(t.Context(), "UPDATE scan_runs SET completed_at=?", private); err != nil {
		t.Fatal(err)
	}
	result := Check(t.Context(), root, s.archive.Path(), "diagnostic-test", s.workspaceID)
	if result.Ready || result.ErrorCode != "WORKSPACE_NOT_READY" || result.Error == "" {
		t.Fatalf("异常索引应返回可识别的未就绪状态: %+v", result)
	}
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{private, "private-diagnostic-value", "secret-value", root, s.archive.Path()} {
		if strings.Contains(string(encoded), value) {
			t.Fatalf("失败诊断泄漏异常索引内容: %s", encoded)
		}
	}
	if result.WorkspaceID != s.workspaceID {
		t.Fatal("失败诊断也应标识当前工作区")
	}
}
