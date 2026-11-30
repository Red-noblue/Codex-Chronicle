// 中文说明：验证复制工作区链接、订阅认证、并发通知补拉及停止后不再刷新旧页面。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/workspace-sync.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { workspaceURL, globalAPI, watchWorkspace, verifyWorkspaceResponse } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
const flush = () => new Promise(resolve => setImmediate(resolve));
const snapshot = (revision = 1, workspace = 'A') => ({ workspace_id: workspace, server_epoch: 'boot-1', revision, write_generation: 0, active_operation: null, recovery_required: false });

function environment(t) {
  const previous = Object.fromEntries(['window', 'document', 'location', 'WebSocket'].map(key => [key, globalThis[key]]));
  const sockets = [];
  globalThis.window = new EventTarget();
  globalThis.document = Object.assign(new EventTarget(), { visibilityState: 'visible' });
  globalThis.location = new URL('http://127.0.0.1:8787/sessions?workspace=A');
  globalThis.WebSocket = class {
    sent = [];
    constructor(url) { this.url = url; sockets.push(this); }
    send(payload) { this.sent.push(JSON.parse(payload)); }
    close() { this.onclose?.(); }
    message(payload) { this.onmessage?.({ data: JSON.stringify(payload) }); }
  };
  t.after(() => { sockets.stop?.(); for (const [key, value] of Object.entries(previous)) { if (value === undefined) delete globalThis[key]; else globalThis[key] = value; } });
  return sockets;
}

test('工作区链接保留阅读定位、筛选及片段，源 ID 只出现一次', () => {
  const url = new URL(workspaceURL('http://localhost/sessions/id?q=hello&read_start=7&workspace=A#message', 'B'), 'http://localhost');
  assert.equal(url.pathname, '/sessions/id');
  assert.equal(url.searchParams.get('workspace'), 'B');
  assert.equal(url.searchParams.get('read_start'), '7');
  assert.equal(url.searchParams.get('q'), 'hello');
  assert.equal(url.hash, '#message');
  assert.equal(url.searchParams.getAll('workspace').length, 1);
});

test('认证更新和注册表全局共享，会话、恢复与索引始终携带工作区', () => {
  for (const path of ['/api/v1/auth/login', '/api/v1/update/status', '/api/v1/desktop/path-picker', '/api/v1/workspaces', '/api/v1/github/settings']) assert.equal(globalAPI(path), true, path);
  for (const path of ['/api/v1/conversations', '/api/v1/view-state', '/api/v1/search-index', '/api/v1/archives/local/restore/execute', '/api/v1/operations/executions']) assert.equal(globalAPI(path), false, path);
});

test('令牌通过首帧发送，URL 不含令牌；订阅就绪后核对快照', async t => {
  const sockets = environment(t);
  const states = [];
  const statuses = [];
  let requests = 0;
  const stop = watchWorkspace({ workspace: 'A', token: () => 'synthetic-token', request: async () => { requests++; return Response.json(snapshot(requests)); }, onState: async state => { states.push(state); }, onStatus: status => statuses.push(status) });
  sockets.stop = stop;
  sockets[0].onopen();
  assert.equal(sockets[0].url, 'ws://127.0.0.1:8787/api/v1/events');
  assert.deepEqual(sockets[0].sent, [{ token: 'synthetic-token', workspace_id: 'A' }]);
  await flush();
  sockets[0].message({ type: 'ready' });
  await flush();
  assert.ok(requests >= 2);
  assert.ok(states.length >= 2);
  assert.ok(statuses.includes('connected'));
});

test('快照读取过程中收到通知会补拉，不丢失初始化窗口内的变化', async t => {
  const sockets = environment(t);
  let finish;
  let requests = 0;
  const states = [];
  const stop = watchWorkspace({ workspace: 'A', token: () => '', request: async () => { if (++requests === 1) await new Promise(resolve => { finish = resolve; }); return Response.json(snapshot(requests)); }, onState: async state => { states.push(state); }, onStatus: () => {} });
  sockets.stop = stop;
  sockets[0].message({ type: 'ready' });
  sockets[0].message({ type: 'tasks_changed' });
  finish();
  await flush(); await flush();
  assert.equal(requests, 2);
  assert.equal(states.at(-1).revision, 2);
});

test('停止后晚到的快照不能更新页面，且不会重连', async t => {
  const sockets = environment(t);
  let finish;
  const states = [];
  const stop = watchWorkspace({ workspace: 'A', token: () => '', request: async () => { await new Promise(resolve => { finish = resolve; }); return Response.json(snapshot()); }, onState: async state => { states.push(state); }, onStatus: () => {} });
  sockets.stop = stop;
  stop(); finish(); await flush();
  assert.deepEqual(states, []);
  assert.equal(sockets.length, 1);
});

test('拒绝认证和错误工作区的快照，不能把别的数据源显示在当前页', async t => {
  const sockets = environment(t);
  const states = [];
  const statuses = [];
  let response = new Response('{}', { status: 401 });
  const stop = watchWorkspace({ workspace: 'A', token: () => '', request: async () => response.clone(), onState: async state => { states.push(state); }, onStatus: status => statuses.push(status) });
  sockets.stop = stop;
  await flush();
  assert.ok(statuses.includes('unauthorized'));
  response = Response.json(snapshot(2, 'B'));
  window.dispatchEvent(new Event('focus'));
  await flush();
  assert.deepEqual(states, []);
});

test('注册表变化通知刷新工作区管理信息，不改变页面正在使用的数据源', async t => {
  const sockets = environment(t);
  let changed = 0;
  window.addEventListener('chronicle-workspaces-changed', () => { changed++; });
  const states = [];
  const stop = watchWorkspace({ workspace: 'A', token: () => '', request: async () => Response.json(snapshot()), onState: async state => { states.push(state); }, onStatus: () => {} });
  sockets.stop = stop;
  sockets[0].message({ type: 'workspaces_changed' });
  await flush();
  assert.equal(changed, 1);
  assert.ok(states.every(state => state.workspace_id === 'A'));
});

test('工作区握手同时验证响应标识与快照，不接受旧后台或错误数据源', async () => {
  const supported = () => Response.json(snapshot(), { headers: { 'X-Chronicle-Workspace-ID': 'A' } });
  assert.equal((await verifyWorkspaceResponse(supported(), 'A')).workspace_id, 'A');
  await assert.rejects(verifyWorkspaceResponse(new Response('{}', { status: 404 }), 'A'));
  await assert.rejects(verifyWorkspaceResponse(Response.json(snapshot()), 'A'));
  await assert.rejects(verifyWorkspaceResponse(Response.json(snapshot(1, 'B'), { headers: { 'X-Chronicle-Workspace-ID': 'A' } }), 'A'));
  await assert.rejects(verifyWorkspaceResponse(Response.json({ ...snapshot(), server_epoch: '' }, { headers: { 'X-Chronicle-Workspace-ID': 'A' } }), 'A'));
});
