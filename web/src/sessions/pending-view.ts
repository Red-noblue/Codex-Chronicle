// 中文说明：集中待处理意图的过期判断、下一步提示和可分享队列地址生成。
export type PendingViewTab = 'conversations' | 'operations' | 'recovery';

export type PendingViewOperation = {
  state: string;
  expires_at?: string;
};

export function pendingViewSearch(tab: PendingViewTab, query: string, filter: string) {
  const params = new URLSearchParams();
  if (tab !== 'conversations') params.set('queue', tab);
  if (query) params.set('q', query);
  if (filter) params.set('state', filter);
  const value = params.toString();
  return value ? `?${value}` : '';
}

export function pendingExpired(operation: PendingViewOperation, now = Date.now()) {
  return Boolean(operation.expires_at && new Date(operation.expires_at).getTime() < now);
}

export function pendingNextStep(operation: PendingViewOperation, now = Date.now()) {
  if (['completed', 'cancelled'].includes(operation.state)) return '已结束，仅保留记录';
  if (pendingExpired(operation, now)) return '意图已过期，请重新检查会话后创建';
  if (operation.state === 'waiting_for_idle') return '等待活动写入结束，再手动探测';
  if (operation.state === 'idle_detected') return '可重新生成影响预览';
  if (operation.state === 'confirmation_required') return '检查最新预览后，再次确认';
  if (operation.state === 'ready_for_fixture_execution') return '已确认，仅限测试副本；尚未执行';
  if (operation.state === 'revalidation_failed') return '资产发生变化，需要重新探测';
  return '查看阻塞原因与资产证据';
}
