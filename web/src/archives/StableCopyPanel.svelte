<!-- 中文说明：稳定副本设置子视图。 -->
<script lang="ts">
  import SettingsPanel from '../settings/SettingsPanel.svelte';
  import PathInput from '../PathInput.svelte';
  import type { ArchiveController } from './copy-controller.svelte';
  import { newCopyFolderName } from '../path-picker';
  export let controller: ArchiveController;
  export let request: typeof fetch;
  export let formatBytes: (value: number) => string;
  export let ready = false;
  $: state = controller.state;
</script>

        <SettingsPanel id="copy">
      <div class="copy-panel">
        <div class="section-label">制作稳定副本</div>
        <div class="copy-note">先读取并校验当前 .codex，再由你确认发布到外部目录。</div>
        {#if state.persistedCopyTasks.length}
          <div class="copy-saved-plans">
            <small>已保存的待确认计划</small>
            {#each state.persistedCopyTasks.slice(0, 4) as savedPlan}
              <button class="copy-saved-plan" title={savedPlan.destination_root || savedPlan.plan?.destination_root || '外部副本'} on:click={() => controller.resumeCopyPlan(savedPlan)}>
                <span>{savedPlan.destination_root || savedPlan.plan?.destination_root || '外部副本'}</span>
                <small>{savedPlan.plan?.file_count ?? 0} 个文件 · {formatBytes(savedPlan.plan?.total_bytes ?? 0)}</small>
              </button>
            {/each}
          </div>
        {/if}
        <PathInput bind:value={state.copyDestination} request={request} placeholder={controller.defaultDestination || '副本目标目录（必须位于 .codex 外）'} label="稳定副本目标目录" title="选择副本存放位置，将自动填写新的子目录名" buttonLabel="选择位置" initialPath={state.copyDestination || controller.defaultDestination} appendName={newCopyFolderName} />
        <label class="copy-exclude-field">
          <span>副本排除路径（每行一个相对路径）</span>
          <textarea bind:value={state.copyExcludePathsText} rows="3" aria-label="副本排除路径" placeholder="例如：auth.json&#10;tmp&#10;具体路径相对于 .codex 根目录"></textarea>
        </label>
        <div class="copy-note">默认不添加自定义排除项。可按需填写 auth.json 等敏感文件或目录；目录会递归排除，且只影响副本，源 .codex 不会被修改。</div>
        <label class="copy-risk-option"><input type="checkbox" bind:checked={state.copyAllowUnavailableProcessProbe} />无法探测打开文件进程时仍继续（风险较高）</label>
        <div class="copy-actions">
          <button class="secondary-button" on:click={controller.startCopyPrepare} disabled={state.copyLoading || !ready}>{state.copyLoading && state.copyTask?.kind === 'copy_prepare' ? '读取中…' : '生成只读计划'}</button>
          {#if state.copyTask?.kind === 'copy_prepare' && state.copyTask.status === 'completed'}
            <button class="copy-confirm" on:click={controller.executeCopy} disabled={state.copyLoading}>确认制作副本</button>
          {/if}
          {#if state.copyTask?.result?.published}
            <button class="copy-verify" on:click={controller.verifyCopy} disabled={state.copyLoading}>验证副本</button>
          {/if}
        </div>
        {#if state.copyTask}
          <div class:copy-task-error={state.copyTask.status === 'failed'} class="copy-task">
            <div class="copy-task-head"><strong>{state.copyTask.status === 'completed' ? '已完成' : state.copyTask.status === 'failed' ? '已阻断' : state.copyTask.status === 'cancelled' ? '已取消' : '处理中'}</strong><span>{state.copyTask.phase || state.copyTask.kind}</span></div>
            {#if state.copyTask.files_total || state.copyTask.bytes_total}
              <div class="copy-progress"><i style={`width: ${Math.min(100, Math.max(0, (state.copyTask.bytes_done || 0) / Math.max(1, state.copyTask.bytes_total || 1) * 100))}%`}></i></div>
              <small>{state.copyTask.files_done || 0} / {state.copyTask.files_total || 0} 个文件 · {formatBytes(state.copyTask.bytes_done || 0)} / {formatBytes(state.copyTask.bytes_total || 0)}</small>
            {/if}
            {#if state.copyTask.plan}<small>源清单摘要：{state.copyTask.plan.source_manifest_sha256.slice(0, 16)}… · {state.copyTask.plan.file_count} 个文件</small>{/if}
            {#if state.copyTask.plan?.marker}<small>兼容身份：{state.copyTask.plan.marker.adapter_id || '未绑定'}{state.copyTask.plan.marker.schema_sha256 ? ` · schema ${state.copyTask.plan.marker.schema_sha256.slice(0, 12)}…` : ''}</small>{/if}
            {#if state.copyTask.plan?.activity}
              <small>活动探测：{state.copyTask.plan.activity.process_probe_available === false ? '进程探测不可用' : '进程探测可用'} · {state.copyTask.plan.activity.lock_probe_available === false ? '锁目录不可读' : `writer lock ${state.copyTask.plan.activity.lock_file_count ?? 0} 个`}</small>
              {#if state.copyTask.plan.activity.lock_ids?.length}
                <details class="copy-excluded">
                  <summary>活动锁 ID（{state.copyTask.plan.activity.lock_ids.length}）</summary>
                  <div class="copy-excluded-list">
                    {#each state.copyTask.plan.activity.lock_ids as lockID}<code>{lockID}</code>{/each}
                  </div>
                </details>
              {/if}
            {/if}
            {#if state.copyTask.plan?.excluded_paths?.length}
              <details class="copy-excluded">
                <summary>副本排除项（{state.copyTask.plan.excluded_paths.length}）</summary>
                <div class="copy-excluded-list">
                  {#each state.copyTask.plan.excluded_paths.slice(0, 64) as path}<code>{path}</code>{/each}
                </div>
                {#if state.copyTask.plan.excluded_paths.length > 64}<small>仅显示前 64 项，其余路径仍保存在副本计划中。</small>{/if}
              </details>
            {/if}
            {#if state.copyTask.plan?.warnings?.length}{#each state.copyTask.plan.warnings as warning}<small class="copy-error-text">{warning}</small>{/each}{/if}
            {#if state.copyTask.error}<small class="copy-error-text">{state.copyTask.error}</small>{/if}
          </div>
        {/if}
        {#if state.copyMessage}<div class="copy-note">{state.copyMessage}</div>{/if}
      </div>

        </SettingsPanel>
