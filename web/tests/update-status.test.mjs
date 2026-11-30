// 中文说明：验证更新首页的状态优先级，避免将暂停、待安装或失败误报为已经更新，也不误报为自动安装。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/settings/update-status.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { describeUpdate } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
const status = (phase, extra = {}) => ({ online_configured: true, automatic: { mode: 'automatic', phase }, ...extra });

test('恢复异常和预检阻断优先于可用更新提示', () => {
  assert.equal(describeUpdate(status('available', { recovery_required: true }), { check: { available: true } }).tone, 'warning');
  assert.equal(describeUpdate(status('up_to_date'), { blocked: true }).title, '暂时无法安装更新');
});

test('安装事务不会被下载暂停设置误报为已经暂停', () => {
  const view = describeUpdate(status('activating', { automatic: { phase: 'activating', download_paused: true } }));
  assert.equal(view.title, '正在完成更新');
  assert.equal(view.busy, true);
});

test('暂停状态优先于尚未清除的传输进度', () => {
  const view = describeUpdate(status('downloading', { automatic: { phase: 'downloading', download_paused: true }, download: {} }));
  assert.equal(view.title, '更新下载已暂停');
  assert.equal(view.busy, false);
});

test('下载与重启分别显示当前实际阶段', () => {
  assert.equal(describeUpdate(status('downloading', { download: {} })).title, '正在下载更新');
  assert.equal(describeUpdate(status('up_to_date'), { restartRequired: true }).title, '更新已安装，等待重启');
});

test('人工后台下载和离线计划都保留人工安装的含义', () => {
  const manual = describeUpdate(status('waiting_install', { automatic: { mode: 'automatic', manual_plan_id: 'manual', phase: 'waiting_install' } }), { prepared: true });
  assert.match(manual.description, /安装时间由你决定/);
  assert.match(describeUpdate(status('waiting_install'), { localPlan: true }).description, /安装时间由你决定/);
  assert.match(describeUpdate(status('waiting_idle'), { prepared: true }).description, /空闲后会自动更新/);
});

test('新检查进行中不会沿用上一次没有更新的提示', () => {
  assert.equal(describeUpdate(status('up_to_date'), { checking: true, check: { available: false } }).title, '正在检查更新');
});

test('发布暂停与下载失败不会显示成功状态', () => {
  assert.equal(describeUpdate(status('up_to_date'), { check: { available: false, updates_paused: true } }).title, '在线更新暂缓');
  assert.equal(describeUpdate(status('failed')).tone, 'warning');
  assert.equal(describeUpdate(status('blocked_version')).title, '已跳过不可用的更新');
});

test('只有确实检查过没有新版本时才显示没有可用更新', () => {
  assert.equal(describeUpdate(status('idle')).title, '等待检查更新');
  assert.equal(describeUpdate(status('up_to_date')).title, '当前没有可用更新');
  assert.equal(describeUpdate(status('idle'), { check: { available: true } }).title, '有新版本可用');
});

test('旧版关闭开关和未配置在线来源均有明确文案', () => {
  assert.equal(describeUpdate({ online_configured: true, automatic: { enabled: false } }).title, '已设为手动更新');
  assert.equal(describeUpdate({ online_configured: false }).title, '使用离线安装包更新');
});

test('手动检查失败不沿用上次已经检查成功的提示', () => {
  const view = describeUpdate(status('up_to_date'), { checkFailed: true });
  assert.equal(view.title, '未能检查更新');
  assert.equal(view.tone, 'warning');
});

const catalogSource = await readFile(new URL('../src/settings/catalog.ts', import.meta.url), 'utf8');
const catalogCode = ts.transpileModule(catalogSource, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const { findSettings } = await import(`data:text/javascript;base64,${Buffer.from(catalogCode).toString('base64')}`);

test('隐藏的代理、诊断和保留设置仍可从全局设置搜索找到', () => {
  for (const query of ['更新 代理', '诊断', '保留', '暂停']) assert.ok(findSettings(query, 'system').includes('updates'), query);
});
