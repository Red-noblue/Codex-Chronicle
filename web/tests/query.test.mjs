// 中文说明：验证会话列表和正文搜索请求使用相同的筛选参数映射与空值规则。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/query.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { appendConversationFilters } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

const filters = (overrides = {}) => ({
  search: '', searchScope: '', status: '全部状态', query: '', cwd: '', model: '', modelExact: '', cwdExact: '',
  from: '', to: '', minTokens: '', maxTokens: '', minBytes: '', maxBytes: '', diagnostics: '', favorite: '', tag: '', ...overrides
});

test('筛选字段按接口名称映射、去除首尾空格并省略默认值', () => {
  const query = new URLSearchParams();
  appendConversationFilters(query, filters({
    status: 'stable', query: '  计划  ', cwd: ' /work/project ', model: ' gpt ', modelExact: 'true', cwdExact: 'true',
    from: '2026-01-01', to: '2026-02-01', minTokens: '10', maxTokens: '80', minBytes: '1024', maxBytes: '4096', diagnostics: 'true', favorite: 'true', tag: '重要'
  }));
  assert.deepEqual(Object.fromEntries(query), {
    status: 'stable', q: '计划', cwd: '/work/project', model: 'gpt', model_exact: 'true', cwd_exact: 'true',
    from: '2026-01-01', to: '2026-02-01', min_tokens: '10', max_tokens: '80', min_bytes: '1024', max_bytes: '4096', has_diagnostics: 'true', favorite: 'true', tag: '重要'
  });
});

test('精确筛选标记要求有对应关键词，并支持正文搜索的参数前缀', () => {
  const query = new URLSearchParams();
  appendConversationFilters(query, filters({ modelExact: 'true', cwdExact: 'true', query: ' title ' }), 'conversation_');
  assert.deepEqual(Object.fromEntries(query), { conversation_q: 'title' });
});

