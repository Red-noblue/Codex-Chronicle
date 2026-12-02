// 中文说明：验证实际会话控制器装配后的响应式选择、搜索与操作门禁，测试只使用合成会话。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { effect_root, render_effect, flush as flushSync, proxy } from 'svelte/internal/client';
import { loadSourceModule } from './source-module.mjs';
const { createSessionWorkbench } = await loadSourceModule('../src/sessions/workbench-controller.svelte.ts');
function fixture(request = async()=>assert.fail('测试不应连接真实服务')) {
  const app=proxy({report:{root:'/fixture',conversations:[],files:[],generated_at:'2026-12-01T00:00:00Z'},currentWorkspace:{id:'w1',root:'/fixture'},activeWorkspace:'sessions',activeWrite:null,workspaceRecoveryRequired:false,workspaceRequestVersion:0,inventoryReady:true,removedConversationMessage:''});
  let workbench;
  const dispose=effect_root(()=>{workbench=createSessionWorkbench(request,{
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

test('滚动追加第二页时补全新增会话的收藏标签，不重读前一页标注', async () => {
  const calls = [];
  const {workbench:w,app,dispose}=fixture(async path => {
    calls.push(String(path));
    if (String(path).startsWith('/api/v1/conversation-annotations')) return Response.json({items:{c201:{conversation_id:'c201',favorite:true,tags:['第二页标签'],note:'',updated_at:'v1'}}});
    return Response.json({items:[{id:'c201',rollout_paths:[],related_asset_paths:[],status:'stable',token_usage:{total_tokens:0}}],total:201});
  });
  try {
    app.report.conversations=Array.from({length:200},(_,i)=>({id:`c${i+1}`,rollout_paths:[],related_asset_paths:[],token_usage:{total_tokens:0}}));
    w.conversationList.state.conversationOffset=200;
    w.conversationList.state.conversationTotal=201;
    await w.loadMoreConversations();
    assert.equal(app.report.conversations.length,201);
    assert.equal(w.annotations.state.items.c201?.favorite,true);
    assert.deepEqual(w.annotations.state.items.c201.tags,['第二页标签']);
    assert.equal(calls.filter(path=>path.startsWith('/api/v1/conversation-annotations')).length,1);
    assert.equal(new URL(calls.at(-1),'http://fixture').searchParams.get('ids'),'c201');
  } finally {dispose();}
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
