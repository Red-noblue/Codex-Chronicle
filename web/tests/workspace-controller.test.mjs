// 中文说明：验证工作区注册控制器的选择、添加、移除顺序及兼容错误，只使用合成目录。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadSourceModule } from './source-module.mjs';

const { createWorkspaceController } = await loadSourceModule('../src/settings/workspace-controller.svelte.ts');

function browser(search = '') {
  const replaced = [];
  return {
    location: { search, href: `http://127.0.0.1:8787/${search}` },
    history: { state: null, replaceState(...args) { replaced.push(args); } },
    confirm: () => true,
    replaced
  };
}

function controller(apiFetch, options = {}) {
  return createWorkspaceController(apiFetch, {
    onUnavailable() {}, onRootChanged() {}, async selectWorkspace() {}, ...options
  });
}

test('保留网址指定的工作区，缺失时进入不可用状态', async () => {
  const original = globalThis.window;
  globalThis.window = browser('?workspace=w2');
  try {
    const c = controller(async () => Response.json({
      current_id: 'w1', current: { id: 'w1', root: '/fixture/one' }, persisted: true,
      workspaces: [{ id: 'w1', root: '/fixture/one' }, { id: 'w2', root: '/fixture/two' }]
    }));
    assert.equal(await c.loadWorkspaces(), true);
    assert.equal(c.state.currentWorkspace.id, 'w2');
    assert.equal(globalThis.window.replaced.at(-1)[2], '/?workspace=w2');

    globalThis.window = browser('?workspace=removed');
    let unavailable = 0;
    const removed = controller(async () => Response.json({ current_id: 'w1', workspaces: [] }), {
      onUnavailable() { unavailable++; }
    });
    assert.equal(await removed.loadWorkspaces(), false);
    assert.equal(removed.state.workspaceUnavailable, true);
    assert.equal(removed.state.currentWorkspace, null);
    assert.equal(unavailable, 1);
    assert.match(removed.state.workspaceMessage, /已移除或不可用/);
  } finally { globalThis.window = original; }
});

test('自动识别接口不支持时显示升级提示', async () => {
  const original = globalThis.window;
  globalThis.window = browser();
  try {
    const c = controller(async () => new Response('', { status: 404 }));
    await c.loadWorkspaceDiscovery();
    assert.match(c.state.workspaceDiscoveryMessage, /尚不支持自动识别/);
    assert.equal(c.state.workspaceDiscoveryLoading, false);
  } finally { globalThis.window = original; }
});

test('添加已识别目录按原载荷创建并选择工作区', async () => {
  const original = globalThis.window;
  globalThis.window = browser();
  try {
    const calls = [], selected = [];
    const candidate = { root: '/fixture/codex', name: '合成目录' };
    const c = controller(async (url, init) => {
      calls.push([url, JSON.parse(init.body)]);
      return Response.json({ workspace: { id: 'new-workspace', root: candidate.root } });
    }, { async selectWorkspace(...args) {
      selected.push(args);
      // 与页面切换入口相同：只能进入已由服务器确认存在的工作区。
      const next = c.state.workspaces.find(item=>item.id===args[0]);
      assert.ok(next, '创建响应必须在切换前加入注册表缓存');
      c.state.currentWorkspace = next;
    } });
    c.state.workspacePersisted = true;
    await c.addWorkspace(candidate);
    assert.deepEqual(calls, [['/api/v1/workspaces', { name: candidate.name, root: candidate.root, archive_db: '' }]]);
    assert.deepEqual(selected, [['new-workspace', true]]);
    assert.equal(c.state.currentWorkspace?.id, 'new-workspace');
    assert.equal(c.state.workspaceLoading, false);
  } finally { globalThis.window = original; }
});

test('移除旧默认项前先将当前工作区设为新默认', async () => {
  const original = globalThis.window;
  globalThis.window = browser();
  try {
    const calls = [];
    const c = controller(async (url, init = {}) => {
      calls.push([url, init.method || 'GET']);
      if (url.endsWith('/select')) return new Response(null, { status: 204 });
      if (url.endsWith('/remove')) return Response.json({});
      return Response.json({ current_id: 'w2', current: { id: 'w2', root: '/fixture/two' }, workspaces: [{ id: 'w2', root: '/fixture/two' }] });
    });
    c.state.workspaceDefaultID = 'w1';
    c.state.currentWorkspace = { id: 'w2', root: '/fixture/two' };
    await c.removeWorkspace('w1');
    assert.deepEqual(calls, [
      ['/api/v1/workspaces/w2/select', 'POST'],
      ['/api/v1/workspaces/w1/remove', 'DELETE'],
      ['/api/v1/workspaces', 'GET'],
      ['/api/v1/workspaces/discovery', 'GET']
    ]);
  } finally { globalThis.window = original; }
});

test('用户取消移除时不发送请求', async () => {
  const original = globalThis.window;
  globalThis.window = { ...browser(), confirm: () => false };
  try {
    const calls = [];
    const c = controller(async (...args) => { calls.push(args); return Response.json({}); });
    c.state.currentWorkspace = { id: 'w2', root: '/fixture/two' };
    await c.removeWorkspace('w1');
    assert.deepEqual(calls, []);
  } finally { globalThis.window = original; }
});
