<!-- 中文说明：本地归档恢复设置子视图。 -->
<script lang="ts">
  import SettingsPanel from '../settings/SettingsPanel.svelte';
  import PathInput from '../PathInput.svelte';
  import type { ArchiveController } from './copy-controller.svelte';

  export let controller: ArchiveController;
  export let request: typeof fetch;
  export let formatTime: (value?: string) => string;
  $: state = controller.state;
</script>

        <SettingsPanel id="restore">
      <div class="local-restore-panel">
        <div class="recovery-heading"><div class="section-label">本地归档恢复{#if state.localRestoreRecoveryItems.length} · {state.localRestoreRecoveryItems.length}{/if}</div><button class="recovery-refresh" on:click={controller.refreshLocalRestoreSources} disabled={state.localRestoreRecoveryLoading || state.localArchivesLoading}>{state.localRestoreRecoveryLoading || state.localArchivesLoading ? '读取中…' : '刷新'}</button></div>
        {#if state.localArchivesAvailable && state.localArchives.length}
          <select bind:value={state.localRestoreArchivePath} aria-label="从本地归档清单选择归档">
            <option value="">从 ArchiveRoot 选择归档…</option>
            {#each state.localArchives as item (item.path)}
              <option value={item.path}>{item.operation_id} · {item.asset_count} 个文件{item.encrypted ? ' · 已加密' : ''}{item.staging ? ' · staging' : ''}</option>
            {/each}
          </select>
        {:else if state.localArchivesLoading}
          <div class="empty-note compact-note">正在读取本地归档清单…</div>
        {:else if !state.localArchivesAvailable}
          <div class="github-note">尚未配置独立 ArchiveRoot，可手动输入归档目录。</div>
        {:else}
          <div class="empty-note compact-note">ArchiveRoot 内暂无可识别归档。</div>
        {/if}
        <PathInput bind:value={state.localRestoreArchivePath} request={request} placeholder="输入归档路径，或选择文件夹" label="本地归档目录绝对路径" title="选择本地归档文件夹" />
        <PathInput bind:value={state.localRestoreTargetRoot} request={request} placeholder="恢复目标目录（可选，来源 journal 可省略）" label="恢复目标目录" title="选择本地恢复目标文件夹" />
        <label class="settings-field-label">来源删除 operation ID<input bind:value={state.localRestoreSourceOperationID} placeholder="可选" aria-label="来源删除 operation ID" /></label>
        <label class="settings-field-label">加密归档密码<input bind:value={state.localRestorePassword} type="password" placeholder="仅本次操作" aria-label="加密归档密码" /></label>
        <div class="local-restore-actions">
          <button class="secondary-button" on:click={controller.previewLocalArchiveRestore} disabled={state.localRestoreLoading || !state.localRestoreArchivePath.trim()}>{state.localRestoreLoading ? '处理中…' : '预览恢复'}</button>
          {#if state.localRestorePlan?.preview.ready}<button class="copy-confirm" on:click={controller.executeLocalArchiveRestore} disabled={state.localRestoreLoading}>确认恢复</button>{/if}
        </div>
        {#if state.localRestorePlan}
          <div class:local-restore-blocked={!state.localRestorePlan.preview.ready} class="local-restore-preview">
            <strong>{state.localRestorePlan.preview.ready ? '预览通过' : '存在目标冲突'}</strong>
            <span>{state.localRestorePlan.preview.files.length} 个文件 · {state.localRestorePlan.preview.encrypted ? '已加密' : '未加密'} · {state.localRestorePlan.control_plane_bound ? '控制面已绑定' : '控制面需来源 journal'}</span>
            {#if state.localRestorePlan.preview.conflicts?.length}<small>{state.localRestorePlan.preview.conflicts.join('；')}</small>{/if}
            <small>恢复操作：{state.localRestorePlan.restore_operation_id}</small>
          </div>
        {/if}
        {#if state.localRestoreRecoveryItems.length}
          <div class="local-restore-recovery-list">
            {#each state.localRestoreRecoveryItems as item (item.restore_operation_id)}
              <div class="recovery-row">
                <div class="recovery-row-head"><strong>{item.restore_operation_id}</strong><span class="status-pill recovery-phase">{item.phase}</span></div>
                <small>{item.asset_count} 个文件 · {formatTime(item.updated_at)}</small>
                {#if item.error_message}<small class="recovery-error">{item.error_code ? `${item.error_code}：` : ''}{item.error_message}</small>{/if}
                <button class="recovery-button" on:click={() => controller.recoverLocalArchive(item)} disabled={state.localRestoreRecoveryExecuting !== ''}>{state.localRestoreRecoveryExecuting === item.restore_operation_id ? '续接中…' : '续接恢复'}</button>
              </div>
            {/each}
          </div>
        {:else if state.localRestoreRecoveryAvailable && !state.localRestoreRecoveryLoading}
          <div class="empty-note compact-note">没有待续接的归档恢复。</div>
        {/if}
        {#if state.localArchivesMessage}<div class="recovery-error">{state.localArchivesMessage}</div>{/if}
        {#if state.localRestoreMessage}<div class="recovery-message">{state.localRestoreMessage}</div>{/if}
      </div>

        </SettingsPanel>
