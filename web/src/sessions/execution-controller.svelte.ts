// 中文说明：集中执行数字确认、任务提交与串行轮询，保持目的地校验和失败后核对记录的原有顺序。
import type { ExecutionConfirmation, ExecutionTask } from './execution';
import type { ConversationSummary, OperationOptions } from './models';
import type { createOperationPreviewController } from './operation-preview-controller.svelte';
import type { createSelectionController } from './selection-controller.svelte';
import { reviewFamilyItems } from './families';

export function createExecutionController(apiFetch: typeof fetch, options: {
  workspace: () => { id: string; root: string } | null;
  selectedConversation: () => ConversationSummary | null;
  singleReady: () => boolean;
  batchReady: () => boolean;
  archivePassword: () => string;
  activeWrite: () => unknown;
  effectiveOperationOptions: () => OperationOptions;
  checkDestinations: () => Promise<boolean>;
  previews: ReturnType<typeof createOperationPreviewController>;
  selection: ReturnType<typeof createSelectionController>;
  reconcileSelection: () => void;
  setBatchPanelOpen: (open: boolean) => void;
  refreshInventory: (root: string, taskID: string) => Promise<unknown>;
  loadRecoveryItems: () => Promise<unknown>;
}) {
  let executionPollTimer: ReturnType<typeof setTimeout> | undefined;
  const state = $state({
    executionOpen: false,
    executionChallenge: (null) as ExecutionConfirmation | null,
    executionOrigin: 'single' as 'single' | 'batch',
    executionPreviewID: '',
    executionTargets: ([]) as Array<{ id: string; title: string; automaticallyIncluded?: boolean; subagent?: boolean }>,
    executionSourceRoot: '',
    executionPackagedTrash: false,
    executionStrategy: ({ archive: false, encrypted: false, trash: true, permanent_delete: false }) as OperationOptions,
    executionPassword: '',
    executionBusy: false,
    executionMessage: '',
    executionTasks: ([]) as ExecutionTask[],
    executionTask: (null) as ExecutionTask | null,
    executionResult: (null) as ExecutionTask | null,
    submittedExecutionID: '',
    executionPolling: false,
    executionTasksRequestToken: 0,
    reconciledExecutionID: '',
    operationExecuting: false,
    batchOperationExecuting: false,
  });

  function cancelExecutionConfirmation() {
    state.executionOpen = false;
    state.executionChallenge = null;
    state.executionPassword = '';
    state.executionPreviewID = '';
    state.executionPackagedTrash = false;
  }

  async function beginExecutionConfirmation(origin: 'single' | 'batch') {
    if (state.executionBusy || (origin === 'single' ? !options.singleReady() : !options.batchReady())) return;
    const previewID = origin === 'single' ? options.previews.state.impactPreview?.preview_id : options.previews.state.batchOperationPreview?.preview_id;
    if (!previewID || !await options.checkDestinations()) return;
    if (previewID !== (origin === 'single' ? options.previews.state.impactPreview?.preview_id : options.previews.state.batchOperationPreview?.preview_id)) return;
    state.executionOrigin = origin;
    state.executionPreviewID = previewID;
    state.executionStrategy = { ...options.effectiveOperationOptions() };
    state.executionPackagedTrash = Boolean((origin === 'single' ? options.previews.state.impactPreview : options.previews.state.batchOperationPreview)?.restricted_preview?.trash_package);
    state.executionPassword = options.archivePassword();
    state.executionSourceRoot = (origin === 'single' ? options.previews.state.impactPreview?.source_root : options.previews.state.batchOperationPreview?.source_root) || options.workspace()?.root || '';
    const previewItems = origin === 'batch' ? options.previews.state.batchOperationPreview?.items : options.previews.state.impactPreview?.items;
    state.executionTargets = previewItems?.length
      ? reviewFamilyItems(previewItems).map(item => ({ id: item.source_id || item.conversation_id, title: item.title || '', automaticallyIncluded: item.automatically_included, subagent: item.thread_kind === 'subagent' }))
      : options.selectedConversation() ? [{ id: options.selectedConversation()!.source_id || options.selectedConversation()!.id, title: options.selectedConversation()!.title || '' }] : [];
    await requestExecutionConfirmation();
  }

  async function requestExecutionConfirmation() {
    if (state.executionBusy || !state.executionPreviewID) return;
    const previewID = state.executionPreviewID;
    const sourceRoot = options.workspace()?.root;
    state.executionBusy = true;
    state.executionMessage = '';
    try {
      const response = await apiFetch('/api/v1/operations/confirmations', {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ preview_id: previewID })
      });
      const body = await response.json() as ExecutionConfirmation & { error?: string };
      if (sourceRoot !== options.workspace()?.root || previewID !== state.executionPreviewID) return;
      if (!response.ok) throw new Error(body.error || '无法生成确认，请重新预览');
      state.executionChallenge = body;
      state.executionOpen = true;
    } catch (error) {
      if (sourceRoot !== options.workspace()?.root || previewID !== state.executionPreviewID) return;
      state.executionMessage = error instanceof Error ? error.message : '无法获取确认数字';
      if (state.executionOrigin === 'batch') options.previews.state.batchOperationMessage = state.executionMessage; else options.previews.state.operationMessage = state.executionMessage;
    } finally { if (sourceRoot === options.workspace()?.root) state.executionBusy = false; }
  }

  async function submitExecutionConfirmation(codes: { code: string; additionalCode: string }) {
    if (state.executionBusy || options.activeWrite() || !state.executionChallenge) return;
    const sourceRoot = options.workspace()?.root;
    const previewID = state.executionPreviewID;
    state.executionBusy = true;
    state.executionMessage = '';
    const expectedTaskID = state.executionChallenge.task_id;
    if (expectedTaskID) { try { sessionStorage.setItem(`chronicle-execution:${options.workspace()?.id}`, expectedTaskID); } catch { /* 任务仍可由后台列表查询。 */ } }
    try {
      const response = await apiFetch('/api/v1/operations/executions', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ confirmation_id: state.executionChallenge.confirmation_id, confirmation_code: codes.code, additional_code: codes.additionalCode, archive_password: state.executionPassword })
      });
      const body = await response.json() as ExecutionTask & { error?: string };
      if (sourceRoot !== options.workspace()?.root) return;
      if (!response.ok) throw new Error(body.error || '服务端未接受执行，请重新预览');
      state.executionTask = body;
      state.executionTasks = [body, ...state.executionTasks.filter(task => task.id !== body.id)];
      state.submittedExecutionID = body.id;
      state.executionResult = null;
      state.operationExecuting = body.state === 'running';
      state.batchOperationExecuting = state.operationExecuting;
      options.previews.state.impactPreview = null;
      options.previews.state.batchOperationPreview = null;
      options.selection.pruneLatestBatchSelection();
      cancelExecutionConfirmation();
      if (state.executionOrigin === 'batch') options.previews.state.batchOperationMessage = '任务已提交，可在这里或待处理页面查看进度。'; else options.previews.state.operationMessage = '任务已提交，可在这里或待处理页面查看进度。';
      await loadExecutionTasks();
    } catch (error) {
      if (sourceRoot !== options.workspace()?.root) return;
      state.executionMessage = error instanceof Error ? error.message : '执行请求未返回结果，请刷新任务列表核对';
      // 响应丢失可能发生在任务已经启动之后；先查询持久化记录，禁止直接创建第二个任务。
      await loadExecutionTasks();
      if (state.executionTasks.some(task => task.preview_id === previewID)) cancelExecutionConfirmation();
    } finally { if (sourceRoot === options.workspace()?.root) state.executionBusy = false; }
  }

  async function loadExecutionTasks() {
    if (state.executionPolling) return;
    const requestToken = ++state.executionTasksRequestToken;
    const sourceRoot = options.workspace()?.root;
    state.executionPolling = true;
    if (executionPollTimer) clearTimeout(executionPollTimer);
    try {
      const response = await apiFetch('/api/v1/operations/executions?view=progress');
      const body = await response.json() as { items?: ExecutionTask[]; errors?: string[]; error?: string };
      if (requestToken !== state.executionTasksRequestToken || sourceRoot !== options.workspace()?.root) return;
      if (!response.ok) throw new Error(body.error || '读取执行任务失败');
      if (body.errors?.length) state.executionMessage = body.errors.join('；');
      try {
        const key = `chronicle-execution:${options.workspace()?.id}`;
        const remembered = sessionStorage.getItem(key);
        if (remembered) {
          const found = body.items?.find(task => task.id === remembered);
          if (found) state.submittedExecutionID = remembered;
          else state.executionMessage = '上次提交未查到执行记录，请保留选择并重新预览。';
          if (!found || found.state !== 'running') sessionStorage.removeItem(key);
        }
      } catch { /* 存储受限不影响后台任务查询。 */ }
      const previousTask = state.executionTask;
      state.executionTasks = body.items || [];
      state.executionTask = state.executionTasks.find(task => task.state === 'running') || state.executionTasks[0] || null;
      state.operationExecuting = state.executionTasks.some(task => task.state === 'running');
      state.batchOperationExecuting = state.operationExecuting;
      options.reconcileSelection();
      if (state.executionTask && state.executionTask.state !== 'running' && (state.executionTask.id === state.submittedExecutionID || previousTask?.id === state.executionTask.id && previousTask.state === 'running')) {
        state.executionResult = state.executionTask;
        state.submittedExecutionID = '';
        options.previews.state.batchOperationMessage = '';
        options.previews.state.operationMessage = '';
        if (state.executionTask.state === 'completed' && options.selection.state.selectedConversationIDs.size === 0) options.setBatchPanelOpen(false);
      }
      if (state.executionTask && state.executionTask.state !== 'running' && state.reconciledExecutionID !== state.executionTask.id) {
        state.reconciledExecutionID = state.executionTask.id;
        void options.refreshInventory(sourceRoot || '', state.executionTask.id);
        void options.loadRecoveryItems();
      }
    } catch (error) { if (requestToken === state.executionTasksRequestToken && sourceRoot === options.workspace()?.root) state.executionMessage = error instanceof Error ? error.message : '任务状态暂不可读，请刷新核对'; }
    finally {
      if (requestToken === state.executionTasksRequestToken) {
        state.executionPolling = false;
        if (state.executionTasks.some(task => task.state === 'running')) executionPollTimer = setTimeout(() => void loadExecutionTasks(), 500);
      }
    }
  }

  async function stopExecutionTask(task: ExecutionTask) {
    try {
      const response = await apiFetch(`/api/v1/operations/executions/${encodeURIComponent(task.id)}/stop`, { method: 'POST' });
      const body = await response.json() as ExecutionTask & { error?: string };
      if (!response.ok) throw new Error(body.error || '停止请求失败');
      state.executionMessage = '停止请求已保存，正在执行的项会先结束。';
      await loadExecutionTasks();
    } catch (error) { state.executionMessage = error instanceof Error ? error.message : '无法停止后续项'; }
  }

  function stopPolling() { if (executionPollTimer) clearTimeout(executionPollTimer); }
  function invalidatePolling() {
    state.executionTasksRequestToken += 1;
    state.executionPolling = false;
    stopPolling();
  }
  function resetWorkspace() {
    invalidatePolling();
    state.executionBusy = false;
    state.executionTasks = [];
    state.executionTask = null;
    state.executionResult = null;
    state.submittedExecutionID = '';
    state.executionMessage = '';
    state.reconciledExecutionID = '';
    state.operationExecuting = false;
    state.batchOperationExecuting = false;
  }
  return { state, stopPolling, invalidatePolling, resetWorkspace, cancelExecutionConfirmation, beginExecutionConfirmation, requestExecutionConfirmation, submitExecutionConfirmation, loadExecutionTasks, stopExecutionTask };
}
