// 中文说明：按当前会话读取事件分页，并丢弃切换会话前发出的过期响应。
import type { ConversationEvent } from './models';
import { fetchConversationEvents } from './api';

export function createEventsController(apiFetch: typeof fetch, options: {
  conversationID: () => string | undefined;
  setErrorMessage: (message: string) => void;
}) {
  const state = $state({
    events: [] as ConversationEvent[],
    eventTotal: 0,
    eventsLoading: false,
    eventsLoadingMore: false,
    eventOffset: 0,
    eventRequestToken: 0
  });

  function reset() {
    state.eventRequestToken += 1;
    state.events = [];
    state.eventTotal = 0;
    state.eventOffset = 0;
    state.eventsLoading = false;
    state.eventsLoadingMore = false;
  }

  async function loadEvents(resetPage = true) {
    const conversationID = options.conversationID();
    if (!conversationID) return;
    const requestToken = ++state.eventRequestToken;
    if (resetPage) {
      state.events = [];
      state.eventTotal = 0;
      state.eventOffset = 0;
      state.eventsLoading = true;
    } else {
      state.eventsLoadingMore = true;
    }
    try {
      const body = await fetchConversationEvents(apiFetch, conversationID, state.eventOffset, 80);
      if (requestToken !== state.eventRequestToken || options.conversationID() !== conversationID) return;
      const items = body.items ?? [];
      state.events = resetPage ? items : [...state.events, ...items];
      state.eventTotal = body.total ?? state.events.length;
      state.eventOffset += items.length;
    } catch (error) {
      if (requestToken !== state.eventRequestToken || options.conversationID() !== conversationID) return;
      options.setErrorMessage(error instanceof Error ? error.message : '事件读取失败');
    } finally {
      if (requestToken === state.eventRequestToken) {
        state.eventsLoading = false;
        state.eventsLoadingMore = false;
      }
    }
  }

  async function loadMoreEvents() {
    if (state.eventsLoading || state.eventsLoadingMore || state.eventOffset >= state.eventTotal) return;
    await loadEvents(false);
  }

  return { state, reset, loadEvents, loadMoreEvents };
}

