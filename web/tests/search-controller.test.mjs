// 中文说明：验证搜索控制器的请求、流结果、错误状态与过期请求取消行为。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const base = new URL('../src/sessions/', import.meta.url);
const read = path => readFile(new URL(path, base), 'utf8');
const transpile = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const dataURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`;
const queryURL = dataURL(transpile(await read('query.ts')));
const searchStreamURL = dataURL(transpile(await read('search-stream.ts')));
const controllerSource = transpile((await read('search-controller.svelte.ts')).replace('const state = $state({', 'const state = ({'))
  .replace(/from ['"]\.\/query['"]/, `from ${JSON.stringify(queryURL)}`)
  .replace(/from ['"]\.\/search-stream['"]/, `from ${JSON.stringify(searchStreamURL)}`)
  .replace(/from ['"]\.\/selection['"]/, `from ${JSON.stringify(dataURL(transpile(await read('selection.ts'))))}`);
const { createSearchController } = await import(dataURL(controllerSource));

function searchResponse(events, status = 200, contentType = 'application/x-ndjson') {
  const encoder = new TextEncoder();
  const body = new ReadableStream({
    start(controller) {
      for (const event of events) controller.enqueue(encoder.encode(JSON.stringify(event) + '\n'));
      controller.close();
    }
  });
  return new Response(body, { status, headers: { 'Content-Type': contentType } });
}

function options(extra = {}) {
  return {
    sourceRoot: () => '/workspace',
    currentFilterSnapshot: () => ({ search: '', searchScope: '', status: '全部状态', query: '', cwd: '', model: '', modelExact: '', cwdExact: '', from: '', to: '', minTokens: '', maxTokens: '', minBytes: '', maxBytes: '', diagnostics: '', favorite: '', tag: '' }),
    searchScope: () => '', executionTasks: () => [], selectedConversationID: () => undefined,
    resetListScroll() {}, activateConversation() {}, setSessionPane() {}, ...extra
  };
}

test('正文搜索发送当前工作区筛选并累积进度、命中和结果', async () => {
  const calls = [];
  const controller = createSearchController(async (input, init) => {
    calls.push({ url: String(input), signal: init.signal });
    return searchResponse([
      { type: 'catalog', files_seen: 2 },
      { type: 'search', stage: 'index', files_done: 1, files_total: 2, hits: [{ conversation_id: 'c1', relative_path: 'a.jsonl', start: 0 }], items: [{ id: 'c1' }] },
      { type: 'done', candidate_limit_reached: true }
    ]);
  }, options({ searchScope: () => 'indexed', currentFilterSnapshot: () => ({ ...options().currentFilterSnapshot(), query: 'model name' }) }));

  await controller.runSearch('  find me  ', false);
  assert.equal(calls.length, 1);
  const url = new URL(calls[0].url, 'http://localhost');
  assert.equal(url.pathname, '/api/v1/search');
  assert.equal(url.searchParams.get('q'), 'find me');
  assert.equal(url.searchParams.get('scope'), 'indexed');
  assert.equal(url.searchParams.get('conversation_q'), 'model name');
  assert.equal(calls[0].signal.aborted, false);
  assert.equal(controller.state.searchExecutedQuery, 'find me');
  assert.deepEqual(controller.state.searchHits.map(hit => hit.conversation_id), ['c1']);
  assert.deepEqual(controller.state.searchItems.map(item => item.id), ['c1']);
  assert.equal(controller.state.searchFilesDone, 1);
  assert.equal(controller.state.searchFilesTotal, 2);
  assert.equal(controller.state.searchLimited, true);
  assert.equal(controller.state.searchCompleted, true);
  assert.equal(controller.state.searching, false);
});

test('无效响应和错误事件显示搜索失败，且搜索结束后清除忙碌状态', async () => {
  for (const scenario of [
    { response: searchResponse([], 503), expected: '搜索失败（HTTP 503）' },
    { response: searchResponse([], 200, 'application/json'), expected: '当前后端不支持搜索进度，请更新后端后重试。' },
    { response: searchResponse([{ type: 'error', error: '索引读取失败' }]), expected: '索引读取失败' }
  ]) {
    const controller = createSearchController(async () => scenario.response, options());
    await controller.runSearch('query', false);
    assert.equal(controller.state.searchMessage, scenario.expected);
    assert.equal(controller.state.searching, false);
  }
});

test('停止中的迟到响应不能重新写入搜索结果或覆盖结束状态', async () => {
  let resolveRequest;
  const request = new Promise(resolve => resolveRequest = resolve);
  const controller = createSearchController(() => request, options());
  const pending = controller.runSearch('query', false);
  controller.stopSearch();
  resolveRequest(searchResponse([{ type: 'search', hits: [{ conversation_id: 'late' }], items: [{ id: 'late' }] }, { type: 'done' }]));
  await pending;
  assert.equal(controller.state.searching, false);
  assert.deepEqual(controller.state.searchHits, []);
  assert.deepEqual(controller.state.searchItems, []);
});

