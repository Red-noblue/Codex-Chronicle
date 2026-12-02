<!-- 中文说明：统计筛选与排序共用的可搜索选择器；只选已有值，支持键盘、焦点归还和窄屏弹层。 -->
<script lang="ts">
  import { createEventDispatcher, tick } from 'svelte';
  import { Check, ChevronDown, Search } from '@lucide/svelte';
  export let name: string;
  export let label: string;
  export let value = '';
  export let options: Array<{ value: string; label: string; detail?: string; count?: number }> = [];
  export let showLabel = true;
  let host: HTMLDivElement;
  let trigger: HTMLButtonElement;
  let search: HTMLInputElement;
  let open = false;
  let query = '';
  let active = 0;
  let upwards = false;
  let alignEnd = false;
  const dispatch = createEventDispatcher<{ change: string }>();
  $: listID = `analytics-select-${name}`;
  $: selected = options.find(option => option.value === value);
  $: matches = options.filter(option => `${option.label} ${option.detail || ''} ${option.value}`.toLocaleLowerCase().includes(query.trim().toLocaleLowerCase()));
  async function toggle() {
    if (open) { close(true); return; }
    query = ''; active = Math.max(0, options.findIndex(option => option.value === value));
    const rect = host.getBoundingClientRect(); upwards = rect.bottom + 310 > innerHeight && rect.top > 310; alignEnd = rect.left + Math.max(rect.width, 240) > innerWidth - 12;
    open = true; await tick(); search?.focus(); reveal();
  }
  function close(restore: boolean) { open = false; if (restore) trigger?.focus(); }
  function select(option: typeof options[number]) { value = option.value; dispatch('change', value); close(true); }
  function reveal() { host?.querySelector(`#${listID}-option-${active}`)?.scrollIntoView({ block: 'nearest' }); }
  async function keydown(event: KeyboardEvent) {
    if (event.isComposing) return;
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(true); }
    else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault(); event.stopPropagation(); active = Math.max(0, Math.min(matches.length - 1, active + (event.key === 'ArrowDown' ? 1 : -1))); await tick(); reveal();
    } else if (event.key === 'Enter') { event.preventDefault(); if (matches[active]) select(matches[active]); }
    else if (event.key === 'Tab') window.setTimeout(() => close(false), 0);
  }
  function outside(event: PointerEvent) { if (open && !host.contains(event.target as Node)) close(false); }
</script>
<svelte:window on:pointerdown={outside} />
<div class="analytics-filter-select" class:compact={!showLabel} bind:this={host} data-filter={name}>
  {#if showLabel}<label for={`${listID}-trigger`}>{label}</label>{/if}
  <button class="analytics-select-trigger" id={`${listID}-trigger`} bind:this={trigger} type="button" aria-label={`${label}：${selected?.label || value}`} aria-haspopup="listbox" aria-expanded={open} aria-controls={listID} title={selected?.detail || value || selected?.label} on:click={toggle} on:keydown={(event) => { if (event.key === 'ArrowDown' || event.key === 'ArrowUp') { event.preventDefault(); void toggle(); } }}><span>{selected?.label || value || '全部'}</span><ChevronDown aria-hidden="true" /></button>
  {#if open}
    <div class="analytics-select-popup" class:upwards class:align-end={alignEnd}>
      <div class="analytics-select-search"><Search aria-hidden="true" /><input bind:this={search} value={query} on:input={(event) => { query = event.currentTarget.value; active = 0; }} on:keydown={keydown} placeholder={`搜索${label}`} aria-label={`搜索${label}选项`} role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls={listID} aria-activedescendant={matches[active] ? `${listID}-option-${active}` : undefined} /></div>
      <div id={listID} class="analytics-select-options" role="listbox" aria-label={`${label}选项`}>
        {#each matches as option, index (option.value)}
          <button type="button" role="option" tabindex="-1" id={`${listID}-option-${index}`} aria-selected={value === option.value} class:highlighted={index === active} on:mousemove={() => active = index} on:click={() => select(option)} title={option.detail || option.label}>
            <span class="analytics-select-check">{#if value === option.value}<Check aria-hidden="true" />{/if}</span><span class="analytics-select-option-name"><strong>{option.label}</strong>{#if option.detail && option.detail !== option.label}<small>{option.detail}</small>{/if}</span>{#if option.count !== undefined}<span class="analytics-select-count">{option.count.toLocaleString('zh-CN')}</span>{/if}
          </button>
        {:else}<p role="status">没有匹配的选项</p>{/each}
      </div>
    </div>
  {/if}
</div>
<style>
  .analytics-filter-select { position: relative; display: grid; flex: 1 1 170px; gap: 5px; min-width: 0; max-width: 240px; }
  label { color: var(--text-muted); font-size: var(--font-caption); }
  .analytics-select-trigger { display: flex; align-items: center; justify-content: space-between; gap: 10px; min-width: 0; width: 100%; min-height: var(--control-md); padding: 7px 10px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); background: var(--bg-surface); color: var(--text-primary); font: inherit; font-size: var(--font-ui); cursor: pointer; }
  .analytics-select-trigger:hover { background: var(--bg-hover); }.analytics-select-trigger[aria-expanded='true'] { border-color: var(--accent); }.analytics-select-trigger > span { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  :global(.analytics-filter-select svg) { width: 15px; height: 15px; flex: 0 0 auto; }
  .analytics-select-popup { position: absolute; z-index: 90; top: calc(100% + 5px); left: 0; width: max(100%, 240px); max-width: min(420px, calc(100vw - 24px)); border: 1px solid var(--border-strong); border-radius: var(--radius-panel); background: var(--bg-surface); color: var(--text-primary); box-shadow: var(--shadow); overflow: hidden; }
  .analytics-select-popup.upwards { top: auto; bottom: calc(100% + 5px); }.analytics-select-popup.align-end { left: auto; right: 0; }
  .analytics-select-search { display: flex; align-items: center; gap: 7px; padding: 9px; border-bottom: 1px solid var(--border); color: var(--text-muted); }.analytics-select-search input { box-sizing: border-box; width: 100%; min-width: 0; min-height: 28px; padding: 2px 0; border: 0; background: transparent; color: var(--text-primary); font: inherit; font-size: var(--font-ui); }.analytics-select-search input:focus-visible { outline-offset: 2px; }
  .analytics-select-options { max-height: 240px; padding: 4px; overflow-y: auto; overscroll-behavior: contain; }.analytics-select-options button { display: flex; align-items: center; gap: 8px; width: 100%; min-width: 0; min-height: 36px; padding: 7px; border: 0; border-radius: var(--radius-control); background: transparent; color: var(--text-primary); text-align: start; cursor: pointer; font: inherit; font-size: var(--font-ui); }.analytics-select-options .highlighted { background: var(--bg-hover); }.analytics-select-options [aria-selected='true'] { color: var(--accent); }.analytics-select-options p { margin: 0; padding: 14px 10px; color: var(--text-muted); font-size: var(--font-ui); }
  .analytics-select-check { width: 15px; flex: 0 0 15px; }.analytics-select-option-name { min-width: 0; flex: 1; }.analytics-select-option-name strong { display: block; overflow: hidden; text-overflow: ellipsis; font-weight: 500; }.analytics-select-option-name small { display: block; margin-top: 3px; color: var(--text-muted); font-size: var(--font-caption); overflow-wrap: anywhere; }.analytics-select-count { flex: 0 0 auto; color: var(--text-muted); font-size: var(--font-caption); font-variant-numeric: tabular-nums; }
  .compact { flex: 0 1 132px; max-width: 150px; }.compact .analytics-select-trigger { font-size: var(--font-caption); }
  @media(max-width:700px) { .analytics-filter-select:not(.compact) { max-width: none; flex-basis: 140px; } }
  @media(pointer:coarse) { .analytics-select-trigger,.analytics-select-options button { min-height: var(--control-touch); } }
</style>
