<!-- 中文说明：管理布局偏好、工作区注册表与搜索索引设置视图。 -->
<script lang="ts">
  import DensityControl from './DensityControl.svelte';
  import CodexDiscovery, { type CodexHomeCandidate } from './CodexDiscovery.svelte';
  import PathInput from '../PathInput.svelte';
  import SearchIndexSettings from './SearchIndexSettings.svelte';
  import SettingsPanel from './SettingsPanel.svelte';
  import type { Density } from './settings-view-types';
  export let visibleIDs: string[];
  export let workspaces: Array<{ id: string; name?: string; root: string }>;
  export let currentWorkspace: { id: string; name?: string; root: string } | null;
  export let workspacePersisted: boolean | null;
  export let workspaceLoading: boolean;
  export let workspaceCandidates: CodexHomeCandidate[];
  export let workspaceDiscoveryLoading: boolean;
  export let workspaceDiscoveryMessage: string;
  export let workspaceRegistryPath: string;
  export let workspaceServiceAddress: string;
  export let workspaceName = '';
  export let workspaceRoot = '';
  export let workspaceArchiveDB = '';
  export let workspaceMessage: string;
  export let workspaceScopeReady: boolean;
  export let preferencesStorageError: boolean;
  export let density: Density;
  export let request: typeof fetch;
  export let onSetDensity: (value: Density) => void;
  export let onRefreshDiscovery: () => Promise<unknown>;
  export let onUseCandidate: (candidate: CodexHomeCandidate) => Promise<unknown>;
  export let onSelectWorkspace: (id: string) => Promise<unknown>;
  export let onRemoveWorkspace: (id: string) => Promise<unknown>;
  export let onAddWorkspace: () => Promise<unknown>;
</script>

      {#if visibleIDs.includes('density')}
        <SettingsPanel id="density">
          <div class="settings-preference-row">
            <div><strong>列表与阅读布局</strong><p>紧凑显示更多会话，阅读模式给正文更多空间。</p></div>
            <DensityControl value={density} on:change={(event) => onSetDensity(event.detail)} />
          </div>
          {#if preferencesStorageError}<p class="settings-save-warning" role="status">界面设置未能同步保存；当前仍可使用，请稍后重新打开应用后重试。</p>{/if}
        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('workspaces')}
        <SettingsPanel id="workspaces">
	      <CodexDiscovery candidates={workspaceCandidates} loading={workspaceDiscoveryLoading} busy={workspaceLoading} persisted={workspacePersisted} registryPath={workspaceRegistryPath} serviceAddress={workspaceServiceAddress} message={workspaceDiscoveryMessage} on:refresh={onRefreshDiscovery} on:select={(event) => onUseCandidate(event.detail)} />
	      <div class="workspace-switcher">
	        <label class="section-label" for="workspace-select">当前工作区</label>
	        <select id="workspace-select" value={currentWorkspace?.id ?? ''} on:change={(event) => onSelectWorkspace((event.currentTarget as HTMLSelectElement).value)} disabled={workspaceLoading || workspacePersisted !== true || workspaces.length === 0}>
	          {#if workspaces.length === 0}<option value="">暂无已注册工作区</option>{/if}
	          {#each workspaces as workspace (workspace.id)}
	            <option value={workspace.id}>{workspace.name || workspace.root}</option>
	          {/each}
	        </select>
	        {#if currentWorkspace}<div class="workspace-switcher-path" title={currentWorkspace.root}>{currentWorkspace.root}</div>{/if}
	        {#if workspaces.length > 1}
	          <div class="workspace-remove-list">
	            {#each workspaces.filter((workspace) => workspace.id !== currentWorkspace?.id) as workspace (workspace.id)}
	              <button class="workspace-remove" on:click={() => onRemoveWorkspace(workspace.id)} disabled={workspaceLoading}>移除“{workspace.name || workspace.root}”</button>
	            {/each}
	          </div>
	        {/if}
	      </div>
      <form class="workspace-add" on:submit|preventDefault={onAddWorkspace}>
	        <div class="section-label">添加目录</div>
        <label class="settings-field-label" for="workspace-name">工作区名称<input id="workspace-name" bind:value={workspaceName} maxlength="120" placeholder="可选" aria-label="工作区名称" disabled={workspaceLoading || workspacePersisted !== true} /></label>
	        <PathInput bind:value={workspaceRoot} request={request} required placeholder="输入源目录路径，或选择文件夹" label="工作区源根目录" title="选择 Codex 数据文件夹" initialPath={workspaceRoot || currentWorkspace?.root || ''} disabled={workspaceLoading || workspacePersisted !== true} />
	        <PathInput bind:value={workspaceArchiveDB} request={request} placeholder="独立 archive.db（可选）" label="独立 archive.db 路径" title="选择现有数据库，或选择文件夹使用其中的 archive.db" kinds={['file', 'directory']} appendName="archive.db" disabled={workspaceLoading || workspacePersisted !== true} />
	        <button class="secondary-button" type="submit" disabled={workspaceLoading || workspacePersisted !== true || !workspaceRoot.trim()}>{workspaceLoading ? '处理中…' : '添加并读取'}</button>
	      </form>
	      {#if workspaceMessage}<div class="workspace-message" role="status">{workspaceMessage}</div>{/if}
        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('searchIndex')}
        <SettingsPanel id="searchIndex">
          {#key currentWorkspace?.id}
            {#if workspaceScopeReady}<SearchIndexSettings request={request} />{:else}<p role="status">{workspaceMessage || '正在连接当前工作区…'}</p>{/if}
          {/key}
        </SettingsPanel>
      {/if}
