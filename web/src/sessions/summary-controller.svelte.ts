// 中文说明：管理单条与批量会话摘要、提供方选择和任务轮询结果，不改变摘要 API 契约。
import type { ConversationSummary, ConversationSummaryResult, SummaryTask } from './models';

export function createSummaryController(apiFetch: typeof fetch) {
  const state = $state({
    summaryResults: {} as Record<string, ConversationSummaryResult>,
    conversationSummary: null as ConversationSummaryResult | null,
    summaryLoading: false,
    summaryMessage: '',
    summaryProviderID: 'local-deterministic',
    summaryProviderIDs: ['local-deterministic'],
    summaryTask: null as SummaryTask | null,
    summaryBatchLoading: false,
    summaryPollToken: 0
  });

  function setProviders(providers?: string[]) {
    state.summaryProviderIDs = providers?.length ? providers : ['local-deterministic'];
    if (!state.summaryProviderIDs.includes(state.summaryProviderID)) state.summaryProviderID = state.summaryProviderIDs[0];
  }

  function selectConversation(conversation: ConversationSummary | null) {
    state.conversationSummary = conversation ? state.summaryResults[conversation.id] ?? null : null;
    state.summaryMessage = '';
  }

  function clearWorkspace() {
    state.conversationSummary = null;
    state.summaryResults = {};
    state.summaryTask = null;
    state.summaryMessage = '';
    state.summaryPollToken += 1;
    state.summaryBatchLoading = false;
  }

  function removeConversations(ids: Set<string>) {
    state.summaryResults = Object.fromEntries(Object.entries(state.summaryResults).filter(([id]) => !ids.has(id)));
  }

  async function loadConversationSummary(conversationID: string | undefined, currentConversationID: () => string | undefined) {
    if (!conversationID) return;
    state.summaryLoading = true;
    state.summaryMessage = '';
    try {
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversationID)}/summary?provider=${encodeURIComponent(state.summaryProviderID)}`);
      const body = await response.json() as { result?: ConversationSummaryResult; error?: string };
      if (!response.ok || !body.result) throw new Error(body.error || `读取摘要失败（HTTP ${response.status}）`);
      if (currentConversationID() !== conversationID) return;
      state.conversationSummary = body.result;
      state.summaryResults = { ...state.summaryResults, [conversationID]: body.result };
    } catch (error) {
      state.summaryMessage = error instanceof Error ? error.message : '无法生成本地摘要';
    } finally {
      state.summaryLoading = false;
    }
  }

  async function requestBatchSummary(conversationIDs: string[], currentConversationID: () => string | undefined) {
    if (!conversationIDs.length) {
      state.summaryMessage = '请先选择至少一个对话';
      return;
    }
    state.summaryBatchLoading = true;
    state.summaryMessage = '';
    state.summaryTask = null;
    const token = ++state.summaryPollToken;
    try {
      const response = await apiFetch('/api/v1/summaries', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ conversation_ids: conversationIDs, provider_id: state.summaryProviderID, max_events: 8, max_chars: 1800 })
      });
      const body = await response.json() as { task?: SummaryTask; error?: string };
      if (!response.ok || !body.task) throw new Error(body.error || `批量摘要启动失败（HTTP ${response.status}）`);
      state.summaryTask = body.task;
      for (let attempt = 0; attempt < 240; attempt += 1) {
        if (token !== state.summaryPollToken) return;
        if (state.summaryTask.status === 'completed' || state.summaryTask.status === 'failed' || state.summaryTask.status === 'cancelled') break;
        await new Promise(resolve => setTimeout(resolve, 250));
        const taskResponse = await apiFetch(`/api/v1/summaries/${encodeURIComponent(body.task.id)}`);
        const taskBody = await taskResponse.json() as { task?: SummaryTask; error?: string };
        if (!taskResponse.ok || !taskBody.task) throw new Error(taskBody.error || `读取摘要进度失败（HTTP ${taskResponse.status}）`);
        state.summaryTask = taskBody.task;
      }
      for (const result of state.summaryTask?.results ?? []) state.summaryResults = { ...state.summaryResults, [result.conversation_id]: result };
      const selectedConversationID = currentConversationID();
      if (selectedConversationID && state.summaryResults[selectedConversationID]) state.conversationSummary = state.summaryResults[selectedConversationID];
      state.summaryMessage = state.summaryTask?.status === 'failed' ? state.summaryTask.error || '批量摘要任务失败，请查看下方失败原因。'
        : state.summaryTask?.status === 'cancelled' ? '批量摘要任务已取消。'
        : state.summaryTask?.failed ? `批量摘要完成，但有 ${state.summaryTask.failed} 项失败。` : '批量摘要已完成，结果仅保存在当前页面。';
    } catch (error) {
      state.summaryMessage = error instanceof Error ? error.message : '批量摘要失败';
    } finally {
      if (token === state.summaryPollToken) state.summaryBatchLoading = false;
    }
  }

  return { state, setProviders, selectConversation, clearWorkspace, removeConversations, loadConversationSummary, requestBatchSummary };
}

