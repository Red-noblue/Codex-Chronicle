// 中文说明：管理工作区注册表、目录识别和表单请求，工作区连接生命周期由应用回调维护。
import type { WorkspaceDefinition, WorkspaceResponse } from '../sessions/models';
import type { CodexHomeCandidate } from './CodexDiscovery.svelte';
import { workspaceURL } from '../workspace-sync';

export function createWorkspaceController(apiFetch: typeof fetch, options: {
  onUnavailable: () => void;
  onRootChanged: () => void;
  selectWorkspace: (id: string, refresh?: boolean) => Promise<void>;
}) {
  const state = $state({
    workspaces: ([]) as WorkspaceDefinition[],
    currentWorkspace: (null) as WorkspaceDefinition | null,
    workspaceUnavailable: false,
    workspaceLoading: false,
    workspaceMessage: '',
    workspaceName: '',
    workspaceRoot: '',
    workspaceArchiveDB: '',
    workspacePersisted: (null) as boolean | null,
    workspaceDefaultID: "",
    workspaceRegistryPath: '',
    workspaceCandidates: ([]) as CodexHomeCandidate[],
    workspaceDiscoveryLoading: false,
    workspaceDiscoveryMessage: '',
    workspaceServiceAddress: '',
  });

  async function loadWorkspaces(preserveMessage = false) {
    try {
      const response = await apiFetch('/api/v1/workspaces');
      if (!response.ok) throw new Error(`读取工作区失败（HTTP ${response.status}）`);
      const body = (await response.json()) as WorkspaceResponse;
      state.workspaces = body.workspaces ?? [];
      state.workspaceDefaultID = body.current_id ?? "";
      const requested = new URLSearchParams(window.location.search).get('workspace');
      const next = requested ? state.workspaces.find(item => item.id === requested) ?? null : body.current?.root ? body.current : state.workspaces.find((item) => item.id === body.current_id) ?? null;
      if (requested && !next) { options.onUnavailable(); state.workspaceUnavailable = true; state.currentWorkspace = null; throw new Error('此工作区已移除或不可用，请重新选择工作区。'); }
      if (state.currentWorkspace?.root !== next?.root) {
        options.onRootChanged();
      }
      state.currentWorkspace = next;
      state.workspacePersisted = body.persisted === true;
      state.workspaceRegistryPath = body.registry_path ?? '';
      state.workspaceServiceAddress = window.location.origin;
      if (!preserveMessage) state.workspaceMessage = '';
      state.workspaceUnavailable = false;
      if (next) window.history.replaceState(window.history.state, '', workspaceURL(window.location.href, next.id));
      return true;
    } catch (error) {
      state.workspaceMessage = error instanceof Error ? error.message : '无法读取工作区';
      return false;
    }
  }

  async function loadWorkspaceDiscovery() {
    state.workspaceDiscoveryLoading = true;
    state.workspaceDiscoveryMessage = '';
    try {
      const response = await apiFetch('/api/v1/workspaces/discovery');
      if (response.status === 404) throw new Error('此服务版本尚不支持自动识别，请更新并重启服务，或手动添加目录。');
      if (!response.ok) throw new Error(`识别 Codex 目录失败（HTTP ${response.status}）`);
      const body = await response.json() as { candidates: CodexHomeCandidate[] };
      state.workspaceCandidates = body.candidates ?? [];
    } catch (error) {
      state.workspaceDiscoveryMessage = error instanceof Error ? error.message : '无法识别 Codex 目录';
    } finally {
      state.workspaceDiscoveryLoading = false;
    }
  }

  async function useDiscoveredWorkspace(candidate: CodexHomeCandidate) {
    if (candidate.workspace_id) await options.selectWorkspace(candidate.workspace_id);
    else await addWorkspace(candidate);
  }

  async function addWorkspace(candidate?: CodexHomeCandidate) {
    if (state.workspacePersisted !== true) return;
    const root = candidate?.root ?? state.workspaceRoot.trim();
    if (!root) {
      state.workspaceMessage = '请输入工作区源根目录';
      return;
    }
    state.workspaceLoading = true;
    state.workspaceMessage = '';
    try {
      const response = await apiFetch('/api/v1/workspaces', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ name: candidate?.name ?? state.workspaceName.trim(), root, archive_db: candidate ? '' : state.workspaceArchiveDB.trim() })
      });
      const body = (await response.json()) as { error?: string; workspace?: WorkspaceDefinition };
      if (!response.ok) throw new Error(body.error || `添加工作区失败（HTTP ${response.status}）`);
      state.workspaceName = '';
      state.workspaceRoot = '';
      state.workspaceArchiveDB = '';
      if (body.workspace) {
        const created = body.workspace;
        state.workspaces = [...state.workspaces.filter(item => item.id !== created.id), created];
        await options.selectWorkspace(created.id, true);
      }
    } catch (error) {
      state.workspaceMessage = error instanceof Error ? error.message : '无法添加工作区';
    } finally {
      state.workspaceLoading = false;
    }
  }

  async function removeWorkspace(id: string) {
    if (!id || id === state.currentWorkspace?.id || !window.confirm('只移除注册表中的工作区，不删除源目录。继续？')) return;
    state.workspaceLoading = true;
    state.workspaceMessage = '';
    try {
      // 当前页与新页面默认值已分离；移除旧默认项前，明确采用本页正在查看的另一个源作为新默认。
      if (id === state.workspaceDefaultID && state.currentWorkspace && state.currentWorkspace.id !== id) {
        const selected = await apiFetch(`/api/v1/workspaces/${encodeURIComponent(state.currentWorkspace.id)}/select`, { method: 'POST' });
        if (!selected.ok) throw new Error('无法更新新页面默认工作区，请稍后重试');
      }
      const response = await apiFetch(`/api/v1/workspaces/${encodeURIComponent(id)}/remove`, { method: 'DELETE' });
      const body = (await response.json()) as { error?: string };
      if (!response.ok) throw new Error(body.error || `移除工作区失败（HTTP ${response.status}）`);
      await loadWorkspaces();
      await loadWorkspaceDiscovery();
    } catch (error) {
      state.workspaceMessage = error instanceof Error ? error.message : '无法移除工作区';
    } finally {
      state.workspaceLoading = false;
    }
  }
  return {state, loadWorkspaces, loadWorkspaceDiscovery, useDiscoveredWorkspace, addWorkspace, removeWorkspace};
}
