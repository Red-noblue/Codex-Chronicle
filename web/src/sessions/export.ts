// 中文说明：从现有 reader 事件生成 Markdown 与离线 HTML 外壳，不读取原始文件或其他会话数据。
import type { ReaderEvent } from './reader-state';
import type { ReaderPage } from './reader-state';

export function readerPageHasMore(page: Pick<ReaderPage, 'has_more' | 'next_cursor'>): boolean {
  return page.has_more && Boolean(page.next_cursor);
}

export type ReaderExportConversation = {
  id: string;
  title?: string;
  events: ReaderEvent[];
};

export function filterExportEvents(events: ReaderEvent[], includeTechnical: boolean): ReaderEvent[] {
  return includeTechnical ? events : events.filter(event => (event.role === 'user' || event.role === 'assistant') && event.kind !== 'injected_context');
}

export function buildConversationMarkdown(conversations: ReaderExportConversation[], includeTechnical: boolean): string {
  return conversations.map(conversation => {
    const entries = filterExportEvents(conversation.events, includeTechnical);
    const body = entries.map(event => {
      const role = event.role === 'user' ? '用户' : event.role === 'assistant' ? '助手' : `技术证据 · ${event.kind || '事件'}`;
      const timestamp = event.timestamp ? ` · ${event.timestamp}` : '';
      const location = event.relative_path ? ` · ${event.relative_path}${event.line ? `:${event.line}` : ''}` : '';
      const details = [
        event.tool ? `**工具：** ${event.tool.title || event.tool.kind}${event.tool.target ? `\n\n**目标：** \`${event.tool.target}\`` : ''}${event.tool.cwd ? `\n\n**工作目录：** \`${event.tool.cwd}\`` : ''}${event.tool.output ? `\n\n**工具输出：**${event.tool.output_truncated ? '（已截断）' : ''}\n\n~~~text\n${event.tool.output}\n~~~` : ''}` : '',
        event.changes?.length ? `**记录的文件改动：**\n\n${event.changes.map(change => `- ${change.kind} · ${change.status} · ${change.path}${change.move_path ? ` → ${change.move_path}` : ''}${change.added || change.removed ? `（+${change.added} / −${change.removed}）` : ''}${change.diff ? `\n\n~~~diff\n${change.diff}\n~~~` : ''}`).join('\n')}` : '',
        event.truncated ? '（reader 标记此事件正文已截断）' : ''
      ].filter(Boolean).join('\n\n');
      return `## ${role}${timestamp}${location}\n\n${event.text || '（此事件没有可显示的正文）'}${details ? `\n\n${details}` : ''}`;
    }).join('\n\n---\n\n');
    return `# ${conversation.title?.trim() || '未命名会话'}\n\n会话 ID：\`${conversation.id}\`\n\n${body}`;
  }).join('\n\n---\n\n');
}

export function wrapStandaloneExportHTML(title: string, articleHTML: string, styles: string): string {
  const safeTitle = title.replaceAll('&', '&amp;').replaceAll('<', '&lt;').replaceAll('>', '&gt;').replaceAll('"', '&quot;');
  return `<!doctype html><html lang="zh-CN" data-theme="light"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>${safeTitle}</title><style>${styles}</style></head><body><main class="chronicle-export"><header><h1>${safeTitle}</h1><button type="button" id="theme-toggle" aria-label="切换明暗主题">切换明暗主题</button></header><article class="reader-prose">${articleHTML}</article></main><script>document.getElementById('theme-toggle').addEventListener('click',()=>{const root=document.documentElement;root.dataset.theme=root.dataset.theme==='dark'?'light':'dark'});</script></body></html>`;
}
