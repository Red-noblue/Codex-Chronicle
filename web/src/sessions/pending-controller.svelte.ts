// 中文说明：管理待处理队列和恢复记录；保留请求顺序、取消确认与测试副本写入门禁。
import type { PendingConversation, OperationOptions } from './pending-types';
import type { RoutePage } from '../router';
import { pendingExpired as isPendingExpired, pendingNextStep as buildPendingNextStep, pendingViewSearch as buildPendingViewSearch } from './pending-view';
import type { RecoveryItem, RecoveryResponse, PendingOperation, PendingOperationResponse } from './pending-types';

export function createPendingController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string; conversations: () => PendingConversation[]; selectedConversation: () => PendingConversation | null;
  operationConfirmationCode: () => string; effectiveOperationOptions: () => OperationOptions; operationSummary: (value: OperationOptions) => string;
  lifecycleWritesEnabled: () => boolean; lifecycleFixtureOnly: () => boolean; loadInventory: (refresh?: boolean) => Promise<unknown>;
  selectView: (view: RoutePage) => void; navigate: (route: any) => void; reconcileRemovedConversationRows: () => void; pendingStateLabels: Record<string,string>;
}) {
  const state = $state({
    pendingOperations: ([]) as PendingOperation[],
    pendingLoading: false,
    pendingBusy: '',
    pendingMessage: '',
    pendingLoadError: '',
    pendingTab: ('conversations') as 'conversations' | 'operations' | 'recovery',
    pendingSearchDraft: '',
    pendingQuery: '',
    pendingFilter: '',
    pendingConversationItems: ([]) as PendingConversation[],
    pendingConversationTotal: 0,
    pendingConversationLoading: false,
    pendingConversationError: '',
    pendingConversationStale: false,
    pendingConversationRequestToken: 0,
    pendingOperationsRequestToken: 0,
    pendingSelectedID: '',
    pendingDrawerOpen: false,
    pendingConfirmationCode: '',
    pendingArchivePassword: '',
    pendingPreviewCode: '',
    pendingReviewed: false,
    pendingConversationSnapshotAt: '',
    recoveryItems: ([]) as RecoveryItem[],
    recoveryAvailable: false,
    recoveryErrors: ([]) as string[],
    recoveryLoading: false,
    recoveryRequestToken: 0,
    recoveryExecuting: '',
    recoveryMessage: '',
  });
  $effect(() => {
    if (!state.pendingDrawerOpen) {
      state.pendingArchivePassword = '';
      state.pendingConfirmationCode = '';
      state.pendingPreviewCode = '';
      state.pendingReviewed = false;
    }
  });
async function loadRecoveryItems() {
    const requestToken = ++state.recoveryRequestToken;
    const root = options.sourceRoot();
    state.recoveryLoading = true;
    try {
      const response = await apiFetch('/api/v1/operations/recovery');
      if (!response.ok) throw new Error(`读取待恢复操作失败（HTTP ${response.status}）`);
      const body = (await response.json()) as RecoveryResponse;
      if (requestToken !== state.recoveryRequestToken || root !== options.sourceRoot()) return;
      state.recoveryAvailable = body.available ?? false;
      state.recoveryItems = body.items ?? [];
      state.recoveryErrors = body.errors ?? [];
      state.recoveryMessage = state.recoveryErrors.length ? state.recoveryErrors.join('；') : '';
    } catch (error) {
      if (requestToken === state.recoveryRequestToken && root === options.sourceRoot()) state.recoveryMessage = error instanceof Error ? error.message : '无法读取待恢复操作';
    } finally {
      if (requestToken === state.recoveryRequestToken) state.recoveryLoading = false;
    }
  }

async function recoverOperation(item: RecoveryItem) {
    if (state.recoveryExecuting || !window.confirm(`将按回收站回执恢复操作 ${item.operation_id}，并把 journal 标记为已回滚。继续？`)) return;
    state.recoveryExecuting = item.operation_id;
    state.recoveryMessage = '';
    try {
      const response = await apiFetch('/api/v1/operations/recover', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ operation_id: item.operation_id })
      });
      const body = (await response.json()) as { error?: string; blocked?: boolean; result?: { needs_review?: boolean; phase?: string } };
      if (!response.ok || body.blocked) throw new Error(body.error || `恢复未完成（HTTP ${response.status}）`);
      await loadRecoveryItems();
      await options.loadInventory(true);
      state.recoveryMessage = body.result?.needs_review ? '恢复已停止并进入人工复核，请检查回收站和 journal。' : '操作已恢复，源目录和控制面已重新读取。';
    } catch (error) {
      state.recoveryMessage = error instanceof Error ? error.message : '恢复操作失败';
    } finally {
      state.recoveryExecuting = '';
    }
  }

async function loadPendingOperations() {
    const requestToken = ++state.pendingOperationsRequestToken;
    const root = options.sourceRoot();
    state.pendingLoading = true;
    state.pendingLoadError = '';
    try {
      const response = await apiFetch('/api/v1/operations/pending');
      const body = await response.json() as { items?: Array<{ operation?: PendingOperation }>; error?: string };
      if (!response.ok) throw new Error(body.error || `读取暂存操作失败（HTTP ${response.status}）`);
      if (requestToken !== state.pendingOperationsRequestToken || root !== options.sourceRoot()) return;
      state.pendingOperations = (body.items ?? []).map((item) => item.operation).filter((operation): operation is PendingOperation => Boolean(operation));
    } catch (error) {
      if (requestToken === state.pendingOperationsRequestToken && root === options.sourceRoot()) state.pendingLoadError = error instanceof Error ? error.message : '无法读取暂存操作';
    } finally {
      if (requestToken === state.pendingOperationsRequestToken) state.pendingLoading = false;
    }
  }

function pendingConversation(operation: PendingOperation) {
    return state.pendingConversationItems.find((conversation) => conversation.id === operation.conversation_id) || options.conversations().find((conversation) => conversation.id === operation.conversation_id);
  }

function pendingMatchesQuery(values: Array<string | undefined>) {
    return !state.pendingQuery || values.filter(Boolean).join('\n').toLocaleLowerCase().includes(state.pendingQuery.toLocaleLowerCase());
  }

function pendingExpired(operation: PendingOperation) {
    return isPendingExpired(operation);
  }

function pendingNextStep(operation: PendingOperation) {
    return buildPendingNextStep(operation);
  }

function pendingViewSearch() {
    return buildPendingViewSearch(state.pendingTab, state.pendingQuery, state.pendingFilter);
  }

function syncPendingLocation() {
    window.history.replaceState({}, '', `/pending${pendingViewSearch()}`);
  }

function selectPendingTab(tab: typeof state.pendingTab) {
    state.pendingConversationRequestToken += 1;
    state.pendingConversationLoading = false;
    state.pendingTab = tab;
    state.pendingFilter = '';
    syncPendingLocation();
    if (tab === 'conversations') void loadPendingConversations();
  }

function applyPendingFilters() {
    state.pendingQuery = state.pendingSearchDraft.trim();
    syncPendingLocation();
    if (state.pendingTab === 'conversations') {
      state.pendingConversationItems = [];
      state.pendingConversationTotal = 0;
      void loadPendingConversations();
    }
  }

function clearPendingFilters() {
    state.pendingSearchDraft = '';
    state.pendingFilter = '';
    applyPendingFilters();
  }

async function loadPendingConversations(more = false) {
    if (more && state.pendingConversationLoading) return;
    const requestToken = ++state.pendingConversationRequestToken;
    const root = options.sourceRoot();
    const offset = more ? state.pendingConversationItems.length : 0;
    const query = new URLSearchParams({ attention: 'true', offset: String(offset), limit: '50' });
    if (state.pendingTab === 'conversations' && state.pendingQuery) query.set('q', state.pendingQuery);
    if (state.pendingTab === 'conversations' && state.pendingFilter) query.set('status', state.pendingFilter);
    state.pendingConversationLoading = true;
    state.pendingConversationError = '';
    try {
      const response = await apiFetch(`/api/v1/conversations?${query}`);
      const body = await response.json() as { items?: PendingConversation[]; total?: number; generated_at?: string; stale?: boolean; error?: string };
      if (!response.ok) throw new Error(body.error || `读取需关注会话失败（HTTP ${response.status}）`);
      if (requestToken !== state.pendingConversationRequestToken || root !== options.sourceRoot()) return;
      state.pendingConversationItems = more ? [...state.pendingConversationItems, ...(body.items ?? [])] : body.items ?? [];
      state.pendingConversationTotal = body.total ?? state.pendingConversationItems.length;
      state.pendingConversationSnapshotAt = body.generated_at || '';
      state.pendingConversationStale = Boolean(body.stale);
      options.reconcileRemovedConversationRows();
    } catch (error) {
      if (requestToken === state.pendingConversationRequestToken && root === options.sourceRoot()) state.pendingConversationError = error instanceof Error ? error.message : '无法读取需关注会话';
    } finally {
      if (requestToken === state.pendingConversationRequestToken) state.pendingConversationLoading = false;
    }
  }

async function refreshPendingWorkspace() {
    await Promise.all([loadPendingConversations(), loadPendingOperations(), loadRecoveryItems()]);
  }

function inspectPendingOperation(operation: PendingOperation) {
    state.pendingSelectedID = operation.operation_id;
    state.pendingDrawerOpen = true;
    state.pendingConfirmationCode = '';
    state.pendingArchivePassword = '';
    state.pendingPreviewCode = '';
    state.pendingReviewed = false;
    state.pendingMessage = '';
  }

function openRecoverySettings() {
    options.navigate({ page: 'settings', category: 'archives' });
  }

async function stageCurrentOperation() {
    const selectedConversation = options.selectedConversation();
    if (!selectedConversation || state.pendingBusy) return;
    state.pendingBusy = selectedConversation.id;
    state.pendingMessage = '';
    try {
      const response = await apiFetch('/api/v1/operations/pending', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ conversation_id: selectedConversation.id, ...options.effectiveOperationOptions(), confirmation_code: options.operationConfirmationCode().trim() })
      });
      const body = await response.json() as PendingOperationResponse;
      if (!response.ok && !body.operation) throw new Error(body.error || `暂存操作失败（HTTP ${response.status}）`);
      state.pendingMessage = body.error || `已保存暂存意图：${options.pendingStateLabels[body.operation?.state || 'pending'] || body.operation?.state || '待处理'}。`;
      await loadPendingOperations();
      options.selectView('pending');
    } catch (error) {
      state.pendingMessage = error instanceof Error ? error.message : '无法保存暂存操作';
    } finally {
      state.pendingBusy = '';
    }
  }

async function refreshPendingOperation(operation: PendingOperation) {
    if (state.pendingBusy) return;
    state.pendingBusy = operation.operation_id;
    state.pendingMessage = '';
    state.pendingReviewed = false;
    state.pendingPreviewCode = '';
    try {
      const response = await apiFetch(`/api/v1/operations/pending/${encodeURIComponent(operation.operation_id)}/refresh`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      const body = await response.json() as PendingOperationResponse;
      if (!response.ok && !body.operation) throw new Error(body.error || `刷新暂存状态失败（HTTP ${response.status}）`);
      state.pendingMessage = body.error || `已重新探测：${options.pendingStateLabels[body.operation?.state || operation.state] || body.operation?.state || operation.state}。`;
      await loadPendingOperations();
    } catch (error) {
      state.pendingMessage = error instanceof Error ? error.message : '无法刷新暂存状态';
    } finally {
      state.pendingBusy = '';
    }
  }

async function repreviewPendingOperation(operation: PendingOperation) {
    if (state.pendingBusy) return;
    if (!state.pendingDrawerOpen || state.pendingSelectedID !== operation.operation_id) inspectPendingOperation(operation);
    state.pendingBusy = operation.operation_id;
    state.pendingMessage = '';
    state.pendingReviewed = false;
    state.pendingConfirmationCode = '';
    state.pendingPreviewCode = operation.strategy.permanent_delete ? String(100000 + crypto.getRandomValues(new Uint32Array(1))[0] % 900000) : '';
    try {
      const response = await apiFetch(`/api/v1/operations/pending/${encodeURIComponent(operation.operation_id)}/preview`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ ...operation.strategy, confirmation_code: state.pendingPreviewCode })
      });
      const body = await response.json() as PendingOperationResponse;
      if (!response.ok && !body.operation) throw new Error(body.error || `重新生成暂存预览失败（HTTP ${response.status}）`);
      state.pendingMessage = body.error || '已重新生成影响预览，请检查资产并重新确认。';
      await loadPendingOperations();
    } catch (error) {
      state.pendingMessage = error instanceof Error ? error.message : '无法重新生成暂存预览';
    } finally {
      state.pendingBusy = '';
    }
  }

async function confirmPendingOperation(operation: PendingOperation) {
    if (state.pendingBusy || !state.pendingReviewed || !options.lifecycleWritesEnabled() || !options.lifecycleFixtureOnly() || pendingExpired(operation) || operation.state !== 'confirmation_required' || !operation.preview) return;
    if (operation.preview?.requires_confirmation && (!state.pendingPreviewCode || state.pendingConfirmationCode.trim() !== state.pendingPreviewCode)) return;
    state.pendingBusy = operation.operation_id;
    state.pendingMessage = '';
    try {
      const response = await apiFetch(`/api/v1/operations/pending/${encodeURIComponent(operation.operation_id)}/confirm`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ confirmation_code: state.pendingConfirmationCode.trim(), archive_password: state.pendingArchivePassword })
      });
      const body = await response.json() as PendingOperationResponse;
      if (!response.ok && !body.operation) throw new Error(body.error || `重新确认失败（HTTP ${response.status}）`);
      state.pendingMessage = body.error || (body.idempotent ? '该暂存操作已经确认，未重复执行。' : '已重新确认，等待进入副本执行阶段。');
      await loadPendingOperations();
      state.pendingArchivePassword = '';
      state.pendingConfirmationCode = '';
      state.pendingReviewed = false;
    } catch (error) {
      state.pendingMessage = error instanceof Error ? error.message : '无法重新确认暂存操作';
    } finally {
      state.pendingBusy = '';
    }
  }

async function cancelPendingOperation(operation: PendingOperation) {
    if (state.pendingBusy || !window.confirm('取消这条暂存意图？只更新暂存记录，不会修改源对话。')) return;
    state.pendingBusy = operation.operation_id;
    state.pendingMessage = '';
    try {
      const response = await apiFetch(`/api/v1/operations/pending/${encodeURIComponent(operation.operation_id)}/cancel`, { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      const body = await response.json() as PendingOperationResponse;
      if (!response.ok && !body.operation) throw new Error(body.error || `取消暂存操作失败（HTTP ${response.status}）`);
      state.pendingMessage = body.error || '暂存操作已取消，审核记录仍保留。';
      await loadPendingOperations();
    } catch (error) {
      state.pendingMessage = error instanceof Error ? error.message : '无法取消暂存操作';
    } finally {
      state.pendingBusy = '';
    }
  }


  return { state, loadRecoveryItems, recoverOperation, loadPendingOperations, pendingConversation, pendingExpired, pendingNextStep, pendingViewSearch, syncPendingLocation, selectPendingTab, applyPendingFilters, clearPendingFilters, loadPendingConversations, refreshPendingWorkspace, inspectPendingOperation, openRecoverySettings, stageCurrentOperation, refreshPendingOperation, repreviewPendingOperation, confirmPendingOperation, cancelPendingOperation,
    get pendingSelectedOperation() { return state.pendingOperations.find((operation) => operation.operation_id === state.pendingSelectedID); },
    get pendingOpenCount() { return state.pendingOperations.filter((operation) => !['completed', 'cancelled'].includes(operation.state)).length; },
    get filteredPendingOperations() { return state.pendingOperations.filter((operation) => {
      const stateMatches = state.pendingFilter === 'all' || (state.pendingFilter === 'history' ? ['completed', 'cancelled'].includes(operation.state) : state.pendingFilter ? operation.state === state.pendingFilter : !['completed', 'cancelled'].includes(operation.state));
      return stateMatches && pendingMatchesQuery([operation.operation_id, operation.conversation_id, pendingConversation(operation)?.title, options.operationSummary(operation.strategy), ...(operation.block_reasons ?? [])]);
    }); },
    get filteredRecoveryItems() { return state.recoveryItems.filter((item) => (!state.pendingFilter || (state.pendingFilter === 'rollback' ? item.can_rollback : item.external_state_unknown || !item.can_rollback)) && pendingMatchesQuery([item.operation_id, item.conversation_id, item.error_message, item.reason])); }
  };
}

export type PendingController = ReturnType<typeof createPendingController>;
