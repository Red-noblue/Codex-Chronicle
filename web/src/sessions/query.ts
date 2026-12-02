// 中文说明：把会话筛选状态转换为列表和正文搜索接口共用的 URL 查询参数。
import type { FilterSnapshot } from './view-state';

export function appendConversationFilters(query: URLSearchParams, filters: FilterSnapshot, prefix = '') {
  const values: Record<string, string> = {
    status: filters.status === '全部状态' ? '' : filters.status,
    q: filters.query,
    cwd: filters.cwd,
    model: filters.model,
    model_exact: filters.model.trim() && filters.modelExact ? 'true' : '',
    cwd_exact: filters.cwd.trim() && filters.cwdExact ? 'true' : '',
    from: filters.from,
    to: filters.to,
    min_tokens: filters.minTokens,
    max_tokens: filters.maxTokens,
    min_bytes: filters.minBytes,
    max_bytes: filters.maxBytes,
    has_diagnostics: filters.diagnostics,
    favorite: filters.favorite,
    tag: filters.tag
  };
  for (const [key, value] of Object.entries(values)) if (typeof value === 'string' && value.trim()) query.set(prefix + key, value.trim());
}
