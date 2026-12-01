// 中文说明：管理会话正文搜索请求、进度流、过期响应取消和当前结果集。
import type { ConversationSummary, SearchHit, SearchMatchOrigin, SearchStreamEvent } from './models';
import type { ExecutionTask } from './execution';
import type { FilterSnapshot, SearchScope } from './view-state';
import { appendConversationFilters } from './query';
import { completedRemovalIDs } from './selection';
import { consumeSearchStream } from './search-stream';

export function createSearchController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string | undefined;
  currentFilterSnapshot: () => FilterSnapshot;
  searchScope: () => SearchScope;
  executionTasks: () => ExecutionTask[];
  selectedConversationID: () => string | undefined;
  resetListScroll: () => void;
  activateConversation: (conversation: ConversationSummary) => unknown;
  setSessionPane: () => void;
}) {
  const state = $state({
    searchRequestToken: 0,
    searchExecutedQuery: '',
    searchHits: [] as SearchHit[],
    searchItems: [] as ConversationSummary[],
    searchLimited: false,
    searching: false,
    searchController: null as AbortController | null,
    searchProgressText: '',
    searchFilesDone: 0,
    searchFilesTotal: 0,
    searchStage: undefined as SearchMatchOrigin | undefined,
    searchMessage: '',
    searchCompleted: false,
    searchSnapshotAt: ''
  });

  function stopSearch() {
    state.searchRequestToken += 1;
    state.searchController?.abort();
    state.searchController = null;
    state.searching = false;
  }

  function resetSearchResults() {
    stopSearch();
    state.searchHits = [];
    state.searchItems = [];
    state.searchLimited = false;
    state.searchExecutedQuery = '';
    state.searchProgressText = '';
    state.searchFilesDone = 0;
    state.searchFilesTotal = 0;
    state.searchStage = undefined;
    state.searchMessage = '';
    state.searchCompleted = false;
    state.searchSnapshotAt = '';
  }

  async function runSearch(value: string, selectFirstMatch = true) {
    resetSearchResults();
    const sourceRoot = options.sourceRoot();
    const queryText = value.trim();
    if (!queryText || !sourceRoot) return;
    const controller = new AbortController();
    state.searchController = controller;
    const requestToken = state.searchRequestToken;
    const isCurrent = () => requestToken === state.searchRequestToken && sourceRoot === options.sourceRoot();
    state.searching = true;
    state.searchExecutedQuery = queryText;
    state.searchProgressText = '正在读取会话目录…';
    state.searchSnapshotAt = new Date().toISOString();
    options.resetListScroll();
    const previousSelection = options.selectedConversationID();
    try {
      const query = new URLSearchParams({ q: queryText, limit: '200', stream: '1' });
      const searchScope = options.searchScope();
      if (searchScope) query.set('scope', searchScope);
      appendConversationFilters(query, options.currentFilterSnapshot(), 'conversation_');
      const response = await apiFetch(`/api/v1/search?${query}`, { signal: controller.signal });
      if (!response.ok) {
        const body = await response.json().catch(() => ({}));
        throw new Error(body.error || `搜索失败（HTTP ${response.status}）`);
      }
      if (!response.body || !response.headers.get('Content-Type')?.includes('application/x-ndjson')) {
        throw new Error('当前后端不支持搜索进度，请更新后端后重试。');
      }
      await consumeSearchStream(response, () => !state.searchCompleted && isCurrent(), (event: SearchStreamEvent) => {
        if (event.type === 'catalog') {
          state.searchProgressText = event.files_seen ? `正在读取会话目录 · 已发现 ${new Intl.NumberFormat('zh-CN').format(event.files_seen)} 个文件` : '正在读取会话目录…';
        } else if (event.type === 'search') {
          state.searchStage = event.stage;
          state.searchFilesDone = event.files_done ?? 0;
          state.searchFilesTotal = event.files_total ?? 0;
          state.searchProgressText = state.searchStage === 'index' ? '正在查索引' : state.searchStage === 'source' ? '正在读取原文' : '正在搜索会话';
          if (event.snapshot_generated_at) state.searchSnapshotAt = event.snapshot_generated_at;
          const removed = completedRemovalIDs(sourceRoot, options.executionTasks(), state.searchSnapshotAt);
          if (event.hits?.length) state.searchHits = [...state.searchHits, ...event.hits.filter(hit => !removed.has(hit.conversation_id || ''))];
          if (event.items?.length) state.searchItems = [...state.searchItems, ...event.items.filter(item => !removed.has(item.id))];
        } else if (event.type === 'done') {
          state.searchCompleted = true;
          state.searchLimited = Boolean(event.candidate_limit_reached);
        }
      });
      if (!isCurrent()) return;
      if (!state.searchCompleted) throw new Error('搜索连接提前结束，已显示的结果可能不完整。');
      const firstMatch = state.searchItems[0];
      if (selectFirstMatch && firstMatch && options.selectedConversationID() === previousSelection && previousSelection !== firstMatch.id) {
        void options.activateConversation(firstMatch);
        options.setSessionPane();
      }
    } catch (error) {
      if (!isCurrent()) return;
      state.searchMessage = error instanceof Error ? error.message : '搜索失败';
      controller.abort();
    } finally {
      if (isCurrent()) {
        state.searching = false;
        state.searchController = null;
      }
    }
  }

  return { state, stopSearch, resetSearchResults, runSearch };
}

