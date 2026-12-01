// 中文说明：验证对话事件分页、错误提示和会话切换后的过期响应丢弃。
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
const apiURL = dataURL(transpile(await read('api.ts')));
const controllerSource = transpile((await read('events-controller.svelte.ts')).replace('const state = $state({', 'const state = ({'))
  .replace(/from ['"]\.\/api['"]/, `from ${JSON.stringify(apiURL)}`);
const compiled = compileModule(controllerSource, { generate: 'client', filename: 'events-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')));
const { createEventsController } = await import(dataURL(compiled));

test('按会话读取事件，追加下一页并保留总数', async () => {
  const calls = [];
  let current = 'c1';
  const controller = createEventsController(async url => {
    calls.push(String(url));
    return Response.json(calls.length === 1 ? { items: [{ id: 'e1' }], total: 2 } : { items: [{ id: 'e2' }], total: 2 });
  }, { conversationID: () => current, setErrorMessage: message => assert.fail(message) });
  const dispose = effect_root(() => {});
  try {
    await controller.loadEvents();
    await controller.loadMoreEvents();
    assert.equal(calls[0], '/api/v1/conversations/c1/events?offset=0&limit=80');
    assert.equal(calls[1], '/api/v1/conversations/c1/events?offset=1&limit=80');
    assert.deepEqual(controller.state.events.map(item => item.id), ['e1', 'e2']);
    assert.equal(controller.state.eventTotal, 2);
    assert.equal(controller.state.eventOffset, 2);
    assert.equal(controller.state.eventsLoadingMore, false);
  } finally { dispose(); }
});

test('切换会话后忽略迟到事件，并把当前接口错误写回提示', async () => {
  let current = 'c1';
  let resolveRequest;
  const pendingResponse = new Promise(resolve => resolveRequest = resolve);
  const errors = [];
  const controller = createEventsController(() => pendingResponse, { conversationID: () => current, setErrorMessage: message => errors.push(message) });
  const dispose = effect_root(() => {});
  try {
    const pending = controller.loadEvents();
    current = 'c2';
    resolveRequest(Response.json({ items: [{ id: 'late' }], total: 1 }));
    await pending;
    assert.deepEqual(controller.state.events, []);
    assert.equal(controller.state.eventsLoading, false);

    const failed = createEventsController(async () => Response.json({}, { status: 500 }), { conversationID: () => current, setErrorMessage: message => errors.push(message) });
    await failed.loadEvents();
    assert.deepEqual(errors, ['事件读取失败']);
  } finally { dispose(); }
});

