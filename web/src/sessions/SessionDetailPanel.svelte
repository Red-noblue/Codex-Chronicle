<!-- 中文说明：展示当前会话的阅读、活动证据、关联资产和项目详情。 -->
<script lang="ts">
  import { ArrowLeft, ChevronRight, FolderOpen, ShieldCheck } from '@lucide/svelte';
  import ConversationReader from './ConversationReader.svelte';
  import type { ConversationAnnotation, ConversationSummary, FileInventory, ConversationAssetGraph, AssetGraphNode, ConversationEvent, ActivityResponse, SearchHit, ConversationSummaryResult, ProjectRelationReport } from './models';
  import type { ReaderLocation, ReaderEvent } from './reader-state';
  export let selectedConversation: ConversationSummary | null;
  export let annotationDraftFavorite: boolean;
  export let annotationDraftTags: string;
  export let annotationDraftNote: string;
  export let annotationLoading: boolean;
  export let annotationSaving: boolean;
  export let annotationMessage: string;
  export let onSaveAnnotation: (conversationID: string) => Promise<unknown>;
  export let onExportConversation: (conversationID: string) => void;
  export let selectedAssets: FileInventory[];
  export let selectedAsset: FileInventory | null;
  export let reportRoot: string;
  export let detailView: 'reading' | 'technical';
  export let readerLocation: ReaderLocation | null;
  export let apiFetch: typeof fetch;
  export let statusLabels: Record<string,string>;
  export let graphKindLabels: Record<string,string>;
  export let graphCompletenessLabels: Record<string,string>;
  export let searchOriginLabels: Record<string,string>;
  export let liveConsistencyLabels: Record<string,string>;
  export let conversations: ConversationSummary[];
  export let selectedSearchHits: SearchHit[];
  export let conversationSummary: ConversationSummaryResult | null;
  export let summaryExpanded: boolean;
  export let summaryLoading: boolean;
  export let summaryMessage: string;
  export let summaryProviderID: string;
  export let summaryProviderIDs: string[];
  export let projectRelation: ProjectRelationReport | null;
  export let projectLoading: boolean;
  export let projectMessage: string;
  export let assetGraphLoading: boolean;
  export let assetGraphLoadingMore: boolean;
  export let assetGraphMessage: string;
  export let assetGraphNodeTotal: number;
  export let assetGraphEdgeTotal: number;
  export let assetGraphHasMore: boolean;
  export let conversationActivity: ActivityResponse | null;
  export let activityLoading: boolean;
  export let activityMessage: string;
  export let technicalEvents: ConversationEvent[];
  export let events: ConversationEvent[];
  export let eventsLoading: boolean;
  export let eventsLoadingMore: boolean;
  export let eventTotal: number;
  export let preview: string;
  export let previewStart: number;
  export let previewLength: number;
  export let routeConversationLoading: boolean;
  export let routeConversationError: string;
  export let routeConversationID: string;
  export let copiedValue: string;
  export let summaryProviderLabel: (value:string)=>string;
  export let summaryConfidenceLabel: (value:string)=>string;
  export let projectStatusLabel: (value:string)=>string;
  export let projectConfidenceLabel: (value:string)=>string;
  export let projectLabel: (value:string)=>string;
  export let formatPath: (value:string,keep?:number)=>string;
  export let formatBytes: (value:number)=>string;
  export let formatTime: (value?:string)=>string;
  export let formatTokens: (value:number)=>string;
  export let compactID: (value?:string,keep?:number)=>string;
  export let graphNodeCounts: (graph?:ConversationAssetGraph)=>Array<{count:number;label:string}>;
  export let graphNodeLabel: (graph:ConversationAssetGraph|undefined,id:string)=>string;
  export let graphNodeDetail: (node:AssetGraphNode)=>string;
  export let onReview: () => void;
  export let onRead: () => void;
  export let onBack: () => void;
  export let onTechnical: () => void;
  export let onRelated: (id:string)=>void;
  export let onLoadSummary: () => Promise<unknown>;
  export let onOpenSearchHit: (hit:SearchHit)=>Promise<unknown>;
  export let onCopyText: (value:string|undefined,label:string)=>Promise<unknown>;
  export let onLoadProjectRelation: () => Promise<unknown>;
  export let onLoadAssetGraph: (reset?:boolean)=>Promise<unknown>;
  export let onLoadConversationActivity: () => Promise<unknown>;
  export let onChooseAsset: (asset:FileInventory)=>Promise<unknown>;
  export let onLoadMoreEvents: () => Promise<unknown>;
  export let onOpenReaderEvidence: (event:ReaderEvent)=>Promise<unknown>;
  export let onRestoreConversation: (id:string)=>Promise<unknown>;
</script>

    <aside class="detail-column panel" class:detail-reading={detailView === 'reading'} class:detail-technical={detailView === 'technical'}>
      <div class="panel-heading library-reader-toolbar"><span>对话详情</span>{#if selectedConversation}<button type="button" class="library-text-button" aria-label="导出当前会话" on:click={() => onExportConversation(selectedConversation!.id)}>导出</button>{/if}<button type="button" class="library-text-button" disabled={!selectedConversation} title="归档或删除前查看影响并确认" on:click={() => onReview()}><ShieldCheck aria-hidden="true" />归档与删除</button></div>
      {#if selectedConversation}
        {#key `${reportRoot || ''}:${selectedConversation.id}`}
        <div class="detail-content">
          {#snippet detailViewTabs()}
            <div class="detail-view-tabs" role="tablist" aria-label="详情视图"><button class:active={detailView === 'reading'} role="tab" aria-selected={detailView === 'reading'} on:click={onRead}>阅读</button><button class:active={detailView === 'technical'} role="tab" aria-selected={detailView === 'technical'} on:click={onTechnical}>技术证据</button></div>
          {/snippet}
          <div class="detail-heading-row">
            <div class="detail-title-wrap"><span class="detail-kicker">会话</span><h2 class="detail-title" title={selectedConversation.title || '未命名对话'}>{selectedConversation.title || '未命名对话'}</h2></div>
            <button type="button" class="library-icon-button library-reader-back" aria-label="返回对话列表" on:click={onBack}><ArrowLeft aria-hidden="true" /></button>
          </div>
          <div class="library-reader-meta"><span class={`status-pill ${selectedConversation.status}`}>{statusLabels[selectedConversation.status] ?? selectedConversation.status}</span><span class="library-reader-project" title={selectedConversation.cwd || '未关联项目'}><FolderOpen aria-hidden="true" />{selectedConversation.cwd ? projectLabel(selectedConversation.cwd) : '未关联项目'}</span><span>{formatTokens(selectedConversation.token_usage.total_tokens)} tokens</span><span>{selectedConversation.user_messages} 条提问</span></div>
          <details class="conversation-annotation"><summary>收藏、标签与备注</summary><form on:submit|preventDefault={() => onSaveAnnotation(selectedConversation!.id)}>
            <label class="annotation-favorite"><input type="checkbox" bind:checked={annotationDraftFavorite} disabled={annotationLoading || annotationSaving} />收藏此会话</label>
            <label>标签<input bind:value={annotationDraftTags} maxlength="200" placeholder="多个标签用逗号分隔，例如：发布、复查" disabled={annotationLoading || annotationSaving} /></label>
            <label>备注<textarea bind:value={annotationDraftNote} maxlength="10000" rows="3" placeholder="仅保存在本项目 archive.db" disabled={annotationLoading || annotationSaving}></textarea></label>
            <div class="annotation-actions"><span role="status">{annotationLoading ? '正在读取标注…' : annotationMessage}</span><button class="secondary-button" type="submit" disabled={annotationLoading || annotationSaving}>{annotationSaving ? '保存中…' : '保存到 archive.db'}</button></div>
          </form></details>
          {#if detailView === 'technical'}{@render detailViewTabs()}{/if}
          {#if selectedConversation.thread_kind === 'subagent' || selectedConversation.thread_kind === 'automation' || selectedConversation.descendant_count || selectedConversation.family_conflict || selectedConversation.parent_conversation_id || selectedConversation.parent_missing}
            <div class="conversation-family" aria-label="会话关系">
              {#if selectedConversation.thread_kind === 'subagent'}<span class="family-label">子代理{selectedConversation.agent_nickname ? ` · ${selectedConversation.agent_nickname}` : ''}</span>{/if}
              {#if selectedConversation.thread_kind === 'automation'}<span class="family-label">{selectedConversation.automation_kind === 'memory_consolidation' ? '自动记忆任务' : '自动任务'}</span>{/if}
              {#if selectedConversation.family_conflict}<span class="family-warning">关系冲突，暂不可级联处理</span>{:else if selectedConversation.parent_conversation_id}<button type="button" class="library-text-button" on:click={() => onRelated(selectedConversation!.parent_conversation_id!)}>查看父会话<ChevronRight aria-hidden="true" /></button>{:else if selectedConversation.parent_missing}<span class="family-warning" title={selectedConversation.parent_thread_id}>父会话未找到</span>{/if}
              {#if selectedConversation.descendant_count}<details><summary>{selectedConversation.descendant_count} 个子代理（含后代）</summary><div class="family-children">{#each selectedConversation.child_conversation_ids || [] as childID}<button type="button" class="library-text-button" title={childID} on:click={() => onRelated(childID)}>{conversations.find(item => item.id === childID)?.title || '查看子代理'}<ChevronRight aria-hidden="true" /></button>{/each}</div><small>删除此会话时一并纳入；可单独选择子代理。</small></details>{/if}
            </div>
          {/if}
          {#if detailView === 'reading'}
          <ConversationReader conversationID={selectedConversation.id} workspace={reportRoot || ''} {apiFetch} location={readerLocation}
            on:evidence={(event) => onOpenReaderEvidence(event.detail)}>
          <svelte:fragment slot="view-tabs">{@render detailViewTabs()}</svelte:fragment>
          <button slot="summary-toggle" type="button" class="library-summary-toggle" class:active={summaryExpanded} aria-expanded={summaryExpanded} aria-controls="conversation-summary" title={conversationSummary ? '展开或收起已生成的摘要' : '展开摘要面板，按需生成'} on:click={() => summaryExpanded = !summaryExpanded}><ChevronRight aria-hidden="true" />对话摘要{#if conversationSummary}<span class="summary-ready" title="已生成摘要"><span class="sr-only">已生成</span></span>{/if}</button>
          <svelte:fragment slot="before-content">
          {#if summaryExpanded}
          <section id="conversation-summary" class="summary-panel library-summary-panel" aria-label="对话摘要">
            <p class="library-summary-help">{summaryProviderID === 'local-deterministic' ? '本地摘录元数据与前段事件，不调用模型，不等同于全文总结。' : '点击后调用已配置的摘要服务，仅发送脱敏后的有限事件窗口。'}结果仅保留在当前页面，刷新后清除。</p>
            <div class="summary-panel-head"><div><span class="subheading">摘要</span>{#if conversationSummary}<span class="summary-meta">{summaryProviderLabel(conversationSummary.provider_id)} · 置信度 {summaryConfidenceLabel(conversationSummary.confidence)}</span>{/if}</div><div class="summary-panel-actions">{#if summaryProviderIDs.length > 1}<select bind:value={summaryProviderID} aria-label="摘要生成方式">{#each summaryProviderIDs as providerID}<option value={providerID}>{summaryProviderLabel(providerID)}</option>{/each}</select>{/if}<button class="summary-button" on:click={onLoadSummary} disabled={summaryLoading}>{summaryLoading ? '生成中…' : conversationSummary ? '重新生成' : summaryProviderID === 'openai-compatible' ? '生成云端摘要' : '生成摘要'}</button></div></div>
            {#if conversationSummary}
              <div class="summary-text">{conversationSummary.text}</div>
              <div class="summary-meta summary-meta-wrap"><span>依据：{conversationSummary.evidence?.map((item) => item.label).join('、') || '无'}</span>{#if conversationSummary.redacted}<span>已脱敏 {conversationSummary.redaction_count ?? 0} 处</span>{/if}</div>
              {#if conversationSummary.limitations?.length}<div class="summary-limitations">{#each conversationSummary.limitations as limitation}<span>{limitation}</span>{/each}</div>{/if}
            {:else}
              <div class="summary-empty">尚未生成摘要</div>
            {/if}
            {#if summaryMessage}<p class="summary-message" role="status">{summaryMessage}</p>{/if}
          </section>
          {/if}
          </svelte:fragment>
          </ConversationReader>
          {#if selectedSearchHits.length}
            <div class="subheading">正文命中（{selectedSearchHits.length}）</div>
            {#each selectedSearchHits.slice(0, 12) as hit}
              <button class="search-hit" on:click={() => onOpenSearchHit(hit)} title="定位到命中的消息">
                <div class="search-hit-head"><strong>{hit.relative_path} · 第 {hit.line} 行</strong>{#if hit.match_origin}<span class="library-hit" class:source-hit={hit.match_origin === 'source'}>{searchOriginLabels[hit.match_origin]}</span>{/if}{#if hit.activity_status}<span class={`status-pill ${hit.activity_status}`}>{statusLabels[hit.activity_status] ?? hit.activity_status}</span>{/if}</div>
                <span>{hit.snippet}</span>
                <small>字节 {hit.start}–{hit.end} · 点击定位消息 · {hit.live_consistency ? `读取一致性：${liveConsistencyLabels[hit.live_consistency] ?? hit.live_consistency}` : hit.read_only ? '只读结果' : '状态未知'}</small>
              </button>
            {/each}
          {/if}

          {:else}
          <details class="library-context"><summary>会话信息与项目关系</summary>
          <details class="identity-details">
            <summary>完整标题、标识与路径</summary>
            <dl>
              <div><dt>完整标题</dt><dd><span class="identity-value">{selectedConversation.title || '未命名对话'}</span>{#if selectedConversation.title}<button class="copy-inline" title="复制完整标题" on:click={() => void onCopyText(selectedConversation?.title, '完整标题')}>{copiedValue === '完整标题' ? '已复制' : '复制'}</button>{/if}</dd></div>
              <div><dt>会话 ID</dt><dd><code>{selectedConversation.id}</code><button class="copy-inline" title="复制完整会话 ID" on:click={() => void onCopyText(selectedConversation?.id, '会话 ID')}>{copiedValue === '会话 ID' ? '已复制' : '复制'}</button></dd></div>
              {#if selectedConversation.cli_version}<div><dt>CLI 版本</dt><dd><code>{selectedConversation.cli_version}</code></dd></div>{/if}
              <div><dt>工作目录</dt><dd><code>{selectedConversation.cwd || '未关联项目'}</code>{#if selectedConversation.cwd}<button class="copy-inline" title="复制完整工作目录" on:click={() => void onCopyText(selectedConversation?.cwd, '工作目录')}>{copiedValue === '工作目录' ? '已复制' : '复制'}</button>{/if}</dd></div>
              <div><dt>关联 rollout</dt><dd>{#if selectedConversation.rollout_paths.length}<div class="identity-path-list">{#each selectedConversation.rollout_paths as path}<div class="identity-path-row"><code title={path}>{path}</code><button class="copy-inline" title="复制 rollout 路径" on:click={() => void onCopyText(path, `rollout 路径：${path}`)}>{copiedValue === `rollout 路径：${path}` ? '已复制' : '复制'}</button></div>{/each}</div>{:else}无{/if}</dd></div>
            </dl>
          </details>
          <details class="project-disclosure">
            <summary>项目关系</summary>
            <div class="project-panel">
            <div class="project-panel-head">
              <div><span class="subheading">项目关系</span>{#if projectRelation}<span class="summary-meta">{projectStatusLabel(projectRelation.status)} · 置信度 {projectConfidenceLabel(projectRelation.confidence)}</span>{/if}</div>
              <button class="summary-button" on:click={onLoadProjectRelation} disabled={projectLoading}>{projectLoading ? '扫描中…' : projectRelation ? '重新扫描' : '扫描项目关系'}</button>
            </div>
            {#if projectRelation}
              <div class="project-meta"><span class="project-root-value" title={projectRelation.project_root || undefined}>{formatPath(projectRelation.project_root || '', 3)}</span>{#if projectRelation.project_root}<button class="copy-inline" title="复制项目路径" on:click={() => void onCopyText(projectRelation?.project_root, '项目路径')}>{copiedValue === '项目路径' ? '已复制' : '复制路径'}</button>{/if}<span>{projectRelation.file_count} 个文件 · {formatBytes(projectRelation.total_bytes)}</span><span>忽略 {projectRelation.ignored_file_count}</span>{#if projectRelation.symlink_count}<span>符号链接 {projectRelation.symlink_count}</span>{/if}{#if projectRelation.truncated}<span class="project-warning">已达到扫描预算</span>{/if}</div>
              <dl class="project-facts">
                <div><dt>Git 根目录</dt><dd title={projectRelation.git_root}>{projectRelation.git_root || '未发现'}</dd></div>
                <div><dt>分支</dt><dd>{projectRelation.git_branch || '未知'}</dd></div>
                <div><dt>远程仓库</dt><dd title={projectRelation.git_remote}>{projectRelation.git_remote || '未发现'}</dd></div>
                <div><dt>工作目录相对路径</dt><dd>{projectRelation.working_directory_relative || '.'}</dd></div>
              </dl>
              {#if projectRelation.key_files?.length}
                <details class="project-details" open>
                  <summary>关键文件（{projectRelation.key_files.length}）</summary>
                  <div class="project-file-list">{#each projectRelation.key_files as file}<div><span>{file.relative_path}</span><small>{file.kind} · {formatBytes(file.size_bytes)}</small></div>{/each}</div>
                </details>
              {/if}
              {#if projectRelation.recent_files?.length}
                <details class="project-details">
                  <summary>最近修改文件（{projectRelation.recent_files.length}）</summary>
                  <div class="project-file-list">{#each projectRelation.recent_files as file}<div><span>{file.relative_path}</span><small>{formatTime(file.mod_time)} · {formatBytes(file.size_bytes)}</small></div>{/each}</div>
                </details>
              {/if}
              {#if projectRelation.evidence?.length}
                <details class="project-details"><summary>关系证据（{projectRelation.evidence.length}）</summary><div class="project-evidence-list">{#each projectRelation.evidence as evidence}<span><strong>{evidence.kind}</strong>{evidence.value} · 置信度 {projectConfidenceLabel(evidence.confidence)}</span>{/each}</div></details>
              {/if}
              {#if projectRelation.limitations?.length}<div class="project-limitations">{#each projectRelation.limitations as limitation}<span>{limitation}</span>{/each}</div>{/if}
              <small class="evidence-note">仅读取项目文件元数据和 Git 信息，不读取项目正文，不修改项目目录；结果不会写入 `.codex` 或 archive.db。</small>
            {:else}
              <div class="summary-empty">按需读取项目与 Git 信息</div>
            {/if}
            {#if projectMessage}<div class="summary-message">{projectMessage}</div>{/if}
            </div>
          </details>
          </details>
          <dl class="facts">
            <div><dt>更新时间</dt><dd>{formatTime(selectedConversation.updated_at)}</dd></div>
            <div><dt>工作目录</dt><dd title={selectedConversation.cwd}>{selectedConversation.cwd || '未知'}</dd></div>
            <div><dt>消息 / 回合</dt><dd>{selectedConversation.user_messages} / {selectedConversation.turn_count}</dd></div>
            <div><dt>累计 tokens</dt><dd>{formatTokens(selectedConversation.token_usage.total_tokens)}</dd></div>
            <div><dt>模型</dt><dd>{selectedConversation.model || '未知'}</dd></div>
            <div><dt>资产数量</dt><dd>{selectedAssets.length}</dd></div>
          </dl>

          {#if selectedConversation.asset_graph}
            <div class="asset-graph-panel">
              <div class="subheading">Canonical 资产图</div>
              <div class="asset-graph-summary">
                <span class={`graph-completeness ${selectedConversation.asset_graph.completeness}`}>
                  {graphCompletenessLabels[selectedConversation.asset_graph.completeness] || selectedConversation.asset_graph.completeness}
                </span>
                <span>{selectedConversation.asset_graph.nodes.length} / {assetGraphNodeTotal || selectedConversation.asset_graph.nodes.length} 个节点</span>
                <span>{selectedConversation.asset_graph.edges.length} / {assetGraphEdgeTotal || selectedConversation.asset_graph.edges.length} 条关系</span>
                <span title={selectedConversation.asset_graph.hash}>哈希 {selectedConversation.asset_graph.hash.slice(0, 12)}…</span>
              </div>
              <div class="asset-graph-kinds">
                {#each graphNodeCounts(selectedConversation.asset_graph) as item}
                  <span><strong>{item.count}</strong>{item.label}</span>
                {/each}
              </div>
              {#if selectedConversation.asset_graph.diagnostics?.length}
                <div class="asset-graph-diagnostics">
                  {#each selectedConversation.asset_graph.diagnostics as diagnostic}
                    <span><strong>{diagnostic.code}</strong>{diagnostic.message}</span>
                  {/each}
                </div>
              {/if}
              <details class="asset-graph-details">
                <summary>展开节点、关系和证据</summary>
                <div class="asset-graph-list">
                  {#each selectedConversation.asset_graph.nodes as node (node.id)}
                    <div class="asset-graph-node">
                      <div><span class="graph-kind">{graphKindLabels[node.kind] || node.kind}</span><strong>{graphNodeLabel(selectedConversation.asset_graph, node.id)}</strong><span class={`status-pill ${node.status}`}>{statusLabels[node.status] ?? node.status}</span></div>
                      {#if graphNodeDetail(node)}<small>{graphNodeDetail(node)}</small>{/if}
                    </div>
                  {/each}
                </div>
                <div class="asset-graph-edges">
                  {#each selectedConversation.asset_graph.edges as edge}
                    <div><strong>{graphNodeLabel(selectedConversation.asset_graph, edge.from)}</strong><span>{edge.relation}</span><strong>{graphNodeLabel(selectedConversation.asset_graph, edge.to)}</strong><small>{edge.evidence} · 置信度 {edge.confidence}</small></div>
                  {/each}
                </div>
              </details>
              {#if assetGraphHasMore}
                <button class="secondary-button load-more-button" on:click={() => onLoadAssetGraph(false)} disabled={assetGraphLoadingMore}>{assetGraphLoadingMore ? '正在加载更多资产图…' : '加载更多资产图'}</button>
              {/if}
              {#if assetGraphMessage}<div class="maintenance-message">{assetGraphMessage}</div>{/if}
            </div>
          {:else if assetGraphLoading}
            <div class="summary-empty">正在按页读取资产图…</div>
          {:else if assetGraphMessage}
            <div class="summary-message">{assetGraphMessage}</div>
          {/if}

          <div class="activity-summary-panel">
            <div class="activity-summary-head"><div><span class="subheading">运行时读取状态</span>{#if conversationActivity}<span class="summary-meta">最近探测 {formatTime(conversationActivity.activity.generated_at)}</span>{/if}</div><button class="summary-button" on:click={onLoadConversationActivity} disabled={activityLoading}>{activityLoading ? '探测中…' : conversationActivity ? '重新探测' : '读取活动状态'}</button></div>
            {#if conversationActivity}
              <div class="activity-summary-status"><span class:blocked={conversationActivity.lifecycle_blocked} class="activity-dot"></span><strong>{conversationActivity.lifecycle_blocked ? '生命周期操作已阻断' : '当前可继续只读阅读'}</strong><span>{conversationActivity.readable ? '源文件可读取' : '部分源文件不可读取'}</span><span>{conversationActivity.activity.window_count} 个窗口</span></div>
              {#if conversationActivity.activity.windows?.length}<div class="activity-window-strip">{#each conversationActivity.activity.windows as window}<span title={`窗口 ${window.index} · ${formatTime(window.probed_at)}`}>窗口 {window.index}：{window.changed_count ? `${window.changed_count} 项变化` : '无变化'} · {window.blocked_count} 项阻断</span>{/each}</div>{/if}
              <div class="activity-result-list">
                {#each conversationActivity.activity.results as item}
                  <div class={`activity-result-row ${item.status}`}>
                    <div><span class={`status-pill ${item.activity_status || item.status}`}>{statusLabels[item.activity_status || item.status] ?? (item.activity_status || item.status)}</span><strong title={item.relative_path}>{item.relative_path}</strong></div>
                    <small>{item.evidence.reason || '探测窗口内未发现变化'} · {item.evidence.readable ? '可读' : '不可读'} · {item.mutation_blocked ? '禁止生命周期操作' : '未发现写入阻断'}</small>
                    {#if item.evidence.observed_states?.length}<small>证据：{item.evidence.observed_states.map((state) => statusLabels[state] ?? state).join('、')}</small>{/if}
                    {#if item.evidence.open_by_process?.length}<small>打开进程：{item.evidence.open_by_process.map((process) => `${process.command || '进程'} (${process.pid})`).join('、')}</small>{/if}
                    {#if item.evidence.matching_lock_ids?.length}<small>匹配锁：{item.evidence.matching_lock_ids.join('、')}</small>{/if}
                    {#if item.evidence.sqlite_wal_present || item.evidence.sqlite_shm_present}<small>SQLite 旁路文件：{item.evidence.sqlite_auxiliary?.join('、') || 'WAL/SHM'}</small>{/if}
                    {#if item.evidence.source_hash_compared}<small>已比较源哈希：{item.evidence.source_hash_algorithm || 'SHA-256'}</small>{/if}
                  </div>
                {/each}
              </div>
            {:else if activityLoading}
              <div class="summary-empty">正在读取文件活动、尾行、进程、锁和 SQLite 旁路证据…</div>
            {:else}
              <div class="summary-empty">只读探测不会修改 `.codex`；点击后可识别追加、半截 JSONL、打开进程、writer lock 和 WAL。</div>
            {/if}
            {#if activityMessage}<div class="summary-message">{activityMessage}</div>{/if}
          </div>
          {#if selectedConversation.diagnostics?.length}
            <div class="subheading">诊断证据</div>
            {#each selectedConversation.diagnostics as diagnostic}
              <div class={`diagnostic ${diagnostic.severity}`}><strong>{diagnostic.code}</strong><span>{diagnostic.message}</span>{#if diagnostic.line}<small>第 {diagnostic.line} 行 · {diagnostic.evidence || ''}</small>{/if}</div>
            {/each}
          {/if}

          <div class="subheading">关联文件与资产</div>
          <div class="detail-assets">
            {#each selectedAssets as file (file.relative_path)}
              <div class="detail-asset-row-shell">
                <button class:selected={selectedAsset?.relative_path === file.relative_path} class="detail-asset-row" title={file.relative_path} aria-label={`查看资产 ${file.relative_path}`} on:click={() => onChooseAsset(file)}>
                  <span class="asset-type">{file.kind === 'sqlite' ? 'SQLITE' : file.kind === 'rollout_jsonl' ? 'JSONL' : file.kind === 'session_index_jsonl' ? 'INDEX' : 'FILE'}</span><span class="asset-path">{file.relative_path}</span><span class={`status-pill ${file.status}`}>{statusLabels[file.status] ?? file.status}</span>
                </button>
                <button class="copy-inline asset-copy-button" title="复制资产路径" on:click|stopPropagation={() => void onCopyText(file.relative_path, `资产路径：${file.relative_path}`)}>{copiedValue === `资产路径：${file.relative_path}` ? '已复制' : '复制路径'}</button>
              </div>
            {/each}
          </div>

          <details class="library-transcript library-system-events">
            <summary><span>工具与系统事件</span><small>{eventsLoading ? '正在读取…' : `已载入 ${technicalEvents.length} 项`}</small></summary>
            {#if eventsLoading}<div class="empty-note">正在读取事件…</div>{/if}
            <div class="event-timeline">
              {#each technicalEvents as event (event.id)}
                <details class="event-card system">
                  <summary class="event-card-head"><strong>{event.kind === 'injected_context' ? '注入上下文' : event.kind}</strong><span>第 {event.line} 行 · 字节 {event.start_offset}–{event.end_offset}</span></summary>
                  <div class="event-text">{event.text}</div>
                  {#if event.truncated}<small>仅显示分段预览。</small>{/if}
                </details>
              {:else}{#if !eventsLoading}<div class="empty-note">当前事件页没有工具或系统事件。</div>{/if}{/each}
            </div>
            {#if eventTotal > events.length}<button class="secondary-button load-more-button" on:click={onLoadMoreEvents} disabled={eventsLoadingMore}>{eventsLoadingMore ? '加载中…' : '加载后续事件'}</button>{/if}
          </details>
          {#if selectedAsset}
            <div class="subheading">原始片段 · {selectedAsset.relative_path}{#if previewLength} · 字节 {previewStart}–{previewStart + previewLength}{/if}</div>
            <pre class="source-preview">{preview || '正在读取片段…'}</pre>
            <div class="evidence-note">片段通过固定根目录和字节范围读取，未将整文件载入页面。</div>
          {/if}
          {/if}
        </div>
        {/key}
      {:else if routeConversationLoading}
        <div class="reader-empty" role="status"><strong>正在打开对话</strong><span>{compactID(routeConversationID)}</span></div>
      {:else if routeConversationError}
        <div class="reader-empty" role="alert"><strong>无法打开这个对话</strong><span>{routeConversationError}</span><button type="button" class="secondary-button" on:click={() => void onRestoreConversation(routeConversationID)}>重试</button></div>
      {:else}
        <div class="reader-empty"><svg viewBox="0 0 48 48" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M8 10h13a5 5 0 0 1 5 5v25a8 8 0 0 0-8-4H8V10Zm32 0H29a5 5 0 0 0-5 5v25a8 8 0 0 1 8-4h8V10Z" /></svg><strong>打开一段历史对话</strong><span>选择左侧会话开始阅读</span></div>
      {/if}
    </aside>
