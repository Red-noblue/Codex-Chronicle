<!-- 中文说明：显示筛选状态、批量选择和虚拟化会话列表。 -->
<script lang="ts">
  import { ChevronRight, Download, FolderOpen, Inbox, ListFilter, LoaderCircle, MessagesSquare, PanelLeft, RefreshCw, Search, TriangleAlert, X } from '@lucide/svelte';
  import SearchScopeControl from './SearchScopeControl.svelte';
  import type { ConversationSummary, ConversationAnnotation, InventoryReport, SearchHit, BatchOperationPreview, SavedFilter, SearchMatchOrigin } from './models';
  import type { ExecutionTask } from './execution';
  import type { FilterSnapshot, SearchScope } from './view-state';
  export let report: InventoryReport | null;
  export let activeConversationFilterCount: number;
  export let searchExecutedQuery: string;
  export let searchIsApplied: boolean;
  export let displayedConversations: ConversationSummary[];
  export let conversationTotal: number;
  export let conversations: ConversationSummary[];
  export let conversationsLoading: boolean;
  export let conversationsLoadingMore: boolean;
  export let conversationFiltersOpen: boolean;
  export let batchPanelOpen: boolean;
  export let activeFilterLabels: Array<{key:keyof FilterSnapshot|'time'|'tokens'|'bytes';label:string;value:string}>;
  export let conversationOffset: number;
  export let conversationListElement: HTMLDivElement | undefined;
  export let listViewportHeight: number;
  export let measuredConversationRowHeight: number;
  export let conversationRowHeight: number;
  export let visibleStart: number;
  export let visibleConversations: Array<ConversationSummary & {familyDepth:number;familyHasChildren:boolean;familyExpanded:boolean}>;
  export let statusLabels: Record<string,string>;
  export let search: string;
  export let searchResultsHelp: string;
  export let searchScope: SearchScope;
  export let searchHits: SearchHit[];
  export let searchConversationIDs: Set<string>;
  export let searchOriginsByConversation: Map<string,SearchMatchOrigin | 'mixed'>;
  export let searchOriginLabels: Record<string,string>;
  export let searchHasNoResults: boolean;
  export let searchLimited: boolean;
  export let searchFilesDone: number;
  export let searchFilesTotal: number;
  export let searchMessage: string;
  export let searchProgressText: string;
  export let searchStage: SearchMatchOrigin | undefined;
  export let searching: boolean;
  export let loading: boolean;
  export let inventoryReady: boolean;
  export let errorMessage: string;
  export let liveModeLabel: string;
  export let selectedConversation: ConversationSummary | null;
  export let selectedConversationIDs: Set<string>;
  export let annotations: Record<string, ConversationAnnotation> = {};
  export let selectedConversationCount: number;
  export let allLoadedConversationsSelected: boolean;
  export let batchOperationLoading: boolean;
  export let executionResult: ExecutionTask | null;
  export let latestBatchReview: { selection_origin:string; preview:BatchOperationPreview } | null;
  export let summaryTask: any;
  export let batchOperationPreview: BatchOperationPreview | null;
  export let batchOperationMessage: string;
  export let formatNumber: (value:number)=>string;
  export let formatTime: (value?:string)=>string;
  export let formatConversationDate: (value?:string)=>string;
  export let formatTokens: (value:number)=>string;
  export let projectLabel: (value:string)=>string;
  export let executionResultLabel: (task:ExecutionTask)=>string;
  export let onClearSearch: () => Promise<unknown>;
  export let onLoadSearchCoverage: () => Promise<unknown>;
  export let onRefreshInventory: () => Promise<unknown>;
  export let onStopSearch: () => void;
  export let onRunSearch: (selectFirst?:boolean)=>Promise<unknown>;
  export let onChangeSearchScope: (scope:SearchScope)=>Promise<unknown>;
  export let onOpenFilters: () => void;
  export let onRemoveFilter: (key:keyof FilterSnapshot|'time'|'tokens'|'bytes')=>Promise<unknown>;
  export let onClearConversationFilters: () => Promise<unknown>;
  export let onToggleConversationSelection: (id:string,checked:boolean)=>void;
  export let onSelectLoaded: () => void;
  export let onClearSelection: () => void;
  export let onRestoreBatchSelection: () => void;
  export let onSetCompactPane: (pane:'workspace'|'sessions'|'detail')=>void;
  export let onOpenBatch: () => void;
  export let onExportSelected: () => void;
  export let onClearExecutionResult: () => void;
  export let onOpenPending: () => void;
  export let onOpenConversation: (conversation:ConversationSummary)=>void;
  export let onToggleFamily: (id:string)=>void;
  export let onScroll: (event:Event)=>void;
</script>

    <section class="asset-column panel">
      <header class="library-list-header">
        <div class="library-list-heading">
          <button type="button" class="library-icon-button library-show-sidebar" aria-label="打开项目与视图" on:click={() => onSetCompactPane('workspace')}><PanelLeft aria-hidden="true" /></button>
          <div><h2>会话库 <span>{formatNumber(searchIsApplied ? displayedConversations.length : conversationTotal)}</span></h2><p>{searchIsApplied ? `命中 ${formatNumber(displayedConversations.length)} 个会话 · ${searchLimited ? '前 ' : ''}${formatNumber(searchHits.length)} 处正文` : (loading || conversationsLoading) && !conversations.length ? '正在读取对话列表…' : `最近更新 · 已载入 ${formatNumber(conversations.length)} / ${formatNumber(conversationTotal)}`}</p></div>
          <button type="button" class="secondary-button library-filter-button" aria-expanded={conversationFiltersOpen} on:click={onOpenFilters}><ListFilter aria-hidden="true" />筛选{#if activeConversationFilterCount}<span>{activeConversationFilterCount}</span>{/if}</button>
        </div>
        <div class="library-read-status" class:library-stale={report?.stale || report?.snapshot_status === 'stale'} role="status"><span class="status-dot"></span><span>{liveModeLabel}</span>{#if report?.stale || report?.snapshot_status === 'stale'}<strong>数据有变化</strong><button type="button" on:click={() => onRefreshInventory()} disabled={loading}>{loading ? '刷新中…' : '刷新'}</button>{:else}<span class="library-status-time">{loading ? '正在读取…' : report ? '快照已载入' : '正在连接…'}</span>{/if}</div>
        {#if searchIsApplied}
          <div class="library-search-controls">
            <SearchScopeControl value={searchScope} helpID="library-search-help" helpDetail={searchResultsHelp}
              onHelpOpen={onLoadSearchCoverage} onChange={scope => void onChangeSearchScope(scope)} />
          </div>
        {/if}
        {#if searching}
          <div class="library-read-status library-search-status">
            <span role="status">{searchProgressText}</span>
            {#if searchFilesTotal}<span class="library-search-file-count" aria-label="已检查文件">{formatNumber(searchFilesDone)} / {formatNumber(searchFilesTotal)} 文件</span>{/if}
            <button type="button" on:click={onStopSearch}>停止</button>
          </div>
          {#if searchFilesTotal}<progress class="library-search-progress" class:scanning={searchStage === 'source'} max={searchFilesTotal} value={searchFilesDone} aria-label={searchProgressText}></progress>{/if}
        {:else if searchMessage}
          <div class="library-read-status library-search-status library-stale"><span role="status">{searchMessage}</span><button type="button" on:click={() => void onRunSearch(false)}>重新搜索</button></div>
        {/if}
      </header>
      {#if activeFilterLabels.length}
        <div class="library-filter-chips" aria-label="当前筛选条件">
          {#each activeFilterLabels as filter (filter.key)}
            <span class="library-filter-chip"><button type="button" class="library-chip-value" title={`${filter.label}：${filter.value}`} aria-label={`编辑${filter.label}筛选：${filter.value}`} on:click={onOpenFilters}><span>{filter.label}</span><strong>{filter.key === 'cwd' ? projectLabel(filter.value) : filter.value}</strong></button><button type="button" class="library-chip-remove" aria-label={`移除${filter.label}筛选`} on:click={() => onRemoveFilter(filter.key)}><X aria-hidden="true" /></button></span>
          {/each}
          <button type="button" class="filter-clear-link" on:click={onClearConversationFilters}>清除全部</button>
        </div>
      {/if}
      <div class="library-selection-bar" class:has-selection={selectedConversationCount > 0}>
        <label title="仅选择当前筛选中已载入的会话"><input type="checkbox" checked={allLoadedConversationsSelected} indeterminate={selectedConversationCount > 0 && !allLoadedConversationsSelected} disabled={!displayedConversations.length || batchOperationLoading} on:change={(event) => event.currentTarget.checked ? onSelectLoaded() : onClearSelection()} aria-label="选择当前已载入会话" /><span>{selectedConversationCount ? `已选 ${selectedConversationCount} 项` : '选择已载入'}</span></label>
        {#if selectedConversationCount}<button type="button" class="library-text-button" on:click={onClearSelection}>取消选择</button><button type="button" class="library-text-button" aria-label={`导出已选 ${selectedConversationCount} 个会话`} on:click={onExportSelected}><Download aria-hidden="true" />导出 {selectedConversationCount} 项</button><button type="button" class="library-text-button library-batch-open" on:click={() => onOpenBatch()}>批量处理<ChevronRight aria-hidden="true" /></button>{:else if latestBatchReview?.preview.items.length}<button type="button" class="library-text-button library-batch-open" on:click={onRestoreBatchSelection}>恢复{latestBatchReview.selection_origin === 'reconstructed_from_report' ? '待核对' : '最近预览的'} {latestBatchReview.preview.items.length} 项<ChevronRight aria-hidden="true" /></button>{:else if summaryTask || batchOperationPreview || batchOperationMessage}<button type="button" class="library-text-button library-batch-open" on:click={() => onOpenBatch()}>{summaryTask ? `摘要 ${summaryTask.completed}/${summaryTask.requested}` : '查看处理结果'}<ChevronRight aria-hidden="true" /></button>{/if}
      </div>
      {#if executionResult && !batchPanelOpen}<div class="operation-outcome" role="status"><span>{executionResultLabel(executionResult)}</span><button type="button" class="library-text-button" on:click={onOpenPending}>查看执行记录</button><button type="button" class="library-icon-button" aria-label="关闭处理结果" on:click={() => onClearExecutionResult()}><X aria-hidden="true" /></button></div>{/if}
      {#if errorMessage}
        <div class="error-card" role="alert"><strong>暂时无法载入</strong><span>{errorMessage}</span><button class="secondary-button" on:click={() => onRefreshInventory()} disabled={loading}>{loading ? '重试中…' : '重试'}</button></div>
      <!-- 扫描信息返回后仍可能等待重扫或列表请求；首次读取完成前不能显示空结果。 -->
      {:else if !searchIsApplied && conversations.length === 0 && (!inventoryReady || loading || conversationsLoading)}
        <div class="loading-state"><div class="loading-state-icon" role="status" aria-label="正在加载"><LoaderCircle aria-hidden="true" /></div><strong>{report && conversationsLoading ? '正在读取历史对话' : '正在读取固定扫描根'}</strong><span>{report && conversationsLoading ? '正在整理会话列表，完成后即可开始阅读。' : '首次扫描可能需要一些时间，页面会逐步载入结果。'}</span><div class="loading-lines"><i></i><i></i><i></i></div></div>
      {:else if searchHasNoResults}
        <div class="no-results-state search-no-results" aria-live="polite">
          <div class="no-results-icon">⌕</div>
          <strong>没有找到相关正文</strong>
          <span>“{searchExecutedQuery}”在{searchScope === 'indexed' ? '已加速的内容' : '当前筛选范围'}内没有命中。</span>
          {#if searchScope === 'indexed'}
            <button type="button" class="secondary-button" on:click={() => void onChangeSearchScope('')}>改用全部搜索</button>
          {:else}
            <button type="button" class="secondary-button" on:click={() => void onClearSearch()}>清除搜索</button>
          {/if}
        </div>
      {:else if !searchIsApplied && conversations.length === 0}
        <div class="no-results-state">
          <div class="no-results-icon">⌕</div>
          <strong>{search || activeConversationFilterCount ? '没有符合条件的对话' : '还没有可显示的对话'}</strong>
          <span>{search ? `没有找到“${search}”的结果。` : activeConversationFilterCount ? '当前筛选条件没有匹配项。' : '扫描完成后，历史对话会出现在这里。'}</span>
          {#if search || activeConversationFilterCount}<button class="secondary-button" on:click={() => void onClearConversationFilters()}>清除筛选并返回全部</button>{/if}
        </div>
      {:else}
        <div class="asset-list conversation-list" role="list" aria-label="会话列表" bind:this={conversationListElement} bind:clientHeight={listViewportHeight} on:scroll={onScroll}>
          <!-- 按实际 CSS 行高测量，虚拟列表随密度和浏览器字号同步。 -->
          <div class="conversation-row-size" aria-hidden="true" bind:clientHeight={measuredConversationRowHeight}></div>
          <div class="virtual-list-spacer" style={`height: ${displayedConversations.length * conversationRowHeight + (!searchIsApplied && conversationOffset < conversationTotal ? 40 : 0)}px`}>
            {#each visibleConversations as conversation, index (conversation.id)}
              {@const origin = searchOriginsByConversation.get(conversation.id)}
              <div class:selected={selectedConversation?.id === conversation.id} class:conversation-row-selected={selectedConversation?.id === conversation.id} class:conversation-child={conversation.familyDepth > 0} class="conversation-row-shell" style={`top: ${(visibleStart + index) * conversationRowHeight}px; height: ${conversationRowHeight}px; --family-depth: ${Math.min(3, conversation.familyDepth)}`} role="listitem">
                <label class="conversation-select" title={conversation.descendant_count ? `处理时一并纳入 ${conversation.descendant_count} 个子代理，执行前可核对` : conversation.thread_kind === 'subagent' ? '选择此子代理，保留父会话和兄弟线程' : '选择此对话；当前标签页刷新后保留选择'}>
                  <input type="checkbox" checked={selectedConversationIDs.has(conversation.id)} on:change={(event) => onToggleConversationSelection(conversation.id, event.currentTarget.checked)} aria-label={`选择${conversation.title || '未命名对话'}`} />
                </label>
                {#if conversation.familyHasChildren}<button type="button" class="family-toggle" aria-label={`${conversation.familyExpanded ? '折叠' : '展开'}子代理：${conversation.title}`} aria-expanded={conversation.familyExpanded} on:click={() => onToggleFamily(conversation.id)}><ChevronRight class={conversation.familyExpanded ? 'family-chevron-open' : ''} aria-hidden="true" /></button>{:else}<span class="family-toggle-spacer" aria-hidden="true"></span>{/if}
                <button class="conversation-row" aria-label={`打开对话：${conversation.title || '未命名对话'}${origin && searchIsApplied ? '，来源：' + searchOriginLabels[origin] : ''}`} data-conversation-id={conversation.id} aria-keyshortcuts="ArrowLeft ArrowRight ArrowUp ArrowDown Enter Space" aria-current={selectedConversation?.id === conversation.id ? 'true' : undefined} on:click={() => onOpenConversation(conversation)}>
                  <div class="conversation-head"><span class="conversation-title" title={conversation.title || '未命名对话'}>{conversation.title || '未命名对话'}</span><time class="library-row-date" datetime={conversation.updated_at} title={formatTime(conversation.updated_at)}>{formatConversationDate(conversation.updated_at)}</time></div>
                  <div class="conversation-preview">{#if annotations[conversation.id]?.favorite}<span class="conversation-favorite" aria-label="已收藏" title="已收藏">★</span>{/if}{#each annotations[conversation.id]?.tags ?? [] as tag (tag)}<span class="conversation-tag">{tag}</span>{/each}{#if searchIsApplied && searchConversationIDs.has(conversation.id)}<span class="library-hit" class:source-hit={origin === 'source'}>{origin ? searchOriginLabels[origin] : '命中'}</span>{/if}{conversation.first_user_text || conversation.agent_path || (conversation.thread_kind === 'subagent' ? '独立代理线程' : '暂无内容预览')}</div>
                  <div class="conversation-meta-row">{#if conversation.thread_kind === 'subagent' && !conversation.title?.startsWith('子代理')}<span class="family-label" title={conversation.agent_path || '子代理'}>子代理</span>{/if}{#if conversation.parent_missing}<span class="family-warning">父会话缺失</span>{/if}{#if conversation.descendant_count}<span class="family-label">子代理 {conversation.descendant_count}</span>{/if}<span class="conversation-project" title={conversation.cwd || '未关联项目'}><FolderOpen aria-hidden="true" />{conversation.cwd ? projectLabel(conversation.cwd) : '未关联项目'}</span><span class="library-row-tokens">{formatTokens(conversation.token_usage.total_tokens)} tokens</span><span class="library-row-state" title={statusLabels[conversation.status] ?? conversation.status}><span class={`mini-dot ${conversation.status}`}></span>{statusLabels[conversation.status] ?? conversation.status}</span>{#if conversation.diagnostics?.length}<span class="library-row-risk" title="存在诊断，需要复核"><TriangleAlert aria-hidden="true" /><span class="sr-only">需要复核</span></span>{/if}</div>
                </button>
              </div>
            {/each}
            {#if !searchIsApplied && conversationOffset < conversationTotal}
              <div class="virtual-load-more" style={`top: ${displayedConversations.length * conversationRowHeight}px`}>{conversationsLoadingMore ? '正在加载更多对话…' : `滚动加载更多（已载入 ${conversations.length} / ${conversationTotal}）`}</div>
            {/if}
          </div>
        </div>
      {/if}
    </section>
