// 中文说明：跨页面串行协调危险写入，记录源数据代次；忙时拒绝且不自动排队。
package api

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

var errWriteWorkspaceUnavailable = errors.New("工作区已移除，请重新选择")

type writeOperation struct {
	ID          string    `json:"id"`
	WorkspaceID string    `json:"workspace_id"`
	Kind        string    `json:"kind"`
	StartedAt   time.Time `json:"started_at"`
}

func archiveManagementWrite(r *http.Request) bool {
	return r.Method == http.MethodPost && strings.HasPrefix(r.URL.Path, "/api/v1/archive-center/") && strings.HasSuffix(strings.TrimRight(r.URL.Path, "/"), "/execute")
}

func executionWrite(r *http.Request) bool {
	p := strings.TrimRight(r.URL.Path, "/")
	return r.Method == http.MethodPost && (p == "/api/v1/operations/executions" || p == "/api/v1/operations/execute" || p == "/api/v1/operations/batch/execute" || strings.HasPrefix(p, "/api/v1/operations/pending/") && strings.HasSuffix(p, "/confirm"))
}

func dangerousWorkspaceWrite(r *http.Request) bool {
	if r.Method != http.MethodPost {
		return false
	}
	p := strings.TrimRight(r.URL.Path, "/")
	return executionWrite(r) || archiveManagementWrite(r) || p == "/api/v1/operations/recover" ||
		p == "/api/v1/maintenance/execute" || p == "/api/v1/maintenance/recover" || p == "/api/v1/cleanup/execute" || p == "/api/v1/cleanup/recover" ||
		strings.HasPrefix(p, "/api/v1/archives/local/restore/") && !strings.HasSuffix(p, "/preview") ||
		(strings.HasPrefix(p, "/api/v1/archives/") || strings.HasPrefix(p, "/api/v1/github/archives/")) && (strings.HasSuffix(p, "/restore/execute") || strings.HasSuffix(p, "/delete/execute"))
}

func (s *Server) writeGeneration() uint64 {
	root := s.currentRoot()
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	return s.writeGenerations[root]
}

func (s *Server) acquireWrite(id, kind string) (func(), error) {
	workspace := s.currentWorkspace().Definition
	s.workspaceMu.RLock()
	current, registered := workspaceDefinition(s.workspaceReg, workspace.ID)
	if !registered || current.Root != workspace.Root || current.ArchiveDB != workspace.ArchiveDB {
		s.workspaceMu.RUnlock()
		return nil, errWriteWorkspaceUnavailable
	}
	s.writeMu.Lock()
	s.workspaceMu.RUnlock()
	if s.activeWrite != nil {
		s.writeMu.Unlock()
		return nil, fmt.Errorf("正在处理会话，完成后请重新预览")
	}
	s.activeWrite = &writeOperation{ID: id, WorkspaceID: workspace.ID, Kind: kind, StartedAt: time.Now().UTC()}
	s.writeGenerations[workspace.Root]++
	s.writeMu.Unlock()
	s.views.publish("", "operation_changed")
	var once sync.Once
	return func() {
		once.Do(func() {
			s.tasks.InvalidateInventory(s.currentRoot())
			s.writeMu.Lock()
			s.activeWrite = nil
			s.writeGenerations[workspace.Root]++
			s.writeMu.Unlock()
			s.views.publish("", "operation_changed")
		})
	}, nil
}

func (s *Server) writeConflict(w http.ResponseWriter, err error) {
	if errors.Is(err, errWriteWorkspaceUnavailable) {
		scopeError(w, "workspace_unavailable", err.Error())
		return
	}
	s.writeBusy(w)
}

func (s *Server) writeBusy(w http.ResponseWriter) {
	s.writeMu.Lock()
	var active *writeOperation
	if s.activeWrite != nil {
		copy := *s.activeWrite
		active = &copy
	}
	s.writeMu.Unlock()
	writeJSON(w, http.StatusConflict, map[string]any{"code": "operation_busy", "blocked": true, "error": "正在处理会话，完成后请重新预览", "active_operation": active})
}

func (s *Server) writeMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !dangerousWorkspaceWrite(r) || executionWrite(r) || archiveManagementWrite(r) {
			next.ServeHTTP(w, r)
			return
		}
		release, err := s.acquireWrite("operation-"+randomHex(12), r.URL.Path)
		if err != nil {
			s.writeConflict(w, err)
			return
		}
		defer release()
		if !strings.Contains(r.URL.Path, "recover") && s.sourceRecoveryRequired(r.Context()) {
			writeRecoveryRequired(w)
			return
		}
		next.ServeHTTP(w, r)
	})
}
