// 中文说明：按界面位置移动可操作控件的焦点，保留编辑控件原生按键，并将模态导航限定在传入范围内。
export type NavigationDirection = 'ArrowLeft' | 'ArrowRight' | 'ArrowUp' | 'ArrowDown';
type FocusRect = { left: number; right: number; top: number; bottom: number };

export function isNativeKeyboardTarget(target: EventTarget | null): boolean {
  const element = target as HTMLElement | null;
  if (!element || typeof element.closest !== 'function') return false;
  const input = element.closest<HTMLInputElement>('input');
  if (input) return !['checkbox', 'button', 'submit', 'reset', 'image'].includes(input.type);
  return Boolean(element.closest('textarea, select, [contenteditable]:not([contenteditable="false"]), [role="combobox"], [role="listbox"], [role="slider"], [role="spinbutton"]'));
}

export function findDirectionalTarget(origin: FocusRect, targets: FocusRect[], direction: NavigationDirection): number {
  const horizontal = direction === 'ArrowLeft' || direction === 'ArrowRight';
  const sign = direction === 'ArrowLeft' || direction === 'ArrowUp' ? -1 : 1;
  const along = (rect: FocusRect) => horizontal ? (rect.left + rect.right) / 2 : (rect.top + rect.bottom) / 2;
  const across = (rect: FocusRect) => horizontal ? (rect.top + rect.bottom) / 2 : (rect.left + rect.right) / 2;
  let best = -1;
  let bestScore = Infinity;
  let bestAligned = false;
  targets.forEach((rect, index) => {
    if ((along(rect) - along(origin)) * sign <= 1) return;
    const crossGap = horizontal
      ? Math.max(0, rect.top - origin.bottom, origin.top - rect.bottom)
      : Math.max(0, rect.left - origin.right, origin.left - rect.right);
    const aligned = crossGap === 0;
    const gap = horizontal
      ? Math.max(0, sign > 0 ? rect.left - origin.right : origin.left - rect.right)
      : Math.max(0, sign > 0 ? rect.top - origin.bottom : origin.top - rect.bottom);
    const score = gap + crossGap * 3 + Math.abs(across(rect) - across(origin)) * 0.2;
    if (best < 0 || (aligned && !bestAligned) || (aligned === bestAligned && score < bestScore)) {
      best = index; bestScore = score; bestAligned = aligned;
    }
  });
  return best;
}

function focusableControls(root: ParentNode): HTMLElement[] {
  return Array.from(root.querySelectorAll<HTMLElement>('button, a[href], input, select, textarea, summary, [tabindex], [contenteditable="true"]')).filter(element => {
    // 闭合 details 内的控件可能仍有布局矩形，但浏览器不会允许它们获得焦点。
    if (element.tabIndex < 0 || element.matches(':disabled, [aria-disabled="true"]') || element.closest('[hidden], [inert], [aria-hidden="true"], details:not([open]) > :not(summary)')) return false;
    const rect = element.getBoundingClientRect();
    return rect.width > 0 && rect.height > 0 && getComputedStyle(element).visibility === 'visible';
  });
}

export function keepModalTabFocus(event: KeyboardEvent, dialog: HTMLDialogElement): void {
  if (event.key !== 'Tab' || event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey || event.altKey) return;
  const controls = focusableControls(dialog);
  if (!controls.length) return;
  const active = document.activeElement;
  const boundary = event.shiftKey ? controls[0] : controls[controls.length - 1];
  if (active === boundary || !controls.includes(active as HTMLElement)) {
    event.preventDefault();
    (event.shiftKey ? controls[controls.length - 1] : controls[0]).focus();
  }
}

export function moveDirectionalFocus(event: KeyboardEvent, root: ParentNode = document): boolean {
  if (!['ArrowLeft', 'ArrowRight', 'ArrowUp', 'ArrowDown'].includes(event.key) || event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey || event.altKey || event.shiftKey) return false;
  const active = document.activeElement;
  // 文字输入、下拉选项和单选组保留原生方向键；复选框可用方向键离开，空格仍交给浏览器。
  if (isNativeKeyboardTarget(active)) return false;
  const controls = focusableControls(root);
  const current = controls.indexOf(active as HTMLElement);
  const targetIndex = current < 0 ? controls.findIndex(element => element.matches('.primary-nav [aria-current="page"]')) : findDirectionalTarget(controls[current].getBoundingClientRect(), controls.map(element => element.getBoundingClientRect()), event.key as NavigationDirection);
  const next = current < 0 ? controls[targetIndex < 0 ? 0 : targetIndex] : controls[targetIndex];
  if (next) {
    event.preventDefault();
    next.focus({ preventScroll: true });
    next.scrollIntoView({ block: 'nearest', inline: 'nearest' });
  }
  return true;
}
