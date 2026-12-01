<!-- 中文说明：待处理队列页面，展示需关注会话、暂存操作和恢复任务。 -->
<script lang="ts">
  import { ArrowRight, Database, Inbox, MessagesSquare, RefreshCw, Search, ShieldCheck, ChevronRight } from '@lucide/svelte';
  import ExecutionProgress from './ExecutionProgress.svelte';
  import type { PendingController } from './pending-controller.svelte';
  import type { RoutePage } from '../router';
  import type { ExecutionTask } from './execution';
  export let controller: PendingController;
export let workspaceName = ''; export let reportRoot = '';
  export let executionTasks: ExecutionTask[] = []; export let executionMessage = ''; export let loadExecutionTasks: () => Promise<unknown>; export let stopExecutionTask: (task: ExecutionTask) => Promise<unknown>;
  export let openConversation: (conversation: any) => void; export let selectView: (view: RoutePage) => void; export let refreshInventory: (preserve?: boolean) => Promise<unknown>;
  export let statusLabels: Record<string,string>; export let pendingStateLabels: Record<string,string>; export let recoveryPhaseLabels: Record<string,string>; export let recoveryDispositionLabels: Record<string,string>; export let formatBytes: (value:number)=>string; export let formatTime: (value?:string)=>string;
  export let summaryTask: any = null; export let summaryTaskStatusLabel: (value:string)=>string;
  export let report: { maintenance?: { candidate_count?: number; candidate_bytes?: number } } | null = null;
  export let projectLabel: (value: string) => string; export let formatTokens: (value: number) => string; export let operationSummary: (options: any) => string;
  $: state = controller.state;
</script>

    <main class="workspace-view pending-view">
      <div class="pending-workspace">
        {#if executionTasks.length || executionMessage}<section aria-label="最近执行任务"><h2>执行任务</h2>{#if executionMessage}<p class="pending-feedback" role="status">{executionMessage}<button type="button" on:click={loadExecutionTasks}>重新读取</button></p>{/if}{#each executionTasks.slice(0, 10) as task (task.id)}<ExecutionProgress {task} on:stop={() => stopExecutionTask(task)} on:refresh={loadExecutionTasks} />{/each}</section>{/if}
        <header class="pending-page-heading">
          <div><h2>待处理</h2><span title={reportRoot}>{workspaceName}<span class="pending-heading-note"> · 逐项查看，再决定下一步</span></span></div>
          <button type="button" class="secondary-button pending-refresh" on:click={controller.refreshPendingWorkspace} disabled={state.pendingConversationLoading || state.pendingLoading || state.recoveryLoading}><RefreshCw aria-hidden="true" class={state.pendingConversationLoading || state.pendingLoading || state.recoveryLoading ? 'pending-spinning' : ''} />{state.pendingConversationLoading || state.pendingLoading || state.recoveryLoading ? '刷新中…' : '刷新队列'}</button>
        </header>
        <nav class="pending-queue-tabs" aria-label="待处理队列">
          <button type="button" class:active={state.pendingTab === 'conversations'} aria-current={state.pendingTab === 'conversations' ? 'page' : undefined} on:click={() => controller.selectPendingTab('conversations')}><MessagesSquare aria-hidden="true" /><span>需关注会话</span><small>{state.pendingConversationLoading && !state.pendingConversationItems.length ? '…' : state.pendingConversationTotal}</small></button>
          <button type="button" class:active={state.pendingTab === 'operations'} aria-current={state.pendingTab === 'operations' ? 'page' : undefined} on:click={() => controller.selectPendingTab('operations')}><Inbox aria-hidden="true" /><span>暂存操作</span><small>{controller.pendingOpenCount}</small></button>
          <button type="button" class:active={state.pendingTab === 'recovery'} aria-current={state.pendingTab === 'recovery' ? 'page' : undefined} on:click={() => controller.selectPendingTab('recovery')}><ShieldCheck aria-hidden="true" /><span>恢复任务</span><small>{state.recoveryItems.length}</small></button>
        </nav>
        <section class="pending-queue-panel" aria-label={state.pendingTab === 'conversations' ? '需关注会话' : state.pendingTab === 'operations' ? '暂存操作' : '恢复任务'}>
          <form class="pending-toolbar" on:submit|preventDefault={controller.applyPendingFilters}>
            <label class="pending-search"><Search aria-hidden="true" /><input bind:value={state.pendingSearchDraft} aria-label="搜索当前待处理队列" placeholder={state.pendingTab === 'conversations' ? '搜索标题、项目或会话 ID' : '搜索会话、操作 ID 或原因'} /><button type="submit" aria-label="搜索队列"><ArrowRight aria-hidden="true" /></button></label>
            <label class="pending-state-filter"><span class="sr-only">队列状态</span><select bind:value={state.pendingFilter} aria-label="队列状态" on:change={controller.applyPendingFilters}>
              {#if state.pendingTab === 'conversations'}
                <option value="">全部关注状态</option>{#each Object.entries(statusLabels) as [state, label]}<option value={state}>{state === 'stable' ? '稳定但有诊断' : label}</option>{/each}
              {:else if state.pendingTab === 'operations'}
                <option value="">未结束</option><option value="waiting_for_idle">等待空闲</option><option value="idle_detected">已检测空闲</option><option value="confirmation_required">等待确认</option><option value="revalidation_failed">资产已变化</option><option value="needs_review">人工复核</option><option value="ready_for_fixture_execution">副本待执行</option><option value="history">已完成与已取消</option><option value="all">全部记录</option>
              {:else}
                <option value="">全部恢复任务</option><option value="rollback">可回滚</option><option value="review">需人工检查</option>
              {/if}
            </select></label>
            {#if state.pendingQuery || state.pendingFilter}<button type="button" class="pending-text-button" on:click={controller.clearPendingFilters}>清除条件</button>{/if}
          </form>
          {#if state.pendingTab === 'conversations'}
            <div class="pending-queue-caption"><span>非稳定状态或包含诊断的会话</span><small>活动写入不代表损坏</small></div>
            {#if state.pendingConversationError}<div class="pending-feedback error" role="alert"><span>{state.pendingConversationError}{state.pendingConversationItems.length ? '；下方保留上次结果。' : ''}</span><button type="button" on:click={() => controller.loadPendingConversations()}>重试</button></div>{/if}
            {#if state.pendingConversationStale}<div class="pending-feedback warning" role="status">源数据正在变化，当前显示上次扫描结果。<button type="button" on:click={() => refreshInventory()}>更新扫描</button></div>{/if}
            {#if state.pendingConversationItems.length}
              <div class="pending-rows">
                {#each state.pendingConversationItems as conversation (conversation.id)}
                  <button type="button" class="pending-session-row" on:click={() => openConversation(conversation)}>
                    <span class="pending-row-copy"><span class="pending-row-heading"><strong title={conversation.title || '未命名对话'}>{conversation.title || '未命名对话'}</strong><span class={'status-pill ' + (conversation.status === 'stable' ? 'needs_review' : conversation.status)}>{conversation.status === 'stable' ? '有诊断' : statusLabels[conversation.status] || conversation.status}</span></span><span class="pending-row-preview">{conversation.diagnostics?.[0]?.message || conversation.first_user_text || '打开会话查看内容与证据'}</span><span class="pending-row-meta"><span title={conversation.cwd}>{projectLabel(conversation.cwd || '未关联项目')}</span><time datetime={conversation.updated_at || conversation.started_at}>{formatTime(conversation.updated_at || conversation.started_at)}</time>{#if conversation.diagnostics?.length}<span>{conversation.diagnostics.length} 条诊断</span>{/if}</span></span>
                    <span class="pending-row-trailing"><span>{formatTokens(conversation.token_usage.total_tokens)}<small>tokens</small></span><ChevronRight aria-hidden="true" /></span>
                  </button>
                {/each}
              </div>
            {:else if state.pendingConversationLoading}<div class="pending-empty" role="status"><RefreshCw class="pending-spinning" aria-hidden="true" /><strong>正在读取需关注会话…</strong></div>
            {:else if !state.pendingConversationError}<div class="pending-empty"><ShieldCheck aria-hidden="true" /><strong>{state.pendingQuery || state.pendingFilter ? '没有匹配的会话' : '当前没有需关注会话'}</strong><span>{state.pendingQuery || state.pendingFilter ? '试试其他关键词，或清除筛选条件。' : '按当前扫描结果，未发现非稳定或带诊断的会话。'}</span><button type="button" class="secondary-button" on:click={() => state.pendingQuery || state.pendingFilter ? controller.clearPendingFilters() : selectView('sessions')}>{state.pendingQuery || state.pendingFilter ? '清除条件' : '打开会话库'}</button></div>{/if}
            <footer class="pending-list-footer"><span aria-live="polite">已载入 {state.pendingConversationItems.length} / {state.pendingConversationTotal} 项</span>{#if state.pendingConversationItems.length < state.pendingConversationTotal}<button type="button" class="secondary-button" disabled={state.pendingConversationLoading} on:click={() => controller.loadPendingConversations(true)}>{state.pendingConversationLoading ? '读取中…' : '加载更多'}</button>{/if}</footer>
          {:else if state.pendingTab === 'operations'}
            <div class="pending-queue-caption"><span>保存的处理意图不会自动执行</span><small>{controller.filteredPendingOperations.length} / {state.pendingOperations.length} 条记录</small></div>
            {#if state.pendingLoadError}<div class="pending-feedback error" role="alert"><span>{state.pendingLoadError}{state.pendingOperations.length ? '；下方保留上次结果。' : ''}</span><button type="button" on:click={controller.loadPendingOperations}>重试</button></div>{/if}
            {#if state.pendingMessage}<div class="pending-feedback" role="status">{state.pendingMessage}</div>{/if}
            {#if controller.filteredPendingOperations.length}
              <div class="pending-rows">
                {#each controller.filteredPendingOperations as operation (operation.operation_id)}
                  <article class="pending-intent-row">
                    <button type="button" class="pending-intent-open" on:click={() => controller.inspectPendingOperation(operation)}><span class="pending-row-heading"><strong title={controller.pendingConversation(operation)?.title || operation.conversation_id}>{controller.pendingConversation(operation)?.title || operation.conversation_id}</strong><span class={'status-pill ' + operation.state}>{pendingStateLabels[operation.state] || operation.state}</span>{#if controller.pendingExpired(operation) && !['completed', 'cancelled'].includes(operation.state)}<span class="status-pill needs_review">已过期</span>{/if}</span><span class="pending-row-preview">{operationSummary(operation.strategy)}</span><span class="pending-row-meta"><span>{operation.asset_set.length} 个资产</span><time datetime={operation.last_probe_at || operation.created_at}>{formatTime(operation.last_probe_at || operation.created_at)}</time><span>{controller.pendingNextStep(operation)}</span></span></button>
                    <button type="button" class="pending-text-button" on:click={() => controller.inspectPendingOperation(operation)}>查看详情 <ChevronRight aria-hidden="true" /></button>
                  </article>
                {/each}
              </div>
            {:else if state.pendingLoading}<div class="pending-empty" role="status"><RefreshCw class="pending-spinning" aria-hidden="true" /><strong>正在读取暂存操作…</strong></div>
            {:else if !state.pendingLoadError}<div class="pending-empty"><Inbox aria-hidden="true" /><strong>{state.pendingQuery || state.pendingFilter ? '没有匹配的暂存操作' : '没有未结束的暂存操作'}</strong><span>{state.pendingQuery || state.pendingFilter ? '调整关键词或状态筛选后重试。' : '可在会话库查看影响预览后，保存暂时无法继续的处理意图。'}</span><button type="button" class="secondary-button" on:click={() => state.pendingQuery || state.pendingFilter ? controller.clearPendingFilters() : selectView('sessions')}>{state.pendingQuery || state.pendingFilter ? '清除条件' : '打开会话库'}</button></div>{/if}
          {:else}
            <div class="pending-queue-caption"><span>先检查中断状态与回执，再决定恢复方式</span><button type="button" class="pending-text-button" on:click={controller.openRecoverySettings}>打开恢复控制 <ArrowRight aria-hidden="true" /></button></div>
            {#if state.recoveryMessage}<div class="pending-feedback error" role="alert">{state.recoveryMessage}</div>{/if}
            {#if controller.filteredRecoveryItems.length}
              <div class="pending-rows">
                {#each controller.filteredRecoveryItems as item (item.operation_id)}
                  <article class="pending-recovery-row"><div class="pending-row-copy"><div class="pending-row-heading"><strong title={item.conversation_id || item.operation_id}>{item.conversation_id || item.operation_id}</strong><span class={'status-pill ' + (item.external_state_unknown ? 'needs_review' : 'waiting_for_idle')}>{item.external_state_unknown ? '外部状态待核实' : recoveryPhaseLabels[item.phase] || item.phase}</span></div><p>{item.error_message || item.reason || item.recovery_note || recoveryDispositionLabels[item.disposition] || item.disposition}</p><span class="pending-row-meta"><span>{item.asset_count} 个资产 · {formatBytes(item.bytes)}</span><span>{item.receipt_count} 个回执</span><time datetime={item.updated_at}>{formatTime(item.updated_at)}</time></span></div><button type="button" class="pending-text-button" on:click={controller.openRecoverySettings}>检查恢复 <ChevronRight aria-hidden="true" /></button></article>
                {/each}
              </div>
            {:else if state.recoveryLoading}<div class="pending-empty" role="status"><RefreshCw class="pending-spinning" aria-hidden="true" /><strong>正在读取恢复任务…</strong></div>
            {:else if !state.recoveryMessage}<div class="pending-empty"><ShieldCheck aria-hidden="true" /><strong>{state.pendingQuery || state.pendingFilter ? '没有匹配的恢复任务' : state.recoveryAvailable ? '没有待复核的中断操作' : '当前工作区未配置恢复记录'}</strong><span>{state.pendingQuery || state.pendingFilter ? '可以清除筛选条件后查看全部任务。' : '恢复入口保留在归档与恢复设置中。'}</span><button type="button" class="secondary-button" on:click={() => state.pendingQuery || state.pendingFilter ? controller.clearPendingFilters() : controller.openRecoverySettings()}>{state.pendingQuery || state.pendingFilter ? '清除条件' : '查看归档与恢复'}</button></div>{/if}
          {/if}
        </section>
        <aside class="pending-related" aria-label="相关任务"><button type="button" on:click={() => selectView('maintenance')}><Database aria-hidden="true" /><span>存储维护</span><small>{report?.maintenance?.candidate_count ? formatBytes(report.maintenance.candidate_bytes || 0) + ' 待检查' : '查看维护候选'}</small><ArrowRight aria-hidden="true" /></button><button type="button" on:click={() => selectView('sessions')}><MessagesSquare aria-hidden="true" /><span>批量摘要</span><small>{summaryTask ? summaryTaskStatusLabel(summaryTask.status) + ' · ' + summaryTask.completed + '/' + summaryTask.requested : '在会话库选择对话后生成'}</small><ArrowRight aria-hidden="true" /></button></aside>
      </div>
    </main>
