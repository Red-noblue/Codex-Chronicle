// 中文说明：管理单条与批量操作影响预览请求，并丢弃失效预览结果。
import { tick } from 'svelte';
import type { BatchOperationPreview, ConversationSummary, ImpactPreview, OperationOptions } from './models';

export function createOperationPreviewController(apiFetch: typeof fetch, options: {
  selectedConversation: () => ConversationSummary | null;
  selectedConversationIDs: () => Set<string>;
  operationChosen: () => boolean;
  operationSelectionError: () => string;
  operationExecuting: () => boolean;
  batchOperationExecuting: () => boolean;
  operationConfirmationCode: () => string;
  effectiveOperationOptions: () => OperationOptions;
  setReviewPanelOpen: (open: boolean) => void;
  setBatchPanelOpen: (open: boolean) => void;
  loadLatestBatchReview: () => Promise<unknown>;
  singleImpactPanel: () => HTMLDivElement | undefined;
  batchImpactPanel: () => HTMLDivElement | undefined;
}) {
  const state = $state({
    impactPreview: null as ImpactPreview | null,
    previewLoading: false,
    impactPreviewRequestToken: 0,
    operationMessage: '',
    batchOperationPreview: null as BatchOperationPreview | null,
    batchOperationLoading: false,
    batchPreviewRequestToken: 0,
    batchOperationMessage: ''
  });

  function invalidateSingle() {
    state.impactPreviewRequestToken += 1;
    state.previewLoading = false;
    state.impactPreview = null;
    state.operationMessage = '';
  }

  function invalidateBatch() {
    state.batchPreviewRequestToken += 1;
    if (!options.batchOperationExecuting()) state.batchOperationLoading = false;
    state.batchOperationPreview = null;
    state.batchOperationMessage = '';
  }

  async function loadImpactPreview() {
    const selected = options.selectedConversation();
    if (!selected || !options.operationChosen() || state.previewLoading || options.operationExecuting()) return;
    if (options.operationSelectionError()) return;
    const conversationID = selected.id;
    const requestToken = ++state.impactPreviewRequestToken;
    options.setReviewPanelOpen(true);
    state.previewLoading = true;
    state.impactPreview = null;
    state.operationMessage = '';
    try {
      const settings = options.effectiveOperationOptions();
      const response = await apiFetch('/api/v1/operations/preview', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ conversation_id: conversationID, confirmation_code: options.operationConfirmationCode().trim(), ...settings })
      });
      const body = await response.json() as ImpactPreview;
      if (requestToken !== state.impactPreviewRequestToken || options.selectedConversation()?.id !== conversationID) return;
      if (!response.ok && !body.blocked && !body.plan && !body.asset_graph) throw new Error(body.error || `影响检查失败（HTTP ${response.status}）`);
      state.impactPreview = body;
    } catch (error) {
      if (requestToken === state.impactPreviewRequestToken) state.operationMessage = error instanceof Error ? error.message : '无法读取操作影响';
    } finally {
      if (requestToken === state.impactPreviewRequestToken) {
        state.previewLoading = false;
        await tick();
        options.singleImpactPanel()?.scrollIntoView({ block: 'start' });
      }
    }
  }

  async function loadBatchOperationPreview() {
    if (!options.operationChosen() || state.batchOperationLoading || options.batchOperationExecuting()) return;
    options.setBatchPanelOpen(true);
    if (options.operationSelectionError()) return;
    const conversationIDs = Array.from(options.selectedConversationIDs());
    if (!conversationIDs.length) {
      state.batchOperationMessage = '请先选择至少一个对话';
      return;
    }
    const requestToken = ++state.batchPreviewRequestToken;
    state.batchOperationLoading = true;
    state.batchOperationMessage = '';
    state.batchOperationPreview = null;
    try {
      const settings = options.effectiveOperationOptions();
      const response = await apiFetch('/api/v1/operations/batch/preview', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ conversation_ids: conversationIDs, confirmation_code: options.operationConfirmationCode().trim(), ...settings })
      });
      const body = await response.json() as Partial<BatchOperationPreview> & { error?: string };
      if (requestToken !== state.batchPreviewRequestToken) return;
      if (!body.summary || !Array.isArray(body.items)) throw new Error(body.error || `批量预览失败（HTTP ${response.status}）`);
      state.batchOperationPreview = body as BatchOperationPreview;
      void options.loadLatestBatchReview();
    } catch (error) {
      if (requestToken === state.batchPreviewRequestToken) state.batchOperationMessage = error instanceof Error ? error.message : '无法读取批量操作影响';
    } finally {
      if (requestToken === state.batchPreviewRequestToken) {
        state.batchOperationLoading = false;
        await tick();
        options.batchImpactPanel()?.scrollIntoView({ block: 'start' });
      }
    }
  }

  return { state, invalidateSingle, invalidateBatch, loadImpactPreview, loadBatchOperationPreview };
}

