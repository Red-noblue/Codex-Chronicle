<!-- 中文说明：呈现会话筛选抽屉，筛选状态与提交逻辑由工作台控制器维护。 -->
<script lang="ts">
  import LibraryDrawer from './LibraryDrawer.svelte';
  import TagCombobox from './TagCombobox.svelte';
  import SearchScopeControl from './SearchScopeControl.svelte';
  import { emptySessionFilters, parseSearchScope } from './view-state';
  import { statusLabels } from './presentation';
  import type { createSessionWorkbench } from './workbench-controller.svelte';

  export let request: typeof fetch;
  export let scope: string;
  export let workbench: ReturnType<typeof createSessionWorkbench>;
</script>

<LibraryDrawer bind:open={workbench.state.conversationFiltersOpen} title="筛选会话" description="应用后更新列表，条件会保存在网址中。">
  <form class="library-filter-form" onsubmit={(event) => { event.preventDefault(); workbench.applyConversationFilters(); }}>
    <div class="library-filter-search">
      <label>正文搜索<input type="search" bind:value={workbench.state.filterDraft.search} placeholder="搜索对话正文" /></label>
      <SearchScopeControl value={parseSearchScope(workbench.state.filterDraft.searchScope)} helpID="filter-search-help"
        helpDetail={workbench.searchCoverageText} onHelpOpen={workbench.loadSearchCoverage}
        onChange={value => workbench.state.filterDraft = { ...workbench.state.filterDraft, searchScope: value }} />
    </div>
    <label>标题与元数据<input bind:value={workbench.state.filterDraft.query} placeholder="标题、首条消息、路径或 ID" /></label>
    <label>工作目录<input bind:value={workbench.state.filterDraft.cwd} placeholder="完整路径或目录关键词" /></label>
    <label>模型<input bind:value={workbench.state.filterDraft.model} placeholder="模型或提供方" /></label>
    <label>对话状态<select bind:value={workbench.state.filterDraft.status}><option value="全部状态">全部状态</option>{#each Object.entries(statusLabels) as [status, label]}<option value={status}>{label}</option>{/each}</select></label>
    <label>诊断状态<select bind:value={workbench.state.filterDraft.diagnostics}><option value="">全部</option><option value="true">有诊断</option><option value="false">无诊断</option></select></label>
    <fieldset class="library-annotation-filters"><legend>收藏与标签</legend><label>收藏<select bind:value={workbench.state.filterDraft.favorite}><option value="">全部会话</option><option value="true">仅收藏</option><option value="false">非收藏</option></select></label>
    <TagCombobox id="session-filter-tag" value={workbench.state.filterDraft.tag ? [workbench.state.filterDraft.tag] : []} {request} {scope} multiple={false} allowCreate={false} label="标签" on:change={event => workbench.state.filterDraft = { ...workbench.state.filterDraft, tag: event.detail[0] || '' }} /></fieldset>
    <fieldset><legend>更新时间</legend><label>起点<input type="date" bind:value={workbench.state.filterDraft.from} /></label><label>终点<input type="date" bind:value={workbench.state.filterDraft.to} /></label></fieldset>
    <fieldset><legend>token 数</legend><label>最少<input inputmode="numeric" pattern="[0-9]*" bind:value={workbench.state.filterDraft.minTokens} placeholder="不限" /></label><label>最多<input inputmode="numeric" pattern="[0-9]*" bind:value={workbench.state.filterDraft.maxTokens} placeholder="不限" /></label></fieldset>
    <fieldset><legend>资产大小（字节）</legend><label>最小<input inputmode="numeric" pattern="[0-9]*" bind:value={workbench.state.filterDraft.minBytes} placeholder="不限" /></label><label>最大<input inputmode="numeric" pattern="[0-9]*" bind:value={workbench.state.filterDraft.maxBytes} placeholder="不限" /></label></fieldset>
    <div class="library-form-actions"><button type="button" class="secondary-button" onclick={() => workbench.state.filterDraft = emptySessionFilters()}>重置条件</button><button class="filter-apply-button" type="submit" disabled={workbench.conversationList.state.conversationsLoading}>{workbench.conversationList.state.conversationsLoading ? '筛选中…' : '应用筛选'}</button></div>
  </form>
</LibraryDrawer>
