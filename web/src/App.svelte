<!-- 中文说明：本地优先工作台，以逻辑对话为主视图，并保留底层资产证据和人工确认入口。 -->
<script lang="ts">
  import { createSessionWorkbench } from './sessions/workbench-controller.svelte';

  import { onMount } from 'svelte';
  import { globalAPI, workspaceURL, watchWorkspace, verifyWorkspaceResponse, type ActiveOperation, type ViewState } from './workspace-sync';
  import { Inbox } from '@lucide/svelte';
  import HelpBubble from './HelpBubble.svelte';
  import { createUpdateController } from './settings/update-controller.svelte';
  import { createAuthController } from './settings/auth-controller.svelte';
  import LocalAuthGate from './settings/LocalAuthGate.svelte';
  import { createArchiveController } from './archives/copy-controller.svelte';
  import StableCopyPanel from './archives/StableCopyPanel.svelte';
  import LocalArchiveRestorePanel from './archives/LocalArchiveRestorePanel.svelte';
  import UpdatesPanel from './settings/UpdatesPanel.svelte';
  import './settings/updates.css';
  import CompatibilitySettings from './settings/CompatibilitySettings.svelte';
  import ThemeSwitcher from './ThemeSwitcher.svelte';
  import { initializePreferences, readPreference, savePreference } from './preferences';
  import { initializeTheme } from './theme';
  import NavigationIcon from './NavigationIcon.svelte';
  import SettingsPage from './settings/SettingsPage.svelte';
  import SettingsPanel from './settings/SettingsPanel.svelte';
  import MCPSettings from './settings/MCPSettings.svelte';
  import type { Density } from './settings/settings-view-types';
  import WorkspaceSettingsPanels from './settings/WorkspaceSettingsPanels.svelte';
  import SystemSettingsPanels from './settings/SystemSettingsPanels.svelte';
  import PlatformCapabilitiesPanel from './settings/PlatformCapabilitiesPanel.svelte';
  import AnalyticsPage from './analytics/AnalyticsPage.svelte';
  import HomeDashboard from './analytics/HomeDashboard.svelte';
  import PendingPage from './sessions/PendingPage.svelte';
  import MaintenancePage from './maintenance/MaintenancePage.svelte';
  import { parseRoute, routePath, type AppRoute } from './router';
  import { parseSessionView, sessionViewSearch } from './sessions/view-state';
  import { impactBlockerMessage, impactNeedsRefresh } from './sessions/impact';
  import type { SettingsCategory } from './settings/catalog';
  import type { InventoryReport, OperationOptions, WorkspaceView } from './sessions/models';
  import LibraryDrawer from './sessions/LibraryDrawer.svelte';
  import ArchivesPage from './archives/ArchivesPage.svelte';
  import { createRemoteController } from './archives/remote-controller.svelte';
  import RemoteArchiveSettings from './archives/RemoteArchiveSettings.svelte';
  import SessionDetailPanel from './sessions/SessionDetailPanel.svelte';
  import SessionLibraryPanel from './sessions/SessionLibraryPanel.svelte';
  import OperationDrawers from './sessions/OperationDrawers.svelte';
  import SessionLibrarySidebar from './sessions/SessionLibrarySidebar.svelte';
  import { readerLocationFromURL } from './sessions/reader-state';
  import DestinationConfirmation from './sessions/DestinationConfirmation.svelte';
  import ExecutionConfirmationDialog from './sessions/ExecutionConfirmation.svelte';
  import { executionResultLabel } from './sessions/execution';
  import { reviewFamilyItems } from './sessions/families';
  import { compactID, formatBytes, formatConversationDate, formatNumber, formatPath, formatTime, formatTokens,
    graphCompletenessLabels, graphKindLabels, graphNodeCounts, graphNodeDetail, graphNodeLabel, liveConsistencyLabels, operationPlanStatusLabels,
    pendingStateLabels, platformCapabilityLabels, projectConfidenceLabel, projectLabel, projectStatusLabel, recoveryDispositionLabels,
    recoveryPhaseLabels, searchOriginLabels, statusLabels, summaryConfidenceLabel, summaryProviderLabel,
    summaryTaskStatusLabel
  } from './sessions/presentation';

  import { createPlatformController } from './settings/platform-controller.svelte';

  import { createWorkspaceController } from './settings/workspace-controller.svelte';
  import SessionFiltersDrawer from './sessions/SessionFiltersDrawer.svelte';
  import ConversationExportDialog from './sessions/ConversationExportDialog.svelte';
  import KeyboardShortcutsDialog from './sessions/KeyboardShortcutsDialog.svelte';
  import { resolveShortcut } from './sessions/shortcuts';
  import { isNativeKeyboardTarget, keepModalTabFocus, moveDirectionalFocus } from './keyboard-navigation';

  const auth = createAuthController(apiFetch, startApplication, (message) => { workbench.state.errorMessage = message; });
  const updates = createUpdateController(apiFetch, formatTime);
  const archives = createArchiveController(apiFetch, loadInventory, () => workspaceRegistry.state.currentWorkspace?.root || report?.root || '');
  const remote = createRemoteController(apiFetch, archives.loadLocalRestoreRecoveryItems, loadRemoteCapabilities);

  let report = $state<InventoryReport | null>(null);

  let applicationStarted = $state(false);
  let inventoryReady = $state(false);
  let workspaceScopeReady = $state(false);
  let workspaceRequestVersion = $state(0);
  let workspaceRequests = $state(new AbortController());
  let stopWorkspaceSync = $state<(() => void) | undefined>();
  let activeWrite = $state<ActiveOperation | null>(null);
  let workspaceRecoveryRequired = $state(false);
  let viewSyncMessage = $state('');
  let removedConversationMessage = $state('');
  let lastViewState = $state<ViewState | null>(null);

  let activeWorkspace = $state<WorkspaceView>('home');

  let density = $state<Density>('comfortable');
  let preferencesStorageError = $state(false);
  let settingsCategory = $state<SettingsCategory>('appearance');

  let routeNotFoundPath = $state('');
  let shortcutsOpen = $state(false);

  // 首屏从认证和工作区初始化起保持加载态，避免将尚未读取的会话误报为空。

  const workspaceNavigation: Array<{ id: WorkspaceView; label: string; description: string }> = [
    { id: 'home', label: '工作台', description: '工作区数据、最近对话和活动概览' },
    { id: 'sessions', label: '会话库', description: '搜索、阅读和审核对话' },
    { id: 'archives', label: '归档中心', description: '本地与云端副本、恢复和转换' },
    { id: 'pending', label: '待处理', description: '异常、恢复和待判断队列' },
    { id: 'analytics', label: '统计分析', description: 'token、项目和容量趋势' },
    { id: 'maintenance', label: '存储维护', description: '临时文件、缓存和回收站' },
    { id: 'settings', label: '设置与适配器', description: '工作区、归档、更新和兼容性' }
  ];

  let activeWorkspaceLabel = $derived(workspaceNavigation.find((item) => item.id === activeWorkspace)?.label || '工作台');

  // 隐藏面板会测到零高度，保留上一次有效行高，避免虚拟列表出现除零和空白。

  const workspaceRegistry = createWorkspaceController(apiFetch, {
    onUnavailable: () => { stopWorkspaceSync?.(); workspaceScopeReady = false; workbench.state.selectedConversation = null; report = null; },
    onRootChanged: () => { workbench.searcher.resetSearchResults(); workbench.state.sourcePolicy = 'readonly'; invalidateOperationPreview(); },
    selectWorkspace
  });
  const platform = createPlatformController(apiFetch, {
    sourceRoot: () => workspaceRegistry.state.currentWorkspace?.root || report?.root || '',
    effectiveOperationOptions, invalidateOperationPreview, invalidateBatchOperationPreview
  });
  const workbench = createSessionWorkbench(apiFetch, {
    app: {
      get report() { return report; },
      set report(value) { report = value; },
      get currentWorkspace() { return workspaceRegistry.state.currentWorkspace; },
      set currentWorkspace(value) { workspaceRegistry.state.currentWorkspace = value; },
      get activeWorkspace() { return activeWorkspace; },
      set activeWorkspace(value) { activeWorkspace = value; },
      get activeWrite() { return activeWrite; },
      set activeWrite(value) { activeWrite = value; },
      get workspaceRecoveryRequired() { return workspaceRecoveryRequired; },
      set workspaceRecoveryRequired(value) { workspaceRecoveryRequired = value; },
      get workspaceRequestVersion() { return workspaceRequestVersion; },
      set workspaceRequestVersion(value) { workspaceRequestVersion = value; },
      get inventoryReady() { return inventoryReady; },
      set inventoryReady(value) { inventoryReady = value; },
      get removedConversationMessage() { return removedConversationMessage; },
      set removedConversationMessage(value) { removedConversationMessage = value; },
    }, archives, remote, platform, navigateToRoute, selectWorkspaceView
  });
  async function loadInventory(preserveOperationMessage = false, autoRefresh = true) { return workbench.loadInventory(preserveOperationMessage, autoRefresh); }
  async function loadRemoteCapabilities() { return workbench.loadRemoteCapabilities(); }
  function effectiveOperationOptions(selectedOptions: OperationOptions = workbench.state.operationOptions) { return workbench.effectiveOperationOptions(selectedOptions); }
  function invalidateOperationPreview() { return workbench.invalidateOperationPreview(); }
  function invalidateBatchOperationPreview() { return workbench.invalidateBatchOperationPreview(); }

  async function loadWorkspaces(preserveMessage = false) { return workspaceRegistry.loadWorkspaces(preserveMessage); }
  async function loadWorkspaceDiscovery() { await workspaceRegistry.loadWorkspaceDiscovery(); }
  onMount(() => {
    applyBrowserRoute();
    workbench.savedFilterController.load();
    loadDensity();
    const handlePreferencesError = () => { preferencesStorageError = true; };
    window.addEventListener('chronicle-preferences-error', handlePreferencesError);
    const handleWorkspaceRegistryChanged = () => { void loadWorkspaces(true); };
    window.addEventListener('chronicle-workspaces-changed', handleWorkspaceRegistryChanged);
    void startApplicationWhenAuthorized();
    const handlePopstate = () => applyBrowserRoute();
    const handleFocus = () => {
      if (applicationStarted && inventoryReady) void workbench.loadExecutionTasks();
      if (applicationStarted && activeWorkspace === 'settings' && settingsCategory === 'remote') void remote.loadGitHubStatus();
    };
    let userActivityPending = true;
    const markUserActivity = () => { userActivityPending = true; };
    const reportUpdateActivity = () => {
      if (applicationStarted && document.visibilityState === 'visible') {
        if (userActivityPending) {
        userActivityPending = false;
        void apiFetch('/api/v1/update/activity', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' }).then(async (response) => {
          if (!response.ok) return;
          const body = await response.json() as { running_version?: string };
          if (updates.state.updateRunningVersion && body.running_version && body.running_version !== updates.state.updateRunningVersion) window.location.reload();
        }).catch(() => {});
        }
        if (activeWorkspace === 'settings' && updates.state.updateStatus) void updates.refreshAutomaticUpdateStatus();
      }
    };
    const updateActivityTimer = window.setInterval(reportUpdateActivity, 30_000);
    const updateProgressTimer = window.setInterval(() => {
      if (applicationStarted && document.visibilityState === 'visible' && activeWorkspace === 'settings' && updates.state.updateStatus) void updates.refreshAutomaticUpdateStatus();
    }, 2_000);
    const handleVisibility = () => { if (document.visibilityState === 'visible') { markUserActivity(); handleFocus(); reportUpdateActivity(); } };
    const handleGlobalKeydown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing) return;
      const dialog = document.querySelector<HTMLDialogElement>('dialog[open]');
      if (dialog) { keepModalTabFocus(event, dialog); moveDirectionalFocus(event, dialog); return; }
      if (isNativeKeyboardTarget(event.target)) {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
          event.preventDefault();
          document.querySelector<HTMLInputElement>('.global-search input')?.focus();
        }
        return;
      }
      if (event.metaKey || event.ctrlKey || event.altKey) {
        if ((event.metaKey || event.ctrlKey) && event.key.toLowerCase() === 'k') {
          event.preventDefault();
          document.querySelector<HTMLInputElement>('.global-search input')?.focus();
        }
        return;
      }
      const shortcut = resolveShortcut(event.key, { editable: false, dialogOpen: false });
      const targetElement = event.target as Element | null;
      const focusedConversation = targetElement?.closest('.conversation-row');
      if (focusedConversation && (shortcut === 'move-up' || shortcut === 'move-down') && !event.shiftKey) {
        event.preventDefault();
        void workbench.moveConversationSelection(shortcut === 'move-up' ? -1 : 1, focusedConversation.getAttribute('data-conversation-id') || undefined);
        return;
      }
      if (moveDirectionalFocus(event)) return;
      if (targetElement?.closest('button, a, summary, input, [role="button"], [role="checkbox"], [role="switch"]') && !focusedConversation && shortcut !== 'help' && shortcut !== 'search') return;
      if (shortcut === 'help') { event.preventDefault(); shortcutsOpen = true; return; }
      if (shortcut === 'search') { event.preventDefault(); document.querySelector<HTMLInputElement>('.global-search input')?.focus(); return; }
      if (shortcut === 'close-drawer') {
        if (workbench.state.conversationFiltersOpen) { event.preventDefault(); workbench.state.conversationFiltersOpen = false; return; }
        if (activeWorkspace === 'sessions' && workbench.state.compactPane === 'detail') { event.preventDefault(); selectWorkspaceView('sessions'); return; }
      }
      if (activeWorkspace === 'sessions' && shortcut === 'open' && workbench.state.compactPane === 'sessions' && workbench.state.selectedConversation) { event.preventDefault(); navigateToRoute({ page: 'session', conversationID: workbench.state.selectedConversation.id }, false); return; }
      if (activeWorkspace === 'sessions' && shortcut === 'select' && workbench.state.compactPane === 'sessions' && workbench.state.selectedConversation) {
        event.preventDefault();
        const id = workbench.state.selectedConversation.id;
        workbench.toggleConversationSelection(id, !workbench.selectionController.state.selectedConversationIDs.has(id));
        return;
      }
      if (event.key === 'j' && activeWorkspace === 'sessions') {
        event.preventDefault();
        void workbench.moveConversationSelection(1);
      } else if (event.key === 'k' && activeWorkspace === 'sessions') {
        event.preventDefault();
        void workbench.moveConversationSelection(-1);
      } else if (event.key === 'Enter' && activeWorkspace === 'sessions' && workbench.state.compactPane === 'sessions' && workbench.state.selectedConversation) {
        event.preventDefault();
        navigateToRoute({ page: 'session', conversationID: workbench.state.selectedConversation.id }, false);
      }
    };
    window.addEventListener('pointerdown', markUserActivity, { passive: true });
    window.addEventListener('wheel', markUserActivity, { passive: true });
    window.addEventListener('keydown', markUserActivity);
    window.addEventListener('keydown', handleGlobalKeydown);
    window.addEventListener('popstate', handlePopstate);
    window.addEventListener('focus', handleFocus);
    document.addEventListener('visibilitychange', handleVisibility);
    return () => {
      window.removeEventListener('chronicle-preferences-error', handlePreferencesError);
      window.removeEventListener('chronicle-workspaces-changed', handleWorkspaceRegistryChanged);
      stopWorkspaceSync?.();
      workspaceRequests.abort();
      workbench.searcher.stopSearch();
      remote.stopPolling();
      workbench.executions.stopPolling();
      window.clearInterval(updateActivityTimer);
      window.clearInterval(updateProgressTimer);
      window.removeEventListener('pointerdown', markUserActivity);
      window.removeEventListener('wheel', markUserActivity);
      window.removeEventListener('keydown', markUserActivity);
      window.removeEventListener('keydown', handleGlobalKeydown);
      window.removeEventListener('popstate', handlePopstate);
      window.removeEventListener('focus', handleFocus);
      document.removeEventListener('visibilitychange', handleVisibility);
    };
  });

  function selectWorkspaceView(view: WorkspaceView) {
    const route: AppRoute = view === 'settings' ? { page: 'settings', category: settingsCategory } : { page: view };
    navigateToRoute(route);
  }

  function navigateToRoute(route: AppRoute, restoreConversation = true, replace = false) {
    if (route.page === 'sessions') workbench.state.detailView = 'reading';
    const query = route.page === 'sessions' || route.page === 'session'
      ? sessionViewSearch(workbench.currentFilterSnapshot(), route.page === 'session' ? workbench.state.detailView : 'reading') : route.page === 'pending' ? workbench.pending.pendingViewSearch() : '';
    const targetParams = new URLSearchParams(query);
    if (route.page === 'session' && workbench.state.detailView === 'reading' && workbench.state.readerLocation) {
      targetParams.set('read_path', workbench.state.readerLocation.path); targetParams.set('read_start', String(workbench.state.readerLocation.start));
      if (workbench.state.readerLocation.anchor) targetParams.set('read_anchor', workbench.state.readerLocation.anchor);
      if (workbench.state.readerLocation.query) targetParams.set('read_q', workbench.state.readerLocation.query);
      if (workbench.state.readerLocation.source) targetParams.set('read_source', workbench.state.readerLocation.source);
    }
    if (workspaceRegistry.state.currentWorkspace?.id) targetParams.set('workspace', workspaceRegistry.state.currentWorkspace.id);
    const path = `${routePath(route)}${targetParams.size ? `?${targetParams}` : ''}`;
    if (`${window.location.pathname}${window.location.search}` !== path) {
      if (replace) window.history.replaceState({}, '', path);
      else window.history.pushState({}, '', path);
    }
    applyRoute(route, restoreConversation);
  }

  function applyBrowserRoute() {
    const requestedWorkspace = new URLSearchParams(window.location.search).get('workspace');
    if (applicationStarted && requestedWorkspace && workspaceRegistry.state.currentWorkspace && requestedWorkspace !== workspaceRegistry.state.currentWorkspace.id) {
      void selectWorkspace(requestedWorkspace, true);
      return;
    }
    const route = parseRoute(window.location.pathname);
    if (route.page !== 'not-found') {
      const canonicalPath = routePath(route);
      if (canonicalPath !== window.location.pathname) {
        window.history.replaceState(window.history.state, '', `${canonicalPath}${window.location.search}${window.location.hash}`);
      }
    }
    const isSessionRoute = route.page === 'sessions' || route.page === 'session';
    const view = parseSessionView(window.location.search);
    const filtersChanged = isSessionRoute && JSON.stringify(workbench.currentFilterSnapshot()) !== JSON.stringify(view.filters);
    if (isSessionRoute) {
      workbench.applyFilterSnapshot(view.filters);
      workbench.state.detailView = view.detail;
      workbench.state.readerLocation = route.page === 'session' ? readerLocationFromURL(window.location.search) : null;
    }
    if (route.page === 'pending') {
      const params = new URLSearchParams(window.location.search);
      const queue = params.get('queue');
      workbench.pending.state.pendingTab = queue === 'operations' || queue === 'recovery' ? queue : 'conversations';
      workbench.pending.state.pendingQuery = params.get('q')?.trim() || '';
      workbench.pending.state.pendingSearchDraft = workbench.pending.state.pendingQuery;
      workbench.pending.state.pendingFilter = params.get('state') || '';
      const states = workbench.pending.state.pendingTab === 'conversations' ? Object.keys(statusLabels) : workbench.pending.state.pendingTab === 'operations' ? [...Object.keys(pendingStateLabels), 'all', 'history'] : ['rollback', 'review'];
      if (!states.includes(workbench.pending.state.pendingFilter)) workbench.pending.state.pendingFilter = '';
    }
    applyRoute(route, !filtersChanged);
    if (inventoryReady && filtersChanged) void workbench.reloadSessionResults();
    else if (route.page === 'session' && workbench.state.selectedConversation?.id === route.conversationID && workbench.state.detailView === 'technical') workbench.showTechnicalDetails(false);
  }

  function applyRoute(route: AppRoute, restoreConversation = true) {
    const previousConversationID = workbench.state.routeConversationID;
    workbench.state.routeRestoreToken += 1;
    workbench.state.conversationFiltersOpen = false;
    workbench.state.batchPanelOpen = false;
    workbench.state.reviewPanelOpen = false;
    workbench.pending.state.pendingDrawerOpen = false;
    workbench.pending.state.pendingConfirmationCode = '';
    workbench.pending.state.pendingArchivePassword = '';
    workbench.pending.state.pendingPreviewCode = '';
    workbench.pending.state.pendingReviewed = false;
    routeNotFoundPath = route.page === 'not-found' ? route.pathname : '';
    workbench.state.routeConversationID = route.page === 'session' ? route.conversationID : '';
    if (route.page === 'settings') settingsCategory = route.category;
    activeWorkspace = route.page === 'session' || route.page === 'not-found' ? 'home' : route.page;

    if (route.page === 'session') {
      activeWorkspace = 'sessions';
      workbench.state.compactPane = 'detail';
      if (previousConversationID !== route.conversationID) {
        workbench.state.routeConversationError = '';
        workbench.state.routeConversationLoading = !inventoryReady;
      }
      if (restoreConversation && inventoryReady && workbench.state.selectedConversation?.id !== route.conversationID) {
        void workbench.restoreConversationFromRoute(route.conversationID);
      }
    } else {
      workbench.state.routeConversationLoading = false;
      workbench.state.routeConversationError = '';
      if (route.page === 'sessions' || route.page === 'pending') workbench.state.compactPane = 'sessions';
      else workbench.state.compactPane = 'workspace';
    }
    if (route.page === 'pending' && inventoryReady) void workbench.pending.refreshPendingWorkspace();
  }

  function loadDensity() {
    try {
      const stored = readPreference('codex-chronicle.density.v1');
      if (stored === 'comfortable' || stored === 'compact' || stored === 'reading') density = stored;
    } catch {
      density = 'comfortable';
    }
  }

  function setDensity(value: Density) {
    density = value;
    void savePreference('codex-chronicle.density.v1', value);
  }

  async function startApplicationWhenAuthorized() {
    if (!(await auth.initializeAuth())) return;
    await startApplication();
  }

  async function startApplication() {
    if (applicationStarted) return;
    applicationStarted = true;
    try {
      await initializePreferences(apiFetch);
      initializeTheme();
      loadDensity();
      workbench.savedFilterController.load();
    } catch {
      preferencesStorageError = true;
    }
    if (!(await loadWorkspaces())) { await Promise.all([updates.loadUpdateStatus(), updates.loadUpdatePreflight()]); return; }
    void loadWorkspaceDiscovery();
    if (!(await verifyWorkspaceScope())) { await Promise.all([updates.loadUpdateStatus(), updates.loadUpdatePreflight()]); return; }
    await Promise.all([loadInventory(), loadTrashDetection(), loadPlatformCapabilities(), workbench.pending.loadPendingOperations(), remote.loadRemoteSetup()]);
    await workbench.loadExecutionTasks();
    beginWorkspaceSync();
    await workbench.pending.loadRecoveryItems();
    await archives.loadLocalArchives();
    await archives.loadLocalRestoreRecoveryItems();
    await archives.loadCopyPlans();
    await updates.loadUpdateStatus();
    await updates.loadUpdatePreflight();
  }

  async function apiFetch(input: RequestInfo | URL, init: RequestInit = {}): Promise<Response> {
    const headers = new Headers(init.headers);
    if (auth.state.sessionToken) headers.set('Authorization', `Bearer ${auth.state.sessionToken}`);
    const path = new URL(input instanceof Request ? input.url : String(input), window.location.href).pathname;
    const scoped = !globalAPI(path);
    const version = workspaceRequestVersion;
    const expectedWorkspace = workspaceRegistry.state.currentWorkspace?.id;
    if (scoped && !workspaceScopeReady && !workspaceRegistry.state.workspaceUnavailable && path !== "/api/v1/capabilities") return new Response(JSON.stringify({ code: "workspace_initializing", error: "尚未完成工作区连接验证，请稍后重试" }), { status: 409 });
    if (scoped && workspaceRegistry.state.workspaceUnavailable) return new Response(JSON.stringify({ code: 'workspace_unavailable', error: '工作区已不可用，请重新选择' }), { status: 409 });
    if (scoped && workspaceRegistry.state.currentWorkspace?.id) headers.set('X-Chronicle-Workspace-ID', workspaceRegistry.state.currentWorkspace.id);
    const signal = scoped ? (init.signal ? AbortSignal.any([init.signal, workspaceRequests.signal]) : workspaceRequests.signal) : init.signal;
    const response = await window.fetch(input, { ...init, headers, signal });
    if (scoped && response.status === 409 && version === workspaceRequestVersion) {
      const problem = await response.clone().json().catch(() => ({})) as { code?: string };
      if (problem.code === 'workspace_unavailable') {
        workspaceScopeReady = false;
        workspaceRegistry.state.workspaceUnavailable = true; report = null; workbench.state.selectedConversation = null;
        workspaceRegistry.state.workspaceMessage = '此工作区已移除或不可用，请重新选择工作区。';
        stopWorkspaceSync?.();
      }
    }
    if (scoped && expectedWorkspace && response.ok && response.headers.get('X-Chronicle-Workspace-ID') !== expectedWorkspace && version === workspaceRequestVersion) {
      workspaceScopeReady = false; workspaceRegistry.state.workspaceUnavailable = true; report = null; workbench.state.selectedConversation = null;
      workspaceRegistry.state.workspaceMessage = '后台未确认当前工作区，请更新或重启后台后重新连接。';
      stopWorkspaceSync?.();
      return new Response(JSON.stringify({ code: 'workspace_protocol_required', error: workspaceRegistry.state.workspaceMessage }), { status: 409 });
    }
    const readJSON = response.json.bind(response);
    response.json = async () => {
      const value = await readJSON();
      if (scoped && version !== workspaceRequestVersion) throw new DOMException('工作区已切换', 'AbortError');
      return value;
    };
    return response;
  }

  // 不能把新版页面接到忽略作用域标识的旧后台；探测成功之前不读取或提交源数据。
  async function verifyWorkspaceScope(): Promise<boolean> {
    workspaceScopeReady = false;
    if (!workspaceRegistry.state.currentWorkspace) return true;
    const id = workspaceRegistry.state.currentWorkspace.id;
    const headers = new Headers({ 'X-Chronicle-Workspace-ID': id });
    if (auth.state.sessionToken) headers.set('Authorization', `Bearer ${auth.state.sessionToken}`);
    try {
      const response = await window.fetch('/api/v1/view-state', { headers, cache: 'no-store', signal: workspaceRequests.signal });
      if (response.status === 401) { auth.clearSessionToken(); auth.state.authRequired = true; return false; }
      await verifyWorkspaceResponse(response, id);
      if (workspaceRegistry.state.currentWorkspace?.id !== id) return false;
      workspaceScopeReady = true;
      return true;
    } catch (error) {
      if (workspaceRegistry.state.currentWorkspace?.id === id) {
        workspaceRegistry.state.workspaceUnavailable = true; report = null; workbench.state.selectedConversation = null;
        workspaceRegistry.state.workspaceMessage = error instanceof Error ? error.message : '无法验证后台工作区，请重新连接。';
      }
      return false;
    }
  }

  function beginWorkspaceSync() {
    stopWorkspaceSync?.();
    lastViewState = null;
    activeWrite = null;
    workspaceRecoveryRequired = false;
    if (!workspaceRegistry.state.currentWorkspace) return;
    const workspace = workspaceRegistry.state.currentWorkspace.id;
    stopWorkspaceSync = watchWorkspace({ workspace, token: () => auth.state.sessionToken, request: apiFetch,
      onStatus: (status) => {
        if (workspaceRegistry.state.currentWorkspace?.id !== workspace) return;
        viewSyncMessage = status === 'connected' ? '' : status === 'unauthorized' ? '登录已失效，请重新登录。' : '实时同步正在重连，期间会定期核对。';
        if (status === 'unauthorized') { auth.clearSessionToken(); auth.state.authRequired = true; stopWorkspaceSync?.(); }
      },
      onState: async (state) => {
        if (workspaceRegistry.state.currentWorkspace?.id !== workspace) return;
        if (lastViewState?.server_epoch === state.server_epoch && state.revision < lastViewState.revision) return;
        const previous = lastViewState;
        const annotationsChanged = Boolean(previous && (previous.server_epoch !== state.server_epoch || previous.annotation_revision !== state.annotation_revision));
        const changed = Boolean(previous && (previous.server_epoch !== state.server_epoch || previous.write_generation !== state.write_generation));
        if (previous && previous.server_epoch !== state.server_epoch) {
          workspaceRequests.abort(); workspaceRequests = new AbortController(); workspaceRequestVersion += 1;
          workbench.executions.invalidatePolling();
          if (previous.running_version && state.running_version && previous.running_version !== state.running_version) { window.location.reload(); return; }
        }
        activeWrite = state.active_operation;
        workspaceRecoveryRequired = state.recovery_required;
        lastViewState = state;
        if (changed || state.active_operation && state.active_operation.id !== previous?.active_operation?.id) { invalidateOperationPreview(); invalidateBatchOperationPreview(); workbench.cancelExecutionConfirmation(); }
        await workbench.loadExecutionTasks();
        if (workspaceRegistry.state.currentWorkspace?.id !== workspace) return;
        if (!activeWrite && (changed || previous?.active_operation || !previous)) {
          const root = workspaceRegistry.state.currentWorkspace.root;
          const response = await apiFetch('/api/v1/inventory?offset=0&limit=1');
          if (response.ok) {
            const updated = await response.json() as InventoryReport;
            if (workspaceRegistry.state.currentWorkspace?.id === workspace && updated.root === root) {
              report = { ...updated, conversations: report?.conversations || [] };
              await workbench.loadConversations(true, true);
              if (activeWorkspace === 'pending') void workbench.pending.loadPendingConversations();
            }
          }
          void workbench.pending.loadRecoveryItems();
        }
        if (!activeWrite && annotationsChanged) await workbench.refreshAnnotations();
      }
    });
  }

  async function loadTrashDetection() { await platform.loadTrashDetection(); }
  async function loadPlatformCapabilities() { await platform.loadPlatformCapabilities(); }
  async function saveTrashSettings(customPath = platform.state.trashCustomPath) { await platform.saveTrashSettings(customPath); }
  async function openDestinationCheck(needsArchive = false, needsTrash = true) { await platform.openDestinationCheck(needsArchive, needsTrash); }
  async function checkExecutionDestinations(options: { archive: boolean; archive_local?: boolean; archive_remote?: boolean; trash: boolean } = effectiveOperationOptions()) { return await platform.checkExecutionDestinations(options); }
  async function sendTrashProbe() { await platform.sendTrashProbe(); }
  async function confirmDestination(found?: boolean, archive = false) { await platform.confirmDestination(found, archive); }
  async function correctTrashDestination(path: string) { await platform.correctTrashDestination(path); }

  async function openActiveOperation() {
    const id = activeWrite?.workspace_id;
    if (id && id !== workspaceRegistry.state.currentWorkspace?.id) await selectWorkspace(id);
    selectWorkspaceView('pending');
  }

  async function selectWorkspace(id: string, refresh = false) {
    if (!id || (!refresh && id === workspaceRegistry.state.currentWorkspace?.id)) return;
    workspaceRegistry.state.workspaceLoading = true;
    workspaceRegistry.state.workspaceMessage = '';
    try {
      if (!workspaceRegistry.state.workspaces.some(item => item.id === id)) throw new Error('工作区已不可用，请重新选择');
      stopWorkspaceSync?.();
      workspaceRequests.abort();
      workspaceRequests = new AbortController();
      workspaceScopeReady = false;
      workspaceRequestVersion += 1;
      removedConversationMessage = '';
      window.history.replaceState(window.history.state, '', workspaceURL(window.location.href, id));
      if (!(await loadWorkspaces()) || !(await verifyWorkspaceScope())) return;
      report = null;
      workbench.state.selectedConversation = null;
      inventoryReady = false;
      await loadWorkspaceDiscovery();
      workbench.cancelExecutionConfirmation();
      platform.state.destinationOpen = false;
      platform.state.destinationStatus = null;
      platform.state.destinationMessage = '';
      workbench.executions.resetWorkspace();
      workbench.pending.state.pendingConversationRequestToken += 1;
      workbench.pending.state.pendingOperationsRequestToken += 1;
      workbench.pending.state.recoveryRequestToken += 1;
      workbench.pending.state.pendingConversationItems = [];
      workbench.pending.state.pendingConversationTotal = 0;
      workbench.conversationList.state.conversationSnapshotAt = '';
      workbench.pending.state.pendingConversationSnapshotAt = '';
      workbench.pending.state.pendingOperations = [];
      workbench.pending.state.recoveryItems = [];
      workbench.pending.state.recoveryAvailable = false;
      workbench.pending.state.recoveryMessage = '';
      workbench.pending.state.pendingSelectedID = '';
      workbench.pending.state.pendingDrawerOpen = false;
      workbench.pending.state.pendingMessage = '';
      workbench.pending.state.pendingConfirmationCode = '';
      workbench.pending.state.pendingArchivePassword = '';
      workbench.pending.state.pendingPreviewCode = '';
      workbench.pending.state.pendingReviewed = false;
      await loadInventory();
      await workbench.pending.loadRecoveryItems();
      await archives.loadCopyPlans();
      await workbench.pending.loadPendingOperations();
      await loadRemoteCapabilities();
      await workbench.loadExecutionTasks();
      beginWorkspaceSync();
      applyBrowserRoute();
    } catch (error) {
      workspaceRegistry.state.workspaceMessage = error instanceof Error ? error.message : '无法切换工作区';
    } finally {
      workspaceRegistry.state.workspaceLoading = false;
    }
  }

  // 只移除服务端已确认提交且晚于列表快照的会话，不等待整批完成或目录重扫。

  // 后台同步统计和列表，不重置阅读位置、不因活动会话使快照 stale 而追加第二次全量刷新。

</script>

<svelte:head>
  <title>Codex Chronicle · 本地工作台</title>
</svelte:head>

{#if auth.state.authRequired}
  <LocalAuthGate controller={auth} />
{:else}
<div class="app-shell" class:session-page={activeWorkspace === 'sessions' && !routeNotFoundPath} class:density-compact={density === 'compact'} class:density-reading={density === 'reading'}>
  <header class="topbar">
    <div class="brand-mark">CC</div>
    <div>
      <div class="brand-name">Codex Chronicle</div>
      <h1>对话档案库</h1>
    </div>
    <form class="global-search" onsubmit={(event) => { event.preventDefault(); (workbench.submitSearch)(); }}>
      <div class="global-search-field">
        <span class="search-icon" aria-hidden="true">⌕</span>
        <input bind:value={workbench.state.searchDraft} aria-label="搜索对话正文" aria-keyshortcuts="/ Control+K Meta+K" placeholder="搜索对话正文" />
        {#if workbench.state.searchDraft || workbench.state.search}<button class="search-clear" type="button" aria-label="清除搜索" title="清除搜索" onclick={() => void workbench.clearSearch()}>×</button>{/if}
        <HelpBubble id="global-search-help" label="正文搜索说明" text={workbench.searchHeaderHelp} onOpen={workbench.loadSearchCoverage} />
      </div>
      <button type="submit" disabled={!workspaceRegistry.state.currentWorkspace?.root}>搜索</button>
    </form>
    <span class="readonly-badge" class:write-enabled={workbench.state.lifecycleWritesEnabled} title={workbench.state.lifecycleWritesEnabled && workbench.state.lifecycleFixtureOnly ? '写入仅限明确指定的测试样本或稳定副本，真实 .codex 保持只读' : undefined}>
      <span class="status-dot"></span>{workbench.state.lifecycleWritesEnabled ? (workbench.state.lifecycleFixtureOnly ? '测试样本写入' : workbench.state.lifecycleRealConversations ? '本机会话执行' : '受限真实执行') : '只读模式'}
    </span>
    <button class="secondary-button refresh-button" title="重新扫描源目录，刷新会话列表" onclick={() => workbench.refreshInventory()} disabled={workbench.state.loading}>{workbench.state.loading ? '刷新中…' : '刷新'}</button>
    {#if workbench.executions.state.executionTasks.length || workbench.executions.state.executionMessage}<button class="secondary-button execution-task-button" type="button" title="查看执行进度和恢复材料" onclick={() => selectWorkspaceView('pending')}><Inbox aria-hidden="true" /><span>{workbench.executions.state.operationExecuting ? '执行中' : '执行任务'}</span></button>{/if}
    <ThemeSwitcher />
    <nav class="primary-nav" aria-label="主要工作区">
      {#each workspaceNavigation as item}
        <button class:active={!routeNotFoundPath && activeWorkspace === item.id} aria-current={!routeNotFoundPath && activeWorkspace === item.id ? 'page' : undefined} title={item.description} onclick={() => selectWorkspaceView(item.id)}><NavigationIcon name={item.id} /><span>{item.id === 'settings' ? '设置' : item.label}</span></button>
      {/each}
    </nav>
    <nav class="compact-pane-tabs" class:session-pane-tabs={activeWorkspace === 'sessions'} aria-label="会话库视图">
      <button class:active={workbench.state.compactPane === 'workspace'} aria-pressed={workbench.state.compactPane === 'workspace'} onclick={() => workbench.state.compactPane = 'workspace'}>工作区</button>
      <button class:active={workbench.state.compactPane === 'sessions'} aria-pressed={workbench.state.compactPane === 'sessions'} onclick={() => selectWorkspaceView('sessions')}>对话列表</button>
      <button class:active={workbench.state.compactPane === 'detail'} aria-pressed={workbench.state.compactPane === 'detail'} onclick={() => workbench.state.selectedConversation && navigateToRoute({ page: 'session', conversationID: workbench.state.selectedConversation.id }, false)} disabled={!workbench.state.selectedConversation}>对话详情</button>
    </nav>
  </header>

  {#if activeWrite || workspaceRecoveryRequired || viewSyncMessage || removedConversationMessage || workspaceRegistry.state.workspaceUnavailable}
    <aside class="workspace-sync-status" aria-label="工作区同步状态" role="status">
      {#if workspaceRegistry.state.workspaceUnavailable}<span>{workspaceRegistry.state.workspaceMessage || '工作区已不可用，请重新选择。'}</span>
      {:else if activeWrite}<span>正在处理会话，完成后请重新预览。</span><button type="button" class="library-text-button" onclick={openActiveOperation}>查看任务</button>
      {:else if workspaceRecoveryRequired}<span>此工作区有待复核的操作，请先查看恢复记录。</span><button type="button" class="library-text-button" onclick={() => { workbench.pending.state.pendingTab = 'recovery'; selectWorkspaceView('pending'); }}>查看恢复记录</button>
      {:else}<span>{removedConversationMessage || viewSyncMessage}</span>{/if}
      {#if removedConversationMessage && !activeWrite}<button type="button" class="library-text-button" onclick={() => removedConversationMessage = ''}>关闭提示</button>{/if}
    </aside>
  {/if}

  {#if workspaceRegistry.state.workspaceUnavailable && activeWorkspace !== 'settings'}
    <main class="workspace-view route-not-found"><div><h2>工作区不可用</h2><p>{workspaceRegistry.state.workspaceMessage}</p><button type="button" class="secondary-button" onclick={() => window.location.reload()}>重新连接</button><button type="button" class="secondary-button" onclick={() => navigateToRoute({ page: 'settings', category: 'workspaces' })}>选择工作区</button></div></main>
  {:else if !workspaceScopeReady && activeWorkspace !== 'settings'}
    <main class="workspace-view route-not-found" role="status"><div><h2>{workspaceRegistry.state.currentWorkspace || workspaceRegistry.state.workspacePersisted === null ? '正在连接工作区…' : '请选择工作区'}</h2>{#if !workspaceRegistry.state.currentWorkspace && workspaceRegistry.state.workspacePersisted !== null}<button type="button" class="secondary-button" onclick={() => navigateToRoute({ page: 'settings', category: 'workspaces' })}>选择工作区</button>{/if}</div></main>
  {:else if routeNotFoundPath}
    <main class="workspace-view route-not-found" role="alert">
      <div><span class="eyebrow">页面不存在</span><h2>无法识别这个地址</h2><p title={routeNotFoundPath}>{routeNotFoundPath}</p><button type="button" class="secondary-button" onclick={() => selectWorkspaceView('home')}>返回工作台</button></div>
    </main>
  {:else if activeWorkspace === 'home'}
    {#if report?.analytics}
      <HomeDashboard
        analytics={report.analytics}
        sourceRoot={report.root}
        sourceName={workspaceRegistry.state.currentWorkspace?.name || ''}
        stale={Boolean(report.stale)}
        snapshotStatus={report.snapshot_status}
        lastSuccessfulScanAt={report.last_successful_scan_at}
        generatedAt={report.generated_at}
        loading={workbench.state.loading}
        recentConversations={workbench.recentConversations}
        conversationsLoading={workbench.conversationList.state.conversationsLoading}
        conversationTotal={workbench.conversationList.state.conversationTotal}
        errorMessage={workbench.state.errorMessage}
        projects={workbench.homeProjects}
        trendPoints={workbench.homeTrendPoints}
        trendPeak={workbench.homeTrendPeak}
        {statusLabels}
        {formatPath}
        {formatTime}
        {formatNumber}
        {formatTokens}
        {formatBytes}
        onNavigate={selectWorkspaceView}
        onOpenConversation={(id) => { const conversation = workbench.recentConversations.find((item) => item.id === id); if (conversation) workbench.openConversationFromWorkspace(conversation); }}
        onDrillProject={(project) => workbench.drillIntoAnalytics('project', project)}
      />
    {:else}
      <main class="workspace-view workspace-home">
        <section class="workspace-card-panel home-unavailable">
          <h2>{workbench.state.loading ? '正在读取工作区' : workbench.state.errorMessage ? '工作区暂不可用' : '等待工作区数据'}</h2>
          <p>{workbench.state.errorMessage || '连接本地 daemon 并完成只读扫描后，概览数据会显示在这里。'}</p>
          {#if workbench.state.errorMessage}<button type="button" class="secondary-button" onclick={() => workbench.refreshInventory()}>重试读取</button>{/if}
        </section>
      </main>
    {/if}
  {:else if activeWorkspace === 'pending'}
    <PendingPage controller={workbench.pending} workspaceName={workspaceRegistry.state.currentWorkspace?.name || '当前工作区'} reportRoot={report?.root || ''} executionTasks={workbench.executions.state.executionTasks} executionMessage={workbench.executions.state.executionMessage} loadExecutionTasks={workbench.loadExecutionTasks} stopExecutionTask={workbench.stopExecutionTask} openConversation={workbench.openConversationFromWorkspace} selectView={selectWorkspaceView} refreshInventory={workbench.refreshInventory} {statusLabels} {pendingStateLabels} {recoveryPhaseLabels} {recoveryDispositionLabels} {formatBytes} {formatTime} summaryTask={workbench.summaries.state.summaryTask} {summaryTaskStatusLabel} {report} {projectLabel} {formatTokens} operationSummary={workbench.operationSummary} />
  <LibraryDrawer bind:open={workbench.pending.state.pendingDrawerOpen} title="暂存操作详情" description="查看保存的意图与资产快照。打开详情不会执行源文件操作。">
    {#if workbench.pending.pendingSelectedOperation}
      {@const operation = workbench.pending.pendingSelectedOperation}
      <div class="pending-inspector">
        <div class="pending-inspector-heading"><strong>{workbench.pending.pendingConversation(operation)?.title || operation.conversation_id}</strong><span class={'status-pill ' + operation.state}>{pendingStateLabels[operation.state] || operation.state}</span><p>{workbench.operationSummary(operation.strategy)}</p><p>{workbench.pending.pendingNextStep(operation)}</p></div>
        {#if workbench.pending.state.pendingMessage}<div class="pending-feedback" role="status">{workbench.pending.state.pendingMessage}</div>{/if}
        {#if workbench.pending.pendingExpired(operation) && !['completed', 'cancelled'].includes(operation.state)}<div class="pending-feedback warning">意图已过期，请返回会话重新检查。不会继续预览或确认。</div>{/if}
        {#if operation.block_reasons?.length}<section><h3>当前阻塞原因</h3><div class="pending-operation-reasons">{#each operation.block_reasons as reason}<span>{reason}</span>{/each}</div></section>{/if}
        <dl><dt>会话 ID</dt><dd><code>{operation.conversation_id}</code></dd><dt>创建时间</dt><dd>{formatTime(operation.created_at)}</dd><dt>最近探测</dt><dd>{operation.last_probe_at ? formatTime(operation.last_probe_at) : '尚未探测'}</dd><dt>空闲探测</dt><dd>{operation.probe_window_count || 0} / {operation.required_window_count || 3} 个窗口</dd><dt>有效期至</dt><dd>{operation.expires_at ? formatTime(operation.expires_at) : '未设置'}</dd></dl>
        <details><summary>已保存的资产（{operation.asset_set.length}）</summary><div class="pending-inspector-assets">{#each operation.asset_set as asset}<div><code>{asset.relative_path}</code><span>{formatBytes(asset.size_bytes)} · {asset.kind}</span>{#if asset.sha256}<code>SHA-256: {asset.sha256}</code>{/if}</div>{/each}</div><p>这是暂存时的资产快照，不能代替执行前的完整关联分析和重新校验。</p></details>
        {#if operation.last_activity?.results?.length}<details><summary>活动与锁状态证据（{operation.last_activity.results.length}）</summary><div class="pending-inspector-assets">{#each operation.last_activity.results as item}<div><code>{item.relative_path}</code><span>{statusLabels[item.status] || item.status}</span>{#if item.evidence?.reason}<p>{item.evidence.reason}</p>{/if}{#if item.evidence?.open_by_process?.length}<p>占用进程：{item.evidence.open_by_process.map((process) => process.command || String(process.pid)).join('、')}</p>{/if}{#if item.evidence?.matching_lock_ids?.length}<p>关联锁：{item.evidence.matching_lock_ids.join('、')}</p>{/if}</div>{/each}</div></details>{/if}
        {#if operation.preview}<details open><summary>最近一次影响预览</summary><div><p>计划状态：{operationPlanStatusLabels[operation.preview.status || ''] || operation.preview.status || '未知'}</p><p>动作：{operation.preview.actions?.map((action) => ({ archive: '归档', encrypted_archive: '加密归档', trash: '移入回收站', permanent_delete: '删除', repair: '修复', restore: '恢复' }[action] || action)).join('、') || '没有可执行动作'}</p><div class="pending-inspector-assets">{#each operation.preview.assets || [] as asset}<div><code>{asset.relative_path}</code><span>{formatBytes(asset.size_bytes)}</span><code>SHA-256: {asset.sha256}</code></div>{/each}</div>{#if operation.preview.shared_asset_paths?.length}<p>共享资产：{operation.preview.shared_asset_paths.join('、')}</p>{/if}{#if operation.preview.verification?.length}<p>验证要求：{operation.preview.verification.join('；')}</p>{/if}</div></details>{/if}
        <details><summary>技术标识与来源</summary><dl><dt>完整标题</dt><dd>{workbench.pending.pendingConversation(operation)?.title || operation.conversation_id}</dd><dt>操作 ID</dt><dd><code>{operation.operation_id}</code></dd><dt>源目录</dt><dd><code>{operation.source_root}</code></dd><dt>工作区</dt><dd><code>{operation.workspace}</code></dd><dt>资产指纹</dt><dd><code>{operation.asset_set_hash}</code></dd></dl></details>
        {#if !['completed', 'cancelled'].includes(operation.state)}<div class="pending-inspector-actions">
          {#if ['pending', 'waiting_for_idle', 'revalidation_failed', 'needs_review'].includes(operation.state)}<button type="button" class="secondary-button" onclick={() => workbench.pending.refreshPendingOperation(operation)} disabled={workbench.pending.state.pendingBusy !== '' || workbench.pending.pendingExpired(operation)}>{workbench.pending.state.pendingBusy === operation.operation_id ? '探测中…' : '重新探测空闲'}</button>{/if}
          {#if operation.state === 'idle_detected' || operation.state === 'confirmation_required'}<button type="button" class="secondary-button" onclick={() => workbench.pending.repreviewPendingOperation(operation)} disabled={workbench.pending.state.pendingBusy !== '' || workbench.pending.pendingExpired(operation)}>{workbench.pending.state.pendingBusy === operation.operation_id ? '生成中…' : '重新生成预览'}</button>{/if}
          <button type="button" class="secondary-button" onclick={() => navigateToRoute({ page: 'session', conversationID: operation.conversation_id })}>阅读源会话</button><button type="button" class="github-danger secondary-button" onclick={() => workbench.pending.cancelPendingOperation(operation)} disabled={workbench.pending.state.pendingBusy !== ''}>取消暂存意图</button>
        </div>{/if}
        {#if operation.state === 'confirmation_required' && !workbench.pending.pendingExpired(operation)}
          {#if workbench.state.lifecycleFixtureOnly && workbench.state.lifecycleWritesEnabled}<form class="pending-confirm-form" onsubmit={(event) => { event.preventDefault(); (() => workbench.pending.confirmPendingOperation(operation))(); }}><h3>确认测试副本的暂存计划</h3><p>此处只确认意图，不执行归档或删除。执行前仍须重新校验。</p>
            {#if operation.preview?.requires_confirmation}<label>本次预览确认数字：<code>{workbench.pending.state.pendingPreviewCode || '请先重新生成预览'}</code><input bind:value={workbench.pending.state.pendingConfirmationCode} inputmode="numeric" autocomplete="off" placeholder="输入本次预览的确认数字" aria-label="暂存计划确认数字" /></label>{/if}
            {#if operation.strategy.encrypted}<label>归档密码<input type="password" bind:value={workbench.pending.state.pendingArchivePassword} autocomplete="new-password" /></label>{/if}
            <label class="pending-review-check"><input type="checkbox" bind:checked={workbench.pending.state.pendingReviewed} />我已核对本次预览、资产清单和阻塞原因</label><button type="submit" class="copy-confirm" disabled={workbench.pending.state.pendingBusy !== '' || !workbench.pending.state.pendingReviewed || !operation.preview || (operation.strategy.encrypted && !workbench.pending.state.pendingArchivePassword.trim()) || (operation.preview.requires_confirmation && (!workbench.pending.state.pendingPreviewCode || workbench.pending.state.pendingConfirmationCode.trim() !== workbench.pending.state.pendingPreviewCode))}>{workbench.pending.state.pendingBusy === operation.operation_id ? '确认中…' : '确认暂存计划（不执行）'}</button>
          </form>{:else}<div class="pending-feedback warning">当前工作区仅开放读取、分析和预览。暂存计划的确认入口只对已启用的测试副本开放。</div>{/if}
        {/if}
      </div>
    {:else}<div class="pending-empty"><strong>这条暂存记录已不可用</strong><span>关闭详情后刷新队列，检查最新状态。</span></div>{/if}
  </LibraryDrawer>
  {:else if activeWorkspace === 'analytics'}
    <AnalyticsPage
      workspaceID={workspaceRegistry.state.currentWorkspace?.id || ''} onConversation={(id) => navigateToRoute({ page: 'session', conversationID: id })}
      overview={report?.analytics ?? null}
      sourceRoot={workspaceRegistry.state.currentWorkspace?.root || report?.root || ''}
      sourceName={workspaceRegistry.state.currentWorkspace?.name || '当前工作区'}
      snapshot={report?.generated_at || ''}
      request={apiFetch}
      onInspect={workbench.openAnalyticsConversations}
      onRescan={() => { void loadInventory(true); }}
      {statusLabels}
    />
  {:else if activeWorkspace === 'maintenance'}
    {#key `${workspaceRegistry.state.currentWorkspace?.id || ''}:${workspaceRegistry.state.currentWorkspace?.root || report?.root || ''}`}
      <MaintenancePage
        sourceRoot={workspaceRegistry.state.currentWorkspace?.root || report?.root || ''}
        sourceName={workspaceRegistry.state.currentWorkspace?.name || '当前工作区'}
        snapshot={report?.generated_at || ''}
        request={apiFetch}
        confirmDestination={checkExecutionDestinations}
        onRescan={() => { void workbench.refreshInventory(); }}
        onChanged={async () => { await workbench.refreshInventory(true); await workbench.pending.loadRecoveryItems(); }}
      />
    {/key}
  {:else if activeWorkspace === 'archives'}
    {#key workspaceRegistry.state.currentWorkspace?.root}
      <ArchivesPage request={apiFetch} onLibrary={() => selectWorkspaceView('sessions')} onSettings={() => navigateToRoute({ page: 'settings', category: 'remote' })} onChanged={() => { void workbench.refreshInventory(true); }} />
    {/key}
  {:else if activeWorkspace === 'settings'}
    <SettingsPage bind:category={settingsCategory} on:categorychange={(event) => navigateToRoute({ page: 'settings', category: event.detail })} let:visibleIDs>
      <WorkspaceSettingsPanels
        {visibleIDs} workspaces={workspaceRegistry.state.workspaces} currentWorkspace={workspaceRegistry.state.currentWorkspace} workspacePersisted={workspaceRegistry.state.workspacePersisted} workspaceLoading={workspaceRegistry.state.workspaceLoading}
        workspaceCandidates={workspaceRegistry.state.workspaceCandidates} workspaceDiscoveryLoading={workspaceRegistry.state.workspaceDiscoveryLoading} workspaceDiscoveryMessage={workspaceRegistry.state.workspaceDiscoveryMessage} workspaceRegistryPath={workspaceRegistry.state.workspaceRegistryPath} workspaceServiceAddress={workspaceRegistry.state.workspaceServiceAddress}
        bind:workspaceName={workspaceRegistry.state.workspaceName} bind:workspaceRoot={workspaceRegistry.state.workspaceRoot} bind:workspaceArchiveDB={workspaceRegistry.state.workspaceArchiveDB} workspaceMessage={workspaceRegistry.state.workspaceMessage} {workspaceScopeReady} {preferencesStorageError} {density}
        request={apiFetch} onSetDensity={setDensity} onRefreshDiscovery={loadWorkspaceDiscovery} onUseCandidate={workspaceRegistry.useDiscoveredWorkspace}
        onSelectWorkspace={selectWorkspace} onRemoveWorkspace={workspaceRegistry.removeWorkspace} onAddWorkspace={workspaceRegistry.addWorkspace}
      />
      {#if visibleIDs.includes('copy')}
        <StableCopyPanel controller={archives} request={apiFetch} formatBytes={formatBytes} ready={Boolean(report)} />
      {/if}
      <SystemSettingsPanels
        {visibleIDs} bind:trashCustomPath={platform.state.trashCustomPath} trashDetection={platform.state.trashDetection} trashDetectionLoading={platform.state.trashDetectionLoading} trashDetectionMessage={platform.state.trashDetectionMessage}
        trashSettingsLoading={platform.state.trashSettingsLoading} trashSettingsMessage={platform.state.trashSettingsMessage} trashSettingsError={platform.state.trashSettingsError} destinationBusy={platform.state.destinationBusy}
        pending={workbench.pending} {recoveryPhaseLabels} {recoveryDispositionLabels} {formatTime} {formatBytes}
        request={apiFetch} onLoadTrash={loadTrashDetection} onOpenDestinationCheck={openDestinationCheck}
        onSaveTrashSettings={saveTrashSettings} onLoadRecovery={workbench.pending.loadRecoveryItems} onRecover={workbench.pending.recoverOperation}
      />
      {#if visibleIDs.includes('restore')}
        <LocalArchiveRestorePanel controller={archives} request={apiFetch} formatTime={formatTime} />
      {/if}
      <RemoteArchiveSettings {visibleIDs} controller={remote} request={apiFetch} />
      {#if visibleIDs.includes('updates')}
        <UpdatesPanel controller={updates} {apiFetch} {formatTime} {formatBytes} />
      {/if}
      {#if visibleIDs.includes('adapter')}
        <SettingsPanel id="adapter" helpText={workbench.state.compatibilityHelp}>
          {#if workspaceScopeReady}<CompatibilitySettings root={workspaceRegistry.state.currentWorkspace?.root || report?.root || ''} request={apiFetch} bind:helpText={workbench.state.compatibilityHelp} on:policychange={event => workbench.applySourcePolicy(event.detail.root, event.detail.policy)} />{:else}<p role="status">{workspaceRegistry.state.workspaceMessage || '正在连接当前工作区…'}</p>{/if}
        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('mcp')}{#if workspaceScopeReady}<MCPSettings request={apiFetch} scope={workspaceRegistry.state.currentWorkspace?.id || ''} />{:else}<SettingsPanel id="mcp"><p role="status">正在连接工作区…</p></SettingsPanel>{/if}{/if}
      <PlatformCapabilitiesPanel {visibleIDs} platformCapabilities={platform.state.platformCapabilities} platformCapabilitiesLoading={platform.state.platformCapabilitiesLoading} platformCapabilitiesMessage={platform.state.platformCapabilitiesMessage} {platformCapabilityLabels} onRefresh={loadPlatformCapabilities} />
    </SettingsPage>
  {:else}
  <main class="workspace session-library" aria-label="会话库" class:compact-pane-workspace={workbench.state.compactPane === 'workspace'} class:compact-pane-sessions={workbench.state.compactPane === 'sessions'} class:compact-pane-detail={workbench.state.compactPane === 'detail'}>
    <SessionLibrarySidebar
      activeConversationFilterCount={workbench.activeConversationFilterCount} searchExecutedQuery={workbench.searcher.state.searchExecutedQuery} conversationCount={report?.analytics?.conversation_count} conversationTotal={workbench.conversationList.state.conversationTotal}
      projectFilters={workbench.projectFilters} bind:projectSearch={workbench.state.projectSearch} visibleProjectFilters={workbench.visibleProjectFilters} cwdFilter={workbench.state.cwdFilter} statusFilter={workbench.state.statusFilter} statusCounts={workbench.statusCounts} {statusLabels}
      savedFilters={workbench.savedFilters} bind:savedFilterName={workbench.savedFilterController.state.savedFilterName} currentWorkspaceName={workspaceRegistry.state.currentWorkspace?.name || '当前工作区'} reportRoot={report?.root || ''}
      {formatNumber} {projectLabel} savedFilterDescription={workbench.savedFilterController.describe}
      onSetCompactPane={(value) => workbench.state.compactPane = value} onClearFilters={workbench.clearConversationFilters} onProjectSearch={(value) => workbench.state.projectSearch = value}
      onDrillProject={(value) => workbench.drillIntoAnalytics('project', value)} onSetStatus={workbench.setStatusFilter} onApplySavedFilter={workbench.applySavedFilter}
      onDeleteSavedFilter={(id) => workbench.deleteSavedFilter(id)} onSaveCurrentFilter={workbench.saveCurrentFilter}
    />

  <SessionLibraryPanel
    bind:conversationListElement={workbench.state.conversationListElement} bind:listViewportHeight={workbench.state.listViewportHeight} bind:measuredConversationRowHeight={workbench.state.measuredConversationRowHeight}
    report={report} activeConversationFilterCount={workbench.activeConversationFilterCount} searchExecutedQuery={workbench.searcher.state.searchExecutedQuery} searchIsApplied={workbench.searchIsApplied} displayedConversations={workbench.displayedConversations} conversationTotal={workbench.conversationList.state.conversationTotal} conversations={workbench.conversations} conversationsLoading={workbench.conversationList.state.conversationsLoading} conversationsLoadingMore={workbench.conversationList.state.conversationsLoadingMore} conversationFiltersOpen={workbench.state.conversationFiltersOpen} batchPanelOpen={workbench.state.batchPanelOpen} activeFilterLabels={workbench.activeFilterLabels} conversationOffset={workbench.conversationList.state.conversationOffset} conversationRowHeight={workbench.state.conversationRowHeight} visibleStart={workbench.visibleStart} visibleConversations={workbench.visibleConversations}
    {statusLabels} search={workbench.state.search} searchResultsHelp={workbench.searchResultsHelp} searchScope={workbench.state.searchScope} searchHits={workbench.searcher.state.searchHits} searchConversationIDs={workbench.searchConversationIDs} searchOriginsByConversation={workbench.searchOriginsByConversation} {searchOriginLabels} searchHasNoResults={workbench.searchHasNoResults} searchLimited={workbench.searcher.state.searchLimited} searchFilesDone={workbench.searcher.state.searchFilesDone} searchFilesTotal={workbench.searcher.state.searchFilesTotal} searchMessage={workbench.searcher.state.searchMessage} searchProgressText={workbench.searcher.state.searchProgressText} searchStage={workbench.searcher.state.searchStage} searching={workbench.searcher.state.searching} loading={workbench.state.loading} {inventoryReady} errorMessage={workbench.state.errorMessage} liveModeLabel={workbench.liveModeLabel}
    selectedConversation={workbench.state.selectedConversation} selectedConversationIDs={workbench.selectionController.state.selectedConversationIDs} selectedConversationCount={workbench.selectedConversationCount} allLoadedConversationsSelected={workbench.allLoadedConversationsSelected} batchOperationLoading={workbench.operationPreviews.state.batchOperationLoading} executionResult={workbench.executions.state.executionResult} latestBatchReview={workbench.selectionController.state.latestBatchReview} summaryTask={workbench.summaries.state.summaryTask} batchOperationPreview={workbench.operationPreviews.state.batchOperationPreview} batchOperationMessage={workbench.operationPreviews.state.batchOperationMessage}
    {formatNumber} {formatTime} {formatConversationDate} {formatTokens} {projectLabel} {executionResultLabel}
    onClearSearch={workbench.clearSearch} onLoadSearchCoverage={workbench.loadSearchCoverage}
    onRefreshInventory={workbench.refreshInventory} onStopSearch={() => { workbench.searcher.stopSearch(); workbench.searcher.state.searchMessage = '搜索已停止，已找到的结果仍可查看。'; }} onRunSearch={(selectFirst = true) => workbench.runSearch(workbench.state.search, selectFirst)} onChangeSearchScope={workbench.changeSearchScope} onOpenFilters={workbench.openConversationFilters} onRemoveFilter={workbench.removeSessionFilter} onClearConversationFilters={workbench.clearConversationFilters}
    annotations={workbench.annotations.state.items} onExportSelected={() => workbench.openExport(workbench.selectedConversationIDs)} onToggleConversationSelection={workbench.toggleConversationSelection} onSelectLoaded={workbench.selectLoadedConversations} onClearSelection={workbench.clearConversationSelection} onRestoreBatchSelection={workbench.restoreLatestBatchSelection} onSetCompactPane={(pane) => workbench.state.compactPane = pane} onOpenBatch={() => workbench.state.batchPanelOpen = true} onClearExecutionResult={() => workbench.executions.state.executionResult = null} onOpenPending={() => selectWorkspaceView('pending')}
    onOpenConversation={workbench.openConversationFromWorkspace} onToggleFamily={workbench.toggleFamily} onScroll={workbench.onConversationScroll} 
  />
      <SessionDetailPanel
        bind:summaryExpanded={workbench.state.summaryExpanded} bind:summaryProviderID={workbench.summaries.state.summaryProviderID}
        selectedConversation={workbench.state.selectedConversation} bind:annotationDraftFavorite={workbench.annotations.state.draftFavorite} bind:annotationDraftTags={workbench.annotations.state.draftTags} bind:annotationDraftNote={workbench.annotations.state.draftNote} annotationReady={workbench.annotations.state.draftReady} annotationConflict={workbench.annotations.state.conflict} annotationLoading={workbench.annotations.state.loading} annotationSaving={workbench.annotations.state.saving} annotationMessage={workbench.annotations.state.message} onSaveAnnotation={workbench.annotations.save} onReloadAnnotation={id => workbench.annotations.select(id, true)} onExportConversation={id => workbench.openExport([id])} selectedAssets={workbench.state.selectedAssets} selectedAsset={workbench.state.selectedAsset} reportRoot={report?.root || ''} detailView={workbench.state.detailView} readerLocation={workbench.state.readerLocation} {apiFetch}
        {statusLabels} {graphKindLabels} {graphCompletenessLabels} {searchOriginLabels} {liveConsistencyLabels} conversations={workbench.conversations} selectedSearchHits={workbench.selectedSearchHits}
        conversationSummary={workbench.summaries.state.conversationSummary} summaryLoading={workbench.summaries.state.summaryLoading} summaryMessage={workbench.summaries.state.summaryMessage} summaryProviderIDs={workbench.summaries.state.summaryProviderIDs} projectRelation={workbench.conversationDetails.state.projectRelation} projectLoading={workbench.conversationDetails.state.projectLoading} projectMessage={workbench.conversationDetails.state.projectMessage}
        assetGraphLoading={workbench.conversationDetails.state.assetGraphLoading} assetGraphLoadingMore={workbench.conversationDetails.state.assetGraphLoadingMore} assetGraphMessage={workbench.conversationDetails.state.assetGraphMessage} assetGraphNodeTotal={workbench.conversationDetails.state.assetGraphNodeTotal} assetGraphEdgeTotal={workbench.conversationDetails.state.assetGraphEdgeTotal} assetGraphHasMore={workbench.conversationDetails.state.assetGraphHasMore}
        conversationActivity={workbench.conversationDetails.state.conversationActivity} activityLoading={workbench.conversationDetails.state.activityLoading} activityMessage={workbench.conversationDetails.state.activityMessage} technicalEvents={workbench.technicalEvents} events={workbench.conversationEvents.state.events} eventsLoading={workbench.conversationEvents.state.eventsLoading} eventsLoadingMore={workbench.conversationEvents.state.eventsLoadingMore} eventTotal={workbench.conversationEvents.state.eventTotal}
        preview={workbench.state.preview} previewStart={workbench.state.previewStart} previewLength={workbench.state.previewLength} routeConversationLoading={workbench.state.routeConversationLoading} routeConversationError={workbench.state.routeConversationError} routeConversationID={workbench.state.routeConversationID} copiedValue={workbench.state.copiedValue}
        {summaryProviderLabel} {summaryConfidenceLabel} {projectStatusLabel} {projectConfidenceLabel} {projectLabel} {formatPath} {formatBytes} {formatTime} {formatTokens} {compactID}
        {graphNodeCounts} {graphNodeLabel} {graphNodeDetail}
        onReview={() => workbench.state.reviewPanelOpen = true} onRead={workbench.showReadingDetails} onBack={() => selectWorkspaceView('sessions')} onTechnical={() => workbench.showTechnicalDetails()}
        onRelated={workbench.openRelatedConversation} onLoadSummary={workbench.loadConversationSummary} onOpenSearchHit={workbench.openSearchHit} onCopyText={workbench.copyText}
        onLoadProjectRelation={workbench.conversationDetails.loadProjectRelation} onLoadAssetGraph={workbench.conversationDetails.loadAssetGraph} onLoadConversationActivity={workbench.conversationDetails.loadConversationActivity}
        onChooseAsset={workbench.chooseAsset} onLoadMoreEvents={workbench.conversationEvents.loadMoreEvents} onOpenReaderEvidence={workbench.openReaderEvidence} onRestoreConversation={workbench.restoreConversationFromRoute}
      />
  </main>

  <SessionFiltersDrawer {workbench} request={apiFetch} scope={workspaceRegistry.state.currentWorkspace?.root || ''} />
  <ConversationExportDialog bind:open={workbench.exportState.open} title={workbench.exportState.title} selectedIDs={workbench.exportState.ids} {apiFetch} />
  <KeyboardShortcutsDialog bind:open={shortcutsOpen} />
  <OperationDrawers
    bind:batchPanelOpen={workbench.state.batchPanelOpen} bind:reviewPanelOpen={workbench.state.reviewPanelOpen} bind:operationArchivePassword={workbench.state.operationArchivePassword} bind:batchRawPreviewOpen={workbench.state.batchRawPreviewOpen} bind:singleTechnicalOpen={workbench.state.singleTechnicalOpen} bind:batchImpactPanel={workbench.state.batchImpactPanel} bind:singleImpactPanel={workbench.state.singleImpactPanel}
    selectedConversation={workbench.state.selectedConversation} selectedConversationCount={workbench.selectedConversationCount} executionResult={workbench.executions.state.executionResult} executionTask={workbench.executions.state.executionTask} executionMessage={workbench.executions.state.executionMessage} sourcePolicy={workbench.state.sourcePolicy} operationOptions={workbench.state.operationOptions} lifecycleRestricted={workbench.state.lifecycleRestricted} lifecycleRealConversations={workbench.state.lifecycleRealConversations} lifecycleWritesEnabled={workbench.state.lifecycleWritesEnabled} operationSummary={workbench.operationSummary} conversations={workbench.conversations} batchOperationPreview={workbench.operationPreviews.state.batchOperationPreview} batchOperationLoading={workbench.operationPreviews.state.batchOperationLoading} batchOperationExecuting={workbench.executions.state.batchOperationExecuting} allLoadedConversationsSelected={workbench.allLoadedConversationsSelected} selectionCopyLoading={workbench.selectionController.state.selectionCopyLoading} selectionCopyMessage={workbench.selectionController.state.selectionCopyMessage} selectedConversationTokenTotal={workbench.selectedConversationTokenTotal} selectedConversationIDs={workbench.selectionController.state.selectedConversationIDs} selectionStorageError={workbench.selectionController.state.selectionStorageError} {formatTokens} latestBatchReview={workbench.selectionController.state.latestBatchReview} knownConversations={workbench.knownConversations} batchOperationMessage={workbench.operationPreviews.state.batchOperationMessage} batchSharedError={workbench.batchSharedError} {operationPlanStatusLabels} summaryMessage={workbench.summaries.state.summaryMessage} summaryTask={workbench.summaries.state.summaryTask} summaryBatchLoading={workbench.summaries.state.summaryBatchLoading} {summaryTaskStatusLabel} {summaryProviderLabel} {compactID} {statusLabels} {graphCompletenessLabels} impactPreview={workbench.operationPreviews.state.impactPreview} operationMessage={workbench.operationPreviews.state.operationMessage} operationChosen={workbench.operationChosen} operationSelectionError={workbench.operationSelectionError} operationExecutable={workbench.operationExecutable} batchOperationExecutable={workbench.batchOperationExecutable} previewLoading={workbench.operationPreviews.state.previewLoading} operationExecuting={workbench.executions.state.operationExecuting} executionBusy={workbench.executions.state.executionBusy} destinationBusy={platform.state.destinationBusy} loading={workbench.state.loading} pending={workbench.pending}
    {effectiveOperationOptions} {formatBytes} {impactBlockerMessage} {reviewFamilyItems} {impactNeedsRefresh} {executionResultLabel} setOperationOption={workbench.setOperationOption} {invalidateOperationPreview} {selectWorkspaceView} stopExecutionTask={workbench.stopExecutionTask} loadExecutionTasks={workbench.loadExecutionTasks} selectLoadedConversations={workbench.selectLoadedConversations} clearConversationSelection={workbench.clearConversationSelection} copySelectedConversationIDs={workbench.copySelectedConversationIDs} requestBatchSummary={workbench.requestBatchSummary} refreshImpactLibrary={workbench.refreshImpactLibrary} loadBatchOperationPreview={workbench.loadBatchOperationPreview} executeBatchOperation={workbench.executeBatchOperation} loadImpactPreview={workbench.loadImpactPreview} executeOperation={workbench.executeOperation}
  />
  {/if}
  <ExecutionConfirmationDialog archived={workbench.executions.state.executionStrategy.archive} bind:open={workbench.executions.state.executionOpen} challenge={workbench.executions.state.executionChallenge} action={workbench.operationSummary(workbench.executions.state.executionStrategy)} sourceRoot={workbench.executions.state.executionSourceRoot} targets={workbench.executions.state.executionTargets} destination={[workbench.executions.state.executionStrategy.archive && workbench.executions.state.executionStrategy.archive_local ? platform.state.destinationStatus?.archive_path : '', workbench.executions.state.executionStrategy.archive && workbench.executions.state.executionStrategy.archive_remote ? '云端归档：' + (remote.state.githubArchiveTarget?.full_name || '已选择的私有仓库') : '', workbench.executions.state.executionStrategy.trash ? platform.state.destinationStatus?.trash_path : '', workbench.executions.state.executionStrategy.permanent_delete ? '.codex 源版本删除，跳过回收站' : ''].filter(Boolean).join(' + ')} permanent={workbench.executions.state.executionStrategy.permanent_delete} restricted={workbench.state.lifecycleRestricted} packagedTrash={workbench.executions.state.executionPackagedTrash} busy={workbench.executions.state.executionBusy || Boolean(activeWrite)} message={workbench.executions.state.executionMessage} on:confirm={(event) => workbench.submitExecutionConfirmation(event.detail)} on:refresh={workbench.requestExecutionConfirmation} on:cancel={workbench.cancelExecutionConfirmation} />
  <DestinationConfirmation bind:open={platform.state.destinationOpen} status={platform.state.destinationStatus} busy={platform.state.destinationBusy} message={platform.state.destinationMessage} bind:customPath={platform.state.trashCustomPath} allowCustomPath={platform.state.trashDetection?.os !== 'windows'} needsArchive={platform.state.destinationNeedsArchive} needsTrash={platform.state.destinationNeedsTrash} on:probe={sendTrashProbe} on:found={(event) => confirmDestination(event.detail)} on:savepath={(event) => correctTrashDestination(event.detail)} on:confirmarchive={() => confirmDestination(undefined, true)} on:refresh={() => openDestinationCheck(platform.state.destinationNeedsArchive, platform.state.destinationNeedsTrash)} />
</div>
{/if}
