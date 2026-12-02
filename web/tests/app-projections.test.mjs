// 中文说明：从实际应用装配脚本提取派生声明，验证控制器内部变化能刷新选择计数、技术事件和搜索命中。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
import { effect_root, render_effect, flush as flushSync } from 'svelte/internal/client';

const source = await readFile(new URL('../src/sessions/workbench-controller.svelte.ts', import.meta.url), 'utf8');
const script = source;
const ast = ts.createSourceFile('app.ts', script, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
const names = ['technicalEvents', 'selectedConversationCount', 'searchConversationIDs'];
const factory = ast.statements.find(statement => ts.isFunctionDeclaration(statement) && statement.name.text === 'createSessionWorkbench');
const declarations = names.map(name => {
  const statement = factory.body.statements.find(statement => ts.isVariableStatement(statement) && statement.declarationList.declarations.some(declaration => declaration.name.getText(ast) === name));
  assert.ok(statement, `应用必须显式声明 ${name} 的响应式派生值`);
  const text = statement.getText(ast);
  assert.match(text, /\$derived\(/);
  return text;
});
const fixtureSource = `export function createProjectionFixture() {
  const selectionState = $state({ selectedConversationIDs: new Set() });
  const selectionController = { state: selectionState };
  const eventsState = $state({ events: [] });
  const conversationEvents = { state: eventsState };
  const searchState = $state({ searchHits: [] });
  const searcher = { state: searchState };
  ${declarations.join('\n')}
  return { selectionController, conversationEvents, searcher,
    get count() { return selectedConversationCount; },
    get events() { return technicalEvents; },
    get hits() { return Array.from(searchConversationIDs); }
  };
}`;
const js = compileModule(fixtureSource, { generate: 'client', filename: 'app-projections.svelte.js' }).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')));
const { createProjectionFixture } = await import(`data:text/javascript;base64,${Buffer.from(js).toString('base64')}`);

test('控制器内部状态改变会刷新实际应用使用的派生值', () => {
  const fixture = createProjectionFixture();
  const seen = [];
  const dispose = effect_root(() => { render_effect(() => seen.push([fixture.count, fixture.events.length, fixture.hits])); });
  try {
    fixture.selectionController.state.selectedConversationIDs = new Set(['c1', 'c2']);
    fixture.conversationEvents.state.events = [{ role: 'user', kind: 'message' }, { role: 'tool', kind: 'tool_result' }];
    fixture.searcher.state.searchHits = [{ conversation_id: 'c2' }, { conversation_id: 'c2' }];
    flushSync();
    assert.deepEqual(seen, [[0, 0, []], [2, 1, ['c2']]]);
  } finally { dispose(); }
});
