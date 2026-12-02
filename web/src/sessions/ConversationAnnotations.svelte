<!-- 中文说明：紧凑的会话标注栏沿用项目颜色和分隔线，收藏、标签与备注只在显式保存后写入。 -->
<script lang="ts">
  import { Star, Tag, ChevronRight, StickyNote } from '@lucide/svelte';
  import TagCombobox from './TagCombobox.svelte';
  export let favorite = false;
  export let tags: string[] = [];
  export let note = '';
  export let ready = false;
  export let conflict = false;
  export let loading = false;
  export let saving = false;
  export let message = '';
  export let conversationID: string;
  export let scope: string;
  export let request: typeof fetch;
  export let onSave: (conversationID: string) => Promise<unknown>;
  export let onReload: (conversationID: string) => Promise<unknown>;
  let expanded = false;
</script>

<details class="conversation-annotation" bind:open={expanded}>
  <summary><Tag size={14} aria-hidden="true" /><span>收藏、标签与备注</span><span class="annotation-preview">{favorite ? '已收藏' : ''}{tags.length ? `${favorite ? ' · ' : ''}${tags.length} 个标签` : ''}{note ? `${favorite || tags.length ? ' · ' : ''}有备注` : ''}</span><ChevronRight class={expanded ? 'expanded' : ''} size={14} aria-hidden="true" /></summary>
  <form aria-busy={loading || saving} on:submit|preventDefault={() => onSave(conversationID)}>
    <div class="annotation-topline"><button type="button" class="annotation-favorite" class:saved={favorite} aria-pressed={favorite} disabled={!ready || loading || saving} on:click={() => favorite = !favorite}><Star size={14} fill={favorite ? 'currentColor' : 'none'} aria-hidden="true" />{favorite ? '已收藏' : '收藏会话'}</button><span>仅当前工作区</span></div>
    <TagCombobox id={`annotation-tags-${conversationID}`} bind:value={tags} {request} {scope} disabled={!ready || loading || saving} />
    <label class="annotation-note" for={`annotation-note-${conversationID}`}><span><StickyNote size={12} aria-hidden="true" />备注</span><textarea id={`annotation-note-${conversationID}`} bind:value={note} maxlength="10000" rows="2" disabled={!ready || loading || saving} placeholder="记录待办或稍后复查的内容…"></textarea></label>
    <div class="annotation-actions"><span role="status">{loading ? '正在读取…' : message || '修改后保存生效'}</span>{#if conflict}<button class="secondary-button" type="button" disabled={loading || saving} on:click={() => { if (window.confirm('读取最新标注将替换当前未保存的草稿，继续？')) void onReload(conversationID); }}>读取最新标注</button>{:else}<button class="secondary-button" type="submit" disabled={!ready || loading || saving}>{saving ? '保存中…' : '保存标注'}</button>{/if}</div>
  </form>
</details>

<style>
  .conversation-annotation { margin: 6px 0 12px; border-top: 1px solid var(--border); border-bottom: 1px solid var(--border); background: transparent; }
  summary { display: flex; align-items: center; gap: 7px; min-height: 36px; list-style: none; cursor: pointer; color: var(--text-secondary); font-size: var(--font-caption); }
  summary::-webkit-details-marker { display: none; }
  .annotation-preview { flex: 1; overflow: hidden; text-align: right; text-overflow: ellipsis; white-space: nowrap; color: var(--text-muted); font-size: 11px; }
  summary :global(svg:last-child) { flex-shrink: 0; transition: transform .15s; }
  summary :global(svg.expanded) { transform: rotate(90deg); }
  form { display: grid; gap: 12px; padding: 2px 0 12px; }
  .annotation-topline { display: flex; align-items: center; justify-content: space-between; gap: 8px; }
  .annotation-topline > span { color: var(--text-muted); font-size: 11px; }
  .annotation-favorite { display: inline-flex; align-items: center; gap: 6px; min-height: 28px; padding: 3px 8px; border: 1px solid var(--border); border-radius: var(--radius-control); color: var(--text-secondary); background: var(--bg-surface); font: inherit; font-size: var(--font-caption); cursor: pointer; }
  .annotation-favorite:hover { background: var(--bg-hover); }
  .annotation-favorite.saved { color: var(--warning); }
  .annotation-note { display: grid; gap: 6px; color: var(--text-secondary); font-size: var(--font-caption); }
  .annotation-note > span { display: flex; align-items: center; gap: 5px; }
  textarea { box-sizing: border-box; width: 100%; min-height: 60px; resize: vertical; padding: 7px 8px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); color: var(--text-primary); background: var(--bg-surface); font: inherit; font-size: var(--font-ui); }
  textarea:focus { outline: 2px solid color-mix(in srgb, var(--accent) 16%, transparent); border-color: var(--accent); }
  .annotation-actions { display: flex; align-items: center; justify-content: space-between; gap: 8px; font-size: 11px; color: var(--text-muted); }
  .annotation-actions > span { min-width: 0; overflow-wrap: anywhere; }
  .annotation-actions > button { flex-shrink: 0; font-size: var(--font-caption); }
  button:disabled { opacity: .6; cursor: not-allowed; }
  button:focus-visible, summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
  @media (prefers-reduced-motion: reduce) { summary :global(svg) { transition: none; } }
</style>
