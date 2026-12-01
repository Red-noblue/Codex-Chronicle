// 中文说明：验证目的地确认与平台设置请求，阻止工作区变化和未经确认的目的地被视为可执行。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';
import { compileModule } from 'svelte/compiler';
const asURL = code => `data:text/javascript;base64,${Buffer.from(code).toString('base64')}`;
const js = code => ts.transpileModule(code, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } }).outputText;
const deps = asURL(js(await readFile(new URL('../src/sessions/destinations.ts', import.meta.url), 'utf8')));
const code = compileModule(js(await readFile(new URL('../src/settings/platform-controller.svelte.ts', import.meta.url), 'utf8')), {generate:'client', filename:'platform-controller.svelte.js'}).js.code
  .replaceAll("'svelte/internal/client'", JSON.stringify(import.meta.resolve('svelte/internal/client')))
  .replaceAll("'../sessions/destinations'", JSON.stringify(deps));
const { createPlatformController } = await import(asURL(code));
const options = { sourceRoot: () => '/fixture', effectiveOperationOptions: () => ({ archive: false, trash: true }), invalidateOperationPreview() {}, invalidateBatchOperationPreview() {} };

test('首次执行目的地未确认时打开确认窗口，不放行执行', async () => {
  const calls=[];
  const c=createPlatformController(async url=>{ calls.push(url);return Response.json({source_root:'/fixture',key:'k1',trash_confirmed:false});},options);
  assert.equal(await c.checkExecutionDestinations(),false);
  assert.deepEqual(calls,['/api/v1/operations/destinations']);
  assert.equal(c.state.destinationOpen,true);
  assert.match(c.state.destinationMessage,/首次执行前请确认/);
  assert.equal(c.state.destinationBusy,false);
});

test('切换工作区后的迟到目的地响应不能通过检查', async () => {
  let root='/first', resolve;
  const c=createPlatformController(()=>new Promise(done=>{resolve=done;}),{...options,sourceRoot:()=>root});
  const pending=c.checkExecutionDestinations();root='/second';
  resolve(Response.json({source_root:'/first',trash_confirmed:true,key:'k1'}));
  assert.equal(await pending,false);
  assert.equal(c.state.destinationStatus,null);
  assert.match(c.state.destinationMessage,/工作区已变化/);
});

test('手动回收站路径原样去除空格后保存，失败信息保持可见',async()=>{
  const calls=[];
  const c=createPlatformController(async(url,init)=>{calls.push([url,JSON.parse(init.body)]);return Response.json({trash:{configured:true},settings:{custom_path:'/fixture/trash'}});},options);
  await c.saveTrashSettings(' /fixture/trash ');
  assert.deepEqual(calls,[['/api/v1/platform/trash/settings',{custom_path:'/fixture/trash'}]]);
  assert.equal(c.state.trashCustomPath,'/fixture/trash');
  const failed=createPlatformController(async()=>Response.json({error:'位置不可写'},{status:409}),options);
  await failed.saveTrashSettings('/fixture');
  assert.equal(failed.state.trashSettingsError,true);
  assert.equal(failed.state.trashSettingsMessage,'位置不可写');
});
