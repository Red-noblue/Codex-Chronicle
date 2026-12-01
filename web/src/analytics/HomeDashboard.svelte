<!-- 中文说明：首页概览仅呈现扫描汇总、近期对话、趋势与项目入口；数据读取及导航由外层装配。 -->
<script lang="ts">
  import { Activity, ArrowRight, Database, FolderOpen, MessagesSquare, TriangleAlert } from '@lucide/svelte';
  import type { AnalyticsReport, NamedCount } from './types';
  import type { HomeTrendPoint } from './home-trend';

  type HomeConversation = {
    id: string;
    title?: string;
    status: string;
    diagnostics?: unknown[];
    first_user_text?: string;
    cwd?: string;
    updated_at?: string;
    started_at?: string;
    token_usage: { total_tokens: number };
  };

  export let analytics: AnalyticsReport;
  export let sourceRoot: string;
  export let sourceName: string;
  export let stale: boolean;
  export let snapshotStatus: string | undefined;
  export let lastSuccessfulScanAt: string | undefined;
  export let generatedAt: string;
  export let loading = false;
  export let recentConversations: HomeConversation[] = [];
  export let conversationsLoading = false;
  export let conversationTotal = 0;
  export let errorMessage = '';
  export let projects: NamedCount[] = [];
  export let trendPoints: HomeTrendPoint[] = [];
  export let trendPeak = 1;
  export let statusLabels: Record<string, string>;
  export let formatPath: (value?: string) => string;
  export let formatTime: (value?: string) => string;
  export let formatNumber: (value: number) => string;
  export let formatTokens: (value: number) => string;
  export let formatBytes: (value: number) => string;
  export let onNavigate: (page: 'sessions' | 'analytics' | 'maintenance' | 'pending') => void;
  export let onOpenConversation: (conversationID: string) => void;
  export let onDrillProject: (project: string) => void;
</script>

<main class="workspace-view workspace-home">
  <div class="home-dashboard">
    <header class="workspace-view-heading home-view-heading">
      <div><span class="eyebrow">本地数据总览</span><h2>工作台</h2></div>
      <div class="home-source-meta">
        <span class="home-source" title={sourceRoot}>{sourceName || formatPath(sourceRoot)}</span>
        <span class="status-pill" class:stable={!stale && snapshotStatus !== 'stale'} class:needs_review={stale || snapshotStatus === 'stale'}>{loading ? '正在扫描' : stale || snapshotStatus === 'stale' ? '数据待刷新' : '只读数据'}</span>
        <time datetime={lastSuccessfulScanAt || generatedAt}>更新于 {formatTime(lastSuccessfulScanAt || generatedAt)}</time>
      </div>
    </header>

    <section class="home-metrics" aria-label="工作区概览">
      <button type="button" class="home-metric" on:click={() => onNavigate('sessions')}>
        <span class="home-metric-label"><MessagesSquare aria-hidden="true" />逻辑对话</span>
        <strong>{formatNumber(analytics.conversation_count)}</strong>
        <small>{formatNumber(analytics.stable_count)} 稳定 · {formatNumber(analytics.blocked_count)} 需关注</small>
      </button>
      <button type="button" class="home-metric" on:click={() => onNavigate('analytics')}>
        <span class="home-metric-label"><Activity aria-hidden="true" />累计 tokens</span>
        <strong>{analytics.token_usage.total_tokens ? formatTokens(analytics.token_usage.total_tokens) : '0'}</strong>
        <small>{formatNumber(analytics.message_count)} 条消息 · {formatNumber(analytics.turn_count)} 回合</small>
      </button>
      <button type="button" class="home-metric" on:click={() => onNavigate('maintenance')}>
        <span class="home-metric-label"><Database aria-hidden="true" />源目录</span>
        <strong>{analytics.total_bytes ? formatBytes(analytics.total_bytes) : '0 B'}</strong>
        <small>{formatNumber(analytics.file_count)} 个物理资产</small>
      </button>
      <button type="button" class="home-metric" class:home-metric-attention={analytics.blocked_count > 0} on:click={() => onNavigate('pending')}>
        <span class="home-metric-label"><TriangleAlert aria-hidden="true" />非稳定对话</span>
        <strong>{formatNumber(analytics.blocked_count)}</strong>
        <small>稳定状态之外的会话</small>
      </button>
    </section>

    <div class="home-content-grid">
      <section class="home-panel home-recent-panel">
        <header class="home-panel-heading"><div><h3>最近对话</h3><span>按更新时间排序</span></div><button type="button" class="home-panel-action" on:click={() => onNavigate('sessions')}>全部对话 <ArrowRight aria-hidden="true" /></button></header>
        {#if recentConversations.length}
          <div class="home-recent-list">
            {#each recentConversations as conversation (conversation.id)}
              <button type="button" class="home-recent-row" on:click={() => onOpenConversation(conversation.id)}>
                <span class="home-recent-copy">
                  <span class="home-recent-title"><strong title={conversation.title || '未命名对话'}>{conversation.title || '未命名对话'}</strong>{#if conversation.status !== 'stable' || conversation.diagnostics?.length}<span class={`status-pill ${conversation.status === 'stable' ? 'needs_review' : conversation.status}`}>{conversation.status === 'stable' ? '需复核' : statusLabels[conversation.status] || '需复核'}</span>{/if}</span>
                  <span class="home-recent-preview">{conversation.first_user_text || '暂无首条消息摘要'}</span>
                  <span class="home-recent-meta"><span title={conversation.cwd || undefined}>{formatPath(conversation.cwd)}</span><time datetime={conversation.updated_at || conversation.started_at}>{formatTime(conversation.updated_at || conversation.started_at)}</time></span>
                </span>
                <span class="home-recent-tokens">{conversation.token_usage.total_tokens ? formatTokens(conversation.token_usage.total_tokens) : '0'}<small>tokens</small></span>
              </button>
            {/each}
          </div>
        {:else if conversationsLoading}
          <div class="home-state" role="status">正在读取最近对话…</div>
        {:else}
          <div class="home-state"><strong>{conversationTotal ? '最近对话暂不可用' : '当前工作区还没有对话'}</strong><span>{errorMessage || (conversationTotal ? '可到会话库查看完整列表。' : '扫描 Codex 对话后会显示在这里。')}</span><button type="button" class="secondary-button" on:click={() => onNavigate('sessions')}>打开会话库</button></div>
        {/if}
      </section>

      <div class="home-side-stack">
        <section class="home-panel home-trend-panel">
          <header class="home-panel-heading"><div><h3>每日 token</h3><span>最近 14 天 · 按 UTC 对话更新时间</span></div><button type="button" class="home-icon-action" aria-label="打开统计分析" title="打开统计分析" on:click={() => onNavigate('analytics')}><ArrowRight aria-hidden="true" /></button></header>
          {#if trendPoints.some((point) => point.conversations > 0)}
            <div class="home-trend-chart" role="img" aria-label={`最近 14 天共 ${formatTokens(trendPoints.reduce((sum, point) => sum + point.total_tokens, 0))} tokens，${formatNumber(trendPoints.filter((point) => point.conversations > 0).length)} 天有对话记录`}>
              {#each trendPoints as point}
                <span class="home-trend-column" title={`${point.date} · ${formatNumber(point.conversations)} 个对话 · ${point.total_tokens ? formatTokens(point.total_tokens) : '0'} tokens`}>
                  <i class:empty={point.total_tokens === 0} style={`height: ${point.total_tokens ? Math.max(3, point.total_tokens / trendPeak * 100) : 2}%`}></i>
                </span>
              {/each}
            </div>
            <div class="home-trend-axis"><span>{trendPoints[0].label}</span><span>{trendPoints[6].label}</span><span>{trendPoints[13].label}</span></div>
            <p class="home-trend-summary">14 天累计 {trendPoints.reduce((sum, point) => sum + point.total_tokens, 0) ? formatTokens(trendPoints.reduce((sum, point) => sum + point.total_tokens, 0)) : '0'} tokens</p>
            <details class="home-trend-details"><summary>每日明细</summary><div>{#each trendPoints as point}<span><time>{point.date}</time><strong>{point.total_tokens ? formatTokens(point.total_tokens) : '0'}</strong><small>{point.conversations} 个对话</small></span>{/each}</div></details>
          {:else}
            <div class="home-state home-trend-empty">最近 14 天没有对话记录。</div>
          {/if}
        </section>

        <section class="home-panel home-project-panel">
          <header class="home-panel-heading"><div><h3>活跃项目</h3><span>{formatNumber(projects.length)} 个项目</span></div><button type="button" class="home-icon-action" aria-label="打开项目统计" title="打开项目统计" on:click={() => onNavigate('analytics')}><ArrowRight aria-hidden="true" /></button></header>
          {#if projects.length}
            <div class="home-project-list">
              {#each projects as project}
                <button type="button" class="home-project-row" on:click={() => onDrillProject(project.name)}>
                  <span><FolderOpen aria-hidden="true" /><strong title={project.name}>{formatPath(project.name)}</strong></span>
                  <small>{formatNumber(project.count)} 个对话</small>
                </button>
              {/each}
            </div>
          {:else}
            <div class="home-state home-project-empty">尚无可归类的项目目录。</div>
          {/if}
        </section>
      </div>
    </div>
  </div>
</main>
