<!-- 中文说明：可搜索的已有标签选择器；会话编辑允许 Enter 创建，筛选只接受已有标签。 -->
<script lang="ts">
  import { createEventDispatcher, onDestroy } from 'svelte';
  import { Tag, X, Check, Plus, ChevronDown } from '@lucide/svelte';
  import { commitTag, tagKey, type TagOption } from './tags';
  export let value: string[] = [];
  export let request: typeof fetch;
  export let scope: string;
  export let id: string;
  export let label = '标签';
  export let disabled = false;
  export let multiple = true;
  export let allowCreate = true;
  let query = '';
  let options: TagOption[] = [];
  let expanded = false;
  let loading = false;
  let error = '';
  let hasMore = false;
  let active = -1;
  let input: HTMLInputElement;
  let root: HTMLDivElement;
  let controller: AbortController | undefined;
  let requestNumber = 0;
  let optionsQuery = '';
  let loadedScope = scope;
  const dispatch = createEventDispatcher<{ change: string[] }>();
  $: matches = options.filter(option => !value.some(tag => tagKey(tag) === tagKey(option.name)));
  $: exact = options.find(option => tagKey(option.name) === tagKey(query));
  $: canCreate = allowCreate && !!query.trim() && !exact && !value.some(tag => tagKey(tag) === tagKey(query));
  $: if (scope !== loadedScope) { loadedScope = scope; controller?.abort(); requestNumber += 1; options = []; expanded = false; query = ''; error = ''; loading = false; active = -1; }
  onDestroy(() => { requestNumber += 1; controller?.abort(); });
  async function load() {
    if (disabled) return;
    const search = query.trim();
    if (loading && optionsQuery === search) return;
    if (optionsQuery !== search) options = [];
    optionsQuery = search;
    const token = ++requestNumber;
    const workspace = scope;
    controller?.abort(); controller = new AbortController();
    loading = true; active = -1; error = '';
    try {
      const response = await request(`/api/v1/conversation-tags?${new URLSearchParams({ q: search, limit: '20' })}`, { cache: 'no-store', signal: controller.signal });
      const body = await response.json() as { tags?: TagOption[]; has_more?: boolean; error?: string };
      if (!response.ok || !Array.isArray(body.tags)) throw new Error(body.error || '暂时无法读取已有标签');
      if (workspace !== scope || token !== requestNumber) return;
      options = body.tags; hasMore = body.has_more === true;
    } catch (cause) {
      if (workspace === scope && token === requestNumber && !(cause instanceof DOMException && cause.name === 'AbortError')) error = cause instanceof Error ? cause.message : '读取标签失败';
    } finally { if (token === requestNumber) loading = false; }
  }
  function update(next: string[]) { value = next; dispatch('change', next); }
  function choose(text: string) {
    try {
      const next = commitTag(text, options, multiple ? value : [], allowCreate);
      if (!next.length && !allowCreate) return;
      update(next); query = ''; active = -1; error = ''; expanded = false;
      input?.focus();
    } catch (cause) { error = cause instanceof Error ? cause.message : '标签无效'; }
  }
  function keydown(event: KeyboardEvent) {
    if (event.isComposing || event.keyCode === 229) return;
    if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault(); event.stopPropagation();
      if (!expanded) { expanded = true; void load(); return; }
      if (matches.length) active = (active + (event.key === 'ArrowDown' ? 1 : -1) + matches.length) % matches.length;
    } else if (event.key === 'Enter') {
      event.preventDefault(); event.stopPropagation();
      if (active >= 0 && matches[active]) choose(matches[active].name);
      else if (query.trim() && (allowCreate || exact)) choose(exact?.name ?? query);
      else { expanded = true; void load(); }
    } else if (event.key === 'Tab' && expanded && query.trim()) {
      const match = matches[active >= 0 ? active : 0] ?? exact;
      if (match) { event.preventDefault(); event.stopPropagation(); choose(match.name); }
      expanded = false;
    } else if (event.key === 'Escape' && expanded) {
      event.preventDefault(); event.stopPropagation(); expanded = false;
    }
  }
</script>

<div class="tag-picker" bind:this={root} on:focusout={event => { if (!root.contains(event.relatedTarget as Node)) { expanded = false; query = ''; } }}>
  <label class="tag-picker-label" for={id}>{label}</label>
  <div class="tag-picker-control" class:disabled>
    <div class="tag-picker-values">
      {#each value as tag (tag)}
        <span class="tag-picker-chip"><Tag size={11} aria-hidden="true" /><span>{tag}</span><button type="button" disabled={disabled} aria-label={`移除标签 ${tag}`} on:click={() => update(value.filter(item => item !== tag))}><X size={12} aria-hidden="true" /></button></span>
      {/each}
      <input bind:this={input} {id} bind:value={query} {disabled} role="combobox" aria-label={label} aria-autocomplete="list" aria-expanded={expanded} aria-controls={`${id}-options`} aria-describedby={`${id}-hint`} aria-activedescendant={expanded && active >= 0 ? `${id}-option-${active}` : undefined} autocomplete="off" placeholder={value.length ? (multiple ? '继续添加…' : '更换标签…') : allowCreate ? '搜索或新建标签…' : '选择已有标签…'}
        on:focus={() => { expanded = true; void load(); }} on:input={event => { query = event.currentTarget.value; expanded = true; void load(); }} on:keydown={keydown} />
    </div>
    <button type="button" class="tag-picker-toggle" disabled={disabled} aria-label="展开已有标签" aria-expanded={expanded} on:click={() => { input.focus(); expanded = true; void load(); }}><ChevronDown size={14} aria-hidden="true" /></button>
  </div>
  {#if expanded}
    <div class="tag-picker-menu">
      <div class="tag-picker-options" id={`${id}-options`} role="listbox" aria-label="已有标签" aria-busy={loading}>
        {#each matches as option, index (option.name)}
          <button type="button" role="option" aria-selected={active === index} tabindex="-1" id={`${id}-option-${index}`} class:active={active === index} on:mousedown|preventDefault on:click={() => choose(option.name)}>
            <Tag size={13} aria-hidden="true" /><span>{option.name}</span><small>{option.count}</small>{#if active === index}<Check size={13} aria-hidden="true" />{/if}
          </button>
        {/each}
      </div>
      {#if loading}<div class="tag-picker-note" role="status">正在读取已有标签…</div>
      {:else if error}<div class="tag-picker-note" role="alert">{error}<button type="button" on:mousedown|preventDefault on:click={load}>重试</button></div>
      {:else if !matches.length && !canCreate}<div class="tag-picker-note">{query.trim() ? '没有匹配的已有标签' : value.length ? '没有其他标签' : '当前工作区还没有标签'}</div>{/if}
      {#if canCreate}<button type="button" class="tag-picker-create" on:mousedown|preventDefault on:click={() => choose(query)}><Plus size={13} aria-hidden="true" /><span>新建“{query.trim()}”</span><kbd>Enter</kbd></button>{/if}
      {#if hasMore && !loading}<div class="tag-picker-note">继续输入以缩小范围</div>{/if}
    </div>
  {/if}
  <small id={`${id}-hint`} class="tag-picker-hint">{allowCreate ? 'Enter 新建 · Tab 选用匹配项' : '输入搜索 · Tab 或点击选择'}</small>
  {#if error && !expanded}<small role="alert">{error}</small>{/if}
</div>

<style>
  .tag-picker { min-width: 0; position: relative; font-size: var(--font-ui); }
  .tag-picker-label { display: block; margin-bottom: 6px; color: var(--text-secondary); font-size: var(--font-caption); font-weight: 500; }
  .tag-picker-control { display: flex; align-items: center; gap: 4px; min-height: 34px; padding: 4px 6px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); background: var(--bg-surface); }
  .tag-picker-control:focus-within { border-color: var(--accent); outline: 2px solid color-mix(in srgb, var(--accent) 16%, transparent); }
  .tag-picker-values { display: flex; flex: 1; flex-wrap: wrap; align-items: center; gap: 5px; min-width: 0; }
  .tag-picker-values input { flex: 1 1 125px; box-sizing: border-box; width: 100%; min-width: 60px; min-height: 24px; padding: 0 3px; border: 0; outline: 0; background: transparent; color: var(--text-primary); font: inherit; }
  .tag-picker-chip { display: inline-flex; align-items: center; gap: 4px; max-width: 100%; padding: 2px 4px 2px 6px; border: 1px solid var(--border); border-radius: var(--radius-control); background: var(--bg-subtle); color: var(--text-secondary); font-size: var(--font-caption); }
  .tag-picker-chip > span { min-width: 0; overflow-wrap: anywhere; }
  .tag-picker-chip button, .tag-picker-toggle { display: inline-grid; place-items: center; flex: 0 0 auto; min-height: 22px; width: 22px; padding: 0; border: 0; border-radius: 3px; background: transparent; color: var(--text-muted); cursor: pointer; }
  .tag-picker-chip button:hover, .tag-picker-toggle:hover { background: var(--bg-hover); color: var(--text-primary); }
  .tag-picker-menu { position: absolute; top: calc(100% - 13px); left: 0; right: 0; z-index: 12; padding: 4px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); background: var(--bg-surface); box-shadow: var(--overlay-shadow); }
  .tag-picker-options { max-height: 180px; overflow-y: auto; }
  .tag-picker-options button, .tag-picker-create { display: flex; align-items: center; gap: 8px; box-sizing: border-box; width: 100%; padding: 7px 8px; border: 0; border-radius: 4px; background: transparent; color: var(--text-primary); font: inherit; text-align: left; cursor: pointer; }
  .tag-picker-options button.active, .tag-picker-options button:hover, .tag-picker-create:hover { background: var(--bg-hover); }
  .tag-picker-options button > span, .tag-picker-create > span { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .tag-picker-options small, .tag-picker-create kbd { color: var(--text-muted); font-size: var(--font-caption); }
  .tag-picker-note { display: flex; align-items: center; justify-content: space-between; gap: 8px; padding: 8px; font-size: var(--font-caption); color: var(--text-muted); }
  .tag-picker-note button { padding: 0; border: 0; background: none; color: var(--accent); cursor: pointer; }
  .tag-picker-hint { display: block; margin-top: 4px; color: var(--text-muted); font-size: 11px; }
  .disabled { opacity: .6; }
  button:focus-visible { outline: 2px solid var(--accent); outline-offset: 2px; }
</style>
