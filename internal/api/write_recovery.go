// 中文说明：未决 journal 或损坏记录会阻止同一源的新危险操作；恢复入口仍保留，已完成的回滚不会永久锁住工作区。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"codex-chronicle.local/internal/lifecycle"
)

// sourceRecoveryRequiredLocked 调用者持有 executionMu；只读取记录，不自动恢复或重试删除。
func (s *Server) sourceRecoveryRequiredLocked(ctx context.Context) bool {
	if len(s.executionLoadErrors) > 0 {
		return true
	}
	root := s.currentRoot()
	for _, task := range s.executionTasks {
		if task.SourceRoot != root || task.State != "needs_review" {
			continue
		}
		if task.Restricted {
			data, err := os.ReadFile(filepath.Join(task.RecoveryPath, "journal.json"))
			var journal struct {
				Phase string `json:"phase"`
			}
			if err != nil || json.Unmarshal(data, &journal) != nil || journal.Phase != "rolled_back" {
				return true
			}
			continue
		}
		known := false
		for _, item := range task.Preview.Items {
			if item.Result == nil {
				continue
			}
			known = true
			entry, err := lifecycle.LoadJournal(ctx, item.Result.JournalPath)
			if err != nil || lifecycle.NeedsRecovery(entry) {
				return true
			}
		}
		if !known {
			return true
		}
	}
	if s.lifecycle == nil || s.lifecycle.JournalRoot == "" {
		return false
	}
	entries, err := os.ReadDir(s.lifecycle.JournalRoot)
	if err != nil {
		return !os.IsNotExist(err)
	}
	for _, file := range entries {
		if file.IsDir() || filepath.Ext(file.Name()) != ".json" {
			continue
		}
		info, err := file.Info()
		if err != nil || !info.Mode().IsRegular() || file.Type()&os.ModeSymlink != 0 {
			return true
		}
		path := filepath.Join(s.lifecycle.JournalRoot, file.Name())
		if strings.HasPrefix(file.Name(), "restore-") {
			entry, err := lifecycle.LoadRestoreJournal(ctx, path)
			if err != nil || lifecycle.RestoreNeedsRecovery(entry) && (entry.Plan.Root == "" || samePath(entry.Plan.Root, root)) {
				return true
			}
		} else {
			entry, err := lifecycle.LoadJournal(ctx, path)
			if err != nil || lifecycle.NeedsRecovery(entry) && (entry.Plan.Root == "" || samePath(entry.Plan.Root, root)) {
				return true
			}
		}
	}
	return false
}

func (s *Server) sourceRecoveryRequired(ctx context.Context) bool {
	s.executionMu.Lock()
	defer s.executionMu.Unlock()
	return s.sourceRecoveryRequiredLocked(ctx)
}

func writeRecoveryRequired(w http.ResponseWriter) {
	scopeError(w, "recovery_required", "此工作区有未完成或不可核验的操作，请先到待处理页面完成复核或恢复")
}
