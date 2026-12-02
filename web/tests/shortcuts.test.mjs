// 中文说明：验证全局快捷键只在非输入区域和非模态对话框中生效。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/shortcuts.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { resolveShortcut } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

test('会话库快捷键有清晰映射', () => {
  assert.equal(resolveShortcut('/', { editable: false, dialogOpen: false }), 'search');
  assert.equal(resolveShortcut('?', { editable: false, dialogOpen: false }), 'help');
  assert.equal(resolveShortcut('ArrowUp', { editable: false, dialogOpen: false }), 'move-up');
  assert.equal(resolveShortcut('ArrowDown', { editable: false, dialogOpen: false }), 'move-down');
  assert.equal(resolveShortcut('Enter', { editable: false, dialogOpen: false }), 'open');
  assert.equal(resolveShortcut(' ', { editable: false, dialogOpen: false }), 'select');
});

test('输入区域和打开的模态对话框保持浏览器原生按键行为', () => {
  for (const key of ['/', '?', 'Escape', 'ArrowDown', 'Enter', ' ']) {
    assert.equal(resolveShortcut(key, { editable: true, dialogOpen: false }), '');
    assert.equal(resolveShortcut(key, { editable: false, dialogOpen: true }), '');
  }
});
