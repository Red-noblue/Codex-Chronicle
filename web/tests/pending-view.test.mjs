// 中文说明：验证待处理意图过期判断、状态提示和队列链接编码。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/pending-view.ts', import.meta.url), 'utf8');
const output = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const { pendingExpired, pendingNextStep, pendingViewSearch } = await import(`data:text/javascript;base64,${Buffer.from(output).toString('base64')}`);

 test('过期判断保留严格时间边界，缺失或无效日期仍按未过期处理', () => {
  const now = Date.parse('2026-11-30T12:00:00Z');
  for (const scenario of [
    { expires_at: undefined, expected: false },
    { expires_at: 'invalid', expected: false },
    { expires_at: '2026-11-30T11:59:59Z', expected: true },
    { expires_at: '2026-11-30T12:00:00Z', expected: false },
    { expires_at: '2026-11-30T12:00:01Z', expected: false }
  ]) assert.equal(pendingExpired(scenario, now), scenario.expected);
});

test('下一步提示覆盖终态、过期和每个待处理阶段', () => {
  const now = Date.parse('2026-11-30T12:00:00Z');
  for (const [state, expected] of [
    ['completed', '已结束，仅保留记录'], ['cancelled', '已结束，仅保留记录'],
    ['waiting_for_idle', '等待活动写入结束，再手动探测'], ['idle_detected', '可重新生成影响预览'],
    ['confirmation_required', '检查最新预览后，再次确认'], ['ready_for_fixture_execution', '已确认，仅限测试副本；尚未执行'],
    ['revalidation_failed', '资产发生变化，需要重新探测'], ['needs_review', '查看阻塞原因与资产证据']
  ]) assert.equal(pendingNextStep({ state }, now), expected);
  assert.equal(pendingNextStep({ state: 'waiting_for_idle', expires_at: '2026-11-30T11:00:00Z' }, now), '意图已过期，请重新检查会话后创建');
});

test('队列 URL 只包含非默认队列和已填写的筛选，并正确编码', () => {
  assert.equal(pendingViewSearch('conversations', '', ''), '');
  assert.equal(pendingViewSearch('operations', 'alpha beta', 'needs_review'), '?queue=operations&q=alpha+beta&state=needs_review');
  assert.equal(pendingViewSearch('recovery', '中文/归档', ''), '?queue=recovery&q=%E4%B8%AD%E6%96%87%2F%E5%BD%92%E6%A1%A3');
});
