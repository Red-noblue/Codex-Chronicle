// 中文说明：验证会话标注控制器只调用 archive.db API、保存正确载荷并防止迟到响应污染当前会话。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadSourceModule } from './source-module.mjs';

const { createConversationAnnotationController } = await loadSourceModule('../src/sessions/annotation-controller.svelte.ts');

test('批量读取和保存收藏标签备注，回写后刷新组合筛选列表', async () => {
  const calls = [], refreshed = [];
  let root = '/fixture';
  const annotation = { conversation_id: 'c1', favorite: true, tags: ['发布', '复查'], note: '稍后看' };
  const controller = createConversationAnnotationController(async (url, init) => {
    calls.push([url, init?.method || 'GET', init?.body]);
    return String(url).startsWith('/api/v1/conversation-annotations')
      ? Response.json({ items: { c1: annotation } })
      : Response.json({ annotation });
  }, { sourceRoot: () => root, async onSaved() { refreshed.push(root); } });
  await controller.loadMany(['c1', 'c2']);
  assert.equal(controller.state.items.c1.favorite, true);
  await controller.select('c1');
  assert.deepEqual(controller.state.draftTags, ['发布', '复查']);
  controller.state.draftTags = ['发布', '回归'];
  controller.state.draftNote = '验证完成';
  await controller.save('c1');
  assert.deepEqual(JSON.parse(calls.at(-1)[2]), { favorite: true, tags: ['发布', '回归'], note: '验证完成' });
  assert.deepEqual(refreshed, ['/fixture']);
  assert.equal(controller.state.message, '已保存');
});

test('切换工作区后迟到读取不覆盖新会话草稿', async () => {
  let root = '/first', resolveOld;
  const controller = createConversationAnnotationController(url => String(url).includes('/old/')
    ? new Promise(done => { resolveOld = done; })
    : Promise.resolve(Response.json({ annotation: { conversation_id: 'new', favorite: false, tags: [], note: '' } })), {
    sourceRoot: () => root, async onSaved() {}
  });
  const pending = controller.select('old');
  root = '/second';
  await controller.select('new');
  resolveOld(Response.json({ annotation: { conversation_id: 'old', favorite: true, tags: ['旧'], note: '旧工作区' } }));
  await pending;
  assert.equal(controller.state.draftConversationID, 'new');
  assert.equal(controller.state.draftNote, '');
});
