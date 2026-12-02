// 中文说明：验证会话展示格式化、搜索覆盖摘要与关联图标签的纯逻辑。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/presentation.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const presentation = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('路径、标识符、大小和数量格式保持现有展示规则', () => {
  assert.equal(presentation.formatPath(''), '未关联项目');
  assert.equal(presentation.formatPath('/Users/one/two/three'), 'Users/…/two/three');
  assert.equal(presentation.formatPath('C:\\one\\two\\three', 1), 'C:/…/three');
  assert.equal(presentation.compactID(''), '未知');
  assert.equal(presentation.compactID('12345678901234567890', 4), '1234…7890');
  assert.equal(presentation.formatBytes(1024), '1.0 KB');
  assert.equal(presentation.formatTokens(0), '—');
  assert.equal(presentation.formatNumber(12345), new Intl.NumberFormat('zh-CN').format(12345));
  assert.equal(presentation.formatTime(), '时间未知');
  assert.equal(presentation.formatConversationDate('invalid'), '时间未知');
});

test('搜索来源合并不同命中并生成已勾选内容的覆盖摘要', () => {
  const origins = presentation.summarizeSearchOrigins([
    { conversation_id: 'c1', match_origin: 'index' },
    { conversation_id: 'c1', match_origin: 'source' },
    { conversation_id: 'c2', match_origin: 'source' },
    { match_origin: 'index' }
  ]);
  assert.deepEqual([...origins], [['c1', 'mixed'], ['c2', 'source']]);

  const tree = [{ id: 'messages', label: '消息', children: [
    { id: 'messages.user', label: '用户消息' }, { id: 'messages.assistant', label: '助手消息' }
  ] }];
  assert.deepEqual(presentation.indexCoverageLabels(tree, new Set(['messages.user'])), ['消息／用户消息']);
  const summary = presentation.describeSearchCoverage({
    available: true,
    index: { documents: 4, indexed_files: 3, partial_files: 1, catalog_files: 5, settings: { content: ['messages.user'], recent_context: true } },
    content_tree: tree
  });
  assert.match(summary, /消息／用户消息/);
  assert.match(summary, /覆盖 3 \/ 5 个会话文件/);
  assert.match(summary, /另有 1 个部分覆盖/);
  assert.match(summary, /最近约一个窗口/);
  assert.equal(presentation.describeSearchCoverage({ available: false }), '当前工作区暂无可用索引，仍可直接搜索原文。');
});

test('关联图摘要忽略空类别并使用稳定的中文标签', () => {
  const graph = { nodes: [
    { id: 'file-1', kind: 'file', relative_path: 'rollout.jsonl' },
    { id: 'file-2', kind: 'file', relative_path: 'events.jsonl' },
    { id: 'row-1', kind: 'sqlite_row', table: 'threads', row_key: '17' }
  ] };
  assert.deepEqual(presentation.graphNodeCounts(graph), [
    { kind: 'file', label: '文件', count: 2 }, { kind: 'sqlite_row', label: 'SQLite 行', count: 1 }
  ]);
  assert.equal(presentation.graphNodeLabel(graph, 'file-1'), 'rollout.jsonl');
  assert.equal(presentation.graphNodeLabel(graph, 'missing'), 'missing');
  assert.equal(presentation.graphNodeDetail({ relative_path: 'events.jsonl', line: 8, table: 'threads', column: 'id', thread_id: 't1', row_key_kind: 'rowid', row_key: '17' }), 'events.jsonl:8 · threads.id · t1 · rowid=17');
});

