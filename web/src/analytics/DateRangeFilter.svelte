<!-- 中文说明：UTC 时间范围弹层把快捷范围与自定义草稿分开，只有明确应用才更新统计条件。 -->
<script lang="ts">
  import { createEventDispatcher, tick } from 'svelte';
  import { CalendarDays, Check, ChevronDown } from '@lucide/svelte';
  import { validDate } from './view-state';
  import type { AnalyticsView } from './types';
  export let range: AnalyticsView['range'] = '30d';
  export let from = '';
  export let to = '';
  let host: HTMLDivElement;
  let trigger: HTMLButtonElement;
  let firstDate: HTMLInputElement;
  let open = false;
  let draftCustom = false;
  let draftFrom = '';
  let draftTo = '';
  let error = '';
  const presets: Array<{ value: AnalyticsView['range']; label: string }> = [{ value: '7d', label: '最近 7 天' }, { value: '30d', label: '最近 30 天' }, { value: '90d', label: '最近 90 天' }, { value: 'all', label: '全部日期' }, { value: 'custom', label: '自定义日期' }];
  const dispatch = createEventDispatcher<{ change: Pick<AnalyticsView, 'range' | 'from' | 'to'> }>();
  async function toggle() { if (open) { close(true); return; } draftCustom = range === 'custom'; draftFrom = from; draftTo = to; error = ''; open = true; await tick(); host.querySelector<HTMLButtonElement>(`[data-range="${range}"]`)?.focus(); }
  function close(restore: boolean) { open = false; if (restore) trigger?.focus(); }
  async function select(value: AnalyticsView['range']) { if (value === 'custom') { draftCustom = true; await tick(); firstDate?.focus(); } else { dispatch('change', { range: value, from: '', to: '' }); close(true); } }
  function apply() { if (!validDate(draftFrom) || !validDate(draftTo) || draftFrom > draftTo) { error = '请选择有效日期，开始日期不能晚于结束日期。'; return; } dispatch('change', { range: 'custom', from: draftFrom, to: draftTo }); close(true); }
  function keydown(event: KeyboardEvent) {
    if (event.key === 'Escape') { event.preventDefault(); event.stopPropagation(); close(true); }
    else if ((event.key === 'ArrowDown' || event.key === 'ArrowUp') && (event.target as HTMLElement).matches('[data-range]')) { event.preventDefault(); const buttons = Array.from(host.querySelectorAll<HTMLButtonElement>('[data-range]')); const i = buttons.indexOf(event.target as HTMLButtonElement); buttons[Math.max(0, Math.min(buttons.length - 1, i + (event.key === 'ArrowDown' ? 1 : -1)))]?.focus(); }
    else if (event.key === 'Enter' && (event.target as HTMLElement).matches('input')) { event.preventDefault(); apply(); }
  }
</script>
<svelte:window on:pointerdown={(event) => { if (open && !host.contains(event.target as Node)) close(false); }} />
<div class="analytics-date-filter" bind:this={host} on:focusout={(event) => { if (open && event.relatedTarget && !host.contains(event.relatedTarget as Node)) close(false); }}>
  <label for="analytics-date-trigger">时间范围</label>
  <button type="button" id="analytics-date-trigger" bind:this={trigger} aria-label={`统计时间范围：${presets.find(preset => preset.value === range)?.label}`} aria-expanded={open} aria-haspopup="dialog" on:click={toggle} on:keydown={(event) => { if (event.key === 'ArrowDown') { event.preventDefault(); void toggle(); } }}><CalendarDays aria-hidden="true" /><span>{range === 'custom' ? `${from} 至 ${to}` : presets.find(preset => preset.value === range)?.label}</span><ChevronDown aria-hidden="true" /></button>
  {#if open}
    <div class="analytics-date-popup" role="dialog" aria-label="选择统计日期范围" tabindex="-1" on:keydown={keydown}>
      <div class="analytics-date-presets">{#each presets as preset}<button type="button" data-range={preset.value} aria-pressed={range === preset.value} on:click={() => select(preset.value)}><span>{preset.label}</span>{#if range === preset.value}<Check aria-hidden="true" />{/if}</button>{/each}</div>
      {#if draftCustom}<div class="analytics-custom-dates"><label>开始日期<input type="date" bind:this={firstDate} bind:value={draftFrom} aria-label="统计开始日期" /></label><label>结束日期<input type="date" bind:value={draftTo} aria-label="统计结束日期" /></label>{#if error}<p role="alert">{error}</p>{/if}<button type="button" class="secondary-button" on:click={apply}>应用日期</button></div>{/if}
      <small>按 UTC 日期统计，包含起止当天。</small>
    </div>
  {/if}
</div>
<style>
  .analytics-date-filter { position: relative; display: grid; flex: 1 1 190px; gap: 5px; min-width: 0; max-width: 260px; }label { display: grid; gap: 5px; color: var(--text-muted); font-size: var(--font-caption); }
  button { color: var(--text-primary); font: inherit; font-size: var(--font-ui); cursor: pointer; }#analytics-date-trigger { display: flex; align-items: center; gap: 8px; width: 100%; min-height: var(--control-md); padding: 7px 10px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); background: var(--bg-surface); }#analytics-date-trigger span { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; text-align: start; }#analytics-date-trigger:hover { background: var(--bg-hover); }#analytics-date-trigger[aria-expanded='true'] { border-color: var(--accent); }:global(.analytics-date-filter svg) { width: 15px; height: 15px; flex: 0 0 auto; }
  .analytics-date-popup { position: absolute; z-index: 90; top: calc(100% + 5px); left: 0; width: min(310px, calc(100vw - 32px)); padding: 5px; border: 1px solid var(--border-strong); border-radius: var(--radius-panel); background: var(--bg-surface); box-shadow: var(--shadow); }.analytics-date-presets { display: grid; }.analytics-date-presets button { display: flex; justify-content: space-between; align-items: center; min-height: 34px; padding: 7px 9px; border: 0; border-radius: var(--radius-control); background: transparent; text-align: start; }.analytics-date-presets button:hover { background: var(--bg-hover); }.analytics-date-presets [aria-pressed='true'] { color: var(--accent); background: var(--bg-selected); }.analytics-date-popup > small { display: block; padding: 9px; color: var(--text-muted); font-size: var(--font-caption); }
  .analytics-custom-dates { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; padding: 12px 8px 8px; border-top: 1px solid var(--border); }.analytics-custom-dates input { box-sizing: border-box; width: 100%; min-width: 0; min-height: var(--control-md); padding: 6px; border: 1px solid var(--border-strong); border-radius: var(--radius-control); background: var(--bg-surface); color: var(--text-primary); font: inherit; }.analytics-custom-dates p { grid-column: 1 / -1; margin: 0; color: var(--danger, #b84444); font-size: var(--font-caption); }.analytics-custom-dates > button { grid-column: 1 / -1; justify-self: end; }
  @media(max-width:700px) { .analytics-date-filter { max-width: none; flex-basis: 140px; } }
  @media(pointer:coarse) { #analytics-date-trigger,.analytics-date-presets button { min-height: var(--control-touch); } }
</style>
