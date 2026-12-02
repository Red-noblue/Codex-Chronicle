// 中文说明：装配会话领域控制器，管理阅读、筛选和会话操作交互；全局路由与工作区连接由应用注入。
import { tick } from 'svelte';
import type { createArchiveController } from '../archives/copy-controller.svelte';
import type { createRemoteController } from '../archives/remote-controller.svelte';
import type { createPlatformController } from '../settings/platform-controller.svelte';
import type { ActiveOperation } from '../workspace-sync';
import type { AppRoute } from '../router';
import type { WorkspaceDefinition } from './models';
import { readPreference, savePreference } from "../preferences";
import { buildHomeTrend } from "../analytics/home-trend";
import { createPendingController } from "./pending-controller.svelte";
import { archiveLocationMissing } from "./destinations";
import { emptySessionFilters, parseSearchScope } from "./view-state";
import type { AnalyticsSelection } from "../analytics/types";
import type { HomeTrendPoint } from "../analytics/home-trend";
import type { ConversationSummary, InventoryReport, SearchIndexCoverage, SearchHit, ConversationDetail, OperationOptions, CompactPane, WorkspaceView, DetailView, FileInventory, SavedFilter } from "./models";
import type { ExecutionTask } from "./execution";
import type { FilterSnapshot, SearchScope } from "./view-state";
import type { AnalyticsReport } from "../analytics/types";
import type { RemoteArchiveProviderInfo } from "../archives/remote-types";
import { type ReaderEvent, type ReaderLocation } from "./reader-state";
import { completedRemovalIDs } from "./selection";
import { createSelectionController } from "./selection-controller.svelte";
import { projectFamilies } from "./families";
import { fetchConversationDetail, fetchSourceRange } from "./api";
import { createSearchController } from "./search-controller.svelte";
import { createConversationListController } from "./list-controller.svelte";
import { createConversationAnnotationController } from "./annotation-controller.svelte";
import { createSavedFilterController } from "./saved-filter-controller.svelte";
import { createSummaryController } from "./summary-controller.svelte";
import { createEventsController } from "./events-controller.svelte";
import { createOperationPreviewController } from "./operation-preview-controller.svelte";
import { createDetailController } from "./detail-controller.svelte";
import { describeSearchCoverage, pendingStateLabels, statusLabels, summarizeSearchOrigins } from "./presentation";
import { createExecutionController } from "./execution-controller.svelte";

export function createSessionWorkbench(apiFetch: typeof fetch, options: {
  app: {
    report: InventoryReport | null;
    currentWorkspace: WorkspaceDefinition | null;
    activeWorkspace: WorkspaceView;
    activeWrite: ActiveOperation | null;
    workspaceRecoveryRequired: boolean;
    workspaceRequestVersion: number;
    inventoryReady: boolean;
    removedConversationMessage: string;
  };
  archives: ReturnType<typeof createArchiveController>;
  remote: ReturnType<typeof createRemoteController>;
  platform: ReturnType<typeof createPlatformController>;
  navigateToRoute: (route: AppRoute, restore?: boolean, replace?: boolean) => void;
  selectWorkspaceView: (view: WorkspaceView) => void;
}) {
  const state = $state({
    lifecycleWritesEnabled: false,
    sourcePolicy: ('automatic') as 'automatic' | 'readonly',
    compatibilityHelp: 'Codex 更新后会自动尝试读取会话。只读保护可阻止本项目修改原始记录。',
    lifecycleFixtureOnly: false,
    expandedFamilyIDs: new Set<string>(),
    lifecycleRestricted: false,
    lifecycleRealConversations: false,
    detailView: ('reading') as DetailView,
    summaryExpanded: false,
    compactPane: ('sessions') as CompactPane,
    routeConversationID: '',
    routeConversationLoading: false,
    routeConversationError: '',
    routeRestoreToken: 0,
    copiedValue: '',
    selectedConversation: (null) as ConversationSummary | null,
    selectedAsset: (null) as FileInventory | null,
    previewStart: 0,
    previewLength: 0,
    search: '',
    searchDraft: '',
    searchScope: ('') as SearchScope,
    statusFilter: '全部状态',
    conversationQuery: '',
    cwdFilter: '',
    modelFilter: '',
    modelExact: '',
    cwdExact: '',
    fromFilter: '',
    toFilter: '',
    minTokensFilter: '',
    maxTokensFilter: '',
    minBytesFilter: '',
    maxBytesFilter: '',
    diagnosticsFilter: '',
    favoriteFilter: '',
    tagFilter: '',
    conversationFiltersOpen: false,
    filterDraft: emptySessionFilters(),
    batchPanelOpen: false,
    reviewPanelOpen: false,
    projectSearch: '',
    loading: true,
    errorMessage: '',
    preview: '',
    searchCoverage: { root: '', text: '' },
    batchRawPreviewOpen: false,
    singleTechnicalOpen: false,
    operationOptions: ({ archive: true, archive_local: true, archive_remote: true, encrypted: false, trash: true, permanent_delete: false }) as OperationOptions,
    singleImpactPanel: undefined as HTMLDivElement | undefined,
    batchImpactPanel: undefined as HTMLDivElement | undefined,
    operationConfirmationCode: '',
    operationArchivePassword: '',
    readerLocation: (null) as ReaderLocation | null,
    selectedAssets: ([]) as FileInventory[],
    listScrollTop: 0,
    conversationListElement: undefined as HTMLDivElement | undefined,
    listViewportHeight: 640,
    conversationRowHeight: 96,
    measuredConversationRowHeight: 96,
  });
  let searchCoverageRequest = $state.raw<{ root: string } | null>(null);
const pending = createPendingController(apiFetch, { sourceRoot: () => options.app.currentWorkspace?.root || options.app.report?.root || '', conversations: () => conversations, selectedConversation: () => state.selectedConversation, operationConfirmationCode: () => state.operationConfirmationCode, effectiveOperationOptions, operationSummary, lifecycleWritesEnabled: () => state.lifecycleWritesEnabled, lifecycleFixtureOnly: () => state.lifecycleFixtureOnly, loadInventory, selectView: options.selectWorkspaceView, navigate: options.navigateToRoute, reconcileRemovedConversationRows, pendingStateLabels });

const searcher = createSearchController(apiFetch, {
    sourceRoot: () => options.app.currentWorkspace?.root,
    currentFilterSnapshot,
    searchScope: () => state.searchScope,
    executionTasks: () => executions.state.executionTasks,
    selectedConversationID: () => state.selectedConversation?.id,
    resetListScroll: () => { state.listScrollTop = 0; if (state.conversationListElement) state.conversationListElement.scrollTop = 0; },
    activateConversation,
    setSessionPane: () => { state.compactPane = 'sessions'; }
  });

const conversationList = createConversationListController(apiFetch, {
    sourceRoot: () => options.app.currentWorkspace?.root,
    activeWorkspace: () => options.app.activeWorkspace,
    routeConversationID: () => state.routeConversationID,
    searchExecutedQuery: () => searcher.state.searchExecutedQuery,
    currentFilterSnapshot,
    report: () => options.app.report,
    setReport: value => { options.app.report = value; },
    restoreConversationSelection,
    invalidateOperationPreview,
    resetListScroll: () => { state.listScrollTop = 0; if (state.conversationListElement) state.conversationListElement.scrollTop = 0; },
    resetBatchOperationPreview: () => { operationPreviews.invalidateBatch(); },
    reconcileRemovedConversationRows,
    restoreAfterListLoad,
    setErrorMessage: value => { state.errorMessage = value; }
  });

const annotations = createConversationAnnotationController(apiFetch, {
  sourceRoot: () => options.app.currentWorkspace?.root || options.app.report?.root || '',
  onSaved: refreshAnnotations
});

const savedFilterController = createSavedFilterController(readPreference, savePreference);

const summaries = createSummaryController(apiFetch);

const conversationEvents = createEventsController(apiFetch, {
    conversationID: () => state.selectedConversation?.id,
    setErrorMessage: value => { state.errorMessage = value; }
  });
const exportState = $state({ open: false, ids: [] as string[], title: '导出会话' });
function openExport(ids: string[]) {
  exportState.ids = [...new Set(ids)].filter(Boolean);
  exportState.title = exportState.ids.length === 1 ? '导出当前会话' : `导出 ${exportState.ids.length} 个会话`;
  exportState.open = true;
}

const conversationDetails = createDetailController(apiFetch, {
    selectedConversation: () => state.selectedConversation,
    setSelectedConversation: value => { state.selectedConversation = value; }
  });

const operationPreviews = createOperationPreviewController(apiFetch, {
    selectedConversation: () => state.selectedConversation,
    selectedConversationIDs: () => selectionController.state.selectedConversationIDs,
    operationChosen: () => operationChosen,
    operationSelectionError: () => operationSelectionError,
    operationExecuting: () => executions.state.operationExecuting,
    batchOperationExecuting: () => executions.state.batchOperationExecuting,
    operationConfirmationCode: () => state.operationConfirmationCode,
    effectiveOperationOptions,
    setReviewPanelOpen: value => { state.reviewPanelOpen = value; },
    setBatchPanelOpen: value => { state.batchPanelOpen = value; },
    loadLatestBatchReview,
    singleImpactPanel: () => state.singleImpactPanel,
    batchImpactPanel: () => state.batchImpactPanel
  });

const selectionController = createSelectionController(apiFetch, {
    sourceRoot: () => options.app.currentWorkspace?.root || options.app.report?.root || '',
    snapshotAt: () => conversationList.state.conversationSnapshotAt || options.app.report?.generated_at,
    presentIDs: () => options.app.report && options.app.report.root === options.app.currentWorkspace?.root ? options.app.report.conversations.map(item => item.id) : [],
    executionTasks: () => executions.state.executionTasks,
    knownConversations: () => knownConversations,
    batchPreview: () => operationPreviews.state.batchOperationPreview,
    clearExecutionResult: () => { executions.state.executionResult = null; },
    invalidateBatchPreview: invalidateBatchOperationPreview,
    onRestoredBatchPreview: selectionOrigin => {
      operationPreviews.state.batchOperationMessage = selectionOrigin === 'reconstructed_from_report'
        ? '已按你提供的标题与 token 合计恢复候选选择，请逐项核对原始 ID，再重新生成影响预览。此草稿不授予写入权限。'
        : '已恢复最近预览的选择，请重新生成影响预览；旧计划不会用于执行。';
      state.batchPanelOpen = true;
    },
    storage: () => window.sessionStorage,
    copyText: value => navigator.clipboard.writeText(value)
  });

const executions = createExecutionController(apiFetch, {
    workspace: () => options.app.currentWorkspace,
    selectedConversation: () => state.selectedConversation,
    singleReady: () => operationExecutable,
    batchReady: () => batchOperationExecutable,
    archivePassword: () => state.operationArchivePassword,
    activeWrite: () => options.app.activeWrite,
    effectiveOperationOptions,
    checkDestinations: () => options.platform.checkExecutionDestinations(),
    previews: operationPreviews,
    selection: selectionController,
    reconcileSelection: reconcileExecutionSelection,
    setBatchPanelOpen: value => { state.batchPanelOpen = value; },
    refreshInventory: refreshExecutionInventory,
    loadRecoveryItems: pending.loadRecoveryItems
  });
let conversations = $derived(options.app.report?.conversations ?? []);
let technicalEvents = $derived(conversationEvents.state.events.filter((event) => event.kind === 'injected_context' || event.role !== 'user' && event.role !== 'assistant'));
let recentConversations: ConversationSummary[] = $derived(conversations.slice(0, 6));
let homeProjects: NonNullable<AnalyticsReport['projects']> = $derived((options.app.report?.analytics?.projects ?? []).filter((project) => project.name !== '未知项目').slice().sort((left, right) => right.count - left.count || left.name.localeCompare(right.name)).slice(0, 5));
let homeTrendPoints: HomeTrendPoint[] = $derived(buildHomeTrend(options.app.report?.analytics?.daily ?? []));
let homeTrendPeak = $derived(Math.max(1, ...homeTrendPoints.map((point) => point.total_tokens)));
let statusCounts = $derived((options.app.report?.analytics?.statuses ?? []).reduce<Record<string, number>>((counts, status) => {
    counts[status.name] = status.count;
    return counts;
  }, {}));
let searchConversationIDs = $derived(new Set(searcher.state.searchHits.flatMap(({ conversation_id }) => conversation_id ? [conversation_id] : [])));
let searchOriginsByConversation = $derived(summarizeSearchOrigins(searcher.state.searchHits));
let selectedSearchHits = $derived(state.selectedConversation ? searcher.state.searchHits.filter(hit => hit.conversation_id === state.selectedConversation?.id) : []);
let searchIsApplied = $derived(Boolean(searcher.state.searchExecutedQuery && searcher.state.searchExecutedQuery === state.search.trim()));
let filteredConversations = $derived(searchIsApplied ? searcher.state.searchItems.filter(item => searchConversationIDs.has(item.id)) : conversations);
let displayedConversations = $derived(projectFamilies(filteredConversations, state.expandedFamilyIDs, searchIsApplied ? searchConversationIDs : undefined));
let visibleStart = $derived(Math.max(0, Math.floor(state.listScrollTop / state.conversationRowHeight) - 5));
let visibleEnd = $derived(Math.min(displayedConversations.length, visibleStart + Math.ceil(state.listViewportHeight / state.conversationRowHeight) + 10));
let visibleConversations = $derived(displayedConversations.slice(visibleStart, visibleEnd));
let selectedConversationCount = $derived(selectionController.state.selectedConversationIDs.size);
let knownConversations = $derived(new Map([...searcher.state.searchItems, ...conversations].map(item => [item.id, item])));
let selectedConversationTokenTotal = $derived([...selectionController.state.selectedConversationIDs].reduce((total, id) => total + (knownConversations.get(id)?.token_usage.total_tokens ?? 0), 0));
let allLoadedConversationsSelected = $derived(filteredConversations.length > 0 && filteredConversations.every((conversation) => selectionController.state.selectedConversationIDs.has(conversation.id)));
let projectFilters = $derived((options.app.report?.analytics?.projects ?? []).slice().sort((left, right) => right.count - left.count || left.name.localeCompare(right.name)));
let visibleProjectFilters: NonNullable<AnalyticsReport['projects']> = $derived(projectFilters.filter((project) => project.name.toLocaleLowerCase().includes(state.projectSearch.trim().toLocaleLowerCase())));
let savedFilters: SavedFilter[] = $derived(savedFilterController.filtersForScope(savedFilterScope()));
let liveModeLabel = $derived(options.app.report?.mode === 'live_best_effort' ? '活动读取' : options.app.report?.mode === 'live_read' ? '活动读取' : '只读读取');
let activeFilterLabels: Array<{ key: keyof FilterSnapshot | 'time' | 'tokens' | 'bytes'; label: string; value: string }> = $derived([
    { key: 'search', label: '正文', value: searcher.state.searchExecutedQuery },
    { key: 'status', label: '状态', value: state.statusFilter !== '全部状态' ? statusLabels[state.statusFilter] || state.statusFilter : '' },
    { key: 'query', label: '关键词', value: state.conversationQuery.trim() },
    { key: 'cwd', label: state.cwdExact ? '精确项目' : '项目', value: state.cwdFilter.trim() },
    { key: 'model', label: state.modelExact ? '精确模型' : '模型', value: state.modelFilter.trim() },
    { key: 'time', label: '时间', value: state.fromFilter || state.toFilter ? `${state.fromFilter || '不限'} – ${state.toFilter || '不限'}` : '' },
    { key: 'diagnostics', label: '诊断', value: state.diagnosticsFilter ? state.diagnosticsFilter === 'true' ? '有诊断' : '无诊断' : '' },
    { key: 'favorite', label: '收藏', value: state.favoriteFilter === 'true' ? '仅收藏' : state.favoriteFilter === 'false' ? '非收藏' : '' },
    { key: 'tag', label: '标签', value: state.tagFilter.trim() },
    { key: 'tokens', label: 'tokens', value: state.minTokensFilter || state.maxTokensFilter ? `${state.minTokensFilter || '不限'} – ${state.maxTokensFilter || '不限'}` : '' },
    { key: 'bytes', label: '字节', value: state.minBytesFilter || state.maxBytesFilter ? `${state.minBytesFilter || '不限'} – ${state.maxBytesFilter || '不限'}` : '' }
  ].filter((item) => item.value) as typeof activeFilterLabels);
let activeConversationFilterCount = $derived(activeFilterLabels.length);
let searchHasNoResults = $derived(searchIsApplied && searcher.state.searchCompleted && searcher.state.searchHits.length === 0);
let searchCoverageText = $derived(state.searchCoverage.root === options.app.currentWorkspace?.root ? state.searchCoverage.text : '');
let searchHeaderHelp = $derived(['输入关键词后按 Enter 搜索。⌘K 或 Ctrl+K 聚焦搜索框。', searchCoverageText].filter(Boolean).join('\n\n'));
let searchResultsHelp = $derived([searchCoverageText, searcher.state.searchLimited ? '已达到显示上限。可增加筛选条件，或在打开会话后继续搜索。' : ''].filter(Boolean).join('\n\n'));
let operationChosen = $derived(state.operationOptions.archive || state.operationOptions.trash || state.operationOptions.permanent_delete);
let operationSelectionError = $derived(archiveLocationMissing(state.operationOptions) ? '归档至少选择一个保存位置' : '');
let operationExecutable = $derived(Boolean(state.lifecycleWritesEnabled && !options.app.activeWrite && !options.app.workspaceRecoveryRequired && (state.sourcePolicy !== 'readonly' || (!state.operationOptions.trash && !state.operationOptions.permanent_delete)) && !executions.state.executionTasks.some(task => task.state === 'running') && operationPreviews.state.impactPreview?.preview_id && !operationPreviews.state.previewLoading && operationPreviews.state.impactPreview?.plan?.status === 'prepared' && !operationPreviews.state.impactPreview.blocked && (!state.operationOptions.encrypted || state.operationArchivePassword.trim())));
let batchOperationExecutable = $derived(Boolean(state.lifecycleWritesEnabled && !options.app.activeWrite && !options.app.workspaceRecoveryRequired && (state.sourcePolicy !== 'readonly' || (!state.operationOptions.trash && !state.operationOptions.permanent_delete)) && !executions.state.executionTasks.some(task => task.state === 'running') && operationPreviews.state.batchOperationPreview?.preview_id && operationPreviews.state.batchOperationPreview && !operationPreviews.state.batchOperationPreview.blocked && operationPreviews.state.batchOperationPreview.items.length && operationPreviews.state.batchOperationPreview.items.every((item) => !item.blocked && !item.completed && !item.result && item.plan?.status === 'prepared') && (!state.operationOptions.encrypted || state.operationArchivePassword.trim())));
let batchSharedError = $derived(operationPreviews.state.batchOperationPreview?.items.length && operationPreviews.state.batchOperationPreview.items.every(item => item.blocked && item.error === operationPreviews.state.batchOperationPreview?.items[0].error) ? operationPreviews.state.batchOperationPreview.items[0].error || '' : '');
$effect.pre(() => { if (state.measuredConversationRowHeight > 0) state.conversationRowHeight = state.measuredConversationRowHeight; });

function savedFilterScope() {
    return options.app.currentWorkspace?.id || options.app.currentWorkspace?.root || options.app.report?.root || 'default';
  }

async function moveConversationSelection(delta: number, focusedID = state.selectedConversation?.id) {
    const candidates = displayedConversations;
    if (!candidates.length) return;
    const currentIndex = focusedID ? candidates.findIndex((item) => item.id === focusedID) : -1;
    const nextIndex = Math.min(candidates.length - 1, Math.max(0, currentIndex < 0 ? (delta > 0 ? 0 : candidates.length - 1) : currentIndex + delta));
    const next = candidates[nextIndex];
    if (!next) return;
    if (state.conversationListElement) {
      const rowTop = nextIndex * state.conversationRowHeight;
      const rowBottom = rowTop + state.conversationRowHeight;
      if (rowTop < state.conversationListElement.scrollTop) state.conversationListElement.scrollTop = rowTop;
      else if (rowBottom > state.conversationListElement.scrollTop + state.conversationListElement.clientHeight) {
        state.conversationListElement.scrollTop = rowBottom - state.conversationListElement.clientHeight;
      }
      state.listScrollTop = state.conversationListElement.scrollTop;
    }
    const selection = next.id !== state.selectedConversation?.id ? chooseConversation(next) : undefined;
    await tick();
    if (state.selectedConversation?.id === next.id) state.conversationListElement?.querySelector<HTMLButtonElement>('.conversation-row[aria-current="true"]')?.focus({ preventScroll: true });
    await selection;
  }

function openConversationFilters() {
    state.filterDraft = currentFilterSnapshot();
    state.conversationFiltersOpen = true;
  }

function applyFilterSnapshot(filters: FilterSnapshot) {
    state.search = filters.search;
    state.searchDraft = filters.search;
    state.searchScope = filters.search ? parseSearchScope(filters.searchScope) : '';
    state.statusFilter = filters.status;
    state.conversationQuery = filters.query;
    state.cwdFilter = filters.cwd;
    state.modelFilter = filters.model;
    state.modelExact = filters.modelExact || '';
    state.cwdExact = filters.cwdExact || '';
    state.fromFilter = filters.from;
    state.toFilter = filters.to;
    state.minTokensFilter = filters.minTokens;
    state.maxTokensFilter = filters.maxTokens;
    state.minBytesFilter = filters.minBytes;
    state.maxBytesFilter = filters.maxBytes;
    state.diagnosticsFilter = filters.diagnostics;
    state.favoriteFilter = filters.favorite;
    state.tagFilter = filters.tag;
  }

async function reloadSessionResults() {
    state.errorMessage = '';
    if (state.search.trim()) await runSearch(state.search, false);
    else {
      searcher.resetSearchResults();
      await loadConversations(true);
    }
  }

async function refreshAnnotations() {
    if (state.search.trim()) await runSearch(state.search, false);
    else await loadConversations(true, true);
    if (state.selectedConversation) await annotations.loadMany([state.selectedConversation.id]);
  }

async function runSearch(value: string, selectFirst = true) {
    await searcher.runSearch(value, selectFirst);
    await annotations.loadMany(searcher.state.searchItems.map(conversation => conversation.id));
  }

async function removeSessionFilter(key: typeof activeFilterLabels[number]['key']) {
    const filters = currentFilterSnapshot();
    if (key === 'time') { filters.from = ''; filters.to = ''; }
    else if (key === 'tokens') { filters.minTokens = ''; filters.maxTokens = ''; }
    else if (key === 'bytes') { filters.minBytes = ''; filters.maxBytes = ''; }
    else filters[key] = key === 'status' ? '全部状态' : '';
    if (key === 'model') filters.modelExact = '';
    if (key === 'cwd') filters.cwdExact = '';
    applyFilterSnapshot(filters);
    options.navigateToRoute({ page: 'sessions' });
    await reloadSessionResults();
  }

async function copyText(value: string | undefined, label: string) {
    const text = (value || '').trim();
    if (!text) return;
    try {
      if (navigator.clipboard?.writeText) {
        await navigator.clipboard.writeText(text);
      } else {
        const input = document.createElement('textarea');
        input.value = text;
        input.style.position = 'fixed';
        input.style.opacity = '0';
        document.body.appendChild(input);
        input.select();
        document.execCommand('copy');
        input.remove();
      }
      state.copiedValue = label;
      window.setTimeout(() => {
        if (state.copiedValue === label) state.copiedValue = '';
      }, 1400);
    } catch {
      state.copiedValue = '';
    }
  }

function currentFilterSnapshot(): FilterSnapshot {
    return {
      search: state.search,
      searchScope: state.search.trim() ? state.searchScope : '',
      status: state.statusFilter,
      query: state.conversationQuery,
      cwd: state.cwdFilter,
      model: state.modelFilter,
      modelExact: state.modelExact,
      cwdExact: state.cwdExact,
      from: state.fromFilter,
      to: state.toFilter,
      minTokens: state.minTokensFilter,
      maxTokens: state.maxTokensFilter,
      minBytes: state.minBytesFilter,
      maxBytes: state.maxBytesFilter,
      diagnostics: state.diagnosticsFilter,
      favorite: state.favoriteFilter,
      tag: state.tagFilter
    };
  }

function saveCurrentFilter() {
    savedFilterController.save(savedFilterScope(), currentFilterSnapshot());
  }

async function applySavedFilter(filter: SavedFilter) {
    applyFilterSnapshot(filter.filters);
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

function deleteSavedFilter(filterID: string) {
    savedFilterController.remove(savedFilterScope(), filterID);
  }

function openConversationFromWorkspace(conversation: ConversationSummary) {
    void chooseConversation(conversation);
  }

async function drillIntoAnalytics(kind: 'model' | 'project', value: string) {
    state.modelExact = '';
    state.cwdExact = '';
    if (kind === 'model') {
      state.modelFilter = value;
      state.cwdFilter = '';
    } else {
      state.cwdFilter = value;
      state.modelFilter = '';
    }
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function openAnalyticsConversations(selection: AnalyticsSelection) {
    applyFilterSnapshot({
      ...emptySessionFilters(), from: selection.from, to: selection.to,
      model: selection.model, modelExact: selection.model ? 'true' : '',
      cwd: selection.project, cwdExact: selection.project ? 'true' : '',
      status: selection.status || '全部状态'
    });
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function loadSearchCoverage() {
    const root = options.app.currentWorkspace?.root;
    if (!root || searchCoverageRequest?.root === root) return;
    const request = { root };
    searchCoverageRequest = request;
    state.searchCoverage = { root, text: '正在读取索引覆盖…' };
    const current = () => searchCoverageRequest === request && options.app.currentWorkspace?.root === root;
    try {
      const response = await apiFetch('/api/v1/search-index');
      if (!response.ok) throw new Error('无法读取索引覆盖');
      const status: SearchIndexCoverage = await response.json();
      if (status.available && status.root !== root) throw new Error('工作区已切换');
      if (current()) state.searchCoverage = { root, text: describeSearchCoverage(status) };
    } catch {
      if (current()) state.searchCoverage = { root, text: '索引覆盖暂不可读，可继续搜索。' };
    } finally {
      if (searchCoverageRequest === request) searchCoverageRequest = null;
    }
  }

function applySourcePolicy(root: string, policy: 'automatic' | 'readonly') {
    if (root !== (options.app.currentWorkspace?.root || options.app.report?.root || '')) return;
    if (state.sourcePolicy !== policy) invalidateOperationPreview();
    state.sourcePolicy = policy;
    if (policy === 'readonly' && (state.operationOptions.trash || state.operationOptions.permanent_delete)) {
      state.operationOptions = { ...state.operationOptions, trash: false, permanent_delete: false };
      invalidateOperationPreview();
    }
  }

async function loadRemoteCapabilities() {
    const sourceRoot = options.app.currentWorkspace?.root;
    state.lifecycleWritesEnabled = false;
    state.sourcePolicy = 'readonly';
    state.lifecycleFixtureOnly = false;
    state.lifecycleRestricted = false;
    state.lifecycleRealConversations = false;
    try {
      const response = await apiFetch('/api/v1/capabilities');
      if (!response.ok) throw new Error(`读取远端 provider 能力失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { source_policy?: 'automatic' | 'readonly'; write_enabled?: boolean; fixture_only?: boolean; restricted_real_execution?: { enabled: boolean }; real_conversation_execution?: { enabled: boolean }; remote_archive_provider_ready?: boolean; remote_archive?: RemoteArchiveProviderInfo; summary?: { providers?: string[] } };
      if (sourceRoot !== options.app.currentWorkspace?.root) return;
      state.lifecycleRestricted = body.restricted_real_execution?.enabled ?? false;
      state.lifecycleRealConversations = body.real_conversation_execution?.enabled ?? false;
      state.lifecycleWritesEnabled = Boolean(body.write_enabled || state.lifecycleRestricted || state.lifecycleRealConversations);
      if (state.lifecycleRestricted && state.operationOptions.archive) {
        state.operationOptions = { archive: false, archive_local: false, archive_remote: false, encrypted: false, trash: true, permanent_delete: false };
      }
      applySourcePolicy(sourceRoot || '', body.source_policy || 'automatic');
      state.lifecycleFixtureOnly = state.lifecycleWritesEnabled && (body.fixture_only ?? false);
      options.remote.state.remoteProvider = body.remote_archive ?? null;
      options.remote.state.remoteProviderConfigured = body.remote_archive_provider_ready ?? false;
      options.remote.state.remoteTargetRequired = options.remote.state.remoteProvider?.target_required ?? false;
      summaries.setProviders(body.summary?.providers);
    } catch (error) {
      if (sourceRoot !== options.app.currentWorkspace?.root) return;
      options.remote.state.githubArchiveMessage = error instanceof Error ? error.message : '无法读取远端 provider 能力';
    }
  }

async function loadInventory(preserveOperationMessage = false, autoRefresh = true) {
    const version = options.app.workspaceRequestVersion;
    state.loading = true;
    state.errorMessage = '';
    try {
      const response = await apiFetch('/api/v1/inventory?offset=0&limit=1');
      if (!response.ok) throw new Error(`读取 inventory 失败（HTTP ${response.status}）`);
      const inventory = (await response.json()) as InventoryReport;
      options.app.report = { ...inventory, conversations: options.app.report?.root === inventory.root ? options.app.report.conversations : [] };
      if (autoRefresh && options.app.report.stale) {
        await refreshInventory(preserveOperationMessage);
        return;
      }
      conversationList.state.conversationTotal = inventory.conversation_total ?? inventory.conversations.length;
      conversationList.state.conversationOffset = 0;
      state.selectedConversation = null;
      void annotations.select(undefined);
      summaries.clearWorkspace();
      conversationDetails.resetConversationDetail();
      state.selectedAssets = [];
      state.selectedAsset = null;
      operationPreviews.state.impactPreview = null;
      state.operationConfirmationCode = '';
      state.operationArchivePassword = '';
      if (!preserveOperationMessage) operationPreviews.state.operationMessage = '';
      restoreConversationSelection();
      operationPreviews.state.batchOperationPreview = null;
      if (!preserveOperationMessage) operationPreviews.state.batchOperationMessage = '';
      state.listScrollTop = 0;
      await loadConversations(true);
      void loadLatestBatchReview();
      if (version !== options.app.workspaceRequestVersion) return;
      options.app.inventoryReady = true;
      if (options.app.activeWorkspace === 'pending') void pending.loadPendingConversations();
      if (state.search.trim() && !searcher.state.searchExecutedQuery) void runSearch(state.search, false);
    } catch (error) {
      if (version === options.app.workspaceRequestVersion) state.errorMessage = error instanceof Error ? error.message : '无法连接本地 daemon';
    } finally {
      if (version === options.app.workspaceRequestVersion) state.loading = false;
    }
  }

async function refreshInventory(preserveOperationMessage = false) {
    state.loading = true;
    state.errorMessage = '';
    try {
      const response = await apiFetch('/api/v1/inventory/refresh', { method: 'POST' });
      const body = await response.json() as { task?: { id?: string; status?: string }; error?: string };
      if (!response.ok || !body.task?.id) throw new Error(body.error || `启动后台刷新失败（HTTP ${response.status}）`);
      const deadline = Date.now() + 10 * 60 * 1000;
      while (Date.now() < deadline) {
        const taskResponse = await apiFetch(`/api/v1/tasks/${encodeURIComponent(body.task.id)}`);
        const taskBody = await taskResponse.json() as { task?: { status?: string; error?: string }; error?: string };
        if (!taskResponse.ok || !taskBody.task) throw new Error(taskBody.error || '读取后台刷新任务失败');
        const status = taskBody.task.status;
        if (status === 'completed') break;
        if (status === 'failed' || status === 'cancelled') throw new Error(taskBody.task.error || `后台刷新${status === 'cancelled' ? '已取消' : '失败'}`);
        await new Promise((resolve) => setTimeout(resolve, 250));
      }
      if (Date.now() >= deadline) throw new Error('后台刷新超时，请稍后重新读取');
      await loadInventory(preserveOperationMessage, false);
    } catch (error) {
      state.errorMessage = error instanceof Error ? error.message : '后台刷新失败';
    } finally {
      state.loading = false;
    }
  }

function firstAsset(conversation: ConversationSummary | null, files: FileInventory[]) {
    const path = conversation?.rollout_paths[0];
    return path ? files.find((file) => file.relative_path === path) ?? null : null;
  }

async function chooseConversation(conversation: ConversationSummary) {
    state.detailView = 'reading';
    options.navigateToRoute({ page: 'session', conversationID: conversation.id }, false);
    await activateConversation(conversation);
  }

function toggleFamily(id: string) {
    const next = new Set(state.expandedFamilyIDs);
    if (next.has(id)) next.delete(id); else next.add(id);
    state.expandedFamilyIDs = next;
  }

function openRelatedConversation(id: string) {
    state.expandedFamilyIDs = new Set([...state.expandedFamilyIDs, id]);
    state.detailView = 'reading';
    options.navigateToRoute({ page: 'session', conversationID: id }, false);
    void restoreConversationFromRoute(id);
  }

async function activateConversation(conversation: ConversationSummary, resolvedDetail?: ConversationDetail) {
    state.compactPane = 'detail';
    state.readerLocation = null;
    conversationEvents.reset();
    state.selectedConversation = conversation;
    void annotations.select(conversation.id);
    state.errorMessage = '';
    state.routeConversationLoading = false;
    state.routeConversationError = '';
    summaries.selectConversation(conversation);
    state.summaryExpanded = false;
    conversationDetails.resetConversationDetail();
    state.selectedAssets = [];
    state.selectedAsset = null;
    invalidateOperationPreview();
    state.preview = '';
    state.previewStart = 0;
    state.previewLength = 0;
    state.operationConfirmationCode = '';
    state.operationArchivePassword = '';
    operationPreviews.state.operationMessage = '';
    try {
      if (resolvedDetail) {
        state.selectedAssets = resolvedDetail.files ?? [];
        state.selectedConversation = resolvedDetail.conversation;
        state.selectedAsset = firstAsset(state.selectedConversation, state.selectedAssets);
        if (state.detailView === 'technical') showTechnicalDetails(false);
        if (state.detailView === 'technical') await conversationEvents.loadEvents(true);
      } else {
        await Promise.all([loadConversationDetail(conversation.id), state.detailView === 'technical' ? conversationEvents.loadEvents(true) : Promise.resolve()]);
      }
    } catch (error) {
      if (state.selectedConversation?.id === conversation.id) state.errorMessage = error instanceof Error ? error.message : '读取对话失败';
    }
  }

async function restoreConversationFromRoute(conversationID: string) {
    const requestToken = ++state.routeRestoreToken;
    state.routeConversationLoading = true;
    state.routeConversationError = '';
    try {
      if (state.selectedConversation?.id === conversationID) return;
      const knownConversation = knownConversations.get(conversationID);
      if (knownConversation) {
        await activateConversation(knownConversation);
        return;
      }

      state.selectedConversation = null;
      state.selectedAssets = [];
      state.selectedAsset = null;
      conversationEvents.reset();
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversationID)}?graph=none&files=summary`);
      if (!response.ok) throw new Error(response.status === 404 ? '找不到这个对话，或当前工作区无法读取它。' : `读取对话失败（HTTP ${response.status}）`);
      const detail = (await response.json()) as ConversationDetail;
      if (requestToken !== state.routeRestoreToken || state.routeConversationID !== conversationID) return;
      await activateConversation(detail.conversation, detail);
    } catch (error) {
      if (requestToken === state.routeRestoreToken && state.routeConversationID === conversationID) {
        state.routeConversationError = error instanceof Error ? error.message : '无法读取这个对话';
      }
    } finally {
      if (requestToken === state.routeRestoreToken) state.routeConversationLoading = false;
    }
  }

function showTechnicalDetails(updateURL = true) {
    state.detailView = 'technical';
    if (updateURL && state.selectedConversation) options.navigateToRoute({ page: 'session', conversationID: state.selectedConversation.id }, false);
    if (!conversationEvents.state.events.length && state.selectedConversation) void conversationEvents.loadEvents(true);
    if (!state.selectedConversation?.asset_graph) void conversationDetails.loadAssetGraph(true);
    if (!conversationDetails.state.conversationActivity && !conversationDetails.state.activityLoading) void conversationDetails.loadConversationActivity();
    if (!state.preview) void loadPreview();
  }

function showReadingDetails() {
    state.detailView = 'reading';
    if (state.selectedConversation) options.navigateToRoute({ page: 'session', conversationID: state.selectedConversation.id }, false);
  }

function toggleConversationSelection(conversationID: string, checked: boolean) {
    selectionController.toggle(conversationID, checked);
  }

function selectLoadedConversations() {
    selectionController.select(filteredConversations.map(conversation => conversation.id));
  }

function clearConversationSelection() {
    selectionController.clear();
  }

function restoreConversationSelection() {
    selectionController.restore();
  }

async function loadLatestBatchReview() { await selectionController.loadLatestBatchReview(); }

function restoreLatestBatchSelection() { selectionController.restoreLatestBatchSelection(); }

async function copySelectedConversationIDs() { await selectionController.copySelectedConversationIDs(); }

function reconcileExecutionSelection() {
    const completed = selectionController.reconcileCompletedSelections();
    const removed = completedRemovalIDs(selectionController.state.selectionRoot, executions.state.executionTasks, conversationList.state.conversationSnapshotAt || options.app.report?.generated_at);
    if (state.selectedConversation && removed.has(state.selectedConversation.id)) {
      options.app.removedConversationMessage = '此会话已在其他页面移除。';
      state.selectedConversation = null;
      operationPreviews.state.impactPreview = null;
      state.reviewPanelOpen = false;
      if (completed.has(state.routeConversationID)) {
        const keepBatchOpen = state.batchPanelOpen;
        options.navigateToRoute({ page: 'sessions' }, false, true);
        state.batchPanelOpen = keepBatchOpen;
      }
    }
    reconcileRemovedConversationRows();
    selectionController.pruneLatestBatchSelection();
  }

function reconcileRemovedConversationRows() {
    const root = options.app.currentWorkspace?.root || '';
    const removed = completedRemovalIDs(root, executions.state.executionTasks, conversationList.state.conversationSnapshotAt || options.app.report?.generated_at);
    const removedPaths = new Set((options.app.report?.conversations || []).filter(item => removed.has(item.id)).flatMap(item => item.rollout_paths));
    if (options.app.report?.root === root) {
      const items = options.app.report.conversations.filter(item => !removed.has(item.id));
      const count = options.app.report.conversations.length - items.length;
      if (count) {
        conversationList.state.conversationTotal = Math.max(0, conversationList.state.conversationTotal - count);
        conversationList.state.conversationOffset = Math.max(0, conversationList.state.conversationOffset - count);
        options.app.report = { ...options.app.report, conversations: items, conversation_total: conversationList.state.conversationTotal };
        summaries.removeConversations(removed);
      }
    }
    const searchRemoved = completedRemovalIDs(root, executions.state.executionTasks, searcher.state.searchSnapshotAt);
    searcher.state.searchHits = searcher.state.searchHits.filter(hit => !searchRemoved.has(hit.conversation_id || '') && !removedPaths.has(hit.relative_path));
    searcher.state.searchItems = searcher.state.searchItems.filter(item => !searchRemoved.has(item.id));
    const pendingRemoved = completedRemovalIDs(root, executions.state.executionTasks, pending.state.pendingConversationSnapshotAt);
    const pendingItems = pending.state.pendingConversationItems.filter(item => !pendingRemoved.has(item.id));
    pending.state.pendingConversationTotal = Math.max(0, pending.state.pendingConversationTotal - (pending.state.pendingConversationItems.length - pendingItems.length));
    pending.state.pendingConversationItems = pendingItems;
  }

async function restoreAfterListLoad(loadedItems: ConversationSummary[], requestedID: string) {
    state.routeConversationLoading = Boolean(requestedID);
    state.routeConversationError = '';
    state.selectedConversation = requestedID ? loadedItems.find((item) => item.id === requestedID) ?? null : loadedItems[0] ?? null;
    void annotations.select(state.selectedConversation?.id);
    summaries.selectConversation(state.selectedConversation);
    conversationDetails.resetConversationDetail();
    state.selectedAssets = [];
    state.selectedAsset = null;
    state.preview = '';
    state.previewStart = 0;
    state.previewLength = 0;
    if (state.selectedConversation) {
      await Promise.all([loadConversationDetail(state.selectedConversation.id), state.detailView === 'technical' ? conversationEvents.loadEvents(true) : Promise.resolve()]);
      state.routeConversationLoading = false;
    } else if (requestedID) {
      await restoreConversationFromRoute(requestedID);
    }
  }

async function loadConversations(reset = true, preserveView = false) {
    await conversationList.loadConversations(reset, preserveView);
    await annotations.loadMany(conversations.map(conversation => conversation.id));
  }

async function loadMoreConversations() {
    const previousCount = conversations.length;
    await conversationList.loadMoreConversations();
    await annotations.loadMany(conversations.slice(previousCount).map(conversation => conversation.id));
  }

async function loadConversationDetail(conversationID: string) {
    const detail = await fetchConversationDetail(apiFetch, conversationID);
    if (state.selectedConversation?.id !== conversationID) return;
    state.selectedAssets = detail.files ?? [];
    state.selectedConversation = detail.conversation;
    state.selectedAsset = firstAsset(state.selectedConversation, state.selectedAssets);
    if (state.detailView === 'technical') showTechnicalDetails(false);
  }

async function loadConversationSummary() {
    await summaries.loadConversationSummary(state.selectedConversation?.id, () => state.selectedConversation?.id);
  }

async function requestBatchSummary() {
    await summaries.requestBatchSummary(Array.from(selectionController.state.selectedConversationIDs), () => state.selectedConversation?.id);
  }

async function setStatusFilter(value: string) {
    state.statusFilter = value;
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function applyConversationFilters() {
    state.filterDraft = { ...state.filterDraft, modelExact: '', cwdExact: '' };
    applyFilterSnapshot(state.filterDraft);
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function clearConversationFilters() {
    applyFilterSnapshot(emptySessionFilters());
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function clearSearch() {
    state.search = '';
    state.searchDraft = '';
    state.searchScope = '';
    options.selectWorkspaceView('sessions');
    await reloadSessionResults();
  }

async function submitSearch() {
    const next = state.searchDraft.trim();
    if (next !== state.search || !next) state.searchScope = '';
    state.search = next;
    options.selectWorkspaceView('sessions');
    state.errorMessage = '';
    await runSearch(state.search);
  }

async function changeSearchScope(scope: SearchScope) {
    if (scope === state.searchScope || !state.search.trim()) return;
    state.searchScope = scope;
    options.navigateToRoute({ page: 'sessions' }, false, true);
    await runSearch(state.search, false);
  }

function onConversationScroll(event: Event) {
    const target = event.currentTarget as HTMLElement;
    state.listScrollTop = target.scrollTop;
    state.listViewportHeight = target.clientHeight || state.listViewportHeight;
    if (!searchIsApplied && target.scrollTop + target.clientHeight >= target.scrollHeight - state.conversationRowHeight * 3) {
      void loadMoreConversations();
    }
  }

function setOperationOption(option: keyof OperationOptions, checked: boolean) {
    state.operationOptions = { ...state.operationOptions, [option]: checked };
    if (option === 'encrypted' && checked) state.operationOptions = { ...state.operationOptions, archive: true };
    if (option === 'archive' && !checked) state.operationOptions = { ...state.operationOptions, encrypted: false };
    if (option === 'archive' && checked) state.operationOptions = { ...state.operationOptions, archive_local: true, archive_remote: true };
    if (option === 'trash' && checked) state.operationOptions = { ...state.operationOptions, permanent_delete: false };
    if (option === 'permanent_delete' && checked) state.operationOptions = { ...state.operationOptions, trash: false };
    invalidateOperationPreview();
  }

function effectiveOperationOptions(selectedOptions: OperationOptions = state.operationOptions): OperationOptions {
    return { ...selectedOptions };
  }

function operationSummary(selectedOptions: OperationOptions) {
    const options = effectiveOperationOptions(selectedOptions);
    const labels = [];
    if (options.archive) labels.push(options.encrypted ? '加密归档' : '归档');
    if (options.trash) labels.push('移入回收站');
    if (options.permanent_delete) labels.push('删除');
    return labels.join(' + ') || '未选择操作';
  }

function invalidateOperationPreview() {
    cancelExecutionConfirmation();
    operationPreviews.invalidateSingle();
    invalidateBatchOperationPreview();
  }

function invalidateBatchOperationPreview() {
    cancelExecutionConfirmation();
    operationPreviews.invalidateBatch();
  }

async function chooseAsset(file: FileInventory) {
    state.selectedAsset = file;
    await loadPreview();
  }

async function openSearchHit(hit: SearchHit) {
    state.readerLocation = { path: hit.relative_path, start: hit.start, query: state.search.trim() };
    state.detailView = 'reading';
    if (state.selectedConversation) options.navigateToRoute({ page: 'session', conversationID: state.selectedConversation.id }, false);
  }

async function openReaderEvidence(event: ReaderEvent) {
    const id = state.selectedConversation?.id;
    const workspace = options.app.report?.root;
    let file = state.selectedAssets.find((item) => item.relative_path === event.relative_path) || options.app.report?.files.find((item) => item.relative_path === event.relative_path);
    if (!file) {
      try {
        const response = await apiFetch(`/api/v1/inventory?${new URLSearchParams({ q: event.relative_path, offset: '0', limit: '20' })}`);
        if (!response.ok) throw new Error('读取历史来源失败');
        const body = await response.json() as InventoryReport;
        file = body.files?.find((item) => item.relative_path === event.relative_path);
      } catch { state.errorMessage = '历史来源暂时不可读，请重新加载对话。'; return; }
    }
    if (id !== state.selectedConversation?.id || workspace !== options.app.report?.root) return;
    if (!file) { state.errorMessage = '历史来源已不在当前工作区，请重新加载对话。'; return; }
    state.detailView = 'technical';
    if (state.selectedConversation) options.navigateToRoute({ page: 'session', conversationID: state.selectedConversation.id }, false);
    state.selectedAsset = file;
    if (!conversationEvents.state.events.length) void conversationEvents.loadEvents(true);
    await loadPreview(event.start_offset, Math.min(8192, event.end_offset - event.start_offset));
  }

async function loadPreview(start = 0, requestedLength?: number) {
    state.preview = '';
    state.previewStart = Math.max(0, start);
    if (!state.selectedAsset) {
      state.previewLength = 0;
      return;
    }
    const length = Math.min(Math.max(1, state.selectedAsset.size_bytes - state.previewStart), requestedLength ?? 8192);
    const assetPath = state.selectedAsset.relative_path;
    const conversationID = state.selectedConversation?.id;
    state.previewLength = length;
    try {
      const text = await fetchSourceRange(apiFetch, assetPath, state.previewStart, length);
      if (state.selectedConversation?.id === conversationID && state.selectedAsset?.relative_path === assetPath) state.preview = text;
    } catch {
      if (state.selectedConversation?.id === conversationID && state.selectedAsset?.relative_path === assetPath) state.preview = '当前文件片段不可读取，详情页保留诊断状态。';
    }
  }

async function refreshImpactLibrary() {
    clearConversationSelection();
    state.reviewPanelOpen = false;
    state.batchPanelOpen = false;
    await refreshInventory();
  }

async function loadImpactPreview() { await operationPreviews.loadImpactPreview(); }

async function executeOperation() { await beginExecutionConfirmation('single'); }

async function loadBatchOperationPreview() { await operationPreviews.loadBatchOperationPreview(); }

async function executeBatchOperation() { await beginExecutionConfirmation('batch'); }

function cancelExecutionConfirmation() { executions.cancelExecutionConfirmation(); }

async function beginExecutionConfirmation(origin: 'single' | 'batch') { await executions.beginExecutionConfirmation(origin); }

async function requestExecutionConfirmation() { await executions.requestExecutionConfirmation(); }

async function submitExecutionConfirmation(codes: { code: string; additionalCode: string }) { await executions.submitExecutionConfirmation(codes); }

async function loadExecutionTasks() { await executions.loadExecutionTasks(); }

async function refreshExecutionInventory(root: string, taskID: string) {
    try {
      const response = await apiFetch('/api/v1/inventory?offset=0&limit=1');
      if (!response.ok) throw new Error(`读取更新统计失败（HTTP ${response.status}）`);
      const updated = await response.json() as InventoryReport;
      if (root !== options.app.currentWorkspace?.root || taskID !== executions.state.reconciledExecutionID || updated.root !== root) return;
      options.app.report = { ...updated, conversations: options.app.report?.conversations || [] };
      await loadConversations(true, true);
      if (options.app.activeWorkspace === 'pending') void pending.loadPendingConversations();
    } catch (error) {
      if (root === options.app.currentWorkspace?.root && taskID === executions.state.reconciledExecutionID) {
        executions.state.executionMessage = `执行结果已保存，列表同步暂未完成：${error instanceof Error ? error.message : '请稍后重试'}`;
      }
    }
  }

async function stopExecutionTask(task: ExecutionTask) { await executions.stopExecutionTask(task); }
  return { state, pending, searcher, conversationList, annotations, exportState, openExport, savedFilterController, summaries, conversationEvents, conversationDetails, operationPreviews, selectionController, executions, savedFilterScope, moveConversationSelection, openConversationFilters, applyFilterSnapshot, reloadSessionResults, refreshAnnotations, removeSessionFilter, copyText, currentFilterSnapshot, saveCurrentFilter, applySavedFilter, deleteSavedFilter, openConversationFromWorkspace, drillIntoAnalytics, openAnalyticsConversations, loadSearchCoverage, applySourcePolicy, loadRemoteCapabilities, loadInventory, refreshInventory, firstAsset, chooseConversation, toggleFamily, openRelatedConversation, activateConversation, restoreConversationFromRoute, showTechnicalDetails, showReadingDetails, toggleConversationSelection, selectLoadedConversations, clearConversationSelection, restoreConversationSelection, loadLatestBatchReview, restoreLatestBatchSelection, copySelectedConversationIDs, reconcileExecutionSelection, reconcileRemovedConversationRows, restoreAfterListLoad, loadConversations, loadMoreConversations, loadConversationDetail, loadConversationSummary, requestBatchSummary, setStatusFilter, applyConversationFilters, clearConversationFilters, clearSearch, submitSearch, runSearch, changeSearchScope, onConversationScroll, setOperationOption, effectiveOperationOptions, operationSummary, invalidateOperationPreview, invalidateBatchOperationPreview, chooseAsset, openSearchHit, openReaderEvidence, loadPreview, refreshImpactLibrary, loadImpactPreview, executeOperation, loadBatchOperationPreview, executeBatchOperation, cancelExecutionConfirmation, beginExecutionConfirmation, requestExecutionConfirmation, submitExecutionConfirmation, loadExecutionTasks, refreshExecutionInventory, stopExecutionTask,
    get conversations() { return conversations; },
    get technicalEvents() { return technicalEvents; },
    get recentConversations() { return recentConversations; },
    get homeProjects() { return homeProjects; },
    get homeTrendPoints() { return homeTrendPoints; },
    get homeTrendPeak() { return homeTrendPeak; },
    get statusCounts() { return statusCounts; },
    get searchConversationIDs() { return searchConversationIDs; },
    get searchOriginsByConversation() { return searchOriginsByConversation; },
    get selectedSearchHits() { return selectedSearchHits; },
    get searchIsApplied() { return searchIsApplied; },
    get filteredConversations() { return filteredConversations; },
    get displayedConversations() { return displayedConversations; },
    get visibleStart() { return visibleStart; },
    get visibleEnd() { return visibleEnd; },
    get visibleConversations() { return visibleConversations; },
    get selectedConversationCount() { return selectedConversationCount; },
    get selectedConversationIDs() { return Array.from(selectionController.state.selectedConversationIDs); },
    get knownConversations() { return knownConversations; },
    get selectedConversationTokenTotal() { return selectedConversationTokenTotal; },
    get allLoadedConversationsSelected() { return allLoadedConversationsSelected; },
    get projectFilters() { return projectFilters; },
    get visibleProjectFilters() { return visibleProjectFilters; },
    get savedFilters() { return savedFilters; },
    get liveModeLabel() { return liveModeLabel; },
    get activeFilterLabels() { return activeFilterLabels; },
    get activeConversationFilterCount() { return activeConversationFilterCount; },
    get searchHasNoResults() { return searchHasNoResults; },
    get searchCoverageText() { return searchCoverageText; },
    get searchHeaderHelp() { return searchHeaderHelp; },
    get searchResultsHelp() { return searchResultsHelp; },
    get operationChosen() { return operationChosen; },
    get operationSelectionError() { return operationSelectionError; },
    get operationExecutable() { return operationExecutable; },
    get batchOperationExecutable() { return batchOperationExecutable; },
    get batchSharedError() { return batchSharedError; }
  };
}
