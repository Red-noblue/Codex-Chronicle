// 中文说明：验证会话数据访问模块保留现有 HTTP 路径、查询参数和错误文案。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/api.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const api = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);
const jsonResponse = (body, status = 200) => new Response(JSON.stringify(body), { status, headers: { 'Content-Type': 'application/json' } });

test('详情、资产图和项目关系请求保持路径、编码及分页参数', async () => {
  const calls = [];
  const request = async (input) => {
    calls.push(String(input));
    if (calls.length === 1) return jsonResponse({ conversation: { id: 'a/b' }, files: [] });
    if (calls.length === 2) return jsonResponse({ asset_graph: { nodes: [], edges: [] } });
    return jsonResponse({ project: { status: 'detected' } });
  };
  await api.fetchConversationDetail(request, 'a/b');
  await api.fetchAssetGraphPage(request, 'a/b', 4, 8, 20);
  await api.fetchProjectRelation(request, 'a/b');
  assert.equal(calls[0], '/api/v1/conversations/a%2Fb?graph=none&files=summary');
  assert.equal(calls[1], '/api/v1/conversations/a%2Fb/asset-graph?node_offset=4&edge_offset=8&limit=20');
  assert.equal(calls[2], '/api/v1/conversations/a%2Fb/project');
});

test('摘要、事件和片段请求保持参数格式与返回值', async () => {
  const calls = [];
  const request = async (input) => {
    calls.push(String(input));
    if (calls.length === 1) return jsonResponse({ result: { conversation_id: 'c1' } });
    if (calls.length === 2) return jsonResponse({ items: [{ kind: 'message' }], total: 1 });
    return new Response(new TextEncoder().encode('片段'), { status: 200 });
  };
  await api.fetchConversationSummary(request, 'thread/1', 'local rules');
  const events = await api.fetchConversationEvents(request, 'thread/1', 80, 80);
  const snippet = await api.fetchSourceRange(request, '中文 路径/a.jsonl', 12, 64);
  assert.equal(calls[0], '/api/v1/conversations/thread%2F1/summary?provider=local%20rules');
  assert.equal(calls[1], '/api/v1/conversations/thread%2F1/events?offset=80&limit=80');
  assert.match(calls[2], /^\/api\/v1\/source-range\?/);
  assert.deepEqual(events, { items: [{ kind: 'message' }], total: 1 });
  assert.equal(snippet, '片段');
});

test('接口失败继续返回原有的中文错误信息', async () => {
  await assert.rejects(api.fetchConversationDetail(async () => jsonResponse({}, 503), 'c1'), /读取对话详情失败（HTTP 503）/);
  await assert.rejects(api.fetchAssetGraphPage(async () => jsonResponse({ error: '权限不足' }, 403), 'c1', 0, 0, 20), /权限不足/);
  await assert.rejects(api.fetchProjectRelation(async () => jsonResponse({}, 200), 'c1'), /扫描项目关系失败（HTTP 200）/);
  await assert.rejects(api.fetchConversationSummary(async () => jsonResponse({}, 500), 'c1', 'local'), /读取摘要失败（HTTP 500）/);
  await assert.rejects(api.fetchConversationEvents(async () => jsonResponse({}, 500), 'c1', 0, 80), /事件读取失败/);
  await assert.rejects(api.fetchSourceRange(async () => new Response('', { status: 500 }), 'a.jsonl', 0, 8), /片段读取失败/);
});

