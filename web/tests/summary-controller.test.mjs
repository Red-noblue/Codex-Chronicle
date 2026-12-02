// 中文说明：验证摘要控制器的提供方、单条与批量请求，以及工作区清理和过期响应保护。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root } from 'svelte/internal/client';

const source = await readFile(new URL('../src/sessions/summary-controller.svelte.ts', import.meta.url), 'utf8');
const transpiled = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const compiled = compileModule(transpiled, { generate: 'client', filename: 'summary-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')));
const { createSummaryController } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`);
const task = (extra = {}) => ({ id: 'task/1', status: 'completed', results: [{ conversation_id: 'c1', title: '摘要' }], requested: 1, completed: 1, failed: 0, ...extra });

test('单条摘要遵循提供方选择并忽略已切换会话的迟到结果', async () => {
  const calls = [];
  let selected = 'c1';
  const controller = createSummaryController(async url => {
    calls.push(String(url));
    return Response.json({ result: { conversation_id: 'c1', title: '摘要' } });
  });
  const dispose = effect_root(() => {});
  try {
    controller.setProviders(['local', 'cloud']);
    controller.state.summaryProviderID = 'cloud';
    await controller.loadConversationSummary('c1', () => selected);
    assert.equal(calls[0], '/api/v1/conversations/c1/summary?provider=cloud');
    assert.equal(controller.state.conversationSummary.title, '摘要');
    selected = 'c2';
    await controller.loadConversationSummary('c1', () => selected);
    assert.equal(controller.state.conversationSummary.title, '摘要');
    assert.equal(controller.state.summaryResults.c1.title, '摘要');
    let resolveLate;
    let lateSelected = 'c3';
    const lateController = createSummaryController(() => new Promise(resolve => resolveLate = resolve));
    const late = lateController.loadConversationSummary('c3', () => lateSelected);
    lateSelected = 'c4';
    resolveLate(Response.json({ result: { conversation_id: 'c3', title: '迟到摘要' } }));
    await late;
    assert.equal(lateController.state.conversationSummary, null);
    assert.deepEqual(lateController.state.summaryResults, {});
    controller.clearWorkspace();
    assert.deepEqual(controller.state.summaryResults, {});
    assert.equal(controller.state.summaryTask, null);
    assert.deepEqual(controller.state.summaryProviderIDs, ['local', 'cloud']);
  } finally { dispose(); }
});

test('批量摘要立即完成时缓存结果并显示完成状态，空选择不发请求', async () => {
  const calls = [];
  const controller = createSummaryController(async (url, init) => {
    calls.push({ url: String(url), init });
    return Response.json({ task: task() });
  });
  const dispose = effect_root(() => {});
  try {
    await controller.requestBatchSummary([], () => 'c1');
    assert.equal(controller.state.summaryMessage, '请先选择至少一个对话');
    assert.equal(calls.length, 0);
    controller.setProviders(['cloud']);
    await controller.requestBatchSummary(['c1'], () => 'c1');
    assert.equal(calls[0].url, '/api/v1/summaries');
    assert.deepEqual(JSON.parse(calls[0].init.body), { conversation_ids: ['c1'], provider_id: 'cloud', max_events: 8, max_chars: 1800 });
    assert.equal(controller.state.summaryResults.c1.title, '摘要');
    assert.equal(controller.state.conversationSummary.title, '摘要');
    assert.equal(controller.state.summaryMessage, '批量摘要已完成，结果仅保存在当前页面。');
    assert.equal(controller.state.summaryBatchLoading, false);
  } finally { dispose(); }
});

test('摘要接口错误保留中文错误信息并结束加载状态', async () => {
  const controller = createSummaryController(async () => Response.json({ error: '摘要服务暂不可用' }, { status: 503 }));
  const dispose = effect_root(() => {});
  try {
    await controller.loadConversationSummary('c1', () => 'c1');
    assert.equal(controller.state.summaryMessage, '摘要服务暂不可用');
    assert.equal(controller.state.summaryLoading, false);
  } finally { dispose(); }
});


test('批量结果返回时使用当前选中会话，不能使用请求开始时的旧选择', async () => {
  let resolveResponse; let selected = 'c1';
  const controller = createSummaryController(() => new Promise(resolve => { resolveResponse = resolve; }));
  const pending = controller.requestBatchSummary(['c1', 'c2'], () => selected);
  selected = 'c2';
  resolveResponse(Response.json({ task: task({ results: [{ conversation_id: 'c1', title: '旧选择' }, { conversation_id: 'c2', title: '当前选择' }] }) }));
  await pending;
  assert.equal(controller.state.conversationSummary?.conversation_id, 'c2');
});
