<!-- 中文说明：GitHub 连接、仓库选择和远端归档设置子视图。 -->
<script lang="ts">
  import { Check, Copy, ExternalLink, KeyRound, LoaderCircle } from '@lucide/svelte';
  import GitHubConnection from '../settings/GitHubConnection.svelte';
  import PathInput from '../PathInput.svelte';
  import SettingsPanel from '../settings/SettingsPanel.svelte';
  import type { RemoteController } from './remote-controller.svelte';
  export let visibleIDs: string[];
  export let controller: RemoteController;
  export let request: typeof fetch;
  $: state = controller.state;
</script>

      {#if visibleIDs.includes('connection')}
        <SettingsPanel id="connection">
      <GitHubConnection request={request} on:saved={async () => {
        state.githubSession = null;
        state.githubAccount = null;
        state.githubCreatedRepository = null;
        state.githubDownloadPlan = null;
        state.githubDeletePlan = null;
        state.remoteRestorePlan = null;
        await controller.loadRemoteSetup();
      }}>
      {#if state.remoteProvider?.id === 'github' || state.githubStatus?.configured}
      <div class="github-binding">
        <ol class="github-steps" aria-label="GitHub 归档设置进度">
          <li class:complete={Boolean(state.githubAccount)}><span>{#if state.githubAccount}<Check size={13} />{:else}1{/if}</span>连接账户</li>
          <li class:complete={Boolean(state.githubArchiveTarget)}><span>{#if state.githubArchiveTarget}<Check size={13} />{:else}2{/if}</span>选择私有仓库</li>
        </ol>
        {#if !state.githubStatus}
          <div class="empty-note compact-note">正在读取绑定状态…</div>
        {:else}
          <div class="github-status-line"><KeyRound size={18} /><span>{state.githubAccount ? `已连接 @${state.githubAccount.login}` : state.githubStatus.credential_available ? '凭证已保存 · 账户待核验' : '连接 GitHub，将归档保存到自己的私有仓库'}</span></div>
          {#if state.githubSession?.status === 'pending'}
            <div class="github-session">
              <span>在 GitHub 中输入授权码</span><code class="github-user-code">{state.githubSession.user_code}</code>
              <button class="secondary-button" on:click={controller.copyGitHubCodeAndOpen}><Copy size={14} />复制授权码并打开 GitHub<ExternalLink size={13} /></button>
              <div class="github-session-status" role="status"><LoaderCircle size={13} class="connection-spinner" />等待授权，完成后自动连接</div>
              <button class="github-verify" on:click={controller.loadGitHubStatus} disabled={state.githubStatusLoading}>已在 GitHub 授权？检查状态</button>
              {#if state.githubCodeMessage}<span role="status">{state.githubCodeMessage}</span>{/if}
              <a href={state.githubSession.verification_uri_complete || state.githubSession.verification_uri} target="_blank" rel="noreferrer">打开授权页面</a>
            </div>
          {:else if !state.githubStatus.credential_available}
            <div class="github-connect-actions">
              <button class="secondary-button" on:click={controller.startGitHubBinding} disabled={state.githubLoading || !(state.githubStatus.device_flow_available ?? state.githubStatus.configured)}><KeyRound size={15} />{state.githubLoading ? '连接中…' : '连接 GitHub'}</button>
              {#if state.githubStatus.cli_available}<button class="secondary-button" on:click={controller.bindGitHubCLI} disabled={state.githubLoading}>使用已登录的 GitHub CLI</button>{/if}
            </div>
            {#if !(state.githubStatus.device_flow_available ?? state.githubStatus.configured)}<div class="github-note">本版本尚未配置项目登录应用。{state.githubStatus.cli_available ? '可直接使用服务所在设备的 GitHub CLI 登录。' : '可由维护者配置登录应用，或在高级设置中使用自建应用。'}</div>{/if}
            {#if state.githubStatus.cli_available}<small class="github-connection-hint">点击后读取服务所在设备的现有 CLI 登录，并保存到系统凭证库。</small>{/if}
          {/if}
          {#if state.githubStatus.credential_available}
            <details class="github-account-actions"><summary>账户选项</summary><div class="github-connect-actions">
              {#if state.githubStatus.device_flow_available ?? state.githubStatus.configured}<button class="secondary-button" on:click={controller.startGitHubBinding} disabled={state.githubLoading}>重新连接 GitHub</button>{/if}
              {#if state.githubStatus.cli_available}<button class="secondary-button" on:click={controller.bindGitHubCLI} disabled={state.githubLoading}>使用 GitHub CLI 账户</button>{/if}
              <button class="github-revoke" on:click={controller.revokeGitHubBinding} disabled={state.githubLoading}>解除本地绑定</button>
            </div><small class="github-connection-hint">解除仅移除本项目保存的凭证；GitHub CLI 登录与远端仓库保留。</small></details>
          {/if}
          {#if state.githubAccountMessage}<div class="github-error" role="alert">{state.githubAccountMessage}<button class="github-verify" on:click={controller.loadGitHubAccount} disabled={state.githubAccountLoading}>重新核验</button></div>{/if}
          {#if state.githubSession?.error}<div class="github-error" role="alert">{state.githubSession.error}</div>{/if}
        {/if}
        {#if state.githubMessage}<div class="github-error">{state.githubMessage}</div>{/if}
      </div>
      {:else}
        <div class="github-note">当前服务使用其他远端存储。</div>
      {/if}
      </GitHubConnection>

        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('repositories')}
        <SettingsPanel id="repositories">
      {#if state.remoteProvider?.id === 'github'}
      <div class="github-repositories">
        <div class="section-label">GitHub 仓库</div>
        {#if state.githubRepositoriesLoading}
          <div class="empty-note compact-note">正在读取仓库…</div>
        {:else if !state.githubRepositoriesConfigured}
          <div class="github-note">连接账户后可选择或创建私有仓库</div>
        {:else if !state.githubRepositoriesCredentialAvailable}
          <div class="github-note">连接账户后可选择或创建私有仓库</div>
        {:else}
          {#if state.githubArchiveTargetLoading}
            <div class="empty-note compact-note">正在读取当前归档仓库…</div>
          {:else if state.githubArchiveTarget}
            <div class="github-note">当前归档仓库：<strong>{state.githubArchiveTarget.full_name}</strong></div>
          {:else}
            <form class="github-repository-create" on:submit|preventDefault={controller.createGitHubRepository}>
              <div class="github-note">归档仓库：<strong>{state.githubCreatedRepository?.full_name || state.githubRepositoryName}</strong> · 私有</div>
              <details class="github-repository-options"><summary>修改仓库名称和描述</summary>
                <input bind:value={state.githubRepositoryName} required maxlength="100" pattern="[A-Za-z0-9._-]+" placeholder="新私有仓库名称" aria-label="新私有仓库名称" disabled={state.githubRepositoryCreating || Boolean(state.githubCreatedRepository)} />
                <input bind:value={state.githubRepositoryDescription} maxlength="200" placeholder="描述（可选）" aria-label="仓库描述" disabled={state.githubRepositoryCreating || Boolean(state.githubCreatedRepository)} />
              </details>
              <button class="secondary-button" type="submit" disabled={state.githubRepositoryCreating || state.githubArchiveTargetSaving || !state.githubRepositoryName.trim()}>{state.githubRepositoryCreating ? '正在准备归档仓库…' : state.githubCreatedRepository ? '重试使用已创建仓库' : '创建并使用私有归档仓库'}</button>
            </form>
          {/if}
          <details class="github-repository-options">
            <summary>选择已有私有仓库{state.githubRepositories.length ? `（${state.githubRepositories.length}）` : ''}</summary>
          {#if state.githubRepositories.length}
            <div class="github-list-toolbar"><input type="search" bind:value={state.githubRepositoryQuery} on:input={() => state.githubRepositoryLimit = 20} placeholder="搜索仓库" aria-label="搜索 GitHub 仓库" /><button class="secondary-button" on:click={controller.loadGitHubRepositories} disabled={state.githubRepositoriesLoading}>刷新仓库</button></div>
            <div class="github-repository-list">
              {#each controller.repositoryMatches.slice(0, state.githubRepositoryLimit) as repository}
                <div class="github-repository-row">
                  <strong>{repository.full_name}</strong>
                  <span>{repository.private ? '私有' : '公开'} · {repository.default_branch || '默认分支未知'}</span>
                  <button class="github-verify" on:click={() => controller.selectGitHubArchiveTarget(repository)} disabled={!repository.private || state.githubArchiveTargetSaving || state.githubArchiveTarget?.full_name === repository.full_name}>{state.githubArchiveTarget?.full_name === repository.full_name ? '当前目标' : !repository.private ? '仅支持私有仓库' : '选择归档'}</button>
                </div>
              {/each}
            </div>
            {#if !controller.repositoryMatches.length}<div class="github-note">没有匹配的仓库。</div>{/if}
            {#if controller.repositoryMatches.length > state.githubRepositoryLimit}<button class="secondary-button" on:click={() => state.githubRepositoryLimit += 20}>显示更多（还有 {controller.repositoryMatches.length - state.githubRepositoryLimit} 个）</button>{/if}
          {:else}
            <div class="github-note">尚无可用仓库，可创建一个私有仓库。<button class="github-verify" on:click={controller.loadGitHubRepositories}>刷新</button></div>
          {/if}
          </details>
        {/if}
        {#if state.githubRepositoryMessage}<div class="github-note">{state.githubRepositoryMessage}</div>{/if}
      </div>
      {:else}
        <div class="settings-unavailable">当前远端服务未使用 GitHub 仓库。</div>
      {/if}

        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('remoteArchives')}
        <SettingsPanel id="remoteArchives">
      <div class="github-archives">
        <div class="github-list-toolbar"><div class="section-label">{state.remoteProvider?.name || '远端'}归档清单</div><button class="github-verify" on:click={controller.loadGitHubArchives} disabled={state.githubArchivesLoading || !state.remoteProviderConfigured}>刷新清单</button></div>
        {#if state.githubArchivesLoading}
          <div class="empty-note compact-note">正在读取远端清单…</div>
        {:else if !state.remoteProviderConfigured}
          <div class="github-note">请先配置远端连接。</div>
        {:else if !state.githubArchivesCredentialAvailable}
          <div class="github-note">完成远端认证后可读取远端清单</div>
        {:else if state.remoteTargetRequired && (!state.githubArchiveTarget || !state.githubArchivesConfigured)}
          <div class="github-note">请先选择远端归档目标</div>
        {:else if state.githubArchives.length === 0}
          <div class="github-note">远端没有可识别的归档批次</div>
        {:else}
          <div class="github-archive-list">
            {#each state.githubArchives.slice(0, state.githubArchiveLimit) as remoteArchive}
              <div class="github-archive-row">
                <div><strong>{remoteArchive.archive_id}</strong><span>{remoteArchive.file_count} 文件 · {remoteArchive.chunk_count} 分片</span></div>
                <div class="github-archive-actions">
                  <button class="github-verify" on:click={() => controller.verifyGitHubArchive(remoteArchive.archive_id)} disabled={state.githubArchiveVerifying === remoteArchive.archive_id || state.githubArchiveDownloading === remoteArchive.archive_id}>{state.githubArchiveVerifying === remoteArchive.archive_id ? '校验中…' : '校验'}</button>
                  <button class="github-verify" on:click={() => controller.previewGitHubArchiveDownload(remoteArchive.archive_id)} disabled={state.githubArchiveDownloading === remoteArchive.archive_id || state.githubArchiveRestoring === remoteArchive.archive_id || !state.githubDownloadDestination.trim()}>{state.githubArchiveDownloading === remoteArchive.archive_id ? '处理中…' : '下载预览'}</button>
                  <button class="github-verify" on:click={() => controller.previewRemoteArchiveRestore(remoteArchive.archive_id)} disabled={state.githubArchiveDownloading === remoteArchive.archive_id || state.githubArchiveRestoring === remoteArchive.archive_id || !state.remoteRestoreTargetRoot.trim()}>{state.githubArchiveRestoring === remoteArchive.archive_id ? '处理中…' : '恢复预览'}</button>
                  <button class="github-danger" on:click={() => controller.previewGitHubArchiveDelete(remoteArchive.archive_id)} disabled={state.githubArchiveDeleting === remoteArchive.archive_id}>{state.githubArchiveDeleting === remoteArchive.archive_id ? '处理中…' : '删除预览'}</button>
                </div>
              </div>
            {/each}
            {#if state.githubArchives.length > state.githubArchiveLimit}<button class="secondary-button" on:click={() => state.githubArchiveLimit += 20}>显示更多（还有 {state.githubArchives.length - state.githubArchiveLimit} 个）</button>{/if}
          </div>
        {/if}
        {#if state.githubArchiveMessage}<div class="github-note">{state.githubArchiveMessage}</div>{/if}
        {#if state.remoteProviderConfigured && state.githubArchivesCredentialAvailable && (!state.remoteTargetRequired || state.githubArchiveTarget)}
          <div class="github-download-form">
            <PathInput bind:value={state.githubDownloadDestination} request={request} placeholder="下载到已配置恢复根目录内的文件夹" label="远端归档下载目录" title="选择恢复根目录内的下载位置" location="remote-recovery" />
            {#if state.githubDownloadPlan}
              <div class="github-note">预览：将写入 {state.githubDownloadPlan.output_directory}，包含 {state.githubDownloadPlan.archive.file_count} 个文件和 {state.githubDownloadPlan.archive.chunk_count} 个分片。</div>
              <button class="secondary-button" on:click={controller.executeGitHubArchiveDownload} disabled={state.githubArchiveDownloading !== ''}>确认下载到隔离目录</button>
            {/if}
            {#if state.githubDeletePlan}
              <div class="github-danger-note">将删除远端归档 {state.githubDeletePlan.archive_id} 的 manifest 和全部分片，本地源文件与本地归档不受影响。</div>
              <input bind:value={state.githubDeleteConfirmation} placeholder={`输入 ${state.githubDeletePlan.confirmation_required} 以确认`} aria-label="远端归档删除确认" />
              <button class="github-danger-button" on:click={controller.executeGitHubArchiveDelete} disabled={state.githubArchiveDeleting !== '' || state.githubDeleteConfirmation !== state.githubDeletePlan.confirmation_required}>确认删除远端归档</button>
            {/if}
          </div>
          <details class="github-restore-form">
            <summary>恢复远端归档到本机</summary>
            <PathInput bind:value={state.remoteRestoreTargetRoot} request={request} placeholder="本机恢复目标目录（必须是独立目录）" label="远端归档本机恢复目标目录" title="选择独立的恢复目标文件夹" />
            <input bind:value={state.remoteRestoreSourceOperationID} placeholder="来源删除 operation ID（可选，用于控制面恢复）" aria-label="远端归档来源 operation ID" />
            <input bind:value={state.remoteRestorePassword} type="password" placeholder="加密归档密码（仅本次操作）" aria-label="远端归档恢复密码" />
            <div class="github-note">点击某个批次的“恢复预览”后，系统会将已校验归档下载到独立 staging，再展示本地文件冲突。预览阶段会产生本项目归档副本。</div>
            {#if state.remoteRestorePlan}
              <div class:local-restore-blocked={!state.remoteRestorePlan.plan.preview.ready} class="local-restore-preview">
                <strong>{state.remoteRestorePlan.plan.preview.ready ? '远端恢复预览通过' : '远端恢复存在目标冲突'}</strong>
                <span>{state.remoteRestorePlan.plan.preview.files.length} 个文件 · {state.remoteRestorePlan.plan.preview.encrypted ? '已加密' : '未加密'} · {state.remoteRestorePlan.plan.control_plane_bound ? '控制面已绑定' : '控制面需来源 journal'}</span>
                {#if state.remoteRestorePlan.plan.preview.conflicts?.length}<small>{state.remoteRestorePlan.plan.preview.conflicts.join('；')}</small>{/if}
                <small>本地 staging：{state.remoteRestorePlan.archive_path}</small>
                <div class="local-restore-actions"><button class="copy-confirm" on:click={controller.executeRemoteArchiveRestore} disabled={state.githubArchiveRestoring !== '' || !state.remoteRestorePlan.plan.preview.ready}>确认恢复</button></div>
              </div>
            {/if}
          </details>
        {/if}
      </div>

        </SettingsPanel>
      {/if}
