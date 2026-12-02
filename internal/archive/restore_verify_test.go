// 中文说明：覆盖恢复文件校验中的取消、缺失、类型、大小和摘要变化分支。
package archive

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestVerifyRestoredFilesRejectsChangedOrUnsafeTargets(t *testing.T) {
	for _, test := range []struct {
		name       string
		targetKind string
		cancel     bool
		badHash    bool
		wantError  string
	}{
		{name: "匹配文件", targetKind: "file"},
		{name: "缺失文件", targetKind: "missing", wantError: "缺少文件"},
		{name: "目录目标", targetKind: "directory", wantError: "不是普通文件"},
		{name: "大小变化", targetKind: "short", wantError: "大小不匹配"},
		{name: "摘要变化", targetKind: "file", badHash: true, wantError: "哈希不匹配"},
		{name: "中途取消", targetKind: "file", cancel: true, wantError: context.Canceled.Error()},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			target := filepath.Join(root, "restored.jsonl")
			body := []byte("verified recovery bytes\n")
			info := RestoreFile{RelativePath: "restored.jsonl", TargetPath: target, SizeBytes: int64(len(body)), SHA256: sha256HexForVerifyTest(body)}
			switch test.targetKind {
			case "file", "short":
				content := body
				if test.targetKind == "short" {
					content = []byte("short")
				}
				if err := os.WriteFile(target, content, 0o600); err != nil {
					t.Fatal(err)
				}
			case "directory":
				if err := os.Mkdir(target, 0o700); err != nil {
					t.Fatal(err)
				}
			}
			if test.badHash {
				info.SHA256 = strings.Repeat("f", 64)
			}
			ctx := context.Background()
			if test.cancel {
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}
			err := VerifyRestoredFiles(ctx, []RestoreFile{info})
			if test.wantError == "" {
				if err != nil {
					t.Fatalf("valid restored file rejected: %v", err)
				}
				return
			}
			if err == nil || !strings.Contains(err.Error(), test.wantError) {
				t.Fatalf("error=%v, want substring %q", err, test.wantError)
			}
		})
	}
}

func sha256HexForVerifyTest(value []byte) string {
	digest := sha256.Sum256(value)
	return hex.EncodeToString(digest[:])
}
