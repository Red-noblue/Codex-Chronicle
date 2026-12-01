// 中文说明：管理稳定副本与本地归档恢复状态和请求，保持原接口、确认与轮询流程。
import type { CopyTask, LocalArchiveItem, LocalRestorePlan, LocalRestoreRecoveryItem, LocalRestoreRecoveryResponse } from './copy-types';

export function createArchiveController(apiFetch: typeof fetch, reloadInventory: (refresh: boolean) => Promise<unknown>, sourceRoot: () => string) {
  const state = $state({
    localRestoreArchivePath: '',
    localArchives: ([]) as LocalArchiveItem[],
    localArchivesLoading: false,
    localArchivesAvailable: false,
    localArchivesMessage: '',
    localRestoreTargetRoot: '',
    localRestoreSourceOperationID: '',
    localRestorePassword: '',
    localRestorePlan: (null) as LocalRestorePlan | null,
    localRestoreLoading: false,
    localRestoreMessage: '',
    localRestoreRecoveryItems: ([]) as LocalRestoreRecoveryItem[],
    localRestoreRecoveryAvailable: false,
    localRestoreRecoveryLoading: false,
    localRestoreRecoveryExecuting: '',
    copyDestination: '',
    copyExcludePathsText: '',
    copyTask: (null) as CopyTask | null,
    persistedCopyTasks: ([]) as CopyTask[],
    copyLoading: false,
    copyMessage: '',
    copyAllowUnavailableProcessProbe: false,
    copyPollingToken: 0,
  });
  async function loadCopyPlans() {
    try {
      const response = await apiFetch('/api/v1/copies');
      if (!response.ok) throw new Error(`读取副本计划失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { prepared_tasks?: CopyTask[] };
      state.persistedCopyTasks = body.prepared_tasks ?? [];
    } catch (error) {
      state.copyMessage = error instanceof Error ? error.message : '无法读取副本计划';
    }
  }


  async function loadLocalArchives() {
    state.localArchivesLoading = true;
    state.localArchivesMessage = '';
    try {
      const response = await apiFetch('/api/v1/archives/local');
      if (!response.ok) throw new Error(`读取本地归档清单失败（HTTP ${response.status}）`);
      const body = await response.json() as { available: boolean; items?: LocalArchiveItem[]; errors?: string[] };
      state.localArchivesAvailable = body.available ?? false;
      state.localArchives = body.items ?? [];
      if (body.errors?.length) state.localArchivesMessage = body.errors.join('；');
    } catch (error) {
      state.localArchivesAvailable = false;
      state.localArchives = [];
      state.localArchivesMessage = error instanceof Error ? error.message : '无法读取本地归档清单';
    } finally {
      state.localArchivesLoading = false;
    }
  }

  async function refreshLocalRestoreSources() {
    await Promise.all([loadLocalArchives(), loadLocalRestoreRecoveryItems()]);
  }

  async function previewLocalArchiveRestore() {
    if (state.localRestoreLoading || !state.localRestoreArchivePath.trim()) return;
    state.localRestoreLoading = true;
    state.localRestoreMessage = '';
    try {
      const response = await apiFetch('/api/v1/archives/local/restore/preview', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ archive_path: state.localRestoreArchivePath.trim(), target_root: state.localRestoreTargetRoot.trim(), source_operation_id: state.localRestoreSourceOperationID.trim(), archive_password: state.localRestorePassword })
      });
      const body = (await response.json()) as { plan?: LocalRestorePlan; error?: string; conflicts?: string[] };
      if (!response.ok || !body.plan) throw new Error(body.error || (body.conflicts || []).join('；') || `恢复预览失败（HTTP ${response.status}）`);
      state.localRestorePlan = body.plan;
      state.localRestoreMessage = body.plan.preview.ready ? `预览通过：${body.plan.preview.files.length} 个文件待恢复${body.plan.preview.encrypted ? '，归档已加密' : ''}。` : `目标冲突：${(body.plan.preview.conflicts || []).join('；')}`;
    } catch (error) {
      state.localRestorePlan = null;
      state.localRestoreMessage = error instanceof Error ? error.message : '恢复预览失败';
    } finally {
      state.localRestoreLoading = false;
    }
  }

  async function executeLocalArchiveRestore() {
    if (!state.localRestorePlan || state.localRestoreLoading || !window.confirm(`确认恢复归档 ${state.localRestorePlan.archive_path}？目标中的既有文件不会被覆盖。`)) return;
    state.localRestoreLoading = true;
    state.localRestoreMessage = '';
    try {
      const response = await apiFetch('/api/v1/archives/local/restore/execute', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ restore_operation_id: state.localRestorePlan.restore_operation_id, archive_password: state.localRestorePassword })
      });
      const body = (await response.json()) as { result?: { phase?: string; needs_review?: boolean }; error?: string };
      if (!response.ok || body.result?.needs_review) throw new Error(body.error || '恢复已进入人工复核');
      state.localRestoreMessage = `恢复完成：${body.result?.phase || 'committed'}。`;
      state.localRestorePlan = null;
      state.localRestorePassword = '';
      await Promise.all([reloadInventory(true), loadLocalRestoreRecoveryItems()]);
    } catch (error) {
      state.localRestoreMessage = error instanceof Error ? error.message : '恢复执行失败';
      await loadLocalRestoreRecoveryItems();
    } finally {
      state.localRestoreLoading = false;
    }
  }

  async function loadLocalRestoreRecoveryItems() {
    state.localRestoreRecoveryLoading = true;
    try {
      const response = await apiFetch('/api/v1/archives/local/restore/recovery');
      if (!response.ok) throw new Error(`读取归档恢复 journal 失败（HTTP ${response.status}）`);
      const body = (await response.json()) as LocalRestoreRecoveryResponse;
      state.localRestoreRecoveryAvailable = body.available ?? false;
      state.localRestoreRecoveryItems = body.items ?? [];
      if (body.errors?.length) state.localRestoreMessage = body.errors.join('；');
    } catch (error) {
      state.localRestoreRecoveryAvailable = false;
      state.localRestoreRecoveryItems = [];
      state.localRestoreMessage = error instanceof Error ? error.message : '无法读取归档恢复 journal';
    } finally {
      state.localRestoreRecoveryLoading = false;
    }
  }

  async function recoverLocalArchive(item: LocalRestoreRecoveryItem) {
    if (state.localRestoreRecoveryExecuting) return;
    state.localRestoreRecoveryExecuting = item.restore_operation_id;
    state.localRestoreMessage = '';
    try {
      const response = await apiFetch('/api/v1/archives/local/restore/recovery', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ restore_operation_id: item.restore_operation_id, archive_password: state.localRestorePassword })
      });
      const body = (await response.json()) as { result?: { needs_review?: boolean; phase?: string }; error?: string };
      if (!response.ok || body.result?.needs_review) throw new Error(body.error || '归档恢复仍需人工复核');
      state.localRestoreMessage = `归档恢复已续接：${body.result?.phase || 'committed'}。`;
      state.localRestorePassword = '';
      await Promise.all([reloadInventory(true), loadLocalRestoreRecoveryItems()]);
    } catch (error) {
      state.localRestoreMessage = error instanceof Error ? error.message : '归档恢复续接失败';
      await loadLocalRestoreRecoveryItems();
    } finally {
      state.localRestoreRecoveryExecuting = '';
    }
  }

  function resumeCopyPlan(task: CopyTask) {
    state.copyTask = task;
    state.copyDestination = task.destination_root ?? task.plan?.destination_root ?? '';
    state.copyMessage = '已恢复落盘计划。请再次确认摘要后制作副本。';
  }


  function copyDefaultDestination() {
    const root = sourceRoot();
    if (!root || !root.toLowerCase().endsWith('/.codex') && !root.toLowerCase().endsWith('\\.codex')) return '';
    return `${root.slice(0, root.length - '.codex'.length)}codex-chronicle-copy`;
  }

  function copyMarker() {
    // 当前工作区的只读 inventory 不能替代完整 schema/语义校验；副本默认保持未绑定状态。
    return { kind: 'codex-real-copy-v1' };
  }

  function copyExcludePaths() {
    return state.copyExcludePathsText.split(/\r?\n/).map((path) => path.trim()).filter(Boolean);
  }

  async function startCopyPrepare() {
    const destination = (state.copyDestination.trim() || copyDefaultDestination()).trim();
    if (!destination) {
      state.copyMessage = '请输入 .codex 外部的副本目标目录';
      return;
    }
    state.copyDestination = destination;
    state.copyLoading = true;
    state.copyMessage = '';
    state.copyTask = null;
    const token = ++state.copyPollingToken;
    try {
      const response = await apiFetch('/api/v1/copies', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ destination_root: destination, exclude_paths: copyExcludePaths(), marker: copyMarker(), allow_unavailable_process_probe: state.copyAllowUnavailableProcessProbe })
      });
      const body = await response.json() as { task?: CopyTask; error?: string };
      if (!response.ok || !body.task) throw new Error(body.error || `生成副本计划失败（HTTP ${response.status}）`);
      state.copyTask = body.task;
      await pollCopyTask(body.task.id, token);
    } catch (error) {
      if (token === state.copyPollingToken) state.copyMessage = error instanceof Error ? error.message : '无法生成稳定副本计划';
    } finally {
      if (token === state.copyPollingToken) state.copyLoading = false;
    }
  }

  async function executeCopy() {
    if (!state.copyTask?.id || state.copyTask.kind !== 'copy_prepare' || state.copyTask.status !== 'completed') return;
    state.copyLoading = true;
    state.copyMessage = '';
    const token = ++state.copyPollingToken;
    try {
      const response = await apiFetch(`/api/v1/copies/${encodeURIComponent(state.copyTask.id)}/execute`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}'
      });
      const body = await response.json() as { task?: CopyTask; error?: string };
      if (!response.ok || !body.task) throw new Error(body.error || `开始制作副本失败（HTTP ${response.status}）`);
      state.copyTask = body.task;
      await pollCopyTask(body.task.id, token);
      if (state.copyTask?.status === 'completed') state.copyMessage = '稳定副本已发布，可以执行完整验证。';
    } catch (error) {
      if (token === state.copyPollingToken) state.copyMessage = error instanceof Error ? error.message : '无法制作稳定副本';
    } finally {
      if (token === state.copyPollingToken) state.copyLoading = false;
    }
  }

  async function verifyCopy() {
    const destination = state.copyDestination.trim();
    if (!destination) return;
    state.copyLoading = true;
    state.copyMessage = '';
    const token = ++state.copyPollingToken;
    try {
      const response = await apiFetch('/api/v1/copies/verify', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ root: destination })
      });
      const body = await response.json() as { task?: CopyTask; error?: string };
      if (!response.ok || !body.task) throw new Error(body.error || `开始副本验证失败（HTTP ${response.status}）`);
      state.copyTask = body.task;
      await pollCopyTask(body.task.id, token);
      if (state.copyTask?.status === 'completed') state.copyMessage = '副本 manifest 和全部文件哈希已验证。';
    } catch (error) {
      if (token === state.copyPollingToken) state.copyMessage = error instanceof Error ? error.message : '无法验证副本';
    } finally {
      if (token === state.copyPollingToken) state.copyLoading = false;
    }
  }

  async function pollCopyTask(id: string, token: number) {
    while (token === state.copyPollingToken) {
      const response = await apiFetch(`/api/v1/copies/${encodeURIComponent(id)}`);
      const body = await response.json() as { task?: CopyTask; error?: string };
      if (!response.ok || !body.task) throw new Error(body.error || `读取副本任务失败（HTTP ${response.status}）`);
      state.copyTask = body.task;
      if (['completed', 'failed', 'cancelled'].includes(body.task.status)) {
        if (body.task.status !== 'completed' && body.task.error) state.copyMessage = body.task.error;
        return;
      }
      await new Promise((resolve) => setTimeout(resolve, 350));
    }
  }


  return {
    state,
    get defaultDestination() { return copyDefaultDestination(); },
    loadCopyPlans, loadLocalArchives, refreshLocalRestoreSources, previewLocalArchiveRestore, executeLocalArchiveRestore,
    loadLocalRestoreRecoveryItems, recoverLocalArchive, resumeCopyPlan, copyDefaultDestination, startCopyPrepare, executeCopy, verifyCopy
  };
}

export type ArchiveController = ReturnType<typeof createArchiveController>;
