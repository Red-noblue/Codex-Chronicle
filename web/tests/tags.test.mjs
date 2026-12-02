// 中文说明：验证标签大小写复用、Enter 自定义创建、筛选只用已有项和数量限制。
import assert from 'node:assert/strict';
import { test } from 'node:test';
import { loadSourceModule } from './source-module.mjs';
const { commitTag } = await loadSourceModule('../src/sessions/tags.ts');
const saved = [{ name: '论文书写', count: 3 }, { name: 'Review', count: 1 }];
test('新增标签、同名复用，忽略大小写且不重复', () => {
 assert.deepEqual(commitTag(' 新标签 ', saved, []), ['新标签']);
 assert.deepEqual(commitTag('论文书写', saved, []), ['论文书写']);
 assert.deepEqual(commitTag('review', saved, []), ['Review']);
 assert.deepEqual(commitTag('Review', saved, ['review']), ['review']);
 assert.deepEqual(commitTag('论文', saved, []), ['论文']);
});
test('筛选不能新建标签，已有标签可直接复用', () => {
 assert.deepEqual(commitTag('不存在', saved, [], false), []);
 assert.deepEqual(commitTag('论文书写', saved, [], false), ['论文书写']);
});
test('标签按字符限制长度、禁止控制字符、每个会话最多20项', () => {
 assert.throws(() => commitTag('长'.repeat(41), saved, []), /40/);
 assert.throws(() => commitTag('坏\u0000标签', saved, []), /控制/);
 assert.throws(() => commitTag('新标签', saved, Array.from({length:20},(_,i)=>String(i))), /20/);
 assert.deepEqual(commitTag('含，逗号', saved, []), ['含，逗号']);
});
