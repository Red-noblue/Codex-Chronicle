// 中文说明：验证实际会话控制器装配后的响应式选择、搜索与操作门禁，测试只使用合成会话。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { effect_root, render_effect, flush as flushSync } from 'svelte/internal/client';
import { loadSourceModule } from './source-module.mjs';
const { createSessionWorkbench } = await loadSourceModule('../src/sessions/workbench-controller.svelte.ts');
function fixture() {
  const app={report:{root:'/fixture',conversations:[],files:[],generated_at:'2026-12-01T00:00:00Z'},currentWorkspace:{id:'w1',root:'/fixture'},activeWorkspace:'sessions',activeWrite:null,workspaceRecoveryRequired:false,workspaceRequestVersion:0,inventoryReady:true,removedConversationMessage:''};
  let workbench;
  const dispose=effect_root(()=>{workbench=createSessionWorkbench(async()=>assert.fail('测试不应连接真实服务'),{
    app,archives:{},remote:{state:{}},platform:{checkExecutionDestinations:async()=>false,state:{}},navigateToRoute(){},selectWorkspaceView(){}
  });});
  return {workbench,app,dispose};
}

test('真实装配中的选择计数、搜索结果和执行门禁随子控制器状态更新',()=>{
  const {workbench:w,dispose}=fixture();const seen=[];
  const stop=effect_root(()=>{render_effect(()=>seen.push([w.selectedConversationCount,w.searchHasNoResults,w.operationExecutable]));});
  try {
    w.selectionController.state.selectedConversationIDs=new Set(['c1']);
    w.state.search='example';w.searcher.state.searchExecutedQuery='example';w.searcher.state.searchCompleted=true;
    flushSync();
    assert.deepEqual(seen.at(-1),[1,true,false]);
    w.state.lifecycleWritesEnabled=true;
    w.operationPreviews.state.impactPreview={preview_id:'p1',plan:{status:'prepared'},blocked:false};
    flushSync();
    assert.equal(w.operationExecutable,true);
    w.state.sourcePolicy='readonly';flushSync();
    assert.equal(w.operationExecutable,false);
  } finally {stop();dispose();}
});

test('筛选与提供方状态通过公开方法恢复，实际装配保留原接口字段',()=>{
  const {workbench:w,dispose}=fixture();
  try {
    const filters={...w.currentFilterSnapshot(),search:'关键词',searchScope:'source',cwd:'/fixture/project',cwdExact:'true',minTokens:'5'};
    w.applyFilterSnapshot(filters);
    assert.deepEqual(w.currentFilterSnapshot(),filters);
    w.setOperationOption('permanent_delete',true);
    assert.equal(w.state.operationOptions.trash,false);
    assert.equal(w.state.operationOptions.permanent_delete,true);
    w.summaries.setProviders(['local-deterministic','cloud']);
    assert.equal(w.summaries.state.summaryProviderIDs.length,2);
  } finally {dispose();}
});
