// 中文说明：管理当前页面的工作区链接和状态订阅；通知仅触发快照核对，断线后通过轮询补齐。
export type ActiveOperation = { id: string; workspace_id: string; kind: string; started_at: string };
export type ViewState = {
  workspace_id: string; running_version?: string; server_epoch: string; revision: number; write_generation: number; annotation_revision?: number;
  active_operation: ActiveOperation | null; recovery_required: boolean;
};

export function workspaceURL(url: string, workspace: string): string {
  const target = new URL(url, 'http://localhost');
  if (workspace) target.searchParams.set('workspace', workspace);
  else target.searchParams.delete('workspace');
  return `${target.pathname}${target.search}${target.hash}`;
}

export function globalAPI(path: string): boolean {
  return /^\/api\/v1\/(?:auth\/|update\/|desktop\/|workspaces(?:\/|$)|ui-preferences$)/.test(path)
    || /^\/api\/v1\/github\/(?:auth\/|account$|settings$|repositories$|archive-target$|connection-test$)/.test(path);
}

export async function verifyWorkspaceResponse(response: Response, workspace: string): Promise<ViewState> {
  if (!response.ok || response.headers.get('X-Chronicle-Workspace-ID') !== workspace) throw new Error('后台版本不支持此页面的工作区隔离，请更新或重启后台后重新连接。');
  const state = await response.json() as ViewState;
  if (state.workspace_id !== workspace || typeof state.server_epoch !== 'string' || !state.server_epoch) throw new Error('后台未确认当前工作区，请重新连接。');
  return state;
}

export function watchWorkspace(options: {
  workspace: string; token: () => string; request: typeof fetch;
  onState: (state: ViewState) => Promise<void>;
  onStatus: (status: 'connected' | 'reconnecting' | 'unauthorized') => void;
}): () => void {
  let stopped = false;
  let socket: WebSocket | undefined;
  let reconnect: ReturnType<typeof setTimeout> | undefined;
  let poll: ReturnType<typeof setTimeout> | undefined;
  let backoff = 1000;
  let refreshing = false;
  let again = false;

  async function refresh() {
    if (stopped) return;
    if (refreshing) { again = true; return; }
    refreshing = true;
    try {
      do {
        again = false;
        const response = await options.request('/api/v1/view-state', { cache: 'no-store' });
        if (stopped) return;
        if (response.status === 401) { options.onStatus('unauthorized'); return; }
        if (!response.ok) throw new Error('工作区状态暂不可读');
        const state = await response.json() as ViewState;
        if (!stopped && state.workspace_id === options.workspace) await options.onState(state);
      } while (again && !stopped);
    } catch { if (!stopped) options.onStatus('reconnecting'); }
    finally { refreshing = false; }
  }

  function connect() {
    if (stopped) return;
    socket = new WebSocket(`${location.protocol === 'https:' ? 'wss:' : 'ws:'}//${location.host}/api/v1/events`);
    socket.onopen = () => socket?.send(JSON.stringify({ token: options.token(), workspace_id: options.workspace }));
    socket.onmessage = (message) => {
      try {
        const event = JSON.parse(String(message.data)) as { type?: string };
        if (event.type === 'workspaces_changed') window.dispatchEvent(new Event('chronicle-workspaces-changed'));
        if (event.type === 'ready') { backoff = 1000; options.onStatus('connected'); }
        void refresh();
      } catch { /* 无效通知不改变页面数据，定期快照仍会核对。 */ }
    };
    socket.onclose = () => {
      if (stopped) return;
      options.onStatus('reconnecting');
      void refresh();
      reconnect = setTimeout(connect, backoff);
      backoff = Math.min(backoff * 2, 15000);
    };
  }

  function schedulePoll() {
    poll = setTimeout(() => { void refresh(); if (!stopped) schedulePoll(); }, document.visibilityState === 'visible' ? 15000 : 60000);
  }
  const focus = () => { void refresh(); };
  const visible = () => { if (document.visibilityState === 'visible') void refresh(); };
  window.addEventListener('focus', focus);
  document.addEventListener('visibilitychange', visible);
  connect();
  void refresh();
  schedulePoll();
  return () => {
    if (stopped) return;
    stopped = true; clearTimeout(reconnect); clearTimeout(poll); socket?.close();
    window.removeEventListener('focus', focus);
    document.removeEventListener('visibilitychange', visible);
  };
}
