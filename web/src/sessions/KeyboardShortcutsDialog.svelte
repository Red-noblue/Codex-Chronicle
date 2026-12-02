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

<dialog class="shortcut-dialog" bind:this={dialog} aria-labelledby="shortcut-title" aria-describedby="shortcut-description" on:cancel={() => open = false} on:close={() => open = false}>
  <header><h2 id="shortcut-title">键盘快捷键</h2><button type="button" aria-label="关闭快捷键帮助" on:click={() => open = false}>关闭</button></header>
  <dl>
    <div><dt><kbd>←</kbd><kbd>↑</kbd><kbd>↓</kbd><kbd>→</kbd></dt><dd>按界面位置移动焦点；在会话行上按 ↑ / ↓ 切换会话</dd></div>
    <div><dt><kbd>Tab</kbd></dt><dd>依次移动焦点；Shift + Tab 返回上一项</dd></div>
    <div><dt><kbd>Enter</kbd></dt><dd>打开或执行当前聚焦的控件</dd></div>
    <div><dt><kbd>空格</kbd></dt><dd>操作按钮或复选框；列表视图中选择当前会话</dd></div>
    <div><dt><kbd>/</kbd></dt><dd>聚焦正文搜索</dd></div>
    <div><dt><kbd>Esc</kbd></dt><dd>关闭抽屉或对话框</dd></div>
    <div><dt><kbd>?</kbd></dt><dd>打开此帮助</dd></div>
  </dl>
  <footer>文字输入框和下拉框保留原有按键行为，按 Tab 离开；复选框可用方向键移动、空格勾选。弹窗内的焦点不会移到背景页面。</footer>
</dialog>

<style>
   .shortcut-dialog{width:min(440px,calc(100vw - 24px));padding:0;border:1px solid var(--border-strong);border-radius:var(--radius-dialog);background:var(--bg-surface);color:var(--text-primary);box-shadow:var(--overlay-shadow)}
   .shortcut-dialog::backdrop{background:var(--overlay-backdrop)}.shortcut-dialog header,.shortcut-dialog footer{display:flex;align-items:center;justify-content:space-between;gap:var(--space-3);padding:var(--space-4);border-bottom:1px solid var(--border)}
   .shortcut-dialog h2{margin:0;font-size:var(--font-heading)}.shortcut-dialog header button{min-height:var(--control-touch);padding:var(--space-2) var(--space-3);border:1px solid var(--border);border-radius:var(--radius-control);background:var(--bg-subtle);color:var(--text-primary);cursor:pointer}
   .shortcut-dialog dl{display:grid;gap:var(--space-2);margin:0;padding:var(--space-4)}.shortcut-dialog dl div{display:grid;grid-template-columns:7.75rem minmax(0,1fr);align-items:center;gap:var(--space-3);min-height:var(--control-touch);padding:var(--space-1) 0}.shortcut-dialog dt{display:flex;flex-wrap:wrap;gap:var(--space-1)}.shortcut-dialog dd{margin:0;color:var(--text-secondary);font-size:var(--font-ui)}
   .shortcut-dialog kbd{display:inline-flex;align-items:center;justify-content:center;min-width:1.75rem;min-height:1.75rem;padding:var(--space-1) var(--space-2);border:1px solid var(--border-strong);border-radius:var(--radius-control);background:var(--bg-subtle);box-shadow:inset 0 -1px var(--border);text-align:center;font:inherit;font-variant-numeric:tabular-nums}
   .shortcut-dialog footer{justify-content:flex-start;border-top:1px solid var(--border);border-bottom:0;color:var(--text-muted);font-size:var(--font-caption);line-height:var(--line-ui)}
   .shortcut-dialog :focus-visible{outline:2px solid var(--focus-ring);outline-offset:3px}
   @media (max-width:420px){.shortcut-dialog dl div{grid-template-columns:6.5rem minmax(0,1fr)}}
</style>
