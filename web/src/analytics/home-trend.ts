// 中文说明：首页趋势图将最近 14 个 UTC 日期补齐，保持缺失日期为零并保留排序。
import type { DailyUsage } from './types';

export type HomeTrendPoint = DailyUsage & { label: string };

export function buildHomeTrend(daily: DailyUsage[], now = new Date()): HomeTrendPoint[] {
  const byDate = new Map(daily.map((point) => [point.date, point]));
  const today = new Date(now);
  today.setUTCHours(0, 0, 0, 0);
  return Array.from({ length: 14 }, (_, index) => {
    const date = new Date(today.getTime() - (13 - index) * 86_400_000).toISOString().slice(0, 10);
    const point = byDate.get(date);
    return { date, label: date.slice(5).replace('-', '/'), total_tokens: point?.total_tokens ?? 0, conversations: point?.conversations ?? 0, messages: point?.messages ?? 0, turns: point?.turns ?? 0 };
  });
}
