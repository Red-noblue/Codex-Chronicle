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
  assert.deepEqual(JSON.parse(calls.at(-1)[2]), { favorite: true, tags: ['发布', '回归'], note: '验证完成', expected_updated_at: '' });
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

test('新会话标注读取失败后清空旧草稿并阻止保存，重试成功后恢复编辑', async t => {
  for (const failure of ['http', 'network']) {
    await t.test(failure, async () => {
      const writes = [];
      const old = { conversation_id: 'old', favorite: true, tags: ['旧标签'], note: '旧会话备注' };
      const current = { conversation_id: 'new', favorite: false, tags: [], note: '新会话原有备注' };
      let failRead = true;
      const controller = createConversationAnnotationController(async (url, init) => {
        if (init?.method === 'PUT') {
          writes.push([url, JSON.parse(init.body)]);
          return Response.json({ annotation: { conversation_id: 'new', ...JSON.parse(init.body) } });
        }
        if (String(url).includes('/old/')) return Response.json({ annotation: old });
        if (failRead) {
          if (failure === 'network') throw new TypeError('网络暂时断开');
          return Response.json({ error: '读取暂时失败' }, { status: 503 });
        }
        return Response.json({ annotation: current });
      }, { sourceRoot: () => '/fixture', async onSaved() {} });

      await controller.select('old');
      assert.equal(controller.state.draftNote, old.note);
      await controller.select('new');
      assert.equal(controller.state.draftConversationID, 'new');
      assert.equal(controller.state.draftNote, '');
      assert.equal(controller.state.draftFavorite, false);
      assert.deepEqual(controller.state.draftTags, []);
      assert.equal(controller.state.loading, false);
      assert.equal(controller.state.draftReady, false);
      assert.ok(controller.state.message);
      await controller.save('new');
      assert.deepEqual(writes, []);

      failRead = false;
      await controller.select('new');
      assert.equal(controller.state.draftReady, true);
      assert.equal(controller.state.draftNote, current.note);
      controller.state.draftNote = '新会话修改后的备注';
      await controller.save('new');
      assert.deepEqual(writes, [['/api/v1/conversations/new/annotation', {
        favorite: false, tags: [], note: '新会话修改后的备注', expected_updated_at: ''
      }]]);
    });
  }
});

test('新会话标注仍在读取时不能保存旧草稿', async () => {
  const writes = [];
  let resolveRead;
  const controller = createConversationAnnotationController((url, init) => {
    if (init?.method === 'PUT') {
      writes.push(url);
      return Promise.resolve(Response.json({ annotation: { conversation_id: 'new', favorite: false, tags: [], note: '' } }));
    }
    if (String(url).includes('/old/')) return Promise.resolve(Response.json({
      annotation: { conversation_id: 'old', favorite: true, tags: ['旧标签'], note: '旧备注' }
    }));
    return new Promise(done => { resolveRead = done; });
  }, { sourceRoot: () => '/fixture', async onSaved() {} });
  await controller.select('old');
  const pending = controller.select('new');
  try {
    await controller.save('new');
    assert.deepEqual(writes, []);
    assert.equal(controller.state.draftReady, false);
    assert.equal(controller.state.draftNote, '');
  } finally {
    resolveRead(Response.json({ annotation: { conversation_id: 'new', favorite: false, tags: [], note: '正确的新备注' } }));
    await pending;
  }
  assert.equal(controller.state.draftReady, true);
  assert.equal(controller.state.draftNote, '正确的新备注');
});

test('后台标注刷新不覆盖未保存草稿，冲突时必须重读最新版本再保存', async () => {
  let latest = { conversation_id: 'c1', favorite: false, tags: [], note: '旧备注', updated_at: 'v1' };
  const writes = [];
  const controller = createConversationAnnotationController(async (url, init) => {
    if (init?.method === 'PUT') {
      const body = JSON.parse(init.body); writes.push(body);
      if (body.expected_updated_at !== latest.updated_at) return Response.json({ code: 'annotation_conflict', error: '标注已在其他页面修改' }, { status: 409 });
      latest = { ...latest, favorite: body.favorite, tags: body.tags, note: body.note, updated_at: 'v3' };
    }
    return String(url).startsWith('/api/v1/conversation-annotations') ? Response.json({ items: { c1: latest } }) : Response.json({ annotation: latest });
  }, { sourceRoot: () => '/fixture', async onSaved() {} });
  await controller.select('c1');
  latest = { ...latest, note: '另一页面新备注', updated_at: 'v2' };
  await controller.loadMany(['c1']);
  assert.equal(controller.state.draftNote, latest.note);
  controller.state.draftNote = '我还没保存的草稿';
  latest = { ...latest, note: '另一页面再次保存', updated_at: 'v2b' };
  await controller.loadMany(['c1']);
  assert.equal(controller.state.draftNote, '我还没保存的草稿');
  assert.equal(controller.state.conflict, true);
  await controller.save('c1');
  assert.equal(writes.length, 0);
  await controller.select('c1', true);
  assert.equal(controller.state.draftNote, latest.note);
  controller.state.draftFavorite = true;
  await controller.save('c1');
  assert.equal(writes[0].expected_updated_at, 'v2b');
  assert.equal(latest.note, '另一页面再次保存');
});

test('未收到通知时服务端冲突仍保留当前草稿且阻止重复提交', async () => {
  let writes = 0;
  const controller = createConversationAnnotationController(async (_url, init) => {
    if (init?.method === 'PUT') { writes++; return Response.json({ code: 'annotation_conflict', error: '其他页面已保存' }, { status: 409 }); }
    return Response.json({ annotation: { conversation_id: 'c1', favorite: false, tags: [], note: '原备注', updated_at: 'v1' } });
  }, { sourceRoot: () => '/fixture', async onSaved() {} });
  await controller.select('c1'); controller.state.draftNote = '我的草稿';
  await controller.save('c1'); await controller.save('c1');
  assert.equal(controller.state.draftNote, '我的草稿');
  assert.equal(controller.state.conflict, true);
  assert.equal(writes, 1);
});
