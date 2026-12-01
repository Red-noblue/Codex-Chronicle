// 中文说明：管理会话选择草稿、标签页内存储、最近批量预览恢复和原始 ID 复制。
import type { BatchOperationPreview, ConversationSummary } from './models';
import type { ExecutionTask } from './execution';
import { completedRemovalIDs, readConversationSelection, selectionRemovalIDs, writeConversationSelection } from './selection';

export function createSelectionController(apiFetch: typeof fetch, options: {
  sourceRoot: () => string;
  snapshotAt: () => string | undefined;
  presentIDs: () => string[];
  executionTasks: () => ExecutionTask[];
  knownConversations: () => Map<string, ConversationSummary>;
  batchPreview: () => BatchOperationPreview | null;
  clearExecutionResult: () => void;
  invalidateBatchPreview: () => void;
  onRestoredBatchPreview: (selectionOrigin: string) => void;
  storage: () => Pick<Storage, 'getItem' | 'setItem' | 'removeItem'>;
  copyText: (value: string) => Promise<void>;
}) {
  const state = $state({
    selectedConversationIDs: new Set<string>(),
    selectionRoot: '',
    selectionStorageError: false,
    selectionCopyMessage: '',
    selectionCopyLoading: false,
    latestBatchReview: null as { selection_origin: string; preview: BatchOperationPreview } | null
  });

  function save() {
    state.selectionCopyMessage = '';
    try {
      writeConversationSelection(options.storage(), state.selectionRoot, state.selectedConversationIDs);
      state.selectionStorageError = false;
    } catch {
      state.selectionStorageError = true;
    }
  }

  function restore(root = options.sourceRoot()) {
    if (!root || state.selectionRoot === root) return;
    state.selectionRoot = root;
    state.latestBatchReview = null;
    state.selectionCopyMessage = '';
    try {
      state.selectedConversationIDs = readConversationSelection(options.storage(), root);
      state.selectionStorageError = false;
    } catch {
      state.selectedConversationIDs = new Set();
      state.selectionStorageError = true;
    }
    const completed = selectionRemovalIDs(root, options.executionTasks(), options.snapshotAt(), options.presentIDs());
    if (Array.from(state.selectedConversationIDs).some(id => completed.has(id))) {
      state.selectedConversationIDs = new Set(Array.from(state.selectedConversationIDs).filter(id => !completed.has(id)));
      save();
    }
  }

  function toggle(conversationID: string, checked: boolean) {
    options.clearExecutionResult();
    const next = new Set(state.selectedConversationIDs);
    if (checked) next.add(conversationID); else next.delete(conversationID);
    state.selectedConversationIDs = next;
    save();
    options.invalidateBatchPreview();
  }

  function select(ids: string[]) {
    options.clearExecutionResult();
    state.selectedConversationIDs = new Set([...state.selectedConversationIDs, ...ids]);
    save();
    options.invalidateBatchPreview();
  }

  function clear() {
    options.clearExecutionResult();
    state.selectedConversationIDs = new Set();
    save();
    options.invalidateBatchPreview();
  }

  async function loadLatestBatchReview() {
    const root = state.selectionRoot;
    try {
      const response = await apiFetch('/api/v1/operations/batch/preview/latest');
      if (!response.ok) { if (state.selectionRoot === root) state.latestBatchReview = null; return; }
      const body = await response.json() as { read_only?: boolean; approval?: string; selection_origin: string; preview: BatchOperationPreview };
      if (state.selectionRoot === root && body.read_only && body.approval === 'required' && body.preview?.source_root === root && Array.isArray(body.preview.items)) {
        state.latestBatchReview = body;
        pruneLatestBatchSelection();
      }
    } catch { /* 最近预览恢复是补充入口；失败不影响当前选择。 */ }
  }

  function pruneLatestBatchSelection() {
    if (!state.latestBatchReview) return;
    if (options.executionTasks().some(task => task.source_root === state.selectionRoot && task.preview_id === state.latestBatchReview?.preview.preview_id)) {
      state.latestBatchReview = null;
      return;
    }
    const completed = selectionRemovalIDs(state.selectionRoot, options.executionTasks(), options.snapshotAt(), options.presentIDs());
    const items = state.latestBatchReview.preview.items.filter(item => !completed.has(item.conversation_id));
    state.latestBatchReview = items.length ? { ...state.latestBatchReview, preview: { ...state.latestBatchReview.preview, items } } : null;
  }

  function restoreLatestBatchSelection() {
    pruneLatestBatchSelection();
    if (!state.latestBatchReview || state.latestBatchReview.preview.source_root !== state.selectionRoot) return;
    options.clearExecutionResult();
    state.selectedConversationIDs = new Set(state.latestBatchReview.preview.items.map(item => item.conversation_id));
    save();
    options.invalidateBatchPreview();
    options.onRestoredBatchPreview(state.latestBatchReview.selection_origin);
  }

  function reconcileCompletedSelections() {
    const root = state.selectionRoot;
    const completed = selectionRemovalIDs(root, options.executionTasks(), options.snapshotAt(), options.presentIDs());
    const remaining = new Set(Array.from(state.selectedConversationIDs).filter(id => !completed.has(id)));
    const changed = remaining.size !== state.selectedConversationIDs.size;
    if (changed) {
      state.selectedConversationIDs = remaining;
      save();
      options.invalidateBatchPreview();
    }
    if (options.batchPreview()?.items.some(item => completed.has(item.conversation_id))) options.invalidateBatchPreview();
    return completed;
  }

  async function copySelectedConversationIDs() {
    if (state.selectionCopyLoading) return;
    const ids = Array.from(state.selectedConversationIDs);
    const root = state.selectionRoot;
    state.selectionCopyLoading = true;
    state.selectionCopyMessage = '';
    try {
      const sourceIDs: string[] = [];
      for (const id of ids) {
        let conversation = options.knownConversations().get(id);
        if (!conversation) {
          const response = await apiFetch(`/api/v1/conversations/${encodeURIComponent(id)}`);
          const body = await response.json() as { conversation?: ConversationSummary; error?: string };
          if (!response.ok) throw new Error(body.error || `无法核对会话 ${id}`);
          conversation = body.conversation;
        }
        if (!conversation?.source_id) throw new Error(`会话 ${id} 缺少原始 ID，请先检查影响预览。`);
        sourceIDs.push(conversation.source_id);
      }
      if (state.selectionRoot !== root || ids.join() !== Array.from(state.selectedConversationIDs).join()) return;
      await options.copyText(sourceIDs.join('\n'));
      state.selectionCopyMessage = `已复制 ${sourceIDs.length} 个原始 conversation ID；复制和选择均不授予写入权限。`;
    } catch (error) {
      if (state.selectionRoot === root) state.selectionCopyMessage = error instanceof Error ? error.message : '无法复制，请检查浏览器剪贴板权限。';
    } finally { state.selectionCopyLoading = false; }
  }

  return { state, save, restore, toggle, select, clear, loadLatestBatchReview, pruneLatestBatchSelection, restoreLatestBatchSelection, reconcileCompletedSelections, copySelectedConversationIDs };
}

