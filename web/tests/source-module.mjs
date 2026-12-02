// 中文说明：在 Node 测试中加载真实 TypeScript 与 Svelte 控制器及其本地依赖，保留响应式编译。
import { readFile } from 'node:fs/promises';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
const modules = new Map();
const dataURL = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`;
async function resolveSource(base, name) {
  const url = new URL(name, base);
  for (const suffix of ['.ts', '.svelte.ts', '']) {
    const target = new URL(url.href + suffix);
    try { return { url: target, source: await readFile(target, 'utf8') }; }
    catch (error) { if (error.code !== 'ENOENT') throw error; }
  }
  throw new Error(`找不到测试源模块：${url.pathname}`);
}
async function compileSource(url, source) {
  if (modules.has(url.href)) return modules.get(url.href);
  const pending = (async () => {
    let code = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
    if (url.pathname.endsWith('.svelte.ts')) code = compileModule(code, { generate: 'client', filename: url.pathname.replace(/\.ts$/, '.js') }).js.code;
    const replacements = [];
    for (const match of code.matchAll(/\bfrom\s+(['"])([^'"\n]+)\1/g)) {
      const name = match[2];
      let address;
      if (name.startsWith('.')) { const child = await resolveSource(url, name); address = await compileSource(child.url, child.source); }
      else address = import.meta.resolve(name);
      replacements.push([match.index + match[0].indexOf(match[1]), match.index + match[0].length, JSON.stringify(address)]);
    }
    for (const [start, end, replacement] of replacements.reverse()) code = code.slice(0, start) + replacement + code.slice(end);
    return dataURL(code);
  })();
  modules.set(url.href, pending);
  return pending;
}
export async function loadSourceModule(relative) {
  const url = new URL(relative, import.meta.url);
  return import(await compileSource(url, await readFile(url, 'utf8')));
}
