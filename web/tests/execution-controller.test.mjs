// 中文说明：验证执行确认、丢失响应后的任务核对、并发轮询与工作区切换保护，不执行真实写入。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';

const dataURL = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`;
const transpile = code => ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const families = dataURL(transpile(await readFile(new URL('../src/sessions/families.ts', import.meta.url), 'utf8')));
const source = transpile(await readFile(new URL('../src/sessions/execution-controller.svelte.ts', import.meta.url), 'utf8'));
const compiled = compileModule(source, { generate: 'client', filename: 'execution-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')))
  .replaceAll("'./families'", JSON.stringify(families));
const { createExecutionController } = await import(dataURL(compiled));
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };

function fixture(request, overrides = {}) {
  const previews = { state: { impactPreview: { preview_id: 'p1', source_root: '/fixture', items: [] }, batchOperationPreview: null, operationMessage: '', batchOperationMessage: '' } };
  const selection = { state: { selectedConversationIDs: new Set(['c1']) }, pruneLatestBatchSelection() {} };
  const options = {
    workspace: () => ({ id: 'w1', root: '/fixture' }), selectedConversation: () => ({ id: 'c1', source_id: 'raw-1', title: '示例' }),
    singleReady: () => true, batchReady: () => true, archivePassword: () => 'fixture-only', activeWrite: () => null,
    effectiveOperationOptions: () => ({ archive: true, encrypted: true, trash: true, permanent_delete: false }), checkDestinations: async () => true,
    previews, selection, reconcileSelection() {}, setBatchPanelOpen() {}, refreshInventory: async () => {}, loadRecoveryItems: async () => {}, ...overrides
  };
  return { controller: createExecutionController(request, options), options, previews };
}

test('预览通过目的地检查后仅请求数字确认，取消会清空敏感状态', async () => {
  const calls = [];
  const { controller } = fixture(async (url, init) => { calls.push([url, JSON.parse(init.body)]); return Response.json({ confirmation_id: 'confirm', task_id: 'e1' }); });
  await controller.beginExecutionConfirmation('single');
  assert.deepEqual(calls, [['/api/v1/operations/confirmations', { preview_id: 'p1' }]]);
  assert.equal(controller.state.executionOpen, true);
  assert.deepEqual(controller.state.executionTargets.map(item => item.id), ['raw-1']);
  controller.cancelExecutionConfirmation();
  assert.equal(controller.state.executionPassword, '');
  assert.equal(controller.state.executionChallenge, null);
  assert.equal(controller.state.executionPreviewID, '');
});

test('目的地检查未通过或检查中预览已变化时不申请确认', async () => {
  const { controller, previews, options } = fixture(async () => assert.fail('不应发送确认或执行请求'));
  options.checkDestinations = async () => false;
  await controller.beginExecutionConfirmation('single');
  assert.equal(controller.state.executionOpen, false);
  options.checkDestinations = async () => { previews.state.impactPreview = { preview_id: 'changed' }; return true; };
  await controller.beginExecutionConfirmation('single');
  assert.equal(controller.state.executionChallenge, null);
});

test('提交响应丢失时先核对持久化任务并关闭确认，不重发执行请求', async () => {
  const calls = [];
  const task = { id: 'e1', preview_id: 'p1', state: 'stopped', source_root: '/fixture', strategy: { trash: true }, preview: { items: [] } };
  const { controller } = fixture(async (url, init) => {
    calls.push([url, init?.body && JSON.parse(init.body)]);
    if (url.endsWith('/confirmations')) return Response.json({ confirmation_id: 'confirm', task_id: 'e1' });
    if (init?.method === 'POST') throw new Error('响应中断');
    return Response.json({ items: [task] });
  });
  await controller.beginExecutionConfirmation('single');
  await controller.submitExecutionConfirmation({ code: '123', additionalCode: '456' });
  assert.equal(calls.filter(([url]) => url === '/api/v1/operations/executions').length, 1);
  assert.equal(calls.at(-1)[0], '/api/v1/operations/executions?view=progress');
  assert.deepEqual(calls[1][1], { confirmation_id: 'confirm', confirmation_code: '123', additional_code: '456', archive_password: 'fixture-only' });
  assert.equal(controller.state.executionOpen, false);
  assert.equal(controller.state.executionTasks[0].id, 'e1');
  assert.equal(controller.state.executionBusy, false);
});

test('轮询去重且重置工作区后迟到的任务结果不能回填', async () => {
  const response = deferred(); let calls = 0;
  const { controller } = fixture(async () => { calls += 1; return response.promise; });
  const first = controller.loadExecutionTasks();
  await controller.loadExecutionTasks();
  assert.equal(calls, 1);
  controller.resetWorkspace();
  response.resolve(Response.json({ items: [{ id: 'late', state: 'stopped' }] }));
  await first;
  assert.deepEqual(Array.from(controller.state.executionTasks), []);
  assert.equal(controller.state.executionPolling, false);
});
