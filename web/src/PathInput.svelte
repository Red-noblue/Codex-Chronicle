<!-- 中文说明：保留可编辑路径输入框，按字段提供系统选择按钮；只回填选择结果，不保存或执行操作。 -->
<script context="module" lang="ts">
  import { writable } from 'svelte/store';
  const pathPickerBusy = writable(false);
</script>

<script lang="ts">
  import { onDestroy, onMount } from 'svelte';
  import { File, FolderOpen, LoaderCircle } from '@lucide/svelte';
  import { choosePath, pathPickerAvailability, type PathPickerAvailability, type PathPickerKind } from './path-picker';

  export let value = '';
  export let request: typeof fetch;
  export let label: string;
  export let id: string | undefined = undefined;
  export let placeholder = '';
  export let disabled = false;
  export let required = false;
  export let maxlength = 32768;
  export let kinds: PathPickerKind[] = ['directory'];
  export let title = '';
  export let buttonLabel = '';
  export let initialPath = '';
  export let appendName: string | (() => string) = '';
  export let location: 'remote-recovery' | undefined = undefined;

  let availability: PathPickerAvailability | undefined;
  let activeKind: PathPickerKind | undefined;
  let message = '';
  let alive = true;
  let controller: AbortController | undefined;

  onMount(() => {
    void pathPickerAvailability(request).then((result) => { if (alive) availability = result; });
  });
  onDestroy(() => { alive = false; controller?.abort(); });

  async function pick(kind: PathPickerKind) {
    if (disabled || $pathPickerBusy || !availability?.available) return;
    const original = value;
    controller = new AbortController();
    activeKind = kind;
    message = '';
    pathPickerBusy.set(true);
    try {
      const selected = await choosePath(request, {
        kind, initial_path: initialPath || value, title: title || label,
        append_name: kind === 'directory' ? (typeof appendName === 'function' ? appendName() : appendName) || undefined : undefined, location,
      }, controller.signal);
      if (!alive || selected === null) return;
      if (value !== original) {
        message = '路径已手动修改，本次选择未覆盖输入。';
        return;
      }
      value = selected;
    } catch (error) {
      if (alive && !controller.signal.aborted) message = error instanceof Error ? error.message : '选择失败，可继续手动输入路径';
    } finally {
      activeKind = undefined;
      controller = undefined;
      pathPickerBusy.set(false);
    }
  }
</script>

<div class="path-input">
  <div class="path-input-row">
    <input {id} bind:value {placeholder} {disabled} {required} {maxlength} aria-label={label} autocomplete="off" spellcheck="false" on:input={() => message = ''} />
    <div class="path-input-actions">
      {#each kinds as kind}
        <button type="button" class="secondary-button path-input-pick" aria-label={`${kind === 'file' ? '选择文件' : buttonLabel || '选择文件夹'}：${label}`} title={availability?.available ? title || label : availability?.reason || '正在连接系统选择窗口'} disabled={disabled || $pathPickerBusy || !availability?.available} on:click={() => pick(kind)}>
          {#if activeKind === kind}<LoaderCircle size={14} class="path-input-spinner" />{:else if kind === 'file'}<File size={14} />{:else}<FolderOpen size={14} />{/if}
          <span>{activeKind === kind ? '选择中…' : kinds.length === 1 && buttonLabel ? buttonLabel : kind === 'file' ? '选择文件' : '选择文件夹'}</span>
        </button>
      {/each}
    </div>
  </div>
  {#if message}<small class="path-input-message" role="status">{message}</small>{/if}
</div>

<style>
  .path-input { min-width: 0; width: 100%; }
  .path-input-row { display: grid; grid-template-columns: minmax(0, 1fr) auto; align-items: center; gap: 7px; min-width: 0; }
  .path-input-row input { width: 100%; min-width: 0; }
  .path-input-actions { display: flex; flex-wrap: wrap; gap: 5px; }
  .path-input-pick { display: inline-flex; align-items: center; justify-content: center; gap: 5px; white-space: nowrap; }
  .path-input-message { display: block; margin-top: 5px; color: var(--text-secondary); font-size: var(--font-caption); overflow-wrap: anywhere; }
  :global(.path-input-spinner) { animation: path-input-spin 1s linear infinite; }
  @keyframes path-input-spin { to { transform: rotate(360deg); } }
  @media (max-width: 540px) { .path-input-row { grid-template-columns: minmax(0, 1fr); } .path-input-actions { justify-content: flex-end; } }
  @media (prefers-reduced-motion: reduce) { :global(.path-input-spinner) { animation: none; } }
</style>
