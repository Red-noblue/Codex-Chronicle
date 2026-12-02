// 中文说明：提供请求级工作区的本地 REST 边界；源 .codex 默认只读，写入仅经显式人工确认和隔离目标。
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"codex-chronicle.local/internal/activity"
	"codex-chronicle.local/internal/application"
	"codex-chronicle.local/internal/archive"
	"codex-chronicle.local/internal/auth"
	"codex-chronicle.local/internal/compat"
	"codex-chronicle.local/internal/compat/authorizedlive"
	copypkg "codex-chronicle.local/internal/copy"
	"codex-chronicle.local/internal/lifecycle"
	maintenancepkg "codex-chronicle.local/internal/maintenance"
	"codex-chronicle.local/internal/operation"
	"codex-chronicle.local/internal/pathpicker"
	pendingpkg "codex-chronicle.local/internal/pending"
	"codex-chronicle.local/internal/platform"
	resourcepkg "codex-chronicle.local/internal/resource"
	"codex-chronicle.local/internal/store"
	summarypkg "codex-chronicle.local/internal/summary"
	updatepkg "codex-chronicle.local/internal/update"
	workspacepkg "codex-chronicle.local/internal/workspace"
)

// Server 共享后台服务，并为每个请求和任务固定独立的工作区视图。
type Server struct {
	*serverState
	*workspaceState
	scopedWorkspace *workspaceSnapshot
}

// serverState 由各工作区视图共享；视图只复制指针，绝不复制互斥锁。
type serverState struct {
	workspaceBusyRefs      map[string]int
	retiredWorkspaces      map[string]workspaceSnapshot
	workspaceStates        map[string]*workspaceState
	workspaceRefs          map[string]int
	writeMu                sync.Mutex
	activeWrite            *writeOperation
	writeGenerations       map[string]uint64
	views                  *viewHub
	version                string
	drainMu                sync.Mutex
	draining               bool
	activeRequests         int
	updateLastActivity     time.Time
	updateWake             chan struct{}
	updateAutomaticRestart func(context.Context, string) error
	scanner                application.Scanner
	root                   string
	archive                *store.Store
	workspaceMu            sync.RWMutex
	workspaceStore         *workspacepkg.FileStore
	workspaceReg           workspacepkg.Registry
	workspaceCurrent       string
	workspaceArchives      map[string]*store.Store
	executionMu            sync.Mutex
	executionReviews       map[string]*executionReview
	executionConfirmations map[string]*executionConfirmation
	executionTasks         map[string]*executionTask
	executionActive        string
	executionLoadErrors    []string
	restrictedPreviewMu    sync.Mutex
	tasks                  *application.TaskManager
	summaryTasks           *application.SummaryTaskManager
	summaryRegistry        summarypkg.Registry
	lifecycle              *LifecycleOptions
	remoteConfigMu         sync.RWMutex
	githubSettings         *githubSettingsState
	cloudMu                sync.Mutex
	cloud                  *cloudBackupState
	archiveCatalogMu       sync.Mutex
	archiveCatalogCache    map[string]archiveRemoteSnapshot
	registry               compat.Registry
	updatePackageCheck     updatepkg.HealthCheck
	remoteDownloadMu       sync.Mutex
	remoteDownloads        map[string]*remoteDownloadPlan
	remoteRestoreMu        sync.Mutex
	remoteRestores         map[string]*remoteRestorePlan
	localRestoreMu         sync.Mutex
	localRestorePlans      map[string]*localArchiveRestorePlan
	remoteDeletesMu        sync.Mutex
	remoteDeletes          map[string]*remoteDeletePlan
	maintenanceMu          sync.Mutex
	maintenancePlans       map[string]maintenancepkg.Plan
	cleanupMu              sync.Mutex
	cleanupSettingsMu      sync.Mutex
	cleanupPlans           map[string]maintenancepkg.CleanupPlan
	cleanupReportMu        sync.RWMutex
	cleanupReport          maintenancepkg.CleanupReport
	cleanupReportError     string
	cleanupScannedAt       time.Time
	cleanupCancel          context.CancelFunc
	pendingMu              sync.Mutex
	pendingStores          map[string]*pendingpkg.Store
	resourceMu             sync.RWMutex
	resourceBudget         resourcepkg.Budget
	trashSettings          *platform.TrashSettingsStore
	trashSettingsErr       error
	uiPreferencesMu        sync.Mutex
	uiPreferencesPath      string
	compatibilityMu        sync.Mutex
	compatibilityPath      string
	sourcePolicies         map[string]sourcePolicy
	sourceChanges          map[string]int
	trashProbeMu           sync.Mutex
	authManager            *auth.Manager
	liveCopyTasks          *copypkg.LiveManager
	updater                *updatepkg.Manager
	updateRestart          func(context.Context, string) error
	mcpCommand             string
	pathPicker             pathpicker.ChooseFunc
	pathPickerMu           sync.Mutex
	pathPickerCancel       context.CancelFunc
	recoveryMu             sync.RWMutex
	recoveryCandidates     []operation.RecoveryCandidate
	recoveryErrors         []string
	recoveryScannedAt      time.Time
}

// LifecycleOptions 是显式注入的写执行配置；默认 nil，保证 daemon 只读。
// FixtureOnly 为 true 时还会拒绝任何路径组件为 .codex 的源根。
type LifecycleOptions struct {
	AuthorizedLive                 *authorizedlive.Config
	Enabled                        bool
	FixtureOnly                    bool
	Descriptor                     compat.Descriptor
	ControlPlaneMutation           compat.ControlPlaneMutation
	ArchiveRoot                    string
	JournalRoot                    string
	TrashRoot                      string
	CleanupRoot                    string
	TrashProvider                  platform.TrashProvider
	UseSystemTrash                 bool
	RequireDestinationConfirmation bool
	ActivityOptions                *activity.Options
	CleanupOpenFileProbe           func(context.Context, string) (bool, bool, string)
	// CleanupScanInterval 只定期刷新只读候选，不会自动执行移动、删除或恢复。
	CleanupScanInterval  time.Duration
	GitHubAuth           *archive.GitHubDeviceAuthService
	GitHubRepositories   archive.GitHubRepositoryCatalog
	RemoteArchive        archive.RemoteArchiveProvider
	RemoteArchiveID      string
	RemoteArchiveCatalog archive.RemoteArchiveCatalog
	RemoteRecoveryRoot   string
}

// NewServer 创建 API 服务。root 为空时仍可提供健康和能力查询，但不开放 inventory。
func NewServer(root string) *Server {
	return NewServerWithStore(root, nil)
}

// NewServerWithStore 创建绑定独立 archive.db 的本地 API 服务。
func NewServerWithStore(root string, archive *store.Store) *Server {
	return NewServerWithOptions(root, archive, nil)
}

// NewServerWithOptions 创建本地 API；只有显式提供并启用 LifecycleOptions 才注册实际写执行能力。
func NewServerWithOptions(root string, archive *store.Store, lifecycleOptions *LifecycleOptions) *Server {
	return NewServerWithOptionsAndRegistry(root, archive, lifecycleOptions, compat.DefaultRegistry())
}

// NewServerWithOptionsAndRegistry 创建绑定显式兼容 registry 的本地 API，供正式 adapter 和二次开发注入。
func NewServerWithOptionsAndRegistry(root string, archive *store.Store, lifecycleOptions *LifecycleOptions, registry compat.Registry) *Server {
	scanner := application.NewScanner()
	budget, _ := (resourcepkg.Budget{}).Normalize()
	trashSettings, trashSettingsErr := platform.DefaultTrashSettingsStore()
	copyPlanRoot := ""
	if strings.TrimSpace(root) != "" {
		copyPlanRoot = filepath.Join(filepath.Dir(filepath.Clean(root)), ".codex-chronicle-copy-plans")
	} else if archive != nil && archive.Path() != ":memory:" {
		copyPlanRoot = filepath.Join(filepath.Dir(archive.Path()), ".codex-chronicle-copy-plans")
	}
	copyTasks := copypkg.NewManagerWithPlanRoot(copyPlanRoot)
	summaryRegistry := summarypkg.DefaultRegistry()
	server := &Server{workspaceState: &workspaceState{copyTasks: copyTasks}, serverState: &serverState{workspaceBusyRefs: map[string]int{}, retiredWorkspaces: map[string]workspaceSnapshot{}, workspaceStates: map[string]*workspaceState{}, workspaceRefs: map[string]int{}, writeGenerations: map[string]uint64{}, views: newViewHub(), updateWake: make(chan struct{}, 1), scanner: scanner, root: root, archive: archive, tasks: application.NewTaskManager(scanner), summaryTasks: application.NewSummaryTaskManager(scanner, summaryRegistry), summaryRegistry: summaryRegistry, liveCopyTasks: copypkg.NewLiveManager(), lifecycle: lifecycleOptions, registry: registry, remoteDownloads: make(map[string]*remoteDownloadPlan), remoteRestores: make(map[string]*remoteRestorePlan), localRestorePlans: make(map[string]*localArchiveRestorePlan), remoteDeletes: make(map[string]*remoteDeletePlan), maintenancePlans: make(map[string]maintenancepkg.Plan), cleanupPlans: make(map[string]maintenancepkg.CleanupPlan), pendingStores: make(map[string]*pendingpkg.Store), workspaceArchives: make(map[string]*store.Store), resourceBudget: budget, trashSettings: trashSettings, trashSettingsErr: trashSettingsErr}}
	server.executionReviews = make(map[string]*executionReview)
	server.executionConfirmations = make(map[string]*executionConfirmation)
	server.executionTasks = make(map[string]*executionTask)
	server.loadExecutionTasks()
	server.initializeLegacyWorkspace(archive)
	server.refreshRecoveryCatalog(context.Background())
	server.refreshCleanupCatalog(context.Background())
	server.startCleanupScanner()
	return server
}

// Close 停止后台候选扫描器；不会删除或修改任何 registry、源目录或生成物。
func (s *Server) Close() {
	if s == nil {
		return
	}
	s.views.close()
	for _, view := range s.workspaceViews() {
		view.indexTaskMu.Lock()
		if view.indexTaskCancel != nil {
			view.indexTaskCancel()
		}
		done := view.indexTaskDone
		view.indexTaskMu.Unlock()
		if done != nil {
			<-done
		}
	}
	s.closeCloudBackups()
	if s.cleanupCancel != nil {
		s.cleanupCancel()
		s.cleanupCancel = nil
	}
	if s.githubSettings != nil && s.githubSettings.auth != nil {
		s.githubSettings.auth.Close()
	}
}

func (s *Server) startCleanupScanner() {
	if s == nil || s.lifecycle == nil || s.lifecycle.CleanupScanInterval <= 0 || strings.TrimSpace(s.cleanupRoot()) == "" {
		return
	}
	interval := s.lifecycle.CleanupScanInterval
	if interval < time.Second {
		interval = time.Second
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cleanupCancel = cancel
	go func() {
		ticker := time.NewTicker(interval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.refreshCleanupCatalog(ctx)
			}
		}
	}()
}

// SetSummaryRegistry 在 daemon 开始接受请求前替换摘要 provider；未注入时仍只有本地 provider。
func (s *Server) SetSummaryRegistry(registry summarypkg.Registry) {
	if s == nil {
		return
	}
	s.summaryRegistry = registry
	s.summaryTasks = application.NewSummaryTaskManager(s.scanner, registry)
}

// SetResourceBudget 在 daemon 启动完成、开始接受请求前设置派生数据预算。
func (s *Server) SetResourceBudget(budget resourcepkg.Budget) error {
	normalized, err := budget.Normalize()
	if err != nil {
		return err
	}
	s.resourceMu.Lock()
	s.resourceBudget = normalized
	s.resourceMu.Unlock()
	if normalized.MemoryLimitBytes > 0 {
		debug.SetMemoryLimit(normalized.MemoryLimitBytes)
	}
	return nil
}

// SetAuthManager 启用远程网页访问认证；应在 daemon 开始监听前调用。
func (s *Server) SetAuthManager(manager *auth.Manager) {
	s.authManager = manager
}

// SetUpdateManager 注入独立安装根的离线更新管理器；未注入时不开放更新写入口。
func (s *Server) SetUpdateManager(manager *updatepkg.Manager) {
	if s == nil {
		return
	}
	s.updater = manager
	if manager != nil {
		manager.SetArtifactRegistrar(s.cleanupArtifactRegistrar())
	}
}

// SetUpdatePackageCheck 在实际进程入口注入候选包隔离启动检查；测试用的纯数据 bundle 不执行程序。
func (s *Server) SetUpdatePackageCheck(check updatepkg.HealthCheck) {
	s.updatePackageCheck = check
}

// SetUpdateRestart 仅由受桌面启动器管理的后台注入；手动运行的开发服务仍由部署者控制重启。
func (s *Server) SetUpdateRestart(restart func(context.Context, string) error) {
	s.updateRestart = restart
}

func (s *Server) SetAutomaticUpdateRestart(restart func(context.Context, string) error) {
	s.updateAutomaticRestart = restart
}

// SetTrashSettingsStore 注入用户级回收站设置存储；应在 daemon 开始接受请求前调用。
func (s *Server) SetTrashSettingsStore(settings *platform.TrashSettingsStore) {
	if s == nil {
		return
	}
	s.trashSettings = settings
	s.trashSettingsErr = nil
}

func (s *Server) resourceBudgetSnapshot() resourcepkg.Budget {
	s.resourceMu.RLock()
	defer s.resourceMu.RUnlock()
	return s.resourceBudget
}

func (s *Server) resourcePaths() resourcepkg.Paths {
	workspace := s.currentWorkspace()
	paths := resourcepkg.Paths{Persistent: []string{archivePath(workspace.Archive), s.workspaceRegistryPath()}}
	if workspace.Archive != nil {
		paths.Persistent = append(paths.Persistent, workspace.Archive.SearchIndexPath())
	}
	if archive := archivePath(workspace.Archive); archive != "" {
		paths.Persistent = append(paths.Persistent, store.DefaultMigrationBackupRoot(archive))
	}
	if strings.TrimSpace(workspace.Definition.Root) != "" {
		paths.Persistent = append(paths.Persistent, copyPlanRootForWorkspace(workspace.Definition.Root))
		paths.Persistent = append(paths.Persistent, pendingpkg.DefaultRoot(workspace.Definition.Root, archivePath(workspace.Archive)))
	}
	if s.updater != nil {
		paths.Persistent = append(paths.Persistent, s.updater.Root())
	}
	if s.lifecycle != nil {
		paths.Persistent = append(paths.Persistent, s.lifecycle.ArchiveRoot)
		cleanupRoot := s.lifecycle.CleanupRoot
		if strings.TrimSpace(cleanupRoot) == "" && strings.TrimSpace(s.lifecycle.JournalRoot) != "" {
			cleanupRoot = filepath.Join(s.lifecycle.JournalRoot, "cleanup-registry")
		}
		paths.Temporary = append(paths.Temporary, s.lifecycle.JournalRoot, s.lifecycle.TrashRoot, cleanupRoot, s.lifecycle.RemoteRecoveryRoot)
		if s.lifecycle.JournalRoot != "" {
			paths.Temporary = append(paths.Temporary, filepath.Join(filepath.Dir(s.lifecycle.JournalRoot), "cloud-backups"))
		}
	}
	return paths
}

func (s *Server) inspectResources(ctx context.Context) resourcepkg.Snapshot {
	return s.resourceBudgetSnapshot().Inspect(ctx, s.resourcePaths())
}

func (s *Server) checkResources(ctx context.Context) (resourcepkg.Snapshot, error) {
	return s.resourceBudgetSnapshot().Check(ctx, s.resourcePaths())
}

func (s *Server) checkResourcesAdditional(ctx context.Context, persistent, temporary int64) (resourcepkg.Snapshot, error) {
	return s.resourceBudgetSnapshot().CheckAdditional(ctx, s.resourcePaths(), persistent, temporary)
}

// NewServerWithWorkspaceConfig 创建带持久化工作区注册表的 daemon。
// configPath 位于 .codex 外部；已有 scanRoot 会作为初始工作区注册，不会复制或修改源文件。
func NewServerWithWorkspaceConfig(root string, archive *store.Store, lifecycleOptions *LifecycleOptions, configPath string) (*Server, error) {
	server := NewServerWithOptions(root, archive, lifecycleOptions)
	if strings.TrimSpace(configPath) == "" {
		return server, nil
	}
	if err := server.configureWorkspaceStore(context.Background(), configPath); err != nil {
		return nil, err
	}
	return server, nil
}

type workspaceSnapshot struct {
	Definition workspacepkg.Definition
	Archive    *store.Store
}

func (s *Server) initializeLegacyWorkspace(archive *store.Store) {
	s.workspaceReg = workspacepkg.Registry{Version: 1, Workspaces: make([]workspacepkg.Definition, 0)}
	if strings.TrimSpace(s.root) == "" {
		return
	}
	definition, err := workspacepkg.NormalizeDefinition(workspacepkg.Definition{ID: legacyWorkspaceID(s.root), Root: s.root, ArchiveDB: archivePath(archive)})
	if err != nil {
		return
	}
	s.workspaceReg.Workspaces = append(s.workspaceReg.Workspaces, definition)
	s.workspaceReg.CurrentID = definition.ID
	s.workspaceCurrent = definition.ID
	s.workspaceStates[definition.ID] = s.workspaceState
	if archive != nil {
		s.workspaceArchives[definition.ID] = archive
	}
}

func (s *Server) configureWorkspaceStore(ctx context.Context, path string) error {
	workspaceStore, err := workspacepkg.NewFileStore(path)
	if err != nil {
		return err
	}
	registry, err := workspaceStore.Load(ctx)
	if err != nil {
		return err
	}
	if strings.TrimSpace(s.root) != "" && pathWithin(s.root, workspaceStore.Path()) {
		return fmt.Errorf("工作区注册表必须位于扫描根之外")
	}
	for _, definition := range registry.Workspaces {
		if pathWithin(definition.Root, workspaceStore.Path()) {
			return fmt.Errorf("工作区注册表必须位于所有源目录之外")
		}
	}
	if len(registry.Workspaces) == 0 && strings.TrimSpace(s.root) != "" {
		definition, normalizeErr := workspacepkg.NormalizeDefinition(workspacepkg.Definition{ID: legacyWorkspaceID(s.root), Root: s.root, ArchiveDB: archivePath(s.archive)})
		if normalizeErr != nil {
			return normalizeErr
		}
		registry.Workspaces = append(registry.Workspaces, definition)
		registry.CurrentID = definition.ID
		if err := workspaceStore.Save(ctx, registry); err != nil {
			return err
		}
	}
	if err := workspacepkg.Validate(ctx, &registry); err != nil {
		return err
	}
	if registry.CurrentID != "" {
		definition, ok := workspaceDefinition(registry, registry.CurrentID)
		if !ok {
			return fmt.Errorf("当前工作区不存在：%s", registry.CurrentID)
		}
		legacy := s.currentWorkspace()
		var currentArchive *store.Store
		if strings.TrimSpace(definition.ArchiveDB) != "" {
			if legacy.Archive != nil && samePath(legacy.Archive.Path(), definition.ArchiveDB) {
				currentArchive = legacy.Archive
			} else {
				currentArchive, err = store.Open(ctx, definition.ArchiveDB)
				if err != nil {
					return err
				}
			}
		} else if legacy.Archive != nil && samePath(legacy.Definition.Root, definition.Root) {
			currentArchive = legacy.Archive
		}
		s.workspaceMu.Lock()
		s.workspaceStore = workspaceStore
		s.workspaceReg = registry
		s.workspaceCurrent = definition.ID
		s.root = definition.Root
		s.archive = currentArchive
		if currentArchive != nil {
			s.workspaceArchives[definition.ID] = currentArchive
		}
		s.workspaceMu.Unlock()
		return nil
	}
	s.workspaceMu.Lock()
	s.workspaceStore = workspaceStore
	s.workspaceReg = registry
	s.workspaceCurrent = ""
	s.root = ""
	s.archive = nil
	s.workspaceMu.Unlock()
	return nil
}

func (s *Server) currentWorkspace() workspaceSnapshot {
	if s.scopedWorkspace != nil {
		return *s.scopedWorkspace
	}
	s.workspaceMu.RLock()
	defer s.workspaceMu.RUnlock()
	definition, _ := workspaceDefinition(s.workspaceReg, s.workspaceCurrent)
	if definition.Root == "" {
		definition.Root = s.root
	}
	return workspaceSnapshot{Definition: definition, Archive: s.archive}
}

func (s *Server) currentRoot() string {
	return s.currentWorkspace().Definition.Root
}

func (s *Server) currentArchive() *store.Store {
	return s.currentWorkspace().Archive
}

func (s *Server) workspaceDefinitions() (workspacepkg.Registry, bool) {
	s.workspaceMu.RLock()
	defer s.workspaceMu.RUnlock()
	registry := s.workspaceReg
	registry.Workspaces = append([]workspacepkg.Definition(nil), s.workspaceReg.Workspaces...)
	return registry, s.workspaceStore != nil
}

func (s *Server) workspaceRegistryPath() string {
	s.workspaceMu.RLock()
	defer s.workspaceMu.RUnlock()
	if s.workspaceStore == nil {
		return ""
	}
	return s.workspaceStore.Path()
}

func (s *Server) selectWorkspace(ctx context.Context, id string) (workspacepkg.Definition, error) {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	if s.workspaceStore == nil {
		return workspacepkg.Definition{}, fmt.Errorf("尚未配置持久化工作区注册表")
	}
	registry := cloneWorkspaceRegistry(s.workspaceReg)
	definition, err := workspacepkg.Select(ctx, &registry, id)
	if err != nil {
		return workspacepkg.Definition{}, err
	}
	archive := s.workspaceArchives[definition.ID]
	openedArchive := false
	if archive == nil && strings.TrimSpace(definition.ArchiveDB) != "" {
		archive, err = store.Open(ctx, definition.ArchiveDB)
		if err != nil {
			return workspacepkg.Definition{}, err
		}
		openedArchive = true
	}
	if err := s.workspaceStore.Save(ctx, registry); err != nil {
		if openedArchive {
			_ = archive.Close()
		}
		return workspacepkg.Definition{}, err
	}
	s.workspaceReg = registry
	if openedArchive {
		s.workspaceArchives[definition.ID] = archive
	}
	s.workspaceCurrent = definition.ID
	s.root = definition.Root
	s.archive = archive
	s.views.publish("", "workspaces_changed")
	return definition, nil
}

func (s *Server) addWorkspace(ctx context.Context, definition workspacepkg.Definition) (workspacepkg.Definition, error) {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	if s.workspaceStore == nil {
		return workspacepkg.Definition{}, fmt.Errorf("尚未配置持久化工作区注册表")
	}
	registry := cloneWorkspaceRegistry(s.workspaceReg)
	item, err := s.addWorkspaceDefinition(ctx, &registry, definition)
	if err != nil {
		return workspacepkg.Definition{}, err
	}
	if _, retiring := s.retiredWorkspaces[item.ID]; retiring {
		return workspacepkg.Definition{}, fmt.Errorf("旧工作区仍在释放读取请求，请稍后添加")
	}
	if err := s.workspaceStorageConflict(item); err != nil {
		return workspacepkg.Definition{}, err
	}
	if pathWithin(item.Root, s.workspaceStore.Path()) {
		return workspacepkg.Definition{}, fmt.Errorf("工作区源目录不能包含注册表")
	}
	var openedArchive *store.Store
	if strings.TrimSpace(item.ArchiveDB) != "" {
		archive, openErr := store.Open(ctx, item.ArchiveDB)
		if openErr != nil {
			return workspacepkg.Definition{}, openErr
		}
		openedArchive = archive
	}
	if err := s.workspaceStore.Save(ctx, registry); err != nil {
		if openedArchive != nil {
			_ = openedArchive.Close()
		}
		return workspacepkg.Definition{}, err
	}
	s.workspaceReg = registry
	if openedArchive != nil {
		s.workspaceArchives[item.ID] = openedArchive
	}
	if s.workspaceCurrent == "" && registry.CurrentID == item.ID {
		s.workspaceCurrent = item.ID
		s.root = item.Root
		s.archive = openedArchive
	}
	s.views.publish("", "workspaces_changed")
	return item, nil
}

func (s *Server) removeWorkspace(ctx context.Context, id string) (workspacepkg.Definition, error) {
	s.workspaceMu.Lock()
	defer s.workspaceMu.Unlock()
	if s.workspaceStore == nil {
		return workspacepkg.Definition{}, fmt.Errorf("尚未配置持久化工作区注册表")
	}
	if s.workspaceBusyRefs[id] > 0 || s.tasks.ActiveCount() > 0 || s.summaryTasks.ActiveCount() > 0 || s.copyTasks.ActiveCount() > 0 || s.liveCopyTasks.ActiveCount() > 0 {
		return workspacepkg.Definition{}, fmt.Errorf("该工作区仍有请求或后台任务，请等待完成")
	}
	if state := s.workspaceStates[id]; state != nil {
		state.indexTaskMu.Lock()
		busy := state.indexTaskCancel != nil || state.copyTasks.ActiveCount() > 0
		state.indexTaskMu.Unlock()
		if busy {
			return workspacepkg.Definition{}, fmt.Errorf("该工作区仍有索引任务，请先停止或等待完成")
		}
	}
	s.writeMu.Lock()
	busy := s.activeWrite != nil
	s.writeMu.Unlock()
	if busy {
		return workspacepkg.Definition{}, fmt.Errorf("仍有写入任务，请等待完成")
	}
	registry := cloneWorkspaceRegistry(s.workspaceReg)
	item, err := workspacepkg.Remove(ctx, &registry, id)
	if err != nil {
		return workspacepkg.Definition{}, err
	}
	if err := s.workspaceStore.Save(ctx, registry); err != nil {
		return workspacepkg.Definition{}, err
	}
	s.workspaceReg = registry
	s.views.publish("", "workspaces_changed")
	s.retiredWorkspaces[id] = workspaceSnapshot{Definition: item, Archive: s.workspaceArchives[id]}
	s.closeRetiredWorkspaceLocked(id)
	return item, nil
}

func cloneWorkspaceRegistry(registry workspacepkg.Registry) workspacepkg.Registry {
	registry.Workspaces = append([]workspacepkg.Definition(nil), registry.Workspaces...)
	return registry
}

func workspaceDefinition(registry workspacepkg.Registry, id string) (workspacepkg.Definition, bool) {
	for _, definition := range registry.Workspaces {
		if definition.ID == id {
			return definition, true
		}
	}
	return workspacepkg.Definition{}, false
}

func archivePath(archive *store.Store) string {
	if archive == nil {
		return ""
	}
	path := archive.Path()
	if path == ":memory:" {
		return ""
	}
	return path
}

func lifecyclePlanBytes(plan lifecycle.OperationPlan) int64 {
	var total int64
	for _, asset := range plan.Assets {
		if asset.SizeBytes > 0 {
			total += asset.SizeBytes
		}
	}
	return total
}

func samePath(left, right string) bool {
	if strings.TrimSpace(left) == "" || strings.TrimSpace(right) == "" {
		return strings.TrimSpace(left) == strings.TrimSpace(right)
	}
	leftAbs, leftErr := filepath.Abs(left)
	rightAbs, rightErr := filepath.Abs(right)
	return leftErr == nil && rightErr == nil && filepath.Clean(leftAbs) == filepath.Clean(rightAbs)
}

// Handler 返回 HTTP handler；源 Codex 路径固定，写操作必须通过显式预览、确认和独立目标门禁。
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	register := func(path string, handler func(*Server, http.ResponseWriter, *http.Request)) {
		mux.HandleFunc(path, s.workspaceHandler(handler))
	}
	mux.HandleFunc("/api/v1/events", s.eventsHandler)
	register("/api/v1/view-state", (*Server).viewStateHandler)
	register("/api/v1/desktop/path-picker", (*Server).pathPickerHandler)
	mux.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if s.version == "" {
			healthHandler(w, r)
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.version})
	})
	register("/api/v1/capabilities", (*Server).capabilitiesHandler)
	register("/api/v1/ui-preferences", (*Server).uiPreferencesHandler)
	register("/api/v1/compatibility", (*Server).compatibilityHandler)
	register("/api/v1/compatibility/detect", (*Server).compatibilityHandler)
	register("/api/v1/resources", (*Server).resourcesHandler)
	register("/api/v1/readiness", (*Server).readinessHandler)
	register("/api/v1/health/preflight", (*Server).preflightHandler)
	register("/api/v1/update/status", (*Server).updateStatusHandler)
	register("/api/v1/update/diagnostics", (*Server).updateDiagnosticsHandler)
	register("/api/v1/update/proxy", (*Server).updateProxyHandler)
	register("/api/v1/update/automatic", (*Server).updateAutomaticHandler)
	register("/api/v1/update/control", (*Server).updateDownloadControlHandler)
	register("/api/v1/update/cleanup-settings", (*Server).updateCleanupSettingsHandler)
	register("/api/v1/update/activity", (*Server).updateActivityHandler)
	register("/api/v1/update/check", (*Server).updateCheckHandler)
	register("/api/v1/update/download", (*Server).updateDownloadHandler)
	register("/api/v1/update/prepare-online", (*Server).updatePrepareOnlineHandler)
	register("/api/v1/update/prepare", (*Server).updatePrepareHandler)
	register("/api/v1/update/activate", (*Server).updateActivateHandler)
	register("/api/v1/update/restart", (*Server).updateRestartHandler)
	register("/api/v1/update/rollback", (*Server).updateRollbackHandler)
	register("/api/v1/auth/status", (*Server).authStatusHandler)
	register("/api/v1/auth/bind", (*Server).authBindHandler)
	register("/api/v1/auth/login", (*Server).authLoginHandler)
	register("/api/v1/auth/logout", (*Server).authLogoutHandler)
	register("/api/v1/auth/sessions", (*Server).authSessionsHandler)
	register("/api/v1/auth/sessions/revoke", (*Server).authSessionRevokeHandler)
	register("/api/v1/auth/audit", (*Server).authAuditHandler)
	register("/api/v1/auth/reset-binding", (*Server).authResetBindingHandler)
	register("/api/v1/auth/reissue-binding", (*Server).authReissueBindingHandler)
	register("/api/v1/workspaces", (*Server).workspacesHandler)
	register("/api/v1/workspaces/discovery", (*Server).workspaceDiscoveryHandler)
	register("/api/v1/workspaces/", (*Server).workspaceActionHandler)
	register("/api/v1/inventory/refresh", (*Server).inventoryRefreshHandler)
	register("/api/v1/inventory", (*Server).inventoryHandler)
	register("/api/v1/analytics", (*Server).analyticsHandler)
	register("/api/v1/integrations/mcp", (*Server).mcpIntegrationHandler)
	register("/api/v1/integrations/mcp/check", (*Server).mcpIntegrationHandler)
	register("/api/v1/integrations/mcp/diagnostics", (*Server).mcpIntegrationHandler)
	register("/api/v1/maintenance", (*Server).maintenanceHandler)
	register("/api/v1/maintenance/preview", (*Server).maintenancePreviewHandler)
	register("/api/v1/maintenance/execute", (*Server).maintenanceExecuteHandler)
	register("/api/v1/maintenance/recover", (*Server).maintenanceRecoverHandler)
	register("/api/v1/cleanup", (*Server).cleanupHandler)
	register("/api/v1/cleanup/register", (*Server).cleanupRegisterHandler)
	register("/api/v1/cleanup/retention", (*Server).cleanupRetentionHandler)
	register("/api/v1/cleanup/settings", (*Server).cleanupSettingsHandler)
	register("/api/v1/cleanup/preview", (*Server).cleanupPreviewHandler)
	register("/api/v1/cleanup/execute", (*Server).cleanupExecuteHandler)
	register("/api/v1/cleanup/recover", (*Server).cleanupRecoverHandler)
	register("/api/v1/activity", (*Server).activityHandler)
	register("/api/v1/conversations", (*Server).conversationsHandler)
	register("/api/v1/conversations/export/preview", (*Server).conversationExportPreviewHandler)
	register("/api/v1/conversation-tags", (*Server).conversationTagsHandler)
	register("/api/v1/conversation-annotations", (*Server).conversationAnnotationsHandler)
	register("/api/v1/conversations/", (*Server).conversationDetailHandler)
	register("/api/v1/summaries", (*Server).summariesHandler)
	register("/api/v1/summaries/", (*Server).summaryTaskHandler)
	register("/api/v1/search", (*Server).searchHandler)
	register("/api/v1/operations/pending", (*Server).pendingOperationsHandler)
	register("/api/v1/operations/pending/", (*Server).pendingOperationsHandler)
	register("/api/v1/operations/confirmations", (*Server).executionConfirmationHandler)
	register("/api/v1/operations/executions", (*Server).executionTasksHandler)
	register("/api/v1/operations/executions/", (*Server).executionTasksHandler)
	register("/api/v1/operations/preview", (*Server).operationPreviewHandler)
	register("/api/v1/operations/execute", (*Server).operationExecuteHandler)
	register("/api/v1/operations/recovery", (*Server).operationRecoveryListHandler)
	register("/api/v1/operations/recover", (*Server).operationRecoveryExecuteHandler)
	register("/api/v1/operations/batch/preview", (*Server).batchOperationPreviewHandler)
	register("/api/v1/operations/batch/preview/latest", (*Server).latestBatchOperationPreviewHandler)
	register("/api/v1/operations/batch/execute", (*Server).batchOperationExecuteHandler)
	register("/api/v1/archives/local/restore/", (*Server).localArchiveRestoreHandler)
	register("/api/v1/archives/local", (*Server).localArchiveCatalogHandler)
	register("/api/v1/backups", (*Server).cloudBackupsHandler)
	register("/api/v1/backups/", (*Server).cloudBackupsHandler)
	register("/api/v1/archive-center", (*Server).archiveCenterHandler)
	register("/api/v1/archive-center/", (*Server).archiveCenterHandler)
	register("/api/v1/platform/trash", (*Server).trashDetectionHandler)
	register("/api/v1/platform/capabilities", (*Server).platformCapabilitiesHandler)
	register("/api/v1/platform/trash/settings", (*Server).trashSettingsHandler)
	register("/api/v1/operations/destinations", (*Server).operationDestinationsHandler)
	register("/api/v1/platform/trash/probe", (*Server).trashProbeHandler)
	register("/api/v1/operations/destinations/confirm", (*Server).confirmOperationDestinationsHandler)
	register("/api/v1/github/auth/start", (*Server).githubAuthStartHandler)
	register("/api/v1/github/auth/cli", (*Server).githubCLIAuthHandler)
	register("/api/v1/github/account", (*Server).githubAccountHandler)
	register("/api/v1/github/settings", (*Server).githubSettingsHandler)
	register("/api/v1/github/connection-test", (*Server).githubConnectionTestHandler)
	register("/api/v1/github/auth/status", (*Server).githubAuthStatusHandler)
	register("/api/v1/github/auth/revoke", (*Server).githubAuthRevokeHandler)
	register("/api/v1/github/archives", (*Server).githubArchivesHandler)
	register("/api/v1/github/archives/", (*Server).githubArchiveDetailHandler)
	// 通用远端归档入口；保留 GitHub 路径以兼容已有客户端。
	register("/api/v1/archives", (*Server).remoteArchivesHandler)
	register("/api/v1/archives/", (*Server).remoteArchiveDetailHandler)
	register("/api/v1/github/repositories", (*Server).githubRepositoriesHandler)
	register("/api/v1/github/archive-target", (*Server).githubArchiveTargetHandler)
	register("/api/v1/tasks/scan", (*Server).scanTaskHandler)
	register("/api/v1/tasks/", (*Server).taskHandler)
	register("/api/v1/copies", (*Server).copyHandler)
	register("/api/v1/copies/verify", (*Server).copyVerifyHandler)
	register("/api/v1/copies/", (*Server).copyTaskHandler)
	register("/api/v1/live-copies", (*Server).liveCopyHandler)
	register("/api/v1/live-copies/", (*Server).liveCopyTaskHandler)
	register("/api/v1/catalog/sync", (*Server).catalogSyncHandler)
	register("/api/v1/search-index", (*Server).searchIndexHandler)
	register("/api/v1/search-index/", (*Server).searchIndexHandler)
	register("/api/v1/source-range", (*Server).sourceRangeHandler)
	if s.authManager != nil {
		return s.drainMiddleware(s.authMiddleware(s.remoteConfigurationGuard(s.mutationPathGuard(mux))))
	}
	return s.drainMiddleware(s.remoteConfigurationGuard(s.mutationPathGuard(mux)))
}

func healthHandler(writer http.ResponseWriter, _ *http.Request) {
	writeJSON(writer, http.StatusOK, map[string]any{
		"status":  "ok",
		"version": "0.0.0-dev",
	})
}

func (s *Server) capabilitiesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	descriptor := s.lifecycleDescriptor()
	remoteInfo, remoteProviderConfigured := s.remoteArchiveInfo()
	var remoteInfoPayload any
	if remoteProviderConfigured {
		remoteInfoPayload = remoteInfo
	}
	remoteConfigured := remoteProviderConfigured
	if selector := s.githubArchiveSelector(); selector != nil {
		_, remoteConfigured, _ = selector.SelectedArchiveRepository(request.Context())
	} else {
		remoteConfigured = s.remoteArchiveProvider() != nil || s.githubArchiveCatalog() != nil
	}
	var authStatus any
	if s.authManager != nil {
		authStatus = s.authManager.Status()
	}
	realEnabled := s.lifecycle != nil && s.lifecycle.AuthorizedLive != nil && s.executionAllowed(s.currentRoot())
	allConversations := realEnabled && s.lifecycle.AuthorizedLive.AllConversations
	writeJSON(writer, http.StatusOK, map[string]any{
		"api_version":               "v1",
		"source_policy":             s.sourcePolicyFor(s.currentRoot()).Mode,
		"read_only":                 !(s.lifecycleWriteEnabled() || allConversations),
		"write_enabled":             s.lifecycleWriteEnabled() || allConversations,
		"fixture_only":              s.lifecycle != nil && s.lifecycle.FixtureOnly,
		"confirmed_execution":       true,
		"execution_batch_size":      executionBatchSize,
		"restricted_real_execution": map[string]any{"enabled": realEnabled && !allConversations, "allowed_source_ids": authorizedlive.AllowedIDs(), "actions": []string{"trash"}},
		"real_conversation_execution": map[string]any{
			"enabled": allConversations, "scope": "selected_idle_conversations",
			"actions": []string{"trash", "permanent_delete"}, "platform": "macOS",
			"daemon_compatibility": "protocol_checked", "requires_known_schema": true,
			"schema_versions": []string{"0.166", "0.167", "0.171"}, "requires_preview_and_confirmation": true,
		},
		"remote_archive_configured":     remoteConfigured,
		"remote_archive_recovery":       s.githubArchiveRecovery() != nil,
		"remote_archive_delete":         s.githubArchiveDeletion() != nil,
		"remote_archive":                remoteInfoPayload,
		"remote_archive_provider_ready": remoteProviderConfigured,
		"github_repository_configured":  s.githubRepositoryCatalog() != nil,
		"remote_auth_configured":        s.authManager != nil,
		"remote_auth":                   authStatus,
		"summary": map[string]any{
			"available": true,
			"providers": s.summaryRegistry.IDs(),
			"persisted": false,
		},
		"update": map[string]any{
			"available":         s.updater != nil,
			"online_configured": s.updater != nil && s.updater.OnlineConfigured(),
			"source_read_only":  true,
			"restart_required":  true,
		},
		"adapter": descriptor,
	})
}

// resourcesHandler 返回本项目派生数据的预算采样；源 .codex 不计入空间统计。
func (s *Server) resourcesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	snapshot := s.inspectResources(request.Context())
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": true,
		"budget":    snapshot,
	})
}

// readinessHandler 返回发布门槛报告；它不会改变任何 adapter 或写入权限。
func (s *Server) readinessHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	writeJSON(writer, http.StatusOK, s.readinessReport(request.Context()))
}

type workspaceRequest struct {
	ID        string `json:"id,omitempty"`
	Name      string `json:"name"`
	Root      string `json:"root"`
	ArchiveDB string `json:"archive_db,omitempty"`
}

// workspaceDiscoveryHandler 只读识别服务所在设备的固定 Codex 路径，并关联已有工作区，不自动切换源。
func (s *Server) workspaceDiscoveryHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	candidates, err := workspacepkg.DiscoverCodexHomes(request.Context())
	if err != nil {
		writeError(writer, http.StatusInternalServerError, err.Error())
		return
	}
	registry, persisted := s.workspaceDefinitions()
	type discoveredWorkspace struct {
		workspacepkg.CodexHomeCandidate
		WorkspaceID string `json:"workspace_id,omitempty"`
		Current     bool   `json:"current"`
	}
	items := make([]discoveredWorkspace, 0, len(candidates))
	for _, candidate := range candidates {
		item := discoveredWorkspace{CodexHomeCandidate: candidate}
		for _, definition := range registry.Workspaces {
			if samePath(candidate.Root, definition.Root) {
				item.WorkspaceID = definition.ID
				item.Current = definition.ID == registry.CurrentID
				break
			}
		}
		items = append(items, item)
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "scope": "service_device", "persisted": persisted, "candidates": items})
}

// workspacesHandler 管理工作区注册表；切换只改变当前 daemon 的读取上下文，不删除源文件。
func (s *Server) workspacesHandler(writer http.ResponseWriter, request *http.Request) {
	switch request.Method {
	case http.MethodGet:
		registry, persisted := s.workspaceDefinitions()
		current := s.currentWorkspace()
		writeJSON(writer, http.StatusOK, map[string]any{
			"read_only":       true,
			"persisted":       persisted,
			"registry_path":   s.workspaceRegistryPath(),
			"current_id":      s.workspaceCurrentID(),
			"current":         current.Definition,
			"workspaces":      registry.Workspaces,
			"workspace_count": len(registry.Workspaces),
		})
	case http.MethodPost:
		request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
		var input workspaceRequest
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			writeError(writer, http.StatusBadRequest, "工作区请求不是有效 JSON")
			return
		}
		item, err := s.addWorkspace(request.Context(), workspacepkg.Definition{ID: input.ID, Name: input.Name, Root: input.Root, ArchiveDB: input.ArchiveDB})
		if err != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "workspace": item})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET 或 POST")
	}
}

// workspaceActionHandler 处理选择和从注册表移除工作区；移除不会删除对应目录或 archive.db。
func (s *Server) workspaceActionHandler(writer http.ResponseWriter, request *http.Request) {
	suffix := strings.TrimPrefix(request.URL.Path, "/api/v1/workspaces/")
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) != 2 || strings.TrimSpace(parts[0]) == "" {
		writeError(writer, http.StatusBadRequest, "工作区操作路径无效")
		return
	}
	id, action := parts[0], parts[1]
	switch action {
	case "select":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		item, err := s.selectWorkspace(request.Context(), id)
		if err != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "blocked": false, "workspace": item})
	case "remove":
		if request.Method != http.MethodDelete {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 DELETE")
			return
		}
		item, err := s.removeWorkspace(request.Context(), id)
		if err != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "blocked": true, "error": err.Error()})
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "removed": item})
	default:
		writeError(writer, http.StatusNotFound, "未知工作区操作")
	}
}

func (s *Server) workspaceCurrentID() string {
	s.workspaceMu.RLock()
	defer s.workspaceMu.RUnlock()
	return s.workspaceCurrent
}
