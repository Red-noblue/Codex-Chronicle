// 中文说明：读取搜索接口的 NDJSON 事件流，并确保请求失效时停止读取、释放流锁。
import type { SearchStreamEvent } from './models';

export async function consumeSearchStream(response: Response, shouldContinue: () => boolean, consume: (event: SearchStreamEvent) => void) {
  const reader = response.body!.pipeThrough(new TextDecoderStream()).getReader();
  let pending = '';
  try {
    while (shouldContinue()) {
      const { done, value } = await reader.read();
      if (!shouldContinue()) return;
      if (done) break;
      pending += value;
      const lines = pending.split('\n');
      pending = lines.pop() ?? '';
      for (const line of lines) {
        if (!line.trim()) continue;
        const event = JSON.parse(line) as SearchStreamEvent;
        if (event.type === 'error') throw new Error(event.error);
        consume(event);
      }
    }
  } finally {
    reader.releaseLock();
  }
}
