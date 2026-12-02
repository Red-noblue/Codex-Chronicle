// 中文说明：验证会话活动探测、资产关系分页、项目关系及切换会话后的响应隔离。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root } from 'svelte/internal/client';

const base = new URL('../src/sessions/', import.meta.url);
const read = path => readFile(new URL(path, base), 'utf8');
const transpile = source => ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const dataURL = source => `data:text/javascript;base64,${Buffer.from(source).toString('base64')}`;
const apiURL = dataURL(transpile(await read('api.ts')));
const controllerSource = transpile((await read('detail-controller.svelte.ts')).replace('const state = $state({', 'const state = ({'))
  .replace(/from ['"]\.\/api['"]/, `from ${JSON.stringify(apiURL)}`);
const compiled = compileModule(controllerSource, { generate: 'client', filename: 'detail-controller.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')));
const { createDetailController } = await import(dataURL(compiled));

test('资产关系图按分页合并、保持总数并加载项目关系', async () => {
  let selected = { id: 'c1', asset_graph: undefined };
  const calls = [];
  const controller = createDetailController(async url => {
    calls.push(String(url));
    if (String(url).includes('/asset-graph')) {
      const offset = calls.length === 1 ? 0 : 200;
      return Response.json({ asset_graph: { version: 1, nodes: [{ id: `n${offset}`, kind: 'file' }], edges: [] }, node_offset: offset, edge_offset: 0, node_total: 201, edge_total: 0, has_more: offset === 0 });
    }
    if (String(url).endsWith('/project')) return Response.json({ project: { status: 'detected', projects: [] } });
    return Response.json({ conversation_id: 'c1', results: [{ status: 'stable' }] });
  }, { selectedConversation: () => selected, setSelectedConversation: value => { selected = value; } });
  const dispose = effect_root(() => {});
  try {
    await controller.loadAssetGraph(true);
    await controller.loadAssetGraph(false);
    assert.equal(selected.asset_graph.nodes.length, 2);
    assert.equal(controller.state.assetGraphNodeOffset, 201);
    assert.equal(controller.state.assetGraphNodeTotal, 201);
    assert.equal(controller.state.assetGraphHasMore, false);
    assert.match(calls[0], /node_offset=0&edge_offset=0&limit=200/);
    assert.match(calls[1], /node_offset=1&edge_offset=0&limit=200/);
    await controller.loadProjectRelation();
    await controller.loadConversationActivity();
    assert.equal(controller.state.projectRelation.status, 'detected');
    assert.equal(controller.state.conversationActivity.conversation_id, 'c1');
  } finally { dispose(); }
});

test('切换会话后不接收旧关系图或项目关系结果', async () => {
  let selected = { id: 'c1' };
  let resolveGraph;
  let resolveProject;
  const controller = createDetailController(url => String(url).includes('/asset-graph')
    ? new Promise(resolve => resolveGraph = resolve)
    : new Promise(resolve => resolveProject = resolve),
  { selectedConversation: () => selected, setSelectedConversation: value => { selected = value; } });
  const dispose = effect_root(() => {});
  try {
    const graph = controller.loadAssetGraph(true);
    const project = controller.loadProjectRelation();
    selected = { id: 'c2' };
    resolveGraph(Response.json({ asset_graph: { version: 1, nodes: [{ id: 'late' }], edges: [] }, node_offset: 0, edge_offset: 0, node_total: 1, edge_total: 0, has_more: false }));
    resolveProject(Response.json({ project: { status: 'stale' } }));
    await Promise.all([graph, project]);
    assert.equal(selected.id, 'c2');
    assert.equal(selected.asset_graph, undefined);
    assert.equal(controller.state.projectRelation, null);
  } finally { dispose(); }
});

