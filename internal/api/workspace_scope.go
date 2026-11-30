// 中文说明：为每个请求固定工作区及数据库租约，工作区视图共享后台服务但不复制锁或切换全局数据源。
package api

import (
	copypkg "codex-chronicle.local/internal/copy"
	workspacepkg "codex-chronicle.local/internal/workspace"
	"context"
	"crypto/sha256"
	"fmt"
	"net/http"
	"path"
	"path/filepath"
	"strings"
	"sync"

	"codex-chronicle.local/internal/store"
)

const workspaceHeader = "X-Chronicle-Workspace-ID"

type workspaceState struct {
	copyTasks       *copypkg.Manager
	batchReviewMu   sync.RWMutex
	batchReview     *batchOperationReview
	indexTaskMu     sync.Mutex
	indexTask       searchIndexTask
	indexTaskCancel context.CancelFunc
	indexTaskDone   chan struct{}
}

func workspaceGlobalPath(path string) bool {
	return strings.HasPrefix(path, "/api/v1/auth/") || strings.HasPrefix(path, "/api/v1/update/") || strings.HasPrefix(path, "/api/v1/desktop/") ||
		path == "/api/v1/workspaces" || strings.HasPrefix(path, "/api/v1/workspaces/") ||
		path == "/api/v1/ui-preferences" || strings.HasPrefix(path, "/api/v1/github/auth/") ||
		path == "/api/v1/github/account" || path == "/api/v1/github/settings" ||
		path == "/api/v1/github/repositories" || path == "/api/v1/github/archive-target" || path == "/api/v1/github/connection-test"
}

// acquireWorkspace 在注册表锁内取得视图和租约，避免移除操作关闭正在使用的数据库。
func (s *Server) acquireWorkspace(ctx context.Context, id string) (*Server, func(), error) {
	return s.acquireWorkspaceRequest(ctx, id, false)
}

func (s *Server) acquireWorkspaceRequest(ctx context.Context, id string, busy bool) (*Server, func(), error) {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	for retiring := range s.retiredWorkspaces {
		s.closeRetiredWorkspaceLocked(retiring)
	}
	if id == "" {
		id = s.workspaceCurrent
	}
	definition, ok := workspaceDefinition(s.workspaceReg, id)
	if !ok {
		return nil, nil, fmt.Errorf("工作区不存在或已移除，请重新选择")
	}
	if err := s.workspaceStorageConflict(definition); err != nil {
		return nil, nil, err
	}
	database := s.workspaceArchives[id]
	if database == nil && definition.ArchiveDB != "" {
		var err error
		database, err = store.Open(ctx, definition.ArchiveDB)
		if err != nil {
			return nil, nil, err
		}
		s.workspaceArchives[id] = database
	}
	state := s.workspaceStates[id]
	if state == nil {
		state = &workspaceState{copyTasks: copypkg.NewManagerWithPlanRoot(filepath.Join(filepath.Dir(definition.Root), ".codex-chronicle-copy-plans"))}
		s.workspaceStates[id] = state
	}
	s.workspaceRefs[id]++
	if busy {
		s.workspaceBusyRefs[id]++
	}
	view := &Server{serverState: s.serverState, workspaceState: state, scopedWorkspace: &workspaceSnapshot{Definition: definition, Archive: database}}
	return view, func() {
		s.workspaceMu.Lock()
		s.workspaceRefs[id]--
		if busy {
			s.workspaceBusyRefs[id]--
		}
		s.closeRetiredWorkspaceLocked(id)
		s.workspaceMu.Unlock()
	}, nil
}

func (s *Server) retainWorkspace() func() {
	id := s.currentWorkspace().Definition.ID
	s.workspaceMu.Lock()
	s.workspaceRefs[id]++
	s.workspaceBusyRefs[id]++
	s.workspaceMu.Unlock()
	return func() {
		s.workspaceMu.Lock()
		s.workspaceRefs[id]--
		s.workspaceBusyRefs[id]--
		s.closeRetiredWorkspaceLocked(id)
		s.workspaceMu.Unlock()
	}
}

func scopeError(w http.ResponseWriter, code, message string) {
	writeJSON(w, http.StatusConflict, map[string]any{"code": code, "blocked": true, "error": message})
}

func (s *Server) workspaceHandler(handler func(*Server, http.ResponseWriter, *http.Request)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if workspaceGlobalPath(r.URL.Path) {
			handler(s, w, r)
			return
		}
		id := strings.TrimSpace(r.Header.Get(workspaceHeader))
		if id == "" && dangerousWorkspaceWrite(r) {
			scopeError(w, "workspace_required", "操作必须明确工作区，请刷新页面后重新预览")
			return
		}
		view, release, err := s.acquireWorkspaceRequest(r.Context(), id, r.Method != http.MethodGet && r.Method != http.MethodHead)
		if err != nil {
			// 首次启动尚未添加数据源时仍允许读取能力与空状态。
			if id == "" && s.currentRoot() == "" && !dangerousWorkspaceWrite(r) {
				empty := s.currentWorkspace()
				handler(&Server{serverState: s.serverState, workspaceState: s.workspaceState, scopedWorkspace: &empty}, w, r)
				return
			}
			scopeError(w, "workspace_unavailable", err.Error())
			return
		}
		defer release()
		w.Header().Set(workspaceHeader, view.currentWorkspace().Definition.ID)
		view.sourcePolicyMiddleware(view.writeMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { handler(view, w, r) }))).ServeHTTP(w, r)
	}
}

func (s *Server) workspaceViews() []*Server {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	for id := range s.retiredWorkspaces {
		s.closeRetiredWorkspaceLocked(id)
	}
	views := []*Server{{serverState: s.serverState, workspaceState: s.workspaceState}}
	for _, state := range s.workspaceStates {
		if state != s.workspaceState {
			views = append(views, &Server{serverState: s.serverState, workspaceState: state})
		}
	}
	return views
}

// mutationPathGuard 在 ServeMux 重定向前执行已有源策略，避免异常斜杠绕过写保护的状态反馈。
func (s *Server) mutationPathGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		normalized := path.Clean(r.URL.Path)
		if r.Method != http.MethodPost || normalized == r.URL.Path {
			next.ServeHTTP(w, r)
			return
		}
		copy := r.Clone(r.Context())
		target := *r.URL
		target.Path = normalized
		copy.URL = &target
		view, release, err := s.acquireWorkspace(r.Context(), r.Header.Get(workspaceHeader))
		if err != nil {
			next.ServeHTTP(w, r)
			return
		}
		defer release()
		view.sourcePolicyMiddleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { next.ServeHTTP(w, r) })).ServeHTTP(w, copy)
	})
}

// validateWorkspaceDestination 防止一个工作区的恢复或复制请求向另一个注册源写入。
func (s *Server) validateWorkspaceDestination(target string) error {
	current := s.currentWorkspace().Definition.ID
	s.workspaceMu.RLock()
	defer s.workspaceMu.RUnlock()
	for _, definition := range s.workspaceReg.Workspaces {
		if definition.ID != current && pathsOverlap(definition.Root, target) {
			return fmt.Errorf("目标属于其他工作区，请切换到对应工作区或选择独立目录")
		}
	}
	return nil
}

// legacyWorkspaceID 使没有持久注册表的单工作区链接在重启后仍有效，不泄露源路径。
func legacyWorkspaceID(root string) string {
	canonical, err := canonicalLifecycleDestination(root)
	if err != nil {
		canonical = filepath.Clean(root)
	}
	digest := sha256.Sum256([]byte(canonical))
	return fmt.Sprintf("workspace-%x", digest[:16])
}

// workspaceStorageConflict 拒绝物理路径别名、嵌套源及共享数据库；已有歧义注册项保持可管理，但不能读取或写入错误来源。
func (s *Server) workspaceStorageConflict(item workspacepkg.Definition) error {
	root, err := canonicalLifecycleDestination(item.Root)
	if err != nil {
		return err
	}
	database := ""
	if item.ArchiveDB != "" {
		database, err = canonicalLifecycleDestination(item.ArchiveDB)
		if err != nil {
			return err
		}
	}
	definitions := append([]workspacepkg.Definition(nil), s.workspaceReg.Workspaces...)
	for _, retired := range s.retiredWorkspaces {
		definitions = append(definitions, retired.Definition)
	}
	for _, other := range definitions {
		if other.ID == item.ID {
			continue
		}
		otherRoot, err := canonicalLifecycleDestination(other.Root)
		if err != nil {
			return err
		}
		if pathsOverlap(root, otherRoot) {
			return fmt.Errorf("源目录与工作区“%s”重叠，请使用独立目录", other.Name)
		}
		otherDatabase := ""
		if other.ArchiveDB != "" {
			otherDatabase, err = canonicalLifecycleDestination(other.ArchiveDB)
			if err != nil {
				return err
			}
		}
		if database != "" && otherDatabase != "" && (database == otherDatabase || strings.HasPrefix(database, otherDatabase+".") || strings.HasPrefix(otherDatabase, database+".") || strings.HasPrefix(database, otherDatabase+"-") || strings.HasPrefix(otherDatabase, database+"-")) {
			return fmt.Errorf("与工作区“%s”共用数据库或索引文件，请选择独立 archive.db", other.Name)
		}
		if database != "" && pathsOverlap(database, otherRoot) || otherDatabase != "" && pathsOverlap(otherDatabase, root) {
			return fmt.Errorf("数据库落入其他工作区源目录，请选择独立 archive.db")
		}
	}
	return nil
}

// closeRetiredWorkspaceLocked 由持有注册表锁的租约释放者调用；已有读者或派生任务结束前保留原句柄。
func (s *Server) closeRetiredWorkspaceLocked(id string) {
	retired, ok := s.retiredWorkspaces[id]
	if !ok || s.workspaceRefs[id] > 0 {
		return
	}
	if state := s.workspaceStates[id]; state != nil {
		state.indexTaskMu.Lock()
		busy := state.indexTaskCancel != nil
		state.indexTaskMu.Unlock()
		if busy || state.copyTasks.ActiveCount() > 0 {
			return
		}
	}
	if retired.Archive != nil {
		_ = retired.Archive.Close()
	}
	delete(s.workspaceArchives, id)
	delete(s.workspaceStates, id)
	delete(s.workspaceRefs, id)
	delete(s.workspaceBusyRefs, id)
	delete(s.retiredWorkspaces, id)
}
