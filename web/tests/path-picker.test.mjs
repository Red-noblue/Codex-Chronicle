// 中文说明：验证路径回填、取消、旧服务降级与请求取消，不上传文件或自动提交业务操作。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/path-picker.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { choosePath, pathPickerAvailability, newCopyFolderName } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('选择路径只发选择请求，包含取消信号，不上传文件或保存设置', async () => {
  const controller = new AbortController();
  const path = '/Users/示例/中文 空格.zip';
  const calls = [];
  const selected = await choosePath(async (url, init) => {
    calls.push({ url, init });
    return Response.json({ path });
  }, { kind: 'file', initial_path: path, title: '选择安装包' }, controller.signal);
  assert.equal(selected, path);
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, '/api/v1/desktop/path-picker');
  assert.equal(calls[0].init.signal, controller.signal);
  assert.deepEqual(JSON.parse(calls[0].init.body), { kind: 'file', initial_path: path, title: '选择安装包' });
});

test('取消正常返回空结果，不把旧输入清空', async () => {
  assert.equal(await choosePath(async () => Response.json({ cancelled: true }), { kind: 'directory' }), null);
  await assert.rejects(choosePath(async () => Response.json({ cancelled: true, path: '/unexpected' }), { kind: 'directory' }), /有效路径/);
});

test('错误与异常结果明确提示，保留手动输入', async () => {
  await assert.rejects(choosePath(async () => Response.json({ error: '已有选择窗口' }, { status: 409 }), { kind: 'directory' }), /已有选择窗口/);
  await assert.rejects(choosePath(async () => Response.json({}), { kind: 'directory' }), /有效路径/);
  await assert.rejects(choosePath(async () => new Response('not available', { status: 503 }), { kind: 'file' }), /手动输入路径/);
});

test('同次挂载合并能力查询，后续挂载重新核对以支持后台更新', async () => {
  let calls = 0;
  const request = async () => { calls++; return Response.json({ available: true, platform: 'darwin' }); };
  const first = pathPickerAvailability(request);
  const second = pathPickerAvailability(request);
  assert.equal(first, second);
  assert.equal((await first).available, true);
  assert.equal(calls, 1);
  await pathPickerAvailability(request);
  assert.equal(calls, 2);
});

test('旧服务、远程或无图形环境不阻断路径手动输入', async () => {
  const old = await pathPickerAvailability(async () => new Response('', { status: 404 }));
  assert.equal(old.available, false);
  const remote = await pathPickerAvailability(async () => Response.json({ available: false, reason: '请手动输入服务设备路径' }));
  assert.equal(remote.reason, '请手动输入服务设备路径');
  const offline = await pathPickerAvailability(async () => { throw new TypeError('offline'); });
  assert.equal(offline.available, false);
});

test('副本选择存放位置后使用明确的新目录名，兼容三个系统的文件名规则', () => {
  const name = newCopyFolderName(new Date(2026, 10, 30, 9, 8, 7));
  assert.equal(name, 'codex-chronicle-copy-20261130-090807');
  assert.equal(/[\\/:*?"<>|]/.test(name), false);
});
