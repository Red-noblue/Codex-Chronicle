// 中文说明：验证影响预览控制器保留请求载荷、错误处理和失效预览保护。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root } from 'svelte/internal/client';

const source = await readFile(new URL('../src/sessions/operation-preview-controller.svelte.ts', import.meta.url), 'utf8');
const transpiled = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const compiled = compileModule(transpiled, { generate: 'client', filename: 'operation-preview-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')))
  .replaceAll("'svelte'", JSON.stringify(import.meta.resolve('svelte')));
const { createOperationPreviewController } = await import(`data:text/javascript;base64,${Buffer.from(compiled).toString('base64')}`);
const operationOptions = { archive: true, archive_local: true, archive_remote: false, encrypted: false, trash: true, permanent_delete: false };
const makeOptions = (extra = {}) => ({
  selectedConversation: () => ({ id: 'c1' }), selectedConversationIDs: () => new Set(['c1', 'c2']),
  operationChosen: () => true, operationSelectionError: () => '', operationExecuting: () => false, batchOperationExecuting: () => false,
  operationConfirmationCode: () => '  5721  ', effectiveOperationOptions: () => operationOptions,
  setReviewPanelOpen() {}, setBatchPanelOpen() {}, loadLatestBatchReview: async () => {}, singleImpactPanel: () => undefined,
  batchImpactPanel: () => undefined, ...extra
});

test('单条和批量影响预览发送原确认数字与执行选项', async () => {
  const calls = [];
  const controller = createOperationPreviewController(async (url, init) => {
    calls.push({ url: String(url), body: JSON.parse(init.body) });
    return Response.json(String(url).includes('/batch/')
      ? { summary: { conversations: 2 }, items: [{ conversation_id: 'c1' }] }
      : { preview_id: 'p1', plan: { status: 'prepared' } });
  }, makeOptions());
  const dispose = effect_root(() => {});
  try {
    await controller.loadImpactPreview();
    await controller.loadBatchOperationPreview();
    assert.equal(calls[0].url, '/api/v1/operations/preview');
    assert.deepEqual(calls[0].body, { conversation_id: 'c1', confirmation_code: '5721', ...operationOptions });
    assert.equal(calls[1].url, '/api/v1/operations/batch/preview');
    assert.deepEqual(calls[1].body, { conversation_ids: ['c1', 'c2'], confirmation_code: '5721', ...operationOptions });
    assert.equal(controller.state.impactPreview.preview_id, 'p1');
    assert.equal(controller.state.batchOperationPreview.items.length, 1);
    assert.equal(controller.state.previewLoading, false);
    assert.equal(controller.state.batchOperationLoading, false);
  } finally { dispose(); }
});

test('预览失效后忽略迟到响应，空批量选择提示原有错误', async () => {
  let resolveResponse;
  const controller = createOperationPreviewController(() => new Promise(resolve => resolveResponse = resolve), makeOptions());
  const dispose = effect_root(() => {});
  try {
    const pending = controller.loadImpactPreview();
    controller.invalidateSingle();
    resolveResponse(Response.json({ preview_id: 'stale', plan: { status: 'prepared' } }));
    await pending;
    assert.equal(controller.state.impactPreview, null);
    assert.equal(controller.state.previewLoading, false);
  } finally { dispose(); }

  const empty = createOperationPreviewController(async () => { throw new Error('不应请求'); }, makeOptions({ selectedConversationIDs: () => new Set() }));
  const disposeEmpty = effect_root(() => {});
  try {
    await empty.loadBatchOperationPreview();
    assert.equal(empty.state.batchOperationMessage, '请先选择至少一个对话');
  } finally { disposeEmpty(); }
});

