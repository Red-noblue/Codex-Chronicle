// 中文说明：集中保存会话、更新与执行视图共用的标签和纯展示格式化逻辑。
import type { SearchHit, SearchIndexCoverage, SearchMatchOrigin, ConversationAssetGraph, AssetGraphNode } from './models';
import type { IndexContentNode } from '../settings/IndexContentTree.svelte';

export const statusLabels: Record<string, string> = {
  stable: '稳定', active_writing: '正在写入', growing: '正在增长', pending_jsonl_line: 'JSONL 尾行未完成',
  open_by_process: '被进程打开', writer_lock_observed: '发现写入锁', stale_lock: '遗留锁', sqlite_wal_present: 'SQLite WAL 存在',
  source_changed_during_probe: '探测期间发生变化', blocked_for_mutation: '已阻断写入', unknown: '未知', conflict: '冲突',
  unsupported: '不支持', stale: '快照过期', active: '活动中', needs_review: '需要复核'
};
export const liveConsistencyLabels: Record<string, string> = {
  stable: '读取稳定', active_append: '读取期间追加', active_pending_line: '尾行未完成', rewrite_conflict: '读取期间重写',
  truncated: '读取期间截断', prefix_limited: '达到结果上限'
};
export const platformCapabilityLabels: Record<string, string> = { available: '可用', limited: '有限', unavailable: '不可用', unverified: '未实测' };
export const operationPlanStatusLabels: Record<string, string> = { prepared: '可执行', confirmed: '已确认', invalid: '已阻断' };
export const pendingStateLabels: Record<string, string> = {
  pending: '已保存意图', waiting_for_idle: '等待 Codex 空闲', idle_detected: '已检测空闲', confirmation_required: '等待重新确认',
  revalidation_failed: '资产已变化', ready_for_fixture_execution: '可进入副本执行', needs_review: '需要人工复核', completed: '已完成', cancelled: '已取消'
};
export const recoveryPhaseLabels: Record<string, string> = {
  prepared: '已准备', archived: '已归档', isolated: '已隔离', source_removed: '源文件已移除', control_db_updated: '控制面已更新', needs_review: '需要人工复核'
};
export const recoveryDispositionLabels: Record<string, string> = {
  not_started: '尚未开始 · 可重试', retryable: '可重新验证后重试', rollbackable: '可安全回滚', committed: '已提交',
  rolled_back: '已回滚', external_state_unknown: '外部状态未知', needs_review: '需要人工复核'
};
export const searchOriginLabels = { index: '索引命中', source: '原文命中', mixed: '索引 + 原文' };
export const graphKindLabels: Record<string, string> = {
  conversation: '逻辑对话', thread: '线程', rollout: 'rollout', file: '文件', sqlite_relation: 'SQLite 关系', sqlite_row: 'SQLite 行', index_entry: '索引条目'
};
export const graphCompletenessLabels: Record<string, string> = { complete: '关系完整', partial: '关系不完整', unknown: '关系未知' };

export function summarizeSearchOrigins(hits: SearchHit[]) {
  const origins = new Map<string, SearchMatchOrigin | 'mixed'>();
  for (const hit of hits) {
    if (!hit.conversation_id || !hit.match_origin) continue;
    const previous = origins.get(hit.conversation_id);
    origins.set(hit.conversation_id, previous && previous !== hit.match_origin ? 'mixed' : hit.match_origin);
  }
  return origins;
}

export function formatPath(value?: string, keep = 2) {
  const raw = (value || '').trim();
  if (!raw) return '未关联项目';
  const normalized = raw.replaceAll('\\', '/');
  const parts = normalized.split('/').filter(Boolean);
  if (parts.length <= keep + 1) return normalized;
  return `${parts.slice(0, 1).join('/')}/…/${parts.slice(-keep).join('/')}`;
}

export function compactID(value?: string, keep = 8) {
  const raw = (value || '').trim();
  if (!raw || raw.length <= keep * 2 + 1) return raw || '未知';
  return `${raw.slice(0, keep)}…${raw.slice(-keep)}`;
}

export function indexCoverageLabels(nodes: IndexContentNode[], selected: Set<string>, group = ''): string[] {
  return nodes.flatMap(node => {
    if (node.children?.length) return indexCoverageLabels(node.children, selected, node.label);
    if (!selected.has(node.id)) return [];
    return [node.id.includes('.') && group ? group + '／' + node.label : node.label];
  });
}

export function describeSearchCoverage({ available, index, content_tree }: SearchIndexCoverage) {
  if (index?.rebuild_required) return '索引范围待重建，仍可直接搜索原文。';
  if (!available || !index?.documents || (!index.indexed_files && !index.partial_files)) {
    return '当前工作区暂无可用索引，仍可直接搜索原文。';
  }
  let content = '默认内容';
  if (index.settings.content) {
    const labels = indexCoverageLabels(content_tree ?? [], new Set(index.settings.content));
    content = labels.slice(0, 3).join('、') || '自选内容';
    if (labels.length > 3) content += `等 ${labels.length} 项`;
  }
  const files = `覆盖 ${formatNumber(index.indexed_files)} / ${formatNumber(index.catalog_files)} 个会话文件`;
  const partial = index.partial_files ? `，另有 ${formatNumber(index.partial_files)} 个部分覆盖` : '';
  const range = index.settings.recent_context ? '\n普通内容仅加速最近约一个窗口，压缩摘要按所选范围加速。' : '';
  return `当前工作区已加速 · ${content}\n${files}${partial}${range}`;
}

export function summaryConfidenceLabel(value: string) { return value === 'high' ? '高' : value === 'medium' ? '中' : '低'; }
export function summaryTaskStatusLabel(value: string) { return value === 'queued' ? '排队中' : value === 'running' ? '生成中' : value === 'completed' ? '已完成' : value === 'cancelled' ? '已取消' : '失败'; }
export function summaryProviderLabel(value: string) { return value === 'openai-compatible' ? '云端兼容模型' : value === 'local-deterministic' ? '本地规则摘录' : value; }
export function projectStatusLabel(value: string) { return value === 'detected' ? '已检测' : value === 'truncated' ? '预算截断' : value === 'unavailable' ? '不可用' : value; }
export function projectConfidenceLabel(value: string) { return value === 'high' ? '高' : value === 'medium' ? '中' : value === 'low' ? '低' : value; }
export function projectLabel(path: string) { return path.replaceAll('\\', '/').split('/').filter(Boolean).slice(-2).join('/') || path; }

export function formatBytes(bytes: number) {
  if (bytes < 1024) return `${bytes} B`;
  if (bytes < 1024 * 1024) return `${(bytes / 1024).toFixed(1)} KB`;
  if (bytes < 1024 * 1024 * 1024) return `${(bytes / 1024 / 1024).toFixed(1)} MB`;
  return `${(bytes / 1024 / 1024 / 1024).toFixed(2)} GB`;
}
export function formatTokens(tokens: number) { return tokens ? new Intl.NumberFormat('zh-CN', { notation: 'compact', maximumFractionDigits: 1 }).format(tokens) : '—'; }
export function formatNumber(value: number) { return new Intl.NumberFormat('zh-CN').format(value); }
export function formatTime(value?: string) { return value ? new Date(value).toLocaleString('zh-CN') : '时间未知'; }
export function formatConversationDate(value?: string) {
  const date = new Date(value || '');
  if (Number.isNaN(date.getTime())) return '时间未知';
  const today = new Date();
  if (date.toDateString() === today.toDateString()) return date.toLocaleTimeString('zh-CN', { hour: '2-digit', minute: '2-digit' });
  return date.toLocaleDateString('zh-CN', { ...(date.getFullYear() !== today.getFullYear() ? { year: 'numeric' } : {}), month: 'numeric', day: 'numeric' });
}
export function graphNodeCounts(graph?: ConversationAssetGraph) {
  const counts = new Map<string, number>();
  for (const node of graph?.nodes ?? []) counts.set(node.kind, (counts.get(node.kind) ?? 0) + 1);
  return Object.entries(graphKindLabels).map(([kind, label]) => ({ kind, label, count: counts.get(kind) ?? 0 })).filter(item => item.count > 0);
}
export function graphNodeLabel(graph: ConversationAssetGraph | undefined, id: string) {
  const node = graph?.nodes.find(item => item.id === id);
  if (!node) return id;
  return node.relative_path || node.label || node.thread_id || node.row_key || node.id;
}
export function graphNodeDetail(node: AssetGraphNode) {
  const location = node.relative_path ? `${node.relative_path}${node.line ? `:${node.line}` : ''}` : '';
  const table = node.table ? `${node.table}${node.column ? `.${node.column}` : ''}` : '';
  return [location, table, node.thread_id, node.row_key ? `${node.row_key_kind || '行'}=${node.row_key}` : ''].filter(Boolean).join(' · ');
}
