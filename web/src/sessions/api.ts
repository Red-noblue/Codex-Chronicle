// 中文说明：封装会话阅读、关系图、摘要和源码片段接口，集中维护原有路径与错误语义。
import type {
  AssetGraphPageResponse, ConversationAssetGraph, ConversationDetail, ConversationEvent, ConversationSummaryResult,
  ProjectRelationReport
} from './models';

type APIRequest = typeof fetch;

export async function fetchConversationDetail(request: APIRequest, conversationID: string): Promise<ConversationDetail> {
  const response = await request(`/api/v1/conversations/${encodeURIComponent(conversationID)}?graph=none&files=summary`);
  if (!response.ok) throw new Error(`读取对话详情失败（HTTP ${response.status}）`);
  return await response.json() as ConversationDetail;
}

export async function fetchAssetGraphPage(request: APIRequest, conversationID: string, nodeOffset: number, edgeOffset: number, limit: number): Promise<AssetGraphPageResponse & { asset_graph: ConversationAssetGraph }> {
  const query = new URLSearchParams({ node_offset: String(nodeOffset), edge_offset: String(edgeOffset), limit: String(limit) });
  const response = await request(`/api/v1/conversations/${encodeURIComponent(conversationID)}/asset-graph?${query}`);
  const body = await response.json() as AssetGraphPageResponse;
  const assetGraph = body.asset_graph;
  if (!response.ok || !assetGraph) throw new Error(body.error || `读取资产图失败（HTTP ${response.status}）`);
  return { ...body, asset_graph: assetGraph };
}

export async function fetchProjectRelation(request: APIRequest, conversationID: string): Promise<ProjectRelationReport> {
  const response = await request(`/api/v1/conversations/${encodeURIComponent(conversationID)}/project`);
  const body = await response.json() as { project?: ProjectRelationReport; error?: string };
  if (!response.ok || !body.project) throw new Error(body.error || `扫描项目关系失败（HTTP ${response.status}）`);
  return body.project;
}

export async function fetchConversationSummary(request: APIRequest, conversationID: string, providerID: string): Promise<ConversationSummaryResult> {
  const response = await request(`/api/v1/conversations/${encodeURIComponent(conversationID)}/summary?provider=${encodeURIComponent(providerID)}`);
  const body = await response.json() as { result?: ConversationSummaryResult; error?: string };
  if (!response.ok || !body.result) throw new Error(body.error || `读取摘要失败（HTTP ${response.status}）`);
  return body.result;
}

export async function fetchConversationEvents(request: APIRequest, conversationID: string, offset: number, limit: number): Promise<{ items?: ConversationEvent[]; total?: number }> {
  const response = await request(`/api/v1/conversations/${encodeURIComponent(conversationID)}/events?offset=${offset}&limit=${limit}`);
  if (!response.ok) throw new Error('事件读取失败');
  return await response.json() as { items?: ConversationEvent[]; total?: number };
}

export async function fetchSourceRange(request: APIRequest, path: string, start: number, length: number): Promise<string> {
  const query = new URLSearchParams({ path, start: String(start), length: String(length) });
  const response = await request(`/api/v1/source-range?${query}`);
  if (!response.ok) throw new Error('片段读取失败');
  return new TextDecoder().decode(await response.arrayBuffer());
}
