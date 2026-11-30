// 中文说明：系统路径选择只接收路径字符串；取消不改输入，选择失败时继续允许手动填写。
export type PathPickerKind = 'directory' | 'file';
export type PathPickerAvailability = { available: boolean; platform?: string; reason?: string };
export type PathPickerOptions = {
  kind: PathPickerKind;
  initial_path?: string;
  title?: string;
  append_name?: string;
  location?: 'remote-recovery';
};

const pending = new WeakMap<typeof fetch, Promise<PathPickerAvailability>>();

export function pathPickerAvailability(request: typeof fetch): Promise<PathPickerAvailability> {
  const current = pending.get(request);
  if (current) return current;
  const next = (async () => {
    try {
      const response = await request('/api/v1/desktop/path-picker', { cache: 'no-store' });
      if (!response.ok) return { available: false, reason: '当前服务没有系统选择窗口，可继续手动输入路径' };
      const body = await response.json() as PathPickerAvailability;
      return { available: body.available === true, platform: body.platform, reason: body.reason };
    } catch {
      return { available: false, reason: '暂时无法连接系统选择窗口，可继续手动输入路径' };
    }
  })();
  pending.set(request, next);
  void next.then(() => { if (pending.get(request) === next) pending.delete(request); });
  return next;
}

export async function choosePath(request: typeof fetch, options: PathPickerOptions, signal?: AbortSignal): Promise<string | null> {
  const response = await request('/api/v1/desktop/path-picker', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(options), signal,
  });
  const body = await response.json().catch(() => ({})) as { path?: string; cancelled?: boolean; error?: string };
  if (!response.ok) throw new Error(body.error || '无法打开系统选择窗口，请重试或手动输入路径');
  if (body.cancelled === true && !body.path) return null;
  if (body.cancelled || typeof body.path !== 'string' || !body.path || body.path.includes('\0')) throw new Error('系统未返回有效路径，请重试或手动输入');
  return body.path;
}

export function newCopyFolderName(now = new Date()): string {
  const part = (value: number) => String(value).padStart(2, '0');
  return `codex-chronicle-copy-${now.getFullYear()}${part(now.getMonth() + 1)}${part(now.getDate())}-${part(now.getHours())}${part(now.getMinutes())}${part(now.getSeconds())}`;
}
