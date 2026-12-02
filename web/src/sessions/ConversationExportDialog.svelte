<!-- 中文说明：导出前展示 reader 事件数量和大小预估，确认后生成本地 Markdown 或离线 HTML 文件。 -->
<script lang="ts">
  import { createEventDispatcher, onDestroy } from 'svelte';
  import { X } from '@lucide/svelte';
  import { formatBytes, formatNumber } from './presentation';
  import { renderReaderMarkdown, highlightReaderCode } from './reader-markdown';
  import { buildConversationMarkdown, readerPageHasMore, wrapStandaloneExportHTML } from './export';
  import type { ConversationSummary } from './models';
  import type { ReaderEvent, ReaderPage } from './reader-state';
  import themeStyles from '../themes.css?inline';
  import tokenStyles from '../ui-tokens.css?inline';
  import readerStyles from './reader.css?inline';

  export let open = false;
  export let title = '导出会话';
  export let selectedIDs: string[] = [];
  export let apiFetch: typeof fetch;

  let dialog: HTMLDialogElement;
  let previousFocus: HTMLElement | null = null;
  let format: 'markdown' | 'html' = 'markdown';
  let includeTechnical = false;
  let loading = false;
  let exporting = false;
  let error = '';
  type ExportPreview = { entry_count: number; estimated_bytes: number; source_text_bytes: number; items: Array<{ conversation_id: string; title: string; entry_count: number }>; error?: string };
  let preview: ExportPreview | null = null;
  let generation = 0;
  let requests: AbortController | null = null;
  const dispatch = createEventDispatcher<{ close: void }>();
  onDestroy(cancelRequests);

  function cancelRequests() {
    generation += 1;
    requests?.abort();
    requests = null;
  }

  function closeExport() {
    cancelRequests();
    loading = false;
    exporting = false;
    open = false;
    dispatch('close');
  }

  $: if (dialog) {
    if (open && !dialog.open) {
      previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null;
      dialog.showModal();
      void preparePreview();
      dialog.querySelector<HTMLButtonElement>('[data-export-close]')?.focus();
    } else if (!open && dialog.open) { cancelRequests(); dialog.close(); previousFocus?.focus(); previousFocus = null; }
  }

  async function preparePreview() {
    cancelRequests();
    const token = generation;
    const controller = new AbortController();
    requests = controller;
    loading = true; exporting = false; error = ''; preview = null;
    try {
      const response = await apiFetch('/api/v1/conversations/export/preview', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, signal: controller.signal,
        body: JSON.stringify({ conversation_ids: selectedIDs, format, include_technical: includeTechnical })
      });
      const body = await response.json() as ExportPreview;
      if (!response.ok || !body?.items) throw new Error(body.error || `导出预估失败（HTTP ${response.status}）`);
      if (token === generation) preview = body;
    } catch (cause) {
      if (token === generation) error = cause instanceof Error ? cause.message : '导出预估失败';
    } finally { if (token === generation) loading = false; }
  }

  async function readConversation(conversation: ConversationSummary, signal: AbortSignal): Promise<ReaderEvent[]> {
    const items: ReaderEvent[] = [];
    let cursor = '';
    let hasMore = true;
    const seen = new Set<string>();
    do {
      signal.throwIfAborted();
      const query = new URLSearchParams({ full: 'true', ...(cursor ? { cursor } : {}) });
      const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(conversation.id)}/reader?${query}`, { signal });
      const page = await response.json() as ReaderPage & { error?: string };
      signal.throwIfAborted();
      if (!response.ok) throw new Error(page.error || `读取 ${conversation.title || conversation.id} 失败（HTTP ${response.status}）`);
      if (!page.complete || page.pending || page.source_changed || page.indexing) throw new Error(`${conversation.title || conversation.id} 的 reader 历史不完整或正在变化，请稍后重试。`);
      items.push(...page.items);
      cursor = page.next_cursor;
      hasMore = page.has_more;
      if (hasMore && cursor && seen.has(cursor)) throw new Error('reader 分页游标重复，已停止导出。');
      if (hasMore && cursor) seen.add(cursor);
    } while (items.length && readerPageHasMore({ has_more: hasMore, next_cursor: cursor }));
    return items;
  }

  async function exportFile() {
    if (!preview || exporting || loading) return;
    cancelRequests();
    const token = generation;
    const controller = new AbortController();
    requests = controller;
    exporting = true; error = '';
    try {
      const exported = [];
      for (const id of selectedIDs) {
        controller.signal.throwIfAborted();
        const detailResponse = await apiFetch(`/api/v1/conversations/${encodeURIComponent(id)}?graph=none&files=summary`, { signal: controller.signal });
        const detail = await detailResponse.json() as { conversation?: ConversationSummary; error?: string };
        controller.signal.throwIfAborted();
        if (!detailResponse.ok || !detail.conversation) throw new Error(detail.error || '所选会话已不存在或不属于当前工作区。');
        const conversation = detail.conversation;
        exported.push({ id, title: conversation.title, events: await readConversation(conversation, controller.signal) });
      }
      if (token !== generation) return;
      const markdown = buildConversationMarkdown(exported, includeTechnical);
      let content = markdown;
      let mime = 'text/markdown;charset=utf-8';
      let extension = 'md';
      if (format === 'html') {
        const htmlBody = renderReaderMarkdown(markdown);
        const holder = document.createElement('div');
        holder.innerHTML = htmlBody;
        await highlightReaderCode(holder, () => token !== generation);
        const styles = `${themeStyles}\n${tokenStyles}\n${readerStyles}\n.chronicle-export{max-width:920px;margin:0 auto;padding:24px;color:var(--text-primary);background:var(--bg-surface);font-family:system-ui,sans-serif}.chronicle-export header{display:flex;justify-content:space-between;align-items:center;border-bottom:1px solid var(--border)}.chronicle-export button{padding:8px 12px;border:1px solid var(--border);border-radius:var(--radius-control);color:var(--text-primary);background:var(--bg-subtle);cursor:pointer}`;
        content = wrapStandaloneExportHTML('Codex Chronicle 会话导出', holder.innerHTML, styles);
        mime = 'text/html;charset=utf-8'; extension = 'html';
      }
      if (token !== generation || !open || controller.signal.aborted) return;
      const blob = new Blob([content], { type: mime });
      const address = URL.createObjectURL(blob);
      const anchor = document.createElement('a');
      anchor.href = address;
      anchor.download = `Codex-Chronicle-${new Date().toISOString().slice(0, 10)}.${extension}`;
      document.body.append(anchor); anchor.click(); anchor.remove(); window.setTimeout(() => URL.revokeObjectURL(address), 60_000);
      closeExport();
    } catch (cause) {
      if (token === generation) error = cause instanceof Error ? cause.message : '导出失败';
    } finally { if (token === generation) exporting = false; }
  }
</script>

<dialog class="conversation-export-dialog" bind:this={dialog} aria-labelledby="conversation-export-title" aria-describedby="conversation-export-description" on:cancel={closeExport} on:close={closeExport}>
  <header><div><h2 id="conversation-export-title">{title}</h2><p id="conversation-export-description">只读取当前 reader 历史；导出前显示条目数量与大小预估。</p></div><button type="button" data-export-close aria-label="关闭导出窗口" on:click={closeExport}><X aria-hidden="true" /></button></header>
  <div class="conversation-export-body">
    <label>导出格式<select bind:value={format} on:change={() => void preparePreview()}><option value="markdown">Markdown</option><option value="html">离线 HTML（含明暗主题）</option></select></label>
    <label class="export-technical"><input type="checkbox" bind:checked={includeTechnical} on:change={() => void preparePreview()} />含技术证据（工具和系统事件）</label>
    {#if preview}<div class="export-estimate" role="status"><strong>{formatNumber(preview.entry_count)} 条消息</strong><span>预计 {formatBytes(preview.estimated_bytes)}</span><small>源正文 {formatBytes(preview.source_text_bytes)}；预估会随标记与排版略有变化。</small><ul>{#each preview.items as item (item.conversation_id)}<li><span>{item.title || '未命名会话'}</span><strong>{formatNumber(item.entry_count)} 条</strong></li>{/each}</ul></div>{:else if loading}<p role="status">正在读取消息并计算预估…</p>{/if}
    {#if error}<div class="export-error" role="alert"><strong>导出未完成</strong><span>消息暂时无法完整读取，请稍后重试。</span><details><summary>查看原因</summary><span class="export-error-detail">{error}</span></details>{#if !preview}<button class="secondary-button" type="button" disabled={loading} on:click={() => void preparePreview()}>重新读取</button>{/if}</div>{/if}
  </div>
  <footer><button class="secondary-button" type="button" on:click={closeExport}>取消</button><button class="primary-button" type="button" disabled={!preview || loading || exporting} on:click={exportFile}>{exporting ? '读取并生成中…' : '确认导出'}</button></footer>
</dialog>

<style>
  .conversation-export-dialog{width:min(520px,calc(100vw - 24px));max-height:calc(100dvh - 32px);padding:0;border:1px solid var(--border-strong);border-radius:var(--radius-dialog);background:var(--bg-surface);color:var(--text-primary);box-shadow:var(--overlay-shadow);overflow:auto}
  .conversation-export-dialog::backdrop{background:var(--overlay-backdrop)}
  .conversation-export-dialog[open]{display:flex;flex-direction:column;overflow:hidden}
  .conversation-export-dialog header,.conversation-export-dialog footer{display:flex;align-items:center;gap:var(--space-3);padding:var(--space-4)}
  .conversation-export-dialog header{flex-shrink:0;border-bottom:1px solid var(--border)}.conversation-export-dialog header div{flex:1;min-width:0}
  .conversation-export-dialog h2{margin:0;font-size:var(--font-heading)}.conversation-export-dialog p{margin:var(--space-1) 0 0;color:var(--text-secondary);font-size:var(--font-caption);line-height:var(--line-ui)}
  .conversation-export-dialog header button{display:grid;place-items:center;width:var(--control-touch);height:var(--control-touch);min-height:var(--control-touch);margin:-.375rem -.375rem -.375rem 0;border:0;border-radius:var(--radius-control);background:transparent;color:var(--text-secondary);cursor:pointer}
  .conversation-export-dialog header button:hover{background:var(--bg-hover);color:var(--text-primary)}
  .conversation-export-body{display:grid;gap:var(--space-4);min-height:0;overflow:auto;padding:var(--space-4)}.conversation-export-body label{display:grid;gap:var(--space-2);font-size:var(--font-ui)}
  .conversation-export-body select{min-height:var(--control-md);padding:6px 8px;border:1px solid var(--border-strong);border-radius:var(--radius-control);background:var(--bg-surface);color:var(--text-primary);font:inherit}
  .conversation-export-body .export-technical{display:flex;align-items:center;min-height:var(--control-touch);padding:var(--space-2) var(--space-3);border:1px solid var(--border);border-radius:var(--radius-control);background:var(--bg-subtle)}
  .export-estimate{display:grid;gap:var(--space-2);padding:var(--space-3);border:1px solid var(--border);border-radius:var(--radius-card);background:var(--bg-subtle)}.export-estimate small{color:var(--text-muted)}.export-estimate ul{max-height:140px;overflow:auto;margin:0;padding-inline-start:20px;color:var(--text-secondary);font-size:var(--font-caption)}
  .export-estimate li{display:grid;grid-template-columns:minmax(0,1fr) auto;gap:var(--space-3);padding-block:var(--space-1)}
  .export-estimate li span{overflow-wrap:anywhere}.export-estimate li strong{text-align:right;font-weight:500;white-space:nowrap}.export-estimate{font-variant-numeric:tabular-nums}
  .export-error{display:grid;gap:var(--space-1);margin:0;padding:var(--space-3);border:1px solid var(--danger-border);border-radius:var(--radius-card);background:var(--danger-bg);color:var(--danger);font-size:var(--font-caption);line-height:var(--line-ui)}.export-error span,.export-error-detail{color:inherit;overflow-wrap:anywhere}
  .conversation-export-dialog footer{flex-shrink:0;justify-content:flex-end;border-top:1px solid var(--border)}
  .conversation-export-dialog footer button{min-height:var(--control-touch)}
  .conversation-export-dialog :focus-visible{outline:2px solid var(--focus-ring);outline-offset:3px}
  @media (prefers-reduced-motion: reduce){.conversation-export-dialog *{scroll-behavior:auto}}
</style>
