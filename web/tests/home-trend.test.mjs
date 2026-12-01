// 中文说明：首页趋势统计保持 UTC 连续日期、补零及每日原始指标。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/analytics/home-trend.ts', import.meta.url), 'utf8');
const output = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const { buildHomeTrend } = await import(`data:text/javascript;base64,${Buffer.from(output).toString('base64')}`);

test('补齐最近 14 个 UTC 日期，缺失日期为零且每天保持原始指标', () => {
  const points = buildHomeTrend([
    { date: '2026-11-30', conversations: 2, messages: 7, turns: 3, total_tokens: 120 },
    { date: '2026-11-17', conversations: 1, messages: 2, turns: 1, total_tokens: 45 },
    { date: '2026-11-16', conversations: 9, messages: 9, turns: 9, total_tokens: 9_999 }
  ], new Date('2026-11-30T23:00:00Z'));

  assert.equal(points.length, 14);
  assert.equal(points[0].date, '2026-11-17');
  assert.equal(points.at(-1).date, '2026-11-30');
  assert.deepEqual(points[0], { date: '2026-11-17', label: '11/17', conversations: 1, messages: 2, turns: 1, total_tokens: 45 });
  assert.deepEqual(points[1], { date: '2026-11-18', label: '11/18', conversations: 0, messages: 0, turns: 0, total_tokens: 0 });
  assert.equal(points.at(-1).total_tokens, 120);
  assert.equal(points.some((point) => point.date === '2026-11-16'), false);
});

test('按 UTC 今天取边界，不受本地时区偏移影响', () => {
  const points = buildHomeTrend([], new Date('2026-12-01T00:30:00+09:00'));
  assert.equal(points.at(-1).date, '2026-11-30');
  assert.equal(points[0].date, '2026-11-17');
});
