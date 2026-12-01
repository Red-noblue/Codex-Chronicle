// 中文说明：管理会话列表分页、工作区快照和并发请求失效，页面负责呈现当前列表状态。
import type { ConversationSummary, InventoryReport } from './models';
import type { FilterSnapshot } from './view-state';
import { appendConversationFilters } from './query';

const conversationPageSize = 200;

export function createConversationListController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string | undefined;
  activeWorkspace: () => string;
  routeConversationID: () => string;
  searchExecutedQuery: () => string;
  currentFilterSnapshot: () => FilterSnapshot;
  report: () => InventoryReport | null;
  setReport: (report: InventoryReport) => void;
  restoreConversationSelection: () => void;
  invalidateOperationPreview: () => void;
  resetListScroll: () => void;
  resetBatchOperationPreview: () => void;
  reconcileRemovedConversationRows: () => void;
  restoreAfterListLoad: (items: ConversationSummary[], requestedID: string) => Promise<unknown>;
  setErrorMessage: (message: string) => void;
}) {
  const state = $state({
    conversationTotal: 0,
    conversationOffset: 0,
    conversationSnapshotAt: '',
    conversationsLoading: false,
    conversationsLoadingMore: false,
    conversationRequestToken: 0
  });

  async function loadConversations(reset = true, preserveView = false) {
    if (!reset && (state.conversationsLoading || state.conversationsLoadingMore)) return;
    const requestToken = ++state.conversationRequestToken;
    const sourceRoot = options.sourceRoot();
    options.restoreConversationSelection();
    if (reset) {
      state.conversationsLoading = true;
      if (!preserveView) {
        options.invalidateOperationPreview();
        state.conversationOffset = 0;
        options.resetListScroll();
      }
    } else {
      state.conversationsLoadingMore = true;
    }
    try {
      const limit = preserveView ? Math.min(1000, Math.max(conversationPageSize, state.conversationOffset)) : conversationPageSize;
      const query = new URLSearchParams({ offset: String(reset ? 0 : state.conversationOffset), limit: String(limit) });
      appendConversationFilters(query, options.currentFilterSnapshot());
      const response = await apiFetch(`/api/v1/conversations?${query}`);
      if (!response.ok) throw new Error(`读取对话列表失败（HTTP ${response.status}）`);
      const body = await response.json() as { items?: ConversationSummary[]; total?: number; generated_at?: string };
      if (requestToken !== state.conversationRequestToken || sourceRoot !== options.sourceRoot()) return;
      const items = body.items ?? [];
      state.conversationTotal = body.total ?? items.length;
      state.conversationOffset = reset ? items.length : state.conversationOffset + items.length;
      state.conversationSnapshotAt = body.generated_at || '';
      if (reset && !preserveView) options.resetBatchOperationPreview();
      const report = options.report();
      if (report) options.setReport({ ...report, conversations: reset ? items : [...report.conversations, ...items], conversation_total: state.conversationTotal });
      options.reconcileRemovedConversationRows();
      if (preserveView) return;
      if (reset && !options.searchExecutedQuery()) {
        const requestedID = options.activeWorkspace() === 'sessions' ? options.routeConversationID() : '';
        await options.restoreAfterListLoad(options.report()?.conversations || items, requestedID);
      }
    } catch (error) {
      if (requestToken === state.conversationRequestToken) options.setErrorMessage(error instanceof Error ? error.message : '读取对话列表失败');
    } finally {
      if (requestToken === state.conversationRequestToken) {
        state.conversationsLoading = false;
        state.conversationsLoadingMore = false;
      }
    }
  }

  async function loadMoreConversations() {
    if (state.conversationOffset >= state.conversationTotal || state.conversationsLoading || state.conversationsLoadingMore) return;
    await loadConversations(false);
  }

  return { state, loadConversations, loadMoreConversations };
}

