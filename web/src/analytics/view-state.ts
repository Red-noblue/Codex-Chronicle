// 中文说明：解析可恢复的统计网址，并按 UTC 补齐时间轴；长跨度自动聚合，避免生成无限量图形节点。
import type { AnalyticsView, AnalyticsSelection, DailyUsage, TrendBucket } from './types';
const day = 86_400_000;
const stamp = (date: string) => Date.parse(`${date}T00:00:00Z`);
const iso = (value: number) => new Date(value).toISOString().slice(0, 10);

export function validDate(value: string): boolean {
  return /^\d{4}-\d{2}-\d{2}$/.test(value) && Number.isFinite(stamp(value)) && iso(stamp(value)) === value;
}

export function parseAnalyticsView(search: string): AnalyticsView {
  const params = new URLSearchParams(search);
  const range = params.get('range') || '30d';
  const metric = params.get('metric') || 'total_tokens';
  return {
    range: ['7d', '30d', '90d', 'all', 'custom'].includes(range) ? range as AnalyticsView['range'] : '30d',
    metric: ['total_tokens', 'conversations', 'messages'].includes(metric) ? metric as AnalyticsView['metric'] : 'total_tokens',
    from: validDate(params.get('from') || '') ? params.get('from')! : '',
    to: validDate(params.get('to') || '') ? params.get('to')! : '',
    model: params.get('model')?.trim() || '',
    project: params.get('project')?.trim() || ''
  };
}

export function analyticsViewSearch(view: AnalyticsView, workspaceID = ''): string {
  const params = new URLSearchParams();
  if (workspaceID) params.set('workspace', workspaceID);
  if (view.range !== '30d') params.set('range', view.range);
  if (view.metric !== 'total_tokens') params.set('metric', view.metric);
  if (view.range === 'custom') {
    if (view.from) params.set('from', view.from);
    if (view.to) params.set('to', view.to);
  }
  if (view.model) params.set('model', view.model);
  if (view.project) params.set('project', view.project);
  return params.size ? `?${params}` : '';
}

export function analyticsSelection(view: AnalyticsView, now = new Date()): AnalyticsSelection {
  let from = '', to = '';
  if (view.range === 'custom') {
    from = view.from;
    to = view.to;
  } else if (view.range !== 'all') {
    const today = stamp(now.toISOString().slice(0, 10));
    to = iso(today);
    from = iso(today - (Number.parseInt(view.range) - 1) * day);
  }
  return { from, to, model: view.model, project: view.project };
}

export function analyticsAPIQuery(selection: AnalyticsSelection): string {
  const params = new URLSearchParams();
  if (selection.from) params.set('from', selection.from);
  if (selection.to) params.set('to', selection.to);
  if (selection.model) { params.set('model', selection.model); params.set('model_exact', 'true'); }
  if (selection.project) { params.set('cwd', selection.project); params.set('cwd_exact', 'true'); }
  return params.size ? `?${params}` : '';
}

export function buildTimeline(daily: DailyUsage[], selection: Pick<AnalyticsSelection, 'from' | 'to'>): TrendBucket[] {
  const known = daily.filter(point => validDate(point.date)).slice().sort((a, b) => a.date.localeCompare(b.date));
  const first = selection.from || known[0]?.date;
  const last = selection.to || known[known.length - 1]?.date;
  if (!first || !last || !validDate(first) || !validDate(last) || first > last) return [];
  const start = stamp(first), end = stamp(last);
  const days = Math.round((end - start) / day) + 1;
  const unit = days <= 60 ? 'day' : days <= 366 ? 'week' : 'month';
  const months = (new Date(end).getUTCFullYear() - new Date(start).getUTCFullYear()) * 12 + new Date(end).getUTCMonth() - new Date(start).getUTCMonth() + 1;
  const step = unit === 'month' ? Math.max(1, Math.ceil(months / 60)) : 1;
  const buckets: TrendBucket[] = [];
  let cursor = start;
  while (cursor <= end) {
    const date = new Date(cursor);
    let next = cursor + day;
    if (unit === 'week') next = cursor + (8 - (date.getUTCDay() || 7)) * day;
    if (unit === 'month') { date.setUTCDate(1); date.setUTCMonth(date.getUTCMonth() + step); next = date.getTime(); }
    const last = Math.min(end, next - day);
    buckets.push({ from: iso(cursor), to: iso(last), days: Math.round((last - cursor) / day) + 1, unit, step, total_tokens: 0, conversations: 0, messages: 0, turns: 0 });
    cursor = last + day;
  }
  let index = 0;
  for (const point of known) {
    if (point.date < first || point.date > last) continue;
    while (index < buckets.length - 1 && point.date > buckets[index].to) index += 1;
    const bucket = buckets[index];
    bucket.total_tokens += point.total_tokens;
    bucket.conversations += point.conversations;
    bucket.messages += point.messages;
    bucket.turns += point.turns;
  }
  return buckets;
}

// 中文说明：纵轴从零开始，选择整洁的整数刻度；零值或缺失数据不伪造非零柱高。
export function chartScale(peak: number): { max: number; ticks: number[] } {
  const value = Number.isFinite(peak) ? Math.max(1, peak) : 1;
  const raw = value / 4, power = 10 ** Math.floor(Math.log10(raw));
  const ratio = raw / power;
  const step = Math.max(1, (ratio <= 1 ? 1 : ratio <= 2 ? 2 : ratio <= 5 ? 5 : 10) * power);
  return { max: step * 4, ticks: [0, 1, 2, 3, 4].map(index => index * step) };
}
