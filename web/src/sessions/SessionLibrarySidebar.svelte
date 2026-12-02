<!-- 中文说明：会话库侧栏提供项目筛选、状态过滤和已保存视图。 -->
<script lang="ts">
  import { FolderOpen, MessagesSquare, PanelLeft, X } from '@lucide/svelte';
  import type { NamedCount } from '../analytics/types';
  import type { SavedFilter } from './models';
  export let activeConversationFilterCount: number;
  export let searchExecutedQuery: string;
  export let conversationCount: number | undefined;
  export let conversationTotal: number;
  export let projectFilters: NamedCount[];
  export let projectSearch = '';
  export let visibleProjectFilters: NamedCount[];
  export let cwdFilter: string;
  export let statusFilter: string;
  export let statusCounts: Record<string,number>;
  export let statusLabels: Record<string,string>;
  export let savedFilters: SavedFilter[];
  export let savedFilterName = '';
  export let currentWorkspaceName: string;
  export let reportRoot: string;
  export let formatNumber: (value:number)=>string;
  export let projectLabel: (value:string)=>string;
  export let savedFilterDescription: (filter:SavedFilter)=>string;
  export let onSetCompactPane: (value:'workspace'|'sessions'|'detail')=>void;
  export let onClearFilters: ()=>Promise<unknown>;
  export let onProjectSearch: (value:string)=>void;
  export let onDrillProject: (value:string)=>Promise<unknown>;
  export let onSetStatus: (value:string)=>Promise<unknown>;
  export let onApplySavedFilter: (filter:SavedFilter)=>Promise<unknown>;
  export let onDeleteSavedFilter: (id:string)=>void;
  export let onSaveCurrentFilter: ()=>void;
</script>

    <aside class="sidebar panel library-sidebar" aria-label="项目与视图">
      <div class="panel-heading"><strong>项目与视图</strong><button type="button" class="library-icon-button library-sidebar-back" aria-label="返回会话列表" on:click={() => onSetCompactPane('sessions')}><X aria-hidden="true" /></button></div>
      <div class="library-sidebar-scroll">
        <button type="button" class="filter-row library-all-sessions" class:active={!activeConversationFilterCount && !searchExecutedQuery} on:click={onClearFilters}><span><MessagesSquare aria-hidden="true" />全部会话</span><strong>{formatNumber(conversationCount ?? conversationTotal)}</strong></button>
        <details class="library-projects" open>
          <summary><span>项目</span><small>{formatNumber(projectFilters.length)}</small></summary>
          {#if projectFilters.length > 6}<input class="library-project-search" type="search" value={projectSearch} on:input={(event) => onProjectSearch(event.currentTarget.value)} aria-label="查找项目" placeholder="查找项目…" />{/if}
          <div class="library-project-list">
            {#each visibleProjectFilters.slice(0, 40) as project (project.name)}
              <button type="button" class="filter-row library-project-row" class:active={cwdFilter === project.name} aria-pressed={cwdFilter === project.name} title={project.name} on:click={() => onDrillProject(project.name)}><span><FolderOpen aria-hidden="true" /><span>{projectLabel(project.name)}</span></span><strong>{formatNumber(project.count)}</strong></button>
            {:else}<p class="library-sidebar-empty">{projectSearch ? '没有匹配的项目，试试其他名称。' : '当前会话尚未关联项目目录。'}</p>{#if projectSearch}<button type="button" class="library-text-button" on:click={() => onProjectSearch('')}>清除项目搜索</button>{/if}{/each}
          </div>
          {#if visibleProjectFilters.length > 40}<small class="library-sidebar-hint">显示前 40 项，输入名称继续查找</small>{/if}
        </details>
        <div class="library-sidebar-section">
          <label class="section-label" for="library-status">对话状态</label>
          <select id="library-status" value={statusFilter} on:change={(event) => onSetStatus(event.currentTarget.value)}>
            <option value="全部状态">全部状态</option>
            {#each Object.entries(statusLabels) as [status, label]}{#if statusCounts[status]}<option value={status}>{label}（{formatNumber(statusCounts[status])}）</option>{/if}{/each}
          </select>
        </div>
        <div class="library-sidebar-section">
          <div class="section-label">保存的视图</div>
          {#if savedFilters.length}
            <div class="saved-filter-list">
              {#each savedFilters as savedFilter (savedFilter.id)}
                <div class="saved-filter-row"><button type="button" class="saved-filter-apply" on:click={() => onApplySavedFilter(savedFilter)} title={savedFilterDescription(savedFilter)}><strong>{savedFilter.name}</strong><small>{savedFilterDescription(savedFilter)}</small></button><button type="button" class="saved-filter-delete library-icon-button" aria-label={`删除保存的筛选 ${savedFilter.name}`} on:click={() => onDeleteSavedFilter(savedFilter.id)}><X aria-hidden="true" /></button></div>
              {/each}
            </div>
          {:else}<p class="library-sidebar-empty">尚未保存视图。展开下方入口保存常用筛选。</p>{/if}
          <details class="library-save-view"><summary>保存当前筛选</summary><form class="saved-filter-form" on:submit|preventDefault={onSaveCurrentFilter}><input value={savedFilterName} on:input={(event) => savedFilterName = event.currentTarget.value} maxlength="80" placeholder="视图名称" aria-label="保存筛选名称" /><button class="secondary-button" type="submit">保存</button></form></details>
        </div>
      </div>
      <footer class="library-source"><FolderOpen aria-hidden="true" /><div><strong>{currentWorkspaceName}</strong><span title={reportRoot}>{reportRoot ? projectLabel(reportRoot) : '等待连接'}</span></div></footer>
    </aside>
