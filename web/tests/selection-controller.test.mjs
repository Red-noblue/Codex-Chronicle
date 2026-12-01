// 中文说明：验证选择草稿按工作区隔离、已完成删除清理、最近预览恢复和原始 ID 复制。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root } from 'svelte/internal/client';

const base = new URL('../src/sessions/', import.meta.url);
const read = path => readFile(new URL(path, base), 'utf8');
const transpile = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const dataURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`;
const selectionSource = transpile(await read('selection.ts'));
const controllerSource = transpile((await read('selection-controller.svelte.ts')).replace('const state = $state({', 'const state = ({'))
  .replace(/from ['"]\.\/selection['"]/, `from ${JSON.stringify(dataURL(selectionSource))}`);
const compiled = compileModule(controllerSource, { generate: 'client', filename: 'selection-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')));
const { createSelectionController } = await import(dataURL(compiled));

class MemoryStorage {
  values = new Map();
  getItem(key) { return this.values.get(key) ?? null; }
  setItem(key, value) { this.values.set(key, value); }
  removeItem(key) { this.values.delete(key); }
}

const review = (root, ids = ['c1', 'c2']) => ({ selection_origin: 'saved', preview: { preview_id: 'preview-1', source_root: root, items: ids.map(conversation_id => ({ conversation_id, completed: false })) } });
const task = { id: 'exec-1', source_root: '/workspace', updated_at: '2026-12-01T00:00:00Z', strategy: { trash: true }, preview: { items: [{ conversation_id: 'c2', completed: true }] } };

test('选择草稿恢复时按工作区隔离并清除已完成删除项', () => {
  const storage = new MemoryStorage();
  storage.setItem('codex-chronicle.selection.v1:/workspace', JSON.stringify({ version: 1, root: '/workspace', ids: ['c1', 'c2'] }));
  const invalidations = [];
  const controller = createSelectionController(async () => { throw new Error('unused'); }, {
    sourceRoot: () => '/workspace', snapshotAt: () => '2026-11-30T00:00:00Z', presentIDs: () => [], executionTasks: () => [task],
    knownConversations: () => new Map(), batchPreview: () => null, clearExecutionResult() {},
    invalidateBatchPreview: () => invalidations.push('invalidated'), onRestoredBatchPreview() {}, storage: () => storage, copyText: async () => {}
  });
  const dispose = effect_root(() => {});
  try {
    controller.restore();
    assert.deepEqual([...controller.state.selectedConversationIDs], ['c1']);
    assert.equal(controller.state.selectionRoot, '/workspace');
    controller.toggle('c3', true);
    assert.deepEqual([...controller.state.selectedConversationIDs], ['c1', 'c3']);
    assert.equal(JSON.parse(storage.getItem('codex-chronicle.selection.v1:/workspace')).ids.includes('c3'), true);
    assert.equal(invalidations.length, 1);
    assert.deepEqual(controller.reconcileCompletedSelections(), new Set(['c2']));
  } finally { dispose(); }
});

test('最近只读预览恢复为草稿并要求重新生成，且复制逐项核对原始 ID', async () => {
  const storage = new MemoryStorage();
  const invalidations = [];
  const copied = [];
  const conversationMap = new Map([
    ['c1', { id: 'c1', source_id: 'source-1' }], ['c2', { id: 'c2', source_id: 'source-2' }]
  ]);
  const controller = createSelectionController(async path => {
    if (path === '/api/v1/operations/batch/preview/latest') return Response.json({ read_only: true, approval: 'required', ...review('/workspace') });
    throw new Error(`unexpected request ${path}`);
  }, {
    sourceRoot: () => '/workspace', snapshotAt: () => '', presentIDs: () => ['c1', 'c2'], executionTasks: () => [],
    knownConversations: () => conversationMap, batchPreview: () => null, clearExecutionResult() {},
    invalidateBatchPreview: () => invalidations.push('invalidated'), onRestoredBatchPreview: origin => controller.state && (controller.state.selectionCopyMessage = origin),
    storage: () => storage, copyText: async text => copied.push(text)
  });
  const dispose = effect_root(() => {});
  try {
    controller.restore();
    await controller.loadLatestBatchReview();
    assert.equal(controller.state.latestBatchReview.preview.preview_id, 'preview-1');
    controller.restoreLatestBatchSelection();
    assert.deepEqual([...controller.state.selectedConversationIDs], ['c1', 'c2']);
    assert.equal(controller.state.selectionCopyMessage, 'saved');
    assert.equal(invalidations.length, 1);
    await controller.copySelectedConversationIDs();
    assert.deepEqual(copied, ['source-1\nsource-2']);
    assert.match(controller.state.selectionCopyMessage, /已复制 2 个原始 conversation ID/);
  } finally { dispose(); }
});

test('无有效最近预览时不会恢复选择，剪贴板所需原始 ID 缺失时显示错误', async () => {
  const controller = createSelectionController(async () => Response.json({ read_only: false, approval: 'required', ...review('/workspace') }), {
    sourceRoot: () => '/workspace', snapshotAt: () => '', presentIDs: () => [], executionTasks: () => [],
    knownConversations: () => new Map([['c1', { id: 'c1' }]]), batchPreview: () => null, clearExecutionResult() {},
    invalidateBatchPreview() {}, onRestoredBatchPreview() {}, storage: () => new MemoryStorage(), copyText: async () => {}
  });
  const dispose = effect_root(() => {});
  try {
    controller.restore();
    await controller.loadLatestBatchReview();
    controller.restoreLatestBatchSelection();
    assert.deepEqual([...controller.state.selectedConversationIDs], []);
    controller.toggle('c1', true);
    await controller.copySelectedConversationIDs();
    assert.match(controller.state.selectionCopyMessage, /缺少原始 ID/);
    assert.equal(controller.state.selectionCopyLoading, false);
  } finally { dispose(); }
});


test('分页外历史删除仍清除旧选择，不能和隐藏列表所用的时间范围混淆', () => {
  const storage = new MemoryStorage();
  const controller = createSelectionController(async () => assert.fail('不应请求'), {
    sourceRoot: () => '/workspace', snapshotAt: () => '2026-12-02T00:00:00Z', presentIDs: () => [], executionTasks: () => [task],
    knownConversations: () => new Map(), batchPreview: () => null, clearExecutionResult() {}, invalidateBatchPreview() {}, onRestoredBatchPreview() {},
    storage: () => storage, copyText: async () => {}
  });
  controller.restore(); controller.toggle('c2', true);
  assert.deepEqual(controller.reconcileCompletedSelections(), new Set(['c2']));
  assert.deepEqual([...controller.state.selectedConversationIDs], []);
});
