// 中文说明：验证收藏与标签随会话筛选写入网址，非法查询值不会进入筛选快照。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/view-state.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { emptySessionFilters, parseSessionView, sessionViewSearch } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('收藏与标签筛选可进入网址并由已保存视图复原', () => {
  const filters = { ...emptySessionFilters(), cwd: '/fixture/project', from: '2026-11-01', search: '关键字', favorite: 'true', tag: '发布' };
  const query = sessionViewSearch(filters);
  const restored = parseSessionView(query).filters;
  assert.equal(restored.favorite, 'true');
  assert.equal(restored.tag, '发布');
  assert.equal(restored.cwd, '/fixture/project');
  assert.equal(restored.from, '2026-11-01');
  assert.equal(restored.search, '关键字');
});

test('无效收藏值和超长标签不会成为活动筛选', () => {
  const parsed = parseSessionView('?favorite=perhaps&tag=' + '标'.repeat(41));
  assert.equal(parsed.filters.favorite, '');
  assert.equal(parsed.filters.tag, '');
});
