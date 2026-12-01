<!-- 中文说明：应用更新的子视图；通过独立控制器保留页面外的状态和更新动作。 -->
<script lang="ts">
  import { Check, ChevronRight, Download, LoaderCircle, RefreshCw, TriangleAlert } from '@lucide/svelte';
  import SettingsPanel from './SettingsPanel.svelte';
  import PathInput from '../PathInput.svelte';
  import type { UpdateController } from './update-controller.svelte';
  export let controller: UpdateController;
  export let apiFetch: typeof fetch;
  export let formatTime: (value?: string) => string;
  export let formatBytes: (value: number) => string;
  $: state = controller.state;
</script>

        <SettingsPanel id="updates" helpText="自动更新会在后台下载并校验安装包；关闭网页且任务空闲 5 分钟后安装。关闭网页不会中断下载，退出应用会停止下载。安装失败会尝试恢复旧版本及更新前的数据与设置。更新成功后默认保留旧版本 24 小时，之后自动清理本应用管理的旧包；不删除外部安装包和原始对话。">
          <div class="update-settings" aria-busy={state.updateLoading}>
            {#if state.updateStatus && controller.overview}
              <div class="update-overview" class:update-overview-warning={controller.overview.tone === 'warning'}>
                <div class="update-overview-icon" class:update-overview-success={controller.overview.tone === 'success'} aria-hidden="true">
                  {#if controller.overview.busy}<LoaderCircle class="spinning" size={25} />{:else if controller.overview.tone === 'warning'}<TriangleAlert size={25} />{:else if controller.overview.tone === 'success'}<Check size={25} />{:else}<RefreshCw size={25} />{/if}
                </div>
                <div class="update-overview-copy">
                  <h5 role="status">{controller.overview.title}</h5>
                  <p>Codex Chronicle <code>{state.updateRunningVersion || state.updateStatus.state.active_version || '版本未知'}</code>{#if controller.targetVersion && controller.targetVersion !== (state.updateRunningVersion || state.updateStatus.state.active_version)}<span class="update-target-version"> → {controller.targetVersion}</span>{/if}</p>
                  <p class="update-description">{controller.overview.description}</p>
                </div>
                <div class="update-main-actions">
                  {#if ['activating', 'restart_pending'].includes(state.updateStatus.automatic?.phase || '')}
                    <button type="button" class="update-primary" disabled>正在完成更新…</button>
                  {:else if state.updateRestartRequired && state.updateRestartAvailable}
                    <button type="button" class="update-primary" on:click={controller.restartUpdate} disabled={state.updateLoading}>立即重启</button>
                  {:else if state.updatePlan || (controller.preparedUpdateID() && state.updateStatus.automatic?.target_version)}
                    <button type="button" class="update-primary" on:click={() => controller.activateUpdate(state.updateRestartAvailable, state.updatePlan || { id: controller.preparedUpdateID(), version: state.updateStatus?.automatic?.target_version || '' })} disabled={state.updateLoading || state.updatePreflight?.blocked || state.updateStatus.recovery_required}>{state.updateRestartAvailable ? '更新并重启' : '确认安装'}</button>
                    {#if state.updatePlan && state.updateRestartAvailable}<button type="button" class="update-text-button" on:click={() => controller.activateUpdate(false)} disabled={state.updateLoading || state.updatePreflight?.blocked || state.updateStatus.recovery_required}>稍后重启</button>{/if}
                  {:else if state.updateStatus.automatic?.download_paused}
                    <button type="button" class="update-primary" on:click={() => controller.controlUpdateDownload('resume')} disabled={state.updateLoading}>继续下载</button>
                  {:else if state.updateStatus.download || state.updateStatus.automatic?.manual_download || state.updateStatus.automatic?.phase === 'download_queued'}
                    <button type="button" class="secondary-button" on:click={() => controller.controlUpdateDownload('pause')} disabled={state.updateLoading}>暂停下载</button>
                  {:else if state.updateStatus.automatic?.phase === 'failed'}
                    <button type="button" class="update-primary" on:click={() => controller.controlUpdateDownload('retry')} disabled={state.updateLoading}>重试下载</button>
                  {:else if state.onlineUpdate?.available && state.onlineUpdate.release}
                    <button type="button" class="update-primary" on:click={controller.prepareOnlineUpdate} disabled={state.updateLoading || !!state.updateStatus.automatic?.plan_id || !!state.updateStatus.automatic?.manual_plan_id}><Download size={15} aria-hidden="true" />下载更新</button>
                  {:else if state.updateStatus.automatic?.phase === 'available'}
                    <button type="button" class="update-primary" on:click={() => controller.controlUpdateDownload('download')} disabled={state.updateLoading}>下载更新</button>
                  {:else if state.updateStatus.online_configured}
                    <button type="button" class="update-primary" on:click={controller.checkOnlineUpdate} disabled={state.updateLoading || controller.overview.busy}><RefreshCw size={15} class={state.updateAction === 'check' ? 'spinning' : undefined} aria-hidden="true" />{state.updateAction === 'check' ? '检查中…' : state.updateCheckError ? '重试检查' : '检查更新'}</button>
                  {/if}
                  {#if controller.overview.tone === 'warning'}<button type="button" class="update-text-button" on:click={() => state.updateTechnicalOpen = true}>查看详情</button>{/if}
                </div>
                {#if state.updateStatus.download}
                  <div class="update-download-progress">
                    <div><span>{state.updateStatus.automatic?.download_paused ? '下载已暂停' : state.updateStatus.download.resumed ? '正在续传' : '正在下载'}{controller.progressPercent === null ? '' : ` · ${controller.progressPercent}%`}</span><span>{formatBytes(state.updateStatus.download.received_bytes)}{state.updateStatus.download.total_bytes > 0 ? ` / ${formatBytes(state.updateStatus.download.total_bytes)}` : ''}</span></div>
                    {#if state.updateStatus.download.total_bytes > 0}<progress max={state.updateStatus.download.total_bytes} value={Math.max(0, Math.min(state.updateStatus.download.received_bytes, state.updateStatus.download.total_bytes))} aria-label="更新包下载进度"></progress>{:else}<progress aria-label="更新包下载进度"></progress>{/if}
                  </div>
                {/if}
                {#if controller.checkedAt}<small class="update-last-checked">上次检查：{formatTime(controller.checkedAt)}</small>{/if}
              </div>
              {#if state.updateStatus.recovery_required}<div class="update-warning" role="alert">{state.updateStatus.recovery_message || '检测到未完成的更新，请先查看诊断信息。'}</div>
              {:else if state.updatePreflight?.blocked}<div class="update-warning" role="alert">更新检查未通过。展开“技术信息”可查看原因，当前版本仍可使用。</div>{/if}
              {#if !state.updateStatus.signature_required}<div class="update-warning" role="alert">当前未强制验证更新包签名，请仅使用可信的安装包。</div>{/if}
              {#if state.updateMessage}<div class="update-message" role="status">{state.updateMessage}</div>{/if}
              <div class="update-preferences">
                {#if state.updateAutomaticAvailable && state.updateStatus.online_configured}
                  <div class="update-setting-row">
                    <div class="update-setting-copy"><label for="update-mode">更新方式</label><p>{controller.updateModeDescriptions[controller.currentUpdateMode()]}</p></div>
                    <div class="update-setting-control"><select id="update-mode" value={controller.currentUpdateMode()} on:change={(event) => controller.setUpdateMode(event.currentTarget)} disabled={state.updateLoading}><option value="automatic">自动更新（推荐）</option><option value="download">自动下载，手动安装</option><option value="notify">仅提醒</option><option value="manual">手动更新</option></select>
                      {#if !state.updateStatus.download && !state.updateStatus.automatic?.download_paused && ['automatic', 'download'].includes(controller.currentUpdateMode())}<button type="button" class="update-text-button" on:click={() => controller.controlUpdateDownload('pause')} disabled={state.updateLoading}>暂停自动下载</button>{/if}
                    </div>
                  </div>
                {/if}
                {#if state.updateStatus.online_configured}
                  <details class="update-disclosure" data-update-section="proxy">
                    <summary><span class="update-setting-copy"><span>下载代理</span><small>{state.updateProxyURL ? `已启用 · ${state.updateProxyURL.replace(/^\w+:\/\//, '')}` : '未启用，使用直接连接'}</small></span><ChevronRight size={16} aria-hidden="true" /></summary>
                    <div class="update-disclosure-content">
                      <div class="update-proxy-inputs"><label>协议<select id="update-proxy-scheme" bind:value={state.updateProxyScheme} disabled={state.updateLoading}><option value="http">HTTP</option><option value="https">HTTPS</option><option value="socks5">SOCKS5</option><option value="socks5h">SOCKS5h</option></select></label><label for="update-proxy-address">代理地址<input id="update-proxy-address" bind:value={state.updateProxyAddress} autocomplete="off" spellcheck="false" placeholder="127.0.0.1:7890" disabled={state.updateLoading} /></label></div>
                      <div class="update-form-footer"><small>仅用于更新检查和下载。清空地址并保存可关闭代理。</small><button type="button" class="secondary-button" on:click={controller.saveUpdateProxy} disabled={state.updateLoading}>{state.updateAction === 'proxy' ? '保存中…' : '保存代理'}</button></div>
                    </div>
                  </details>
                {/if}
                <details class="update-disclosure" data-update-section="recovery">
                  <summary><span class="update-setting-copy"><span>旧版本与恢复</span><small>{state.updateStatus.state.previous_version ? `可回退到 ${state.updateStatus.state.previous_version}` : '自动清理历史安装包'}</small></span><span class="update-row-value">{controller.updateCleanupOptions.find(option => option.minutes === (state.updateStatus?.state.cleanup_retention_minutes || 1440))?.label.replace('（默认）', '').replace('（测试）', '') || `${state.updateStatus.state.cleanup_retention_minutes} 分钟`}<ChevronRight size={16} aria-hidden="true" /></span></summary>
                  <div class="update-disclosure-content">
                    <div class="update-setting-row update-setting-row-inner"><div class="update-setting-copy"><label for="update-cleanup-retention">旧版本保留时长</label><p>从新版本首次成功启动起计算，清理后无法一键回退。</p></div><select id="update-cleanup-retention" bind:value={state.updateCleanupMinutes} disabled={state.updateLoading}>{#if !controller.updateCleanupOptions.some(option => option.minutes === state.updateCleanupMinutes)}<option value={state.updateCleanupMinutes}>{state.updateCleanupMinutes} 分钟（自定义）</option>{/if}{#each controller.updateCleanupOptions as option}<option value={option.minutes}>{option.label}</option>{/each}</select></div>
                    {#if state.updateCleanupMinutes < 60}<p class="update-detail-warning">测试用短时长，会提前结束回退期。</p>{/if}
                    <div class="update-form-footer"><small>{state.updateStatus.state.cleanup_after ? `当前保留至 ${formatTime(state.updateStatus.state.cleanup_after)}` : '不长期保留历史安装包。'}</small><button type="button" class="secondary-button" data-update-action="save-retention" on:click={controller.saveUpdateCleanupRetention} disabled={state.updateLoading || state.updateStatus.recovery_required || state.updateCleanupMinutes === (state.updateStatus.state.cleanup_retention_minutes || 1440)}>{state.updateAction === 'cleanup' ? '保存中…' : '保存保留时长'}</button></div>
                    {#if state.updateStatus.state.previous_version}<div class="update-form-footer update-rollback-row"><div class="update-setting-copy"><span>恢复旧版本</span><p>将回退到 {state.updateStatus.state.previous_version}，执行前需要确认。</p></div><button type="button" class="update-rollback" on:click={controller.rollbackUpdate} disabled={state.updateLoading}>回退版本…</button></div>{/if}
                    {#if state.updateStatus.last_cleanup}<small class="update-detail-note">上次清理释放 {formatBytes(state.updateStatus.last_cleanup.freed_bytes)} · {formatTime(state.updateStatus.last_cleanup.completed_at)}</small>{/if}
                    {#if state.updateStatus.last_cleanup?.warnings?.length}<p class="update-detail-warning">{state.updateStatus.last_cleanup.warnings.join('；')}</p>{/if}
                  </div>
                </details>
                <details class="update-disclosure" data-update-section="offline">
                  <summary><span class="update-setting-copy"><span>离线安装</span><small>使用已下载到本机的安装包</small></span><ChevronRight size={16} aria-hidden="true" /></summary>
                  <div class="update-disclosure-content"><div class="update-field"><label for="update-offline-path">安装包路径</label><PathInput id="update-offline-path" bind:value={state.updateBundleRoot} request={apiFetch} placeholder="输入路径，或选择 ZIP/TAR 文件及安装包文件夹" label="离线安装包路径" title="选择离线安装包" kinds={['file', 'directory']} disabled={state.updateLoading} /></div><div class="update-form-footer"><small>先检查安装包，确认后才会安装。</small><button type="button" class="secondary-button" on:click={controller.prepareUpdate} disabled={state.updateLoading || !state.updateBundleRoot.trim()}>{state.updateAction === 'offline' ? '检查中…' : '检查安装包'}</button></div>{#if state.updatePlan}<small class="update-detail-note">已检查 {state.updatePlan.version} · {state.updatePlan.file_count} 个文件 · {formatBytes(state.updatePlan.total_bytes)}，可在上方确认安装。</small>{/if}</div>
                </details>
                <details class="update-disclosure" data-update-section="technical" bind:open={state.updateTechnicalOpen}>
                  <summary><span class="update-setting-copy"><span>技术信息</span><small>更新来源、安全检查与故障详情</small></span><ChevronRight size={16} aria-hidden="true" /></summary>
                  <div class="update-disclosure-content"><dl class="update-technical-info"><div><dt>运行版本</dt><dd>{state.updateRunningVersion || state.updateStatus.state.active_version || '未知'}</dd></div><div><dt>更新包签名</dt><dd>{state.updateStatus.signature_required ? `已强制验证 · ${state.updateStatus.trusted_key_count} 个可信密钥` : '未强制验证'}</dd></div><div><dt>更新前检查</dt><dd>{state.updatePreflight ? state.updatePreflight.blocked ? '未通过' : '通过' : '尚未取得结果'}</dd></div><div><dt>更新来源</dt><dd>{state.updateStatus.online_feed_url || '未配置在线来源'}</dd></div>{#if state.onlineUpdate?.release}<div><dt>可用安装包</dt><dd>{state.onlineUpdate.release.os} / {state.onlineUpdate.release.arch} · {formatBytes(state.onlineUpdate.release.size_bytes)}</dd></div>{/if}</dl>
                    {#if state.updateCheckError || state.updateStatus.automatic?.last_error || state.updateStatus.state.last_error}<p class="update-detail-warning">{state.updateCheckError || state.updateStatus.automatic?.last_error || state.updateStatus.state.last_error}</p>{/if}
                    {#if state.onlineUpdate?.pause_reason}<p class="update-detail-note">{state.onlineUpdate.pause_reason}</p>{/if}
                    {#if state.updatePreflight?.blocked}<p class="update-detail-warning">{state.updatePreflight.migration?.status || (state.updatePreflight.adapter?.errors || []).join('；') || '请先检查数据库或数据格式兼容性。'}</p>{/if}
                    {#if state.updateStatus.last_diagnostic}<small class="update-detail-note">最近故障编号：{state.updateStatus.last_diagnostic.id} · {state.updateStatus.last_diagnostic.code || state.updateStatus.last_diagnostic.stage}</small>{/if}
                  </div>
                </details>
              </div>
            {:else if !state.updateStatusLoaded}
              <div class="update-empty" role="status"><LoaderCircle class="spinning" size={20} /><span>正在读取更新状态…</span></div>
            {:else}
              <div class="update-empty"><TriangleAlert size={20} /><span>{state.updateMessage || '当前服务无法读取更新配置。'}</span><button type="button" class="secondary-button" on:click={controller.loadUpdateStatus}>重新读取</button></div>
            {/if}
            <div class="update-diagnostics-footer"><div class="update-setting-copy"><span>遇到更新问题？</span><p>生成脱敏的更新记录，方便开发者排查。</p></div><button type="button" class="secondary-button" on:click={controller.exportUpdateDiagnostics} disabled={state.updateDiagnosticsExporting}>{state.updateDiagnosticsExporting ? '生成中…' : '导出诊断'}</button></div>
            {#if state.updateDiagnosticsMessage}<p class="update-detail-note" role="status">{state.updateDiagnosticsMessage}</p>{/if}
          </div>
        </SettingsPanel>
