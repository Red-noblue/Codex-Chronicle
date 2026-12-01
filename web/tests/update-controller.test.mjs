// 中文说明：验证拆出的更新控制器保持请求契约、取消确认、并发轮询和响应式状态，不访问真实客户端。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root, render_effect, flush as flush_sync } from 'svelte/internal/client';

const transpile = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const dataURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`;
const statusSource = transpile(await readFile(new URL('../src/settings/update-status.ts', import.meta.url), 'utf8'));
const controllerSource = transpile(await readFile(new URL('../src/settings/update-controller.svelte.ts', import.meta.url), 'utf8'));
const compiled = compileModule(controllerSource, { generate: 'client', filename: 'update-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')))
  .replaceAll("'./update-status'", JSON.stringify(dataURL(statusSource)));
const { createUpdateController } = await import(dataURL(compiled));
const fixture = (extra = {}) => ({ state: { active_version: '1.0.0' }, versions: ['1.0.0'], recovery_required: false, read_only_source: true, signature_required: true, trusted_key_count: 1, online_configured: true, automatic: { enabled: true, mode: 'automatic', phase: 'up_to_date' }, ...extra });
const make = request => createUpdateController(request, value => value || '时间未知');
const deferred = () => { let resolve; const promise = new Promise(done => resolve = done); return { promise, resolve }; };

test('读取更新状态只采用可用响应，未配置和错误结果保留原有文案', async () => {
  for (const scenario of [
    { body: { available: false, reason: 'daemon 未配置独立安装根' }, status: 200, message: 'daemon 未配置独立安装根' },
    { body: {}, status: 503, message: '读取更新状态失败（HTTP 503）' }
  ]) {
    const calls = [];
    const c = make(async path => { calls.push(path); return Response.json(scenario.body, { status: scenario.status }); });
    await c.loadUpdateStatus();
    assert.deepEqual(calls, ['/api/v1/update/status']);
    assert.equal(c.state.updateStatus, null);
    assert.equal(c.state.updateStatusLoaded, true);
    assert.equal(c.state.updateMessage, scenario.message);
  }
});

test('状态中的代理、恢复时长与重启能力准确回填且加载状态会传播到视图', async () => {
  const c = make(async () => Response.json({ available: true, running_version: '1.0.0', restart_available: true, restart_required: false, automatic_available: true,
    status: fixture({ online_proxy_url: 'https://127.0.0.1:7890', state: { active_version: '1.0.0', cleanup_retention_minutes: 360 } }) }));
  const seen = [];
  const dispose = effect_root(() => { render_effect(() => seen.push(c.overview?.title || 'empty')); });
  try {
    await c.loadUpdateStatus(); flush_sync();
    assert.deepEqual(seen, ['empty', '当前没有可用更新']);
    assert.equal(c.state.updateProxyScheme, 'https');
    assert.equal(c.state.updateProxyAddress, '127.0.0.1:7890');
    assert.equal(c.state.updateCleanupMinutes, 360);
    assert.equal(c.state.updateAutomaticAvailable, true);
    assert.equal(c.state.updateRestartAvailable, true);
  } finally { dispose(); }
});

test('检查进行时不沿用旧结果；一次点击只发检查请求且不会下载或安装', async () => {
  const wait = deferred(), calls = [];
  const c = make(async (path, options) => { calls.push({ path, options }); return wait.promise; });
  c.state.updateStatus = fixture();
  c.state.onlineUpdate = { available: false, feed_url: 'old', checked_at: 'old' };
  c.state.updateCheckError = '旧错误';
  const pending = c.checkOnlineUpdate();
  assert.equal(c.overview.title, '正在检查更新');
  assert.equal(c.state.updateCheckError, '');
  await c.checkOnlineUpdate();
  assert.equal(calls.length, 1);
  const check = { available: true, feed_url: 'preview', checked_at: 'new', release: { version: '1.1.0', os: 'darwin', arch: 'arm64', url: 'https://example.invalid/release', sha256: 'a'.repeat(64), size_bytes: 10 } };
  wait.resolve(Response.json({ available: true, check })); await pending;
  assert.equal(c.overview.title, '有新版本可用');
  assert.equal(c.targetVersion, '1.1.0');
  assert.equal(c.checkedAt, 'new');
  assert.equal(c.state.updateLoading, false);
  assert.deepEqual(calls.map(x => x.path), ['/api/v1/update/check']);
  assert.equal(calls[0].options, undefined);
});

test('检查失败后清除旧在线结果并提供可重试的错误提示', async () => {
  const c = make(async () => Response.json({ error: '代理连接失败' }, { status: 502 }));
  c.state.updateStatus = fixture();
  c.state.onlineUpdate = { available: false, checked_at: 'old', feed_url: 'old' };
  await c.checkOnlineUpdate();
  assert.equal(c.state.onlineUpdate, null);
  assert.equal(c.state.updateCheckError, '代理连接失败');
  assert.equal(c.overview.title, '未能检查更新');
  assert.equal(c.state.updateAction, '');
});

test('并发状态轮询合并一次请求，保留本地表单和固定配置', async () => {
  const wait = deferred(), calls = [];
  const c = make(async path => { calls.push(path); return wait.promise; });
  c.state.updateStatus = fixture({ online_proxy_url: 'http://saved:7890' });
  c.state.updateProxyAddress = '尚未保存:1234';
  const pending = c.refreshAutomaticUpdateStatus();
  await c.refreshAutomaticUpdateStatus();
  wait.resolve(Response.json({ status: fixture({ online_proxy_url: 'http://changed:9000', state: { active_version: '1.1.0' }, automatic: { enabled: true, phase: 'waiting_idle', plan_id: 'plan' }, pending_plan_ids: ['plan'] }) }));
  await pending;
  assert.equal(calls.length, 1);
  assert.equal(c.state.updateStatus.state.active_version, '1.1.0');
  assert.equal(c.state.updateStatus.online_proxy_url, 'http://saved:7890');
  assert.equal(c.state.updateProxyAddress, '尚未保存:1234');
  assert.equal(c.preparedUpdateID(), 'plan');
  assert.equal(c.state.updateStatusPolling, false);
});

test('轮询失败不会丢掉已显示的状态', async () => {
  const c = make(async () => { throw new TypeError('offline'); });
  c.state.updateStatus = fixture();
  await c.refreshAutomaticUpdateStatus();
  assert.equal(c.state.updateStatus.state.active_version, '1.0.0');
  assert.equal(c.state.updateStatusPolling, false);
});

test('离线预检保持原请求字段，成功后读取状态但不提交安装', async () => {
  const calls = [];
  const c = make(async (path, options) => {
    calls.push({ path, options });
    return path.endsWith('/prepare') ? Response.json({ plan: { id: 'plan', version: '1.1.0', file_count: 2, total_bytes: 10 } }) : Response.json({ available: true, status: fixture() });
  });
  c.state.updateStatus = fixture(); c.state.updateBundleRoot = '  /离线包 中文.zip  ';
  await c.prepareUpdate();
  assert.deepEqual(calls.map(x => x.path), ['/api/v1/update/prepare', '/api/v1/update/status']);
  assert.equal(calls[0].options.method, 'POST');
  assert.deepEqual(JSON.parse(calls[0].options.body), { bundle_root: '/离线包 中文.zip', allow_downgrade: false });
  assert.equal(c.state.updatePlan.id, 'plan');
  assert.equal(c.state.updateLoading, false);
});

test('取消确认不会发送安装、回滚或重启请求', async t => {
  let count = 0; const c = make(async () => { count++; throw new Error('不应发送请求'); });
  c.state.updateStatus = fixture({ state: { active_version: '1.1.0', previous_version: '1.0.0' } });
  c.state.updatePlan = { id: 'plan', version: '1.1.0' };
  t.mock.method(globalThis, 'setTimeout', () => { throw new Error('取消不应进入轮询'); });
  const original = Object.getOwnPropertyDescriptor(globalThis, 'window');
  Object.defineProperty(globalThis, 'window', { value: { confirm: () => false }, configurable: true });
  try { await c.activateUpdate(true); await c.rollbackUpdate(); await c.restartUpdate(); }
  finally { if (original) Object.defineProperty(globalThis, 'window', original); else delete globalThis.window; }
  assert.equal(count, 0);
  assert.equal(c.state.updateLoading, false);
});
