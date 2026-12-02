<!-- 中文说明：展示回收站检测结果与待恢复操作记录。 -->
<script lang="ts">
  import PathInput from '../PathInput.svelte';
  import SettingsPanel from './SettingsPanel.svelte';
  import type { PendingController } from '../sessions/pending-controller.svelte';
  import type { RecoveryItem } from '../sessions/pending-types';
  type TrashDetection = { os: string; architecture: string; candidate_path?: string; default_path?: string; configured: boolean; exists: boolean; is_directory: boolean; writable: boolean; supported: boolean; read_only: boolean; reason: string };
  export let visibleIDs: string[];
  export let trashCustomPath = '';
  export let trashDetection: TrashDetection | null;
  export let trashDetectionLoading: boolean;
  export let trashDetectionMessage: string;
  export let trashSettingsLoading: boolean;
  export let trashSettingsMessage: string;
  export let trashSettingsError: boolean;
  export let destinationBusy: boolean;
  export let pending: PendingController;
  export let recoveryPhaseLabels: Record<string,string>;
  export let recoveryDispositionLabels: Record<string,string>;
  export let formatTime: (value?:string)=>string;
  export let formatBytes: (value:number)=>string;
  export let request: typeof fetch;
  export let onLoadTrash: () => Promise<unknown>;
  export let onOpenDestinationCheck: () => Promise<unknown>;
  export let onSaveTrashSettings: (path?: string) => Promise<unknown>;
  export let onLoadRecovery: () => Promise<unknown>;
  export let onRecover: (item: RecoveryItem) => Promise<unknown>;
</script>

      {#if visibleIDs.includes('trash')}
        <SettingsPanel id="trash">
      <div class="trash-detection-panel">
        <div class="recovery-heading"><div class="section-label">系统回收站</div><button class="recovery-refresh" on:click={onLoadTrash} disabled={trashDetectionLoading || trashSettingsLoading}>{trashDetectionLoading ? '检测中…' : '重新检测'}</button></div>
        {#if trashDetection}
          <div class="stat-line"><span>平台</span><strong>{trashDetection.os} / {trashDetection.architecture}</strong></div>
          <div class="stat-line"><span>检测结果</span><span class={`status-pill ${trashDetection.supported ? 'stable' : 'unsupported'}`}>{trashDetection.supported ? (trashDetection.configured ? '自定义可用' : '候选可用') : '不可用'}</span></div>
          <div class="workspace-switcher-path" title={trashDetection.candidate_path || '未发现候选路径'}>{trashDetection.candidate_path || '未发现候选路径'}</div>
          {#if trashDetection.configured && trashDetection.default_path}<small class="copy-note">系统检测候选：{trashDetection.default_path}</small>{/if}
          <small class="copy-note">{trashDetection.reason}</small>
          <small class="copy-note">只读检测：{trashDetection.exists ? '目录存在' : '目录不存在'} · {trashDetection.is_directory ? '目录格式有效' : '不是目录'} · {trashDetection.writable ? '权限显示可写' : '权限未显示可写'}</small>
          <button class="secondary-button" type="button" on:click={onOpenDestinationCheck} disabled={destinationBusy}>测试并确认位置</button>
          {#if trashDetection.os !== 'windows'}
            <div class="trash-settings-form">
              <label class="section-label" for="trash-custom-path">手动指定回收站目录</label>
              <PathInput id="trash-custom-path" bind:value={trashCustomPath} request={request} placeholder={trashDetection.default_path || '输入路径，或选择现有文件夹'} label="自定义回收站目录" title="选择系统回收站目录" initialPath={trashCustomPath || trashDetection.candidate_path || trashDetection.default_path || ''} />
              <div class="trash-settings-buttons">
                <button class="secondary-button" type="button" on:click={() => onSaveTrashSettings()} disabled={trashSettingsLoading}>{trashSettingsLoading ? '保存中…' : '保存路径'}</button>
                <button class="recovery-refresh" type="button" on:click={() => onSaveTrashSettings('')} disabled={trashSettingsLoading}>恢复默认</button>
              </div>
              <small class="copy-note">Linux 路径应指向 Trash/files 目录；设置只接受现存、权限位显示可写且不在 .codex 内的目录。</small>
            </div>
          {:else}
            <small class="copy-note">Windows 操作由系统 Shell 管理，不能通过目录路径覆盖。</small>
          {/if}
          {#if trashSettingsMessage}<div class="trash-settings-message" class:trash-settings-error={trashSettingsError}>{trashSettingsMessage}</div>{/if}
        {:else if trashDetectionLoading}
          <div class="empty-note compact-note">正在读取本机回收站状态…</div>
        {:else}
          <div class="github-note">{trashDetectionMessage || '回收站状态尚未读取'}</div>
        {/if}
      </div>

        </SettingsPanel>
      {/if}
      {#if visibleIDs.includes('recovery')}
        <SettingsPanel id="recovery">
      <div class="recovery-panel">
        <div class="recovery-heading"><div class="section-label">待恢复操作{#if pending.state.recoveryItems.length} · {pending.state.recoveryItems.length}{/if}</div><button class="recovery-refresh" on:click={onLoadRecovery} disabled={pending.state.recoveryLoading}>{pending.state.recoveryLoading ? '读取中…' : '刷新'}</button></div>
        {#if pending.state.recoveryLoading && !pending.state.recoveryItems.length}
          <div class="empty-note compact-note">正在读取 journal…</div>
        {:else if !pending.state.recoveryAvailable && !pending.state.recoveryItems.length}
          <div class="github-note">当前 daemon 未配置独立恢复 journal。</div>
        {:else if pending.state.recoveryItems.length === 0}
          <div class="empty-note compact-note">没有待人工复核的生命周期操作。</div>
        {:else}
          <div class="recovery-list">
            {#each pending.state.recoveryItems as item (item.operation_id)}
              <div class="recovery-row">
                <div class="recovery-row-head"><strong>{item.conversation_id || item.operation_id}</strong><span class="status-pill recovery-phase">{recoveryPhaseLabels[item.phase] || item.phase}</span></div>
                <small>{formatTime(item.updated_at)} · {item.asset_count} 个资产 · {formatBytes(item.bytes)} · {item.receipt_count} 个回收站回执</small>
                <div class="recovery-disposition" class:recovery-unknown={item.external_state_unknown}>{recoveryDispositionLabels[item.disposition] || item.disposition}</div>
                {#if item.error_message}<small class="recovery-error">{item.error_code ? `${item.error_code}：` : ''}{item.error_message}</small>{/if}
                {#if item.recovery_note}<small class="recovery-note">{item.recovery_note}</small>{/if}
                {#if item.reason}<small class="recovery-reason">判定依据：{item.reason}</small>{/if}
                {#if item.can_rollback}
                  <button class="recovery-button" on:click={() => onRecover(item)} disabled={pending.state.recoveryExecuting !== ''}>{pending.state.recoveryExecuting === item.operation_id ? '恢复中…' : '恢复并回滚回收站资产'}</button>
                {:else if item.external_state_unknown}
                  <small class="recovery-action-blocked">外部状态无法确认，已禁止自动回滚，请检查 staging、归档和 journal。</small>
                {:else if item.can_retry}
                  <small class="recovery-action-hint">可重新扫描并生成新的执行计划；当前入口不会直接重试。</small>
                {:else}
                  <small class="recovery-action-blocked">当前状态需要人工复核，未提供自动操作。</small>
                {/if}
              </div>
            {/each}
          </div>
        {/if}
        {#if pending.state.recoveryErrors.length}<div class="recovery-error">{pending.state.recoveryErrors.join('；')}</div>{/if}
        {#if pending.state.recoveryMessage}<div class="recovery-message">{pending.state.recoveryMessage}</div>{/if}
      </div>


        </SettingsPanel>
      {/if}

