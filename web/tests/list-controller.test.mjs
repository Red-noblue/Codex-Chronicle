// 中文说明：验证会话列表控制器的分页、筛选参数、工作区失效保护和加载状态。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const base = new URL('../src/sessions/', import.meta.url);
const read = path => readFile(new URL(path, base), 'utf8');
const transpile = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const dataURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`;
const queryURL = dataURL(transpile(await read('query.ts')));
const controllerSource = transpile((await read('list-controller.svelte.ts')).replace('const state = $state({', 'const state = ({'))
  .replace(/from ['"]\.\/query['"]/, `from ${JSON.stringify(queryURL)}`);
const { createConversationListController } = await import(dataURL(controllerSource));

const filters = () => ({ search: '', searchScope: '', status: 'stable', query: 'title', cwd: '', model: '', modelExact: '', cwdExact: '', from: '', to: '', minTokens: '', maxTokens: '', minBytes: '', maxBytes: '', diagnostics: '', favorite: '', tag: '' });
const page = (items, total, generated_at = 'snapshot-1') => new Response(JSON.stringify({ items, total, generated_at }), { status: 200 });

test('列表分页复用筛选参数、合并快照，并只在重置后恢复选中会话', async () => {
  const calls = [];
  const hooks = [];
  let data = { conversations: [{ id: 'old' }], conversation_total: 1 };
  const responses = [page([{ id: 'c1' }], 3), page([{ id: 'c2' }], 3, 'snapshot-2')];
  const controller = createConversationListController(async url => {
    calls.push(String(url));
    return responses.shift();
  }, {
    sourceRoot: () => '/workspace', activeWorkspace: () => 'sessions', routeConversationID: () => 'c1', searchExecutedQuery: () => '',
    currentFilterSnapshot: filters, report: () => data, setReport: value => { data = value; },
    restoreConversationSelection: () => hooks.push('selection'), invalidateOperationPreview: () => hooks.push('invalidate'),
    resetListScroll: () => hooks.push('scroll'), resetBatchOperationPreview: () => hooks.push('batch'),
    reconcileRemovedConversationRows: () => hooks.push('reconcile'), restoreAfterListLoad: async (items, id) => hooks.push(['restore', items.map(item => item.id), id]),
    setErrorMessage: message => hooks.push(['error', message])
  });

  await controller.loadConversations();
  await controller.loadMoreConversations();
  assert.equal(new URL(calls[0], 'http://localhost').searchParams.get('offset'), '0');
  assert.equal(new URL(calls[0], 'http://localhost').searchParams.get('status'), 'stable');
  assert.equal(new URL(calls[0], 'http://localhost').searchParams.get('q'), 'title');
  assert.equal(new URL(calls[1], 'http://localhost').searchParams.get('offset'), '1');
  assert.deepEqual(data.conversations.map(item => item.id), ['c1', 'c2']);
  assert.equal(controller.state.conversationTotal, 3);
  assert.equal(controller.state.conversationOffset, 2);
  assert.equal(controller.state.conversationSnapshotAt, 'snapshot-2');
  assert.deepEqual(hooks.filter(item => Array.isArray(item) && item[0] === 'restore'), [['restore', ['c1'], 'c1']]);
  assert.equal(hooks.filter(item => item === 'invalidate').length, 1);
  assert.equal(hooks.filter(item => item === 'batch').length, 1);
  assert.equal(controller.state.conversationsLoading, false);
  assert.equal(controller.state.conversationsLoadingMore, false);
});

test('工作区切换后丢弃迟到列表响应，并在错误时结束加载', async () => {
  let root = '/first';
  let resolveRequest;
  const staleResponse = new Promise(resolve => resolveRequest = resolve);
  const data = { conversations: [], conversation_total: 0 };
  const errors = [];
  const make = request => createConversationListController(request, {
    sourceRoot: () => root, activeWorkspace: () => 'sessions', routeConversationID: () => '', searchExecutedQuery: () => '',
    currentFilterSnapshot: filters, report: () => data, setReport() {}, restoreConversationSelection() {}, invalidateOperationPreview() {},
    resetListScroll() {}, resetBatchOperationPreview() {}, reconcileRemovedConversationRows() {}, restoreAfterListLoad: async () => {},
    setErrorMessage: message => errors.push(message)
  });
  const stale = make(() => staleResponse);
  const pending = stale.loadConversations();
  root = '/second';
  resolveRequest(page([{ id: 'late' }], 1));
  await pending;
  assert.deepEqual(stale.state.conversationOffset, 0);
  assert.deepEqual(data.conversations, []);
  assert.equal(stale.state.conversationsLoading, false);

  const failed = make(async () => new Response('{}', { status: 503 }));
  await failed.loadConversations();
  assert.deepEqual(errors, ['读取对话列表失败（HTTP 503）']);
  assert.equal(failed.state.conversationsLoading, false);
});

