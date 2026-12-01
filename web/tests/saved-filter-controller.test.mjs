// 中文说明：验证已保存视图按工作区隔离、兼容旧偏好，并按上限持久化。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { effect_root } from 'svelte/internal/client';
import { loadSourceModule } from './source-module.mjs';
const { createSavedFilterController } = await loadSourceModule('../src/sessions/saved-filter-controller.svelte.ts');
const filters = { search: '', searchScope: '', status: '全部状态', query: '', cwd: '', model: '', modelExact: '', cwdExact: '', from: '', to: '', minTokens: '', maxTokens: '', minBytes: '', maxBytes: '', diagnostics: '', favorite: '', tag: '' };

test('已保存视图从偏好恢复，按工作区新增、描述和删除', () => {
  const writes = [];
  const stored = JSON.stringify({ first: [{ id: 'old', name: '旧筛选', filters: { ...filters, cwd: '/work/app' } }] });
  const controller = createSavedFilterController(key => key === 'codex-chronicle.saved-filters.v1' ? stored : null, async (...args) => writes.push(args));
  const dispose = effect_root(() => {});
  try {
    controller.load();
    assert.equal(controller.filtersForScope('first').length, 1);
    assert.equal(controller.filtersForScope('second').length, 0);
    assert.equal(controller.describe(controller.filtersForScope('first')[0]), '项目：/work/app');
    controller.state.savedFilterName = '按标题筛选';
    controller.save('second', { ...filters, search: '计划', favorite: 'true', tag: '发布', cwd: '/fixture/project', from: '2026-11-01' });
    assert.equal(controller.filtersForScope('second')[0].name, '按标题筛选');
    assert.equal(controller.filtersForScope('second')[0].filters.favorite, 'true');
    assert.equal(controller.filtersForScope('second')[0].filters.tag, '发布');
    assert.equal(controller.filtersForScope('second')[0].filters.cwd, '/fixture/project');
    assert.equal(controller.filtersForScope('second')[0].filters.from, '2026-11-01');
    assert.equal(controller.filtersForScope('first').length, 1);
    controller.remove('first', 'old');
    assert.deepEqual(controller.filtersForScope('first'), []);
    assert.equal(writes.length, 2);
    assert.match(writes[0][1], /按标题筛选/);
  } finally { dispose(); }
});

test('名称为空时生成序号名称并只保留最近 20 项，无效偏好安全回退', () => {
  const controller = createSavedFilterController(() => '{broken', async () => {});
  const dispose = effect_root(() => {});
  try {
    controller.load();
    assert.deepEqual(controller.filtersForScope('workspace'), []);
    for (let index = 0; index < 21; index += 1) controller.save('workspace', { ...filters, search: String(index) });
    const saved = controller.filtersForScope('workspace');
    assert.equal(saved.length, 20);
    assert.equal(saved[0].name, '筛选 21');
    assert.equal(saved.at(-1).filters.search, '1');
  } finally { dispose(); }
});

