// 中文说明：测试从 reader 事件生成 Markdown、技术证据筛选和自包含 HTML 文档的纯逻辑。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/export.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { buildConversationMarkdown, filterExportEvents, readerPageHasMore, wrapStandaloneExportHTML } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
const events = [
  { role: 'user', kind: 'message', text: '用户问题', timestamp: '2026-11-01T00:00:00Z', relative_path: 'rollout.jsonl', line: 2 },
  { role: 'assistant', kind: 'message', text: '助手回答' },
  { role: 'tool', kind: 'tool_call', text: '工具输出' },
  { role: 'developer', kind: 'injected_context', text: '内部上下文' }
];

test('默认导出只包含用户和助手事件', () => {
  assert.deepEqual(filterExportEvents(events, false).map(event => event.text), ['用户问题', '助手回答']);
  const markdown = buildConversationMarkdown([{ id: 'fixture-id', title: '测试会话', events }], false);
  assert.match(markdown, /# 测试会话/);
  assert.match(markdown, /会话 ID：`fixture-id`/);
  assert.match(markdown, /用户问题/);
  assert.match(markdown, /助手回答/);
  assert.doesNotMatch(markdown, /工具输出|内部上下文/);
});

test('含技术证据模式保留 reader 事件和定位字段', () => {
  const markdown = buildConversationMarkdown([{ id: 'fixture-id', title: '测试会话', events }], true);
  assert.match(markdown, /技术证据 · tool_call/);
  assert.match(markdown, /工具输出/);
  assert.match(markdown, /rollout\.jsonl:2/);
});

test('离线 HTML 包含内嵌样式、中文主题控制且转义文档标题', () => {
  const html = wrapStandaloneExportHTML('<会话 & 证据>', '<p>内容</p>', 'body{color:red}');
  assert.match(html, /<meta charset="utf-8">/);
  assert.match(html, /body\{color:red\}/);
  assert.match(html, /切换明暗主题/);
  assert.match(html, /&lt;会话 &amp; 证据&gt;/);
  assert.doesNotMatch(html, /<script[^>]*>[^<]*https?:/);
});

test('reader 的最终空页即使携带游标也必须停止分页', () => {
  assert.equal(readerPageHasMore({ has_more: false, next_cursor: 'final-cursor' }), false);
  assert.equal(readerPageHasMore({ has_more: true, next_cursor: 'next-cursor' }), true);
  assert.equal(readerPageHasMore({ has_more: true, next_cursor: '' }), false);
});
