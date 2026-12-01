<!-- 中文说明：列出会话库快捷键；使用原生模态 dialog 管理焦点圈定、Escape 和焦点归还。 -->
<script lang="ts">
  export let open = false;
  let dialog: HTMLDialogElement;
  let previousFocus: HTMLElement | null = null;
  $: if (dialog) {
    if (open && !dialog.open) { previousFocus = document.activeElement instanceof HTMLElement ? document.activeElement : null; dialog.showModal(); dialog.querySelector<HTMLButtonElement>('button')?.focus(); }
    else if (!open && dialog.open) { dialog.close(); previousFocus?.focus(); previousFocus = null; }
  }
</script>

<dialog class="shortcut-dialog" bind:this={dialog} aria-labelledby="shortcut-title" on:cancel={() => open = false} on:close={() => open = false}>
  <header><h2 id="shortcut-title">键盘快捷键</h2><button type="button" aria-label="关闭快捷键帮助" on:click={() => open = false}>关闭</button></header>
  <dl><div><dt><kbd>↑</kbd> / <kbd>↓</kbd></dt><dd>在会话列表移动</dd></div><div><dt><kbd>Enter</kbd></dt><dd>打开当前会话</dd></div><div><dt><kbd>空格</kbd></dt><dd>选择或取消选择当前会话</dd></div><div><dt><kbd>/</kbd></dt><dd>聚焦正文搜索</dd></div><div><dt><kbd>Esc</kbd></dt><dd>关闭抽屉或对话框</dd></div><div><dt><kbd>?</kbd></dt><dd>打开此帮助</dd></div></dl>
  <footer>输入框获得焦点时，上述快捷键不会抢占输入。</footer>
</dialog>

<style>
  .shortcut-dialog{width:min(440px,calc(100vw - 24px));padding:0;border:1px solid var(--border-strong);border-radius:var(--radius-dialog);background:var(--bg-surface);color:var(--text-primary);box-shadow:var(--shadow)}
  .shortcut-dialog::backdrop{background:var(--overlay-backdrop,#0008)}.shortcut-dialog header,.shortcut-dialog footer{display:flex;align-items:center;justify-content:space-between;gap:12px;padding:16px;border-bottom:1px solid var(--border)}
  .shortcut-dialog h2{margin:0;font-size:var(--font-heading)}.shortcut-dialog header button{padding:6px 10px;border:1px solid var(--border);border-radius:var(--radius-control);background:var(--bg-subtle);color:var(--text-primary)}
  .shortcut-dialog dl{display:grid;gap:8px;margin:0;padding:16px}.shortcut-dialog dl div{display:grid;grid-template-columns:125px 1fr;align-items:center;gap:12px}.shortcut-dialog dt{display:flex;gap:4px}.shortcut-dialog dd{margin:0;color:var(--text-secondary);font-size:var(--font-ui)}
  .shortcut-dialog kbd{min-width:20px;padding:3px 6px;border:1px solid var(--border-strong);border-radius:4px;background:var(--bg-subtle);text-align:center;font:inherit}.shortcut-dialog footer{justify-content:flex-start;border-top:1px solid var(--border);border-bottom:0;color:var(--text-muted);font-size:var(--font-caption)}
  .shortcut-dialog :focus-visible{outline:2px solid var(--accent);outline-offset:3px}
</style>
