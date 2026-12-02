// 中文说明：执行导出窗口的真实脚本和取消处理，验证延迟请求、分页与高亮阶段取消后不会下载正文。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { parse } from 'svelte/compiler';
import { loadSourceModule } from './source-module.mjs';

const source = await readFile(new URL('../src/sessions/ConversationExportDialog.svelte', import.meta.url), 'utf8');
const ast = parse(source);
const script = source.slice(ast.instance.content.start, ast.instance.content.end);
const parsed = ts.createSourceFile('export-dialog.ts', script, ts.ScriptTarget.Latest, true, ts.ScriptKind.TS);
const executable = parsed.statements.filter(node => !ts.isImportDeclaration(node) && !ts.isLabeledStatement(node))
  .map(node => node.getText(parsed).replace(/^export\s+/, '')).join('\n');
const compiled = ts.transpileModule(executable, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const footer = ast.html.children.find(node => node.name === 'dialog').children.find(node => node.name === 'footer');
const cancel = footer.children.find(node => node.name === 'button').attributes.find(attr => attr.type === 'EventHandler' && attr.name === 'click').expression;
const cancelExpression = source.slice(cancel.start, cancel.end);
const helpers = await loadSourceModule('../src/sessions/export.ts');
const deferred = () => { let resolve; const promise = new Promise(done => { resolve = done; }); return { promise, resolve }; };
const message = { role: 'assistant', kind: 'message', text: '仅用于合成验收的正文' };
const page = (extra = {}) => Response.json({ items: [message], complete: true, has_more: false, next_cursor: '', ...extra });

function fixture(request, highlight = async () => {}) {
  let downloads = 0, destroy;
  const dependencies = {
    ...helpers, createEventDispatcher: () => () => {}, onDestroy: callback => { destroy = callback; },
    renderReaderMarkdown: () => '<p>合成正文</p>', highlightReaderCode: highlight,
    themeStyles: '', tokenStyles: '', readerStyles: '',
    document: { activeElement: null, body: { append() {} }, createElement: () => ({ innerHTML: '', click() { downloads++; }, remove() {} }) },
    window: { setTimeout() {} }
  };
  const load = new Function(...Object.keys(dependencies), `${compiled}\nreturn {
    initialize(request, type) { apiFetch = request; open = true; format = type; selectedIDs = ['c1']; preview = { items: [] }; },
    exportFile, cancel: ${cancelExpression}, getError: () => error
  };`);
  const dialog = load(...Object.values(dependencies));
  dialog.initialize(async (url, init) => String(url).includes('/reader?') ? request(url, init)
    : Response.json({ conversation: { id: 'c1', title: '合成会话' } }), 'markdown');
  return { dialog, downloads: () => downloads, destroy: () => destroy?.(), setFormat: type => dialog.initialize(async (url, init) => String(url).includes('/reader?') ? request(url, init) : Response.json({ conversation: { id: 'c1' } }), type) };
}

test('点击实际取消按钮后中止请求，迟到分页不能继续读取或下载', async () => {
  const waiting = deferred(), started = deferred();
  let calls = 0, signal;
  const f = fixture(async (_url, init) => { calls++; signal = init?.signal; started.resolve(); return waiting.promise; });
  const exporting = f.dialog.exportFile();
  await started.promise;
  f.dialog.cancel();
  waiting.resolve(page({ has_more: true, next_cursor: 'next-page' }));
  await exporting;
  assert.equal(f.downloads(), 0);
  assert.equal(calls, 1);
  assert.equal(signal?.aborted, true);
  assert.equal(f.dialog.getError(), '');
});

test('HTML 高亮期间取消后不创建下载文件', async () => {
  const waiting = deferred(), started = deferred();
  const f = fixture(async () => page(), async () => { started.resolve(); await waiting.promise; });
  f.setFormat('html');
  const exporting = f.dialog.exportFile();
  await started.promise;
  f.dialog.cancel(); waiting.resolve(); await exporting;
  assert.equal(f.downloads(), 0);
});

test('正常导出仍下载一次，窗口销毁时会取消未结束请求', async () => {
  const normal = fixture(async () => page());
  await normal.dialog.exportFile();
  assert.equal(normal.downloads(), 1);
  const waiting = deferred(), started = deferred();
  const f = fixture(async () => { started.resolve(); return waiting.promise; });
  const exporting = f.dialog.exportFile(); await started.promise;
  f.destroy(); waiting.resolve(page()); await exporting;
  assert.equal(f.downloads(), 0);
});
