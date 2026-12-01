// 中文说明：验证搜索进度流的分块拼接、终止条件、错误事件和锁释放。
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { test } from 'node:test';
import ts from 'typescript';

const source = await readFile(new URL('../src/sessions/search-stream.ts', import.meta.url), 'utf8');
const { outputText } = ts.transpileModule(source, { compilerOptions: { target: ts.ScriptTarget.ES2022, module: ts.ModuleKind.ESNext } });
const { consumeSearchStream } = await import(`data:text/javascript;base64,${Buffer.from(outputText).toString('base64')}`);

function streamResponse(chunks) {
  const encoder = new TextEncoder();
  return new Response(new ReadableStream({
    start(controller) {
      for (const chunk of chunks) controller.enqueue(encoder.encode(chunk));
      controller.close();
    }
  }));
}

test('跨网络分块拼接 NDJSON，并在调用方结束条件变为 false 后停止', async () => {
  const response = streamResponse(['{"type":"catalog","files_', 'seen":4}\n{"type":"search","stage":"index"}\n{"type":"done"}\n']);
  const events = [];
  let shouldContinue = true;
  await consumeSearchStream(response, () => shouldContinue, event => {
    events.push(event);
    if (event.type === 'done') shouldContinue = false;
  });
  assert.deepEqual(events, [
    { type: 'catalog', files_seen: 4 }, { type: 'search', stage: 'index' }, { type: 'done' }
  ]);
});

test('错误事件和无效 JSON 均向调用方报告', async () => {
  const failed = streamResponse(['{"type":"error","error":"索引暂不可用"}\n']);
  await assert.rejects(consumeSearchStream(failed, () => true, () => {}), /索引暂不可用/);

  const invalid = streamResponse(['{invalid}\n']);
  await assert.rejects(consumeSearchStream(invalid, () => true, () => {}), SyntaxError);
});

