// 中文说明：管理会话活动、项目关系和资产关系图数据，按会话隔离加载结果。
import type { ActivityResponse, ConversationAssetGraph, ConversationSummary, ProjectRelationReport } from './models';
import { fetchAssetGraphPage, fetchProjectRelation } from './api';

const assetGraphPageSize = 200;

export function createDetailController(apiFetch: typeof fetch, options: {
  selectedConversation: () => ConversationSummary | null;
  setSelectedConversation: (conversation: ConversationSummary) => void;
}) {
  const state = $state({
    conversationActivity: null as ActivityResponse | null,
    activityLoading: false,
    activityMessage: '',
    projectRelation: null as ProjectRelationReport | null,
    projectLoading: false,
    projectMessage: '',
    assetGraphLoading: false,
    assetGraphLoadingMore: false,
    assetGraphMessage: '',
    assetGraphNodeOffset: 0,
    assetGraphEdgeOffset: 0,
    assetGraphNodeTotal: 0,
    assetGraphEdgeTotal: 0,
    assetGraphHasMore: false
  });

  function resetAssetGraphState() {
    state.assetGraphLoading = false;
    state.assetGraphLoadingMore = false;
    state.assetGraphMessage = '';
    state.assetGraphNodeOffset = 0;
    state.assetGraphEdgeOffset = 0;
    state.assetGraphNodeTotal = 0;
    state.assetGraphEdgeTotal = 0;
    state.assetGraphHasMore = false;
  }

  function resetConversationDetail() {
    state.conversationActivity = null;
    state.activityLoading = false;
    state.activityMessage = '';
    state.projectRelation = null;
    state.projectLoading = false;
    state.projectMessage = '';
    resetAssetGraphState();
  }

  async function loadConversationActivity() {
    const conversationID = options.selectedConversation()?.id;
    if (!conversationID) return;
    state.activityLoading = true;
    state.activityMessage = '';
    try {
      const query = new URLSearchParams({ conversation_id: conversationID, interval_ms: '80', windows: '2' });
      const response = await apiFetch(`/api/v1/activity?${query}`);
      if (!response.ok) throw new Error(`活动探测失败（HTTP ${response.status}）`);
      const body = await response.json() as ActivityResponse;
      if (options.selectedConversation()?.id !== conversationID) return;
      state.conversationActivity = body;
    } catch (error) {
      if (options.selectedConversation()?.id === conversationID) state.activityMessage = error instanceof Error ? error.message : '活动探测失败';
    } finally {
      if (options.selectedConversation()?.id === conversationID) state.activityLoading = false;
    }
  }

  async function loadAssetGraph(reset = true, conversationID = options.selectedConversation()?.id) {
    if (!conversationID || (state.assetGraphLoading && reset) || (state.assetGraphLoadingMore && !reset)) return;
    if (reset) {
      state.assetGraphLoading = true;
      state.assetGraphNodeOffset = 0;
      state.assetGraphEdgeOffset = 0;
      state.assetGraphNodeTotal = 0;
      state.assetGraphEdgeTotal = 0;
      state.assetGraphHasMore = false;
    } else {
      state.assetGraphLoadingMore = true;
    }
    state.assetGraphMessage = '';
    try {
      const body = await fetchAssetGraphPage(apiFetch, conversationID, reset ? 0 : state.assetGraphNodeOffset, reset ? 0 : state.assetGraphEdgeOffset, assetGraphPageSize);
      const selected = options.selectedConversation();
      if (selected?.id !== conversationID) return;
      const current = reset ? null : selected.asset_graph;
      const incoming = body.asset_graph;
      const graph: ConversationAssetGraph = current ? {
        ...incoming,
        nodes: [...current.nodes, ...incoming.nodes],
        edges: [...current.edges, ...incoming.edges]
      } : incoming;
      options.setSelectedConversation({ ...selected, asset_graph: graph });
      state.assetGraphNodeOffset = body.node_offset + incoming.nodes.length;
      state.assetGraphEdgeOffset = body.edge_offset + incoming.edges.length;
      state.assetGraphNodeTotal = body.node_total;
      state.assetGraphEdgeTotal = body.edge_total;
      state.assetGraphHasMore = body.has_more;
    } catch (error) {
      if (options.selectedConversation()?.id === conversationID) state.assetGraphMessage = error instanceof Error ? error.message : '无法读取资产图';
    } finally {
      state.assetGraphLoading = false;
      state.assetGraphLoadingMore = false;
    }
  }

  async function loadProjectRelation() {
    const conversationID = options.selectedConversation()?.id;
    if (!conversationID) return;
    state.projectLoading = true;
    state.projectMessage = '';
    try {
      const body = await fetchProjectRelation(apiFetch, conversationID);
      if (options.selectedConversation()?.id !== conversationID) return;
      state.projectRelation = body;
    } catch (error) {
      if (options.selectedConversation()?.id === conversationID) state.projectMessage = error instanceof Error ? error.message : '无法扫描项目关系';
    } finally {
      if (options.selectedConversation()?.id === conversationID) state.projectLoading = false;
    }
  }

  return { state, resetAssetGraphState, resetConversationDetail, loadConversationActivity, loadAssetGraph, loadProjectRelation };
}

