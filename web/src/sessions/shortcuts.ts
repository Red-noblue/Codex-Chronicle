// 中文说明：集中解析会话库的键盘快捷键，输入控件和原生对话框内不拦截按键。
export type ShortcutAction = 'search' | 'help' | 'close-drawer' | 'move-up' | 'move-down' | 'open' | 'select' | '';

export function resolveShortcut(key: string, options: { editable: boolean; dialogOpen: boolean }): ShortcutAction {
  if (options.dialogOpen || options.editable) return '';
  if (key === '/') return 'search';
  if (key === '?') return 'help';
  if (key === 'Escape') return 'close-drawer';
  if (key === 'ArrowUp') return 'move-up';
  if (key === 'ArrowDown') return 'move-down';
  if (key === 'Enter') return 'open';
  if (key === ' ') return 'select';
  return '';
}
