<!-- 中文说明：单项与批量生命周期操作的审核抽屉；只展示原有计划并调用父级动作。 -->
<script lang="ts">
  import LibraryDrawer from './LibraryDrawer.svelte';
  import ExecutionProgress from './ExecutionProgress.svelte';
  import OperationChoices from './OperationChoices.svelte';
  import OperationImpact from './OperationImpact.svelte';
  import ArchiveImpact from '../archives/ArchiveImpact.svelte';
  import OperationWorkflow from './OperationWorkflow.svelte';
  import type { ConversationSummary, ImpactPreview, BatchOperationPreview, OperationOptions, SummaryTask, AssetGraphNode } from './models';
  import type { ExecutionTask } from './execution';
  import type { PendingController } from './pending-controller.svelte';
  import type { RestrictedImpact } from './impact';
  import type { ArchivePreview } from '../archives/types';
  export let batchPanelOpen = false;
  export let reviewPanelOpen = false;
  export let operationArchivePassword = '';
  export let batchRawPreviewOpen = false;
  export let singleTechnicalOpen = false;
  export let batchImpactPanel: HTMLDivElement | undefined;
  export let singleImpactPanel: HTMLDivElement | undefined;
  export let selectedConversation: ConversationSummary | null;
  export let selectedConversationCount: number;
  export let executionResult: ExecutionTask | null;
  export let executionTask: ExecutionTask | null;
  export let executionMessage: string;
  export let sourcePolicy: 'automatic'|'readonly';
  export let operationOptions: OperationOptions;
  export let lifecycleRestricted: boolean;
  export let lifecycleRealConversations: boolean;
  export let lifecycleWritesEnabled: boolean;
  export let operationSummary: (options:OperationOptions)=>string;
  export let conversations: ConversationSummary[];
  export let batchOperationPreview: BatchOperationPreview | null;
  export let batchOperationLoading: boolean;
  export let batchOperationExecuting: boolean;
  export let allLoadedConversationsSelected: boolean;
  export let selectionCopyLoading: boolean;
  export let selectionCopyMessage: string;
  export let selectedConversationTokenTotal: number;
  export let selectedConversationIDs: Set<string>;
  export let selectionStorageError: boolean;
  export let formatTokens: (tokens:number)=>string;
  export let latestBatchReview: {selection_origin:string;preview:BatchOperationPreview}|null;
  export let knownConversations: Map<string,ConversationSummary>;
  export let batchOperationMessage: string;
  export let batchSharedError: string;
  export let operationPlanStatusLabels: Record<string,string>;
  export let summaryMessage: string;
  export let summaryTask: SummaryTask | null;
  export let summaryBatchLoading: boolean;
  export let summaryTaskStatusLabel: (status:string)=>string;
  export let summaryProviderLabel: (provider:string)=>string;
  export let compactID: (value?:string,keep?:number)=>string;
  export let statusLabels: Record<string,string>;
  export let graphCompletenessLabels: Record<string,string>;
  export let impactPreview: ImpactPreview | null;
  export let operationMessage: string;
  export let operationChosen: boolean;
  export let operationSelectionError: string;
  export let operationExecutable: boolean;
  export let batchOperationExecutable: boolean;
  export let previewLoading: boolean;
  export let operationExecuting: boolean;
  export let executionBusy: boolean;
  export let destinationBusy: boolean;
  export let loading: boolean;
  export let pending: PendingController;
  export let effectiveOperationOptions: (options?:OperationOptions)=>OperationOptions;
  export let formatBytes: (value:number)=>string;
  export let impactBlockerMessage: (value:string)=>string;
  export let reviewFamilyItems: (items:BatchOperationPreview['items'])=>BatchOperationPreview['items'];
  export let impactNeedsRefresh: (value:string)=>boolean;
  export let executionResultLabel: (task:ExecutionTask)=>string;
  export let setOperationOption: (option:keyof OperationOptions,checked:boolean)=>void;
  export let invalidateOperationPreview: () => void;
  export let selectWorkspaceView: (view:'pending')=>void;
  export let stopExecutionTask: (task:ExecutionTask)=>Promise<unknown>;
  export let loadExecutionTasks: () => Promise<unknown>;
  export let selectLoadedConversations: () => void;
  export let clearConversationSelection: () => void;
  export let copySelectedConversationIDs: () => Promise<unknown>;
  export let requestBatchSummary: () => Promise<unknown>;
  export let refreshImpactLibrary: () => Promise<unknown>;
  export let loadBatchOperationPreview: () => Promise<unknown>;
  export let executeBatchOperation: () => Promise<unknown>;
  export let loadImpactPreview: () => Promise<unknown>;
  export let executeOperation: () => Promise<unknown>;
</script>

  <LibraryDrawer bind:open={batchPanelOpen} title="批量处理" description={selectedConversationCount ? `已选择 ${selectedConversationCount} 项 · 刷新后保留未完成的选择` : executionResult ? '本次执行结果' : '当前没有待处理的选择'}>
    {#if executionTask?.state === 'running'}<ExecutionProgress task={executionTask} message={executionMessage} on:stop={() => executionTask && stopExecutionTask(executionTask)} on:refresh={loadExecutionTasks} />{/if}
    {#if executionResult}<div class="operation-outcome" role="status"><span>{executionResultLabel(executionResult)}</span><button type="button" class="library-text-button" on:click={() => selectWorkspaceView('pending')}>查看执行记录</button></div>{/if}
    {#if selectedConversationCount}
    <OperationChoices sourceReadOnly={sourcePolicy === 'readonly'} options={operationOptions} trashOnly={lifecycleRestricted} realConversations={lifecycleRealConversations} bind:archivePassword={operationArchivePassword} summary={operationSummary(operationOptions)} writesEnabled={lifecycleWritesEnabled} on:optionchange={(event) => setOperationOption(event.detail.option, event.detail.checked)} on:invalidate={invalidateOperationPreview} />
    {/if}
        <div class="batch-toolbar">
        {#if selectedConversationCount || batchOperationPreview}
        <div class="batch-toolbar-head">
          <div><strong>批量审核</strong><span class="muted">已载入 {conversations.length} 项</span></div>
          <span class="batch-selection-count">已选 {selectedConversationCount} 项</span>
        </div>
        <div class="batch-toolbar-actions">
          <button class="secondary-button" on:click={selectLoadedConversations} disabled={!conversations.length || batchOperationLoading || allLoadedConversationsSelected}>全选已载入</button>
          {#if selectedConversationCount}<button class="secondary-button" on:click={clearConversationSelection} disabled={batchOperationLoading}>清空选择</button>{/if}
          <button class="secondary-button" on:click={copySelectedConversationIDs} disabled={selectionCopyLoading || !selectedConversationCount}>{selectionCopyLoading ? '核对 ID…' : '复制所选原始 ID'}</button>
          <button class="summary-batch-button" on:click={requestBatchSummary} disabled={summaryBatchLoading || selectedConversationCount === 0}>{summaryBatchLoading ? '摘要生成中…' : '生成摘要'}</button>
        </div>
        <div class="batch-selection-meta">已载入的所选会话 tokens：{formatTokens(selectedConversationTokenTotal)} · 选择可跨筛选保留，执行前必须重新预览</div>
        {#if selectionStorageError}<p class="evidence-note" role="status">浏览器未能保存选择；当前选择仍可使用，但刷新可能丢失。</p>{/if}
        {#if selectionCopyMessage}<p class="evidence-note" role="status">{selectionCopyMessage}</p>{/if}
        {#if selectedConversationCount}<details class="batch-evidence batch-selected-list"><summary>核对所选会话标识（{selectedConversationCount}）</summary>{#each Array.from(selectedConversationIDs) as id}{@const item = knownConversations.get(id) || latestBatchReview?.preview.items.find((conversation) => conversation.conversation_id === id)}<div><span>{item?.title || '尚未载入会话'}</span><code>{item?.source_id || id}</code></div>{/each}</details>{/if}
        {#if batchOperationMessage}<div class:batch-message-blocked={Boolean(batchOperationPreview?.blocked || executionMessage && batchOperationMessage === executionMessage)} class="batch-operation-message" role="status">{batchOperationMessage}</div>{/if}
        {#if batchOperationPreview}
          <div bind:this={batchImpactPanel} class:batch-preview-blocked={batchOperationPreview.blocked} class="batch-preview-panel">
            <div class="batch-preview-head">
              <strong>{batchOperationPreview.items.some((item) => item.completed) ? '批量执行结果' : '批量影响预览'}</strong>
              <span class={`status-pill ${batchOperationPreview.blocked ? 'conflict' : 'stable'}`}>{batchOperationPreview.blocked ? '检查未通过' : '检查通过'}</span>
            </div>
            {#if batchOperationPreview.archive_preview}<ArchiveImpact preview={batchOperationPreview.archive_preview} local={Boolean(effectiveOperationOptions().archive_local)} remote={Boolean(operationOptions.archive_remote)} encrypted={operationOptions.encrypted} {formatBytes} />{/if}
            <div class="batch-summary">
              <span>{batchOperationPreview.summary.conversations} 个对话</span>
              {#if batchOperationPreview.items.some(item => item.automatically_included)}<span>含 {batchOperationPreview.items.filter(item => item.automatically_included).length} 个自动纳入的子代理</span>{/if}
              <span>{batchOperationPreview.summary.prepared} 个可执行</span>
              <span>{batchOperationPreview.summary.blocked} 个未通过</span>
              {#if batchOperationPreview.restricted_preview}<span>计划处理文件 {formatBytes(batchOperationPreview.summary.bytes)}</span>{/if}
            </div>
            {#if batchSharedError}<p class="batch-item-error" role="status">{impactBlockerMessage(batchSharedError)}</p>{/if}
            <div class="batch-items" role="list" aria-label="批量处理项目" aria-busy={batchOperationLoading}>
              {#each reviewFamilyItems(batchOperationPreview.items) as item (item.conversation_id)}
                <div class:batch-item-blocked={item.blocked} class:batch-item-complete={item.completed} class="batch-item" role="listitem">
                  <div class="batch-item-head">
                    <span class={`status-pill ${item.completed ? 'stable' : item.blocked ? 'conflict' : 'plan-prepared'}`}>{item.completed ? '已完成' : item.blocked ? '未通过' : operationPlanStatusLabels[item.plan?.status || 'prepared'] || '可执行'}</span>
                    <strong title={item.conversation_id}>{item.automatically_included ? '自动纳入 · ' : ''}{item.thread_kind === 'subagent' && !item.title?.startsWith('子代理') ? '子代理 · ' : ''}{item.title || item.conversation_id}</strong>
                  </div>
                  {#if item.error && !batchSharedError}<p class="batch-item-error">{impactBlockerMessage(item.error)}</p>{/if}
                  <OperationImpact sourceID={item.source_id || item.conversation_id} files={item.plan?.assets || []} discoveredFiles={item.discovered_assets || []} preview={batchOperationPreview.restricted_preview} action={operationSummary(operationOptions)} prepared={item.plan?.status === 'prepared' && !item.blocked} completed={item.completed || false} blocked={item.blocked} {formatBytes} />
                  <details class="batch-evidence operation-technical">
                    <summary>技术详情</summary>
                    <div><span>会话 ID</span><code>{item.source_id || item.conversation_id}</code></div>
                    {#if item.asset_graph}<div><span>关联检查：{graphCompletenessLabels[item.asset_graph.completeness] || item.asset_graph.completeness}</span><small>{item.asset_graph.nodes.length} 个数据节点 · {item.asset_graph.edges.length} 条关联，包含数据库记录，不是文件数量。</small></div>{/if}
                    {#if item.discovered_assets?.length}<details><summary>扫描到的关联文件</summary>{#each item.discovered_assets as asset}<div class="technical-file"><code>{asset.relative_path}</code><small>整文件 {formatBytes(asset.size_bytes)}{asset.kind === 'sqlite' ? ' · 数据库保留，具体行影响见文件与记录清单' : asset.owners > 1 ? ' · 多个会话共用' : ''}</small></div>{/each}</details>{/if}
                    {#if item.activity}<details><summary>活动检查结果</summary>{#each item.activity.results as result}<div class="technical-file"><code>{result.relative_path}</code><small>{statusLabels[result.status] || result.status}{result.evidence.reason ? ` · ${result.evidence.reason}` : ''}</small></div>{/each}</details>{/if}
                    {#if item.error}<div><span>完整阻断原因</span><code>{item.error}</code></div>{/if}
                    {#if item.result?.journal_path}<div><span>执行日志</span><code>{item.result.journal_path}</code></div>{/if}
                  </details>
                </div>
              {/each}
            </div>
            {#if batchOperationPreview.restricted_preview}
              <p class="operation-space-note">{batchOperationPreview.restricted_preview.trash_package ? '目标数据将汇入一个回收文件夹，成功后清理临时备份。清空回收站前仍占磁盘空间；共享数据库不会自动缩小。' : operationOptions.trash ? '回收站内容仍占磁盘空间；共享数据库不会自动缩小。' : '清理记录不会自动缩小共享数据库。'}</p>
              <details class="batch-evidence operation-technical"><summary>恢复位置与完整技术数据</summary><div><span>{batchOperationPreview.restricted_preview.trash_package ? '临时材料位置（成功后只留执行凭据）' : batchOperationPreview.restricted_preview.permanent_delete ? '成功后清理临时恢复正文；失败时保留供复核' : '恢复材料保存在源目录之外'}</span><code>{batchOperationPreview.restricted_preview.recovery_path}</code></div><details class="restricted-impact" bind:open={batchRawPreviewOpen}><summary>原始预览 JSON</summary>{#if batchRawPreviewOpen}<pre>{JSON.stringify(batchOperationPreview.restricted_preview, null, 2)}</pre>{/if}</details></details>
            {/if}
          </div>
        {/if}
        {/if}
        {#if !selectedConversationCount && !batchOperationPreview && !executionResult && executionTask?.state !== 'running'}
          <div class="batch-empty-state"><strong>尚未选择会话</strong><span>返回会话库选择要检查或处理的对话。</span></div>
        {/if}
        {#if impactNeedsRefresh(batchOperationMessage) || impactNeedsRefresh(batchOperationPreview?.error || '') || batchOperationPreview?.items.some(item => impactNeedsRefresh(item.error || ''))}<button type="button" class="secondary-button" disabled={loading || batchOperationLoading || batchOperationExecuting} on:click={refreshImpactLibrary}>刷新并重新选择</button>{/if}
        {#if summaryMessage}<div class="summary-message">{summaryMessage}</div>{/if}
        {#if summaryTask}
          <div class="summary-task-panel">
            <div class="summary-task-head"><strong>批量摘要任务</strong><span class={`status-pill ${summaryTask.status === 'completed' ? 'stable' : summaryTask.status === 'failed' ? 'conflict' : 'active_writing'}`}>{summaryTaskStatusLabel(summaryTask.status)}</span></div>
                  <div class="summary-task-progress"><span>{summaryTask.completed} / {summaryTask.requested} 已完成</span><span>{summaryTask.failed} 项失败</span>{#if summaryTask.current_conversation_id}<span title={summaryTask.current_conversation_id}>当前：{compactID(summaryTask.current_conversation_id)}</span>{/if}</div>
                  <div class="summary-task-progress-bar" role="progressbar" aria-label="批量摘要进度" aria-valuemin="0" aria-valuemax={summaryTask.requested} aria-valuenow={summaryTask.completed}><i style={`width: ${Math.min(100, summaryTask.requested ? summaryTask.completed / summaryTask.requested * 100 : 0)}%`}></i></div>
            {#if summaryTask.errors?.length}<div class="summary-task-errors">{#each summaryTask.errors as item}<span>{item.conversation_id}：{item.error}</span>{/each}</div>{/if}
            <small class="evidence-note">摘要来自 {summaryProviderLabel(summaryTask.provider_id)} provider，结果不会写入 `.codex` 或 archive.db。</small>
          </div>
        {/if}
        </div>
    <div slot="footer">{#if selectedConversationCount}<OperationWorkflow destructive={operationOptions.trash || operationOptions.permanent_delete} count={selectedConversationCount} selected={operationChosen} selectionError={operationSelectionError} previewed={Boolean(batchOperationPreview)} blocked={Boolean(batchOperationPreview?.blocked)} ready={batchOperationExecutable} loading={batchOperationLoading && !batchOperationExecuting} confirming={executionBusy || destinationBusy} running={batchOperationExecuting} writesEnabled={lifecycleWritesEnabled} needsPassword={operationOptions.encrypted && !operationArchivePassword.trim()} message={batchOperationPreview?.blocked ? '请查看未通过会话的原因，处理后重新检查。' : batchOperationMessage} on:preview={loadBatchOperationPreview} on:confirm={executeBatchOperation} />{:else}<button type="button" class="secondary-button" on:click={() => batchPanelOpen = false}>返回会话库</button>{/if}</div>
  </LibraryDrawer>
  <LibraryDrawer bind:open={reviewPanelOpen} title="归档与删除">
    {#if selectedConversation}
      <div class="library-review-identity"><strong title={selectedConversation.title || '未命名对话'}>{selectedConversation.title || '未命名对话'}</strong><code>{selectedConversation.source_id || selectedConversation.id}</code><span class={`status-pill ${selectedConversation.status}`}>{statusLabels[selectedConversation.status] ?? selectedConversation.status}</span></div>
      {#if selectedConversation.parent_thread_id}<p class="operation-space-note">仅处理当前子代理及其后代，保留父会话和兄弟线程。</p>{/if}
      {#if executionTask?.state === 'running'}<ExecutionProgress task={executionTask} message={executionMessage} on:stop={() => executionTask && stopExecutionTask(executionTask)} on:refresh={loadExecutionTasks} />{/if}
      <OperationChoices sourceReadOnly={sourcePolicy === 'readonly'} options={operationOptions} trashOnly={lifecycleRestricted} realConversations={lifecycleRealConversations} bind:archivePassword={operationArchivePassword} summary={operationSummary(operationOptions)} writesEnabled={lifecycleWritesEnabled} on:optionchange={(event) => setOperationOption(event.detail.option, event.detail.checked)} on:invalidate={invalidateOperationPreview} />
      <div class="library-review-actions"><button type="button" class="secondary-button" on:click={pending.stageCurrentOperation} disabled={pending.state.pendingBusy !== ''}>{pending.state.pendingBusy ? '保存中…' : '暂存操作'}</button></div>
          {#if impactPreview}
            <div bind:this={singleImpactPanel} class="impact-panel">
              <div class="batch-preview-head"><strong>操作影响</strong><span class={`status-pill ${impactPreview.blocked ? 'conflict' : 'stable'}`}>{impactPreview.blocked ? '未通过检查' : operationPlanStatusLabels[impactPreview.plan?.status || 'prepared'] || '已准备'}</span></div>
              {#if impactPreview.archive_preview}<ArchiveImpact preview={impactPreview.archive_preview} local={Boolean(effectiveOperationOptions().archive_local)} remote={Boolean(operationOptions.archive_remote)} encrypted={operationOptions.encrypted} {formatBytes} />{/if}
              {#if impactPreview.blocked}<p class="batch-item-error">{impactBlockerMessage(impactPreview.error || '当前计划无法执行，请查看技术详情。')}</p>{/if}
              {#if impactPreview.items && impactPreview.items.length > 1}
                <p class="operation-space-note">本次共 {impactPreview.items.length} 个线程，包含 {impactPreview.items.filter(item => item.automatically_included).length} 个自动纳入的子代理。以下全部对象将一并处理。</p>
                {#each reviewFamilyItems(impactPreview.items) as item}<details class="family-impact" open><summary>{item.automatically_included ? '自动纳入 · ' : ''}{item.thread_kind === 'subagent' && !item.title?.startsWith('子代理') ? '子代理 · ' : ''}{item.title || '未命名对话'}</summary><OperationImpact sourceID={item.source_id || item.conversation_id} files={item.plan?.assets || []} preview={impactPreview.restricted_preview} action={operationSummary(operationOptions)} prepared={item.plan?.status === 'prepared' && !item.blocked} blocked={item.blocked} {formatBytes} /></details>{/each}
              {:else}<OperationImpact sourceID={selectedConversation.source_id || selectedConversation.id} files={impactPreview.plan?.assets || []} preview={impactPreview.restricted_preview} action={operationSummary(operationOptions)} prepared={impactPreview.plan?.status === 'prepared' && !impactPreview.blocked} blocked={impactPreview.blocked} {formatBytes} />{/if}
              {#if impactPreview.restricted_preview}<p class="operation-space-note">{impactPreview.restricted_preview.trash_package ? '目标数据将汇入一个回收文件夹，成功后清理临时备份。清空回收站前仍占磁盘空间；共享数据库不会自动缩小。' : operationOptions.trash ? '回收站内容仍占磁盘空间；共享数据库不会自动缩小。' : '清理记录不会自动缩小共享数据库。'}</p>{/if}
              <details class="batch-evidence operation-technical" bind:open={singleTechnicalOpen}>
                <summary>技术详情与恢复位置</summary>
                {#if singleTechnicalOpen}
                  {#if impactPreview.error}<div><span>完整阻断原因</span><code>{impactPreview.error}</code></div>{/if}
                  {#if impactPreview.asset_graph}
                    <div><span>关联检查：{graphCompletenessLabels[impactPreview.asset_graph.completeness] || impactPreview.asset_graph.completeness}</span><small>{impactPreview.asset_graph.nodes.length} 个数据节点 · {impactPreview.asset_graph.edges.length} 条关联，包含数据库记录，不是文件数量。</small></div>
                    <details class="restricted-impact"><summary>完整关联图（JSON）</summary><pre>{JSON.stringify(impactPreview.asset_graph, null, 2)}</pre></details>
                  {/if}
                  {#if impactPreview.activity}<details><summary>活动检查结果</summary>{#each impactPreview.activity.results as item}<div class="technical-file"><code>{item.relative_path}</code><small>{statusLabels[item.status] ?? item.status} · {item.evidence.reason || item.error || '探测窗口内未发现变化'}</small>{#if item.evidence.open_by_process?.length}<small>打开进程：{item.evidence.open_by_process.map(process => `${process.command || '进程'} (${process.pid})`).join('、')}</small>{/if}{#if item.evidence.matching_lock_ids?.length}<small>匹配锁：{item.evidence.matching_lock_ids.join('、')}</small>{/if}</div>{/each}</details>{/if}
                  {#if impactPreview.plan}<details class="restricted-impact"><summary>计划与文件指纹</summary><pre>{JSON.stringify(impactPreview.plan, null, 2)}</pre></details>{/if}
                  {#if impactPreview.restricted_preview}<div><span>{impactPreview.restricted_preview.trash_package ? '临时材料位置（成功后只留执行凭据）' : impactPreview.restricted_preview.permanent_delete ? '成功后清理临时恢复正文；失败时保留供复核' : '恢复材料保存在源目录之外'}</span><code>{impactPreview.restricted_preview.recovery_path}</code></div><details class="restricted-impact"><summary>原始预览 JSON</summary><pre>{JSON.stringify(impactPreview.restricted_preview, null, 2)}</pre></details>{/if}
                {/if}
              </details>
            </div>
          {/if}
          {#if operationMessage}<div class:operation-message-blocked={Boolean(impactPreview?.blocked || executionMessage && operationMessage === executionMessage)} class="operation-message" role="status">{operationMessage}</div>{/if}
          {#if impactNeedsRefresh(impactPreview?.error || operationMessage)}<button type="button" class="secondary-button" disabled={loading || previewLoading || operationExecuting} on:click={refreshImpactLibrary}>刷新并重新选择</button>{/if}

    {/if}
    <OperationWorkflow destructive={operationOptions.trash || operationOptions.permanent_delete} slot="footer" count={impactPreview?.items?.length || (selectedConversation ? 1 : 0)} selected={operationChosen} selectionError={operationSelectionError} previewed={Boolean(impactPreview)} blocked={Boolean(impactPreview?.blocked)} ready={operationExecutable} loading={previewLoading} confirming={executionBusy || destinationBusy} running={operationExecuting} writesEnabled={lifecycleWritesEnabled} needsPassword={operationOptions.encrypted && !operationArchivePassword.trim()} message={impactPreview?.blocked ? '请处理上方原因后重新检查，也可以先暂存操作。' : operationMessage} on:preview={loadImpactPreview} on:confirm={executeOperation} />
  </LibraryDrawer>
