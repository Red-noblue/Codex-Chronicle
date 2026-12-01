// 中文说明：集中应用更新的表单状态与请求动作；不改变接口、确认流程、轮询或重启策略。
import { describeUpdate } from './update-status';
import type { UpdatePlan, UpdateStatus, OnlineCheck, UpdatePreflight } from './update-types';

export function createUpdateController(apiFetch: typeof fetch, formatTime: (value?: string) => string) {
  const state = $state({
    updateStatus: (null) as UpdateStatus | null,
    updateRunningVersion: '',
    updateRestartAvailable: false,
    updateAutomaticAvailable: false,
    updateRestartRequired: false,
    updatePreflight: (null) as UpdatePreflight | null,
    onlineUpdate: (null) as OnlineCheck | null,
    updateCheckError: '',
    updateProxyURL: '',
    updateProxyScheme: 'http',
    updateProxyAddress: '127.0.0.1:7890',
    updatePlan: (null) as UpdatePlan | null,
    updateBundleRoot: '',
    updateLoading: false,
    updateAction: ('') as 'check' | 'proxy' | 'download' | 'offline' | 'cleanup' | '',
    updateCleanupMinutes: 1440,
    updateStatusPolling: false,
    updateStatusLoaded: false,
    updateTechnicalOpen: false,
    updateMessage: '',
    updateDiagnosticsExporting: false,
    updateDiagnosticsMessage: '',
  });
  const updateCleanupOptions = [
    { minutes: 1, label: '1 分钟（测试）' }, { minutes: 5, label: '5 分钟（测试）' },
    { minutes: 60, label: '1 小时' }, { minutes: 360, label: '6 小时' },
    { minutes: 1440, label: '24 小时（默认）' }, { minutes: 4320, label: '3 天' },
    { minutes: 10080, label: '7 天' }, { minutes: 43200, label: '30 天' }
  ];

  async function loadUpdateStatus() {
    if (!state.updateStatus) state.updateStatusLoaded = false;
    try {
      const response = await apiFetch('/api/v1/update/status');
      if (!response.ok) throw new Error(`读取更新状态失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { available?: boolean; status?: UpdateStatus; reason?: string; running_version?: string; restart_available?: boolean; restart_required?: boolean; automatic_available?: boolean };
      state.updateStatus = body.available && body.status ? body.status : null;
      state.updateRunningVersion = body.running_version || '';
      state.updateRestartAvailable = body.restart_available === true;
      state.updateAutomaticAvailable = body.automatic_available === true;
      state.updateRestartRequired = body.restart_required === true;
      state.updateCleanupMinutes = state.updateStatus?.state.cleanup_retention_minutes || 1440;
      state.updateProxyURL = state.updateStatus?.online_proxy_url || '';
      if (state.updateProxyURL) {
        try {
          const savedProxy = new URL(state.updateProxyURL);
          state.updateProxyScheme = savedProxy.protocol.slice(0, -1);
          state.updateProxyAddress = savedProxy.host;
        } catch { state.updateProxyScheme = 'http'; state.updateProxyAddress = '127.0.0.1:7890'; }
      }
      state.onlineUpdate = null;
      if (!body.available && body.reason) state.updateMessage = body.reason;
    } catch (error) {
      state.updateStatus = null;
      state.updateMessage = error instanceof Error ? error.message : '无法读取更新状态';
    } finally { state.updateStatusLoaded = true; }
  }

  async function refreshAutomaticUpdateStatus() {
    if (state.updateStatusPolling) return;
    state.updateStatusPolling = true;
    try {
      const response = await apiFetch('/api/v1/update/status');
      const body = await response.json() as { status?: UpdateStatus };
      if (response.ok && body.status && state.updateStatus) state.updateStatus = { ...state.updateStatus, state: body.status.state, automatic: body.status.automatic, pending_plan_ids: body.status.pending_plan_ids, recovery_required: body.status.recovery_required, recovery_message: body.status.recovery_message, last_cleanup: body.status.last_cleanup, download: body.status.download, last_diagnostic: body.status.last_diagnostic };
    } catch { /* 状态轮询失败时保留已显示的设置。 */ }
    finally { state.updateStatusPolling = false; }
  }

  // 中文说明：诊断下载沿用登录令牌，独立于更新操作；状态损坏或更新失败时也保留导出入口。
  async function exportUpdateDiagnostics() {
    if (state.updateDiagnosticsExporting) return;
    state.updateDiagnosticsExporting = true;
    state.updateDiagnosticsMessage = '';
    try {
      const response = await apiFetch('/api/v1/update/diagnostics', { cache: 'no-store' });
      if (!response.ok) {
        const body = await response.json() as { error?: string };
        throw new Error(body.error || `诊断导出失败（HTTP ${response.status}）`);
      }
      if (!response.headers.get('Content-Type')?.startsWith('application/zip')) throw new Error('诊断包格式不正确，请尝试启动器离线导出。');
      const filename = response.headers.get('Content-Disposition')?.match(/filename="(codex-chronicle-diagnostics-[a-zA-Z0-9_.-]+\.zip)"/)?.[1] || 'codex-chronicle-diagnostics.zip';
      const objectURL = URL.createObjectURL(await response.blob());
      const link = document.createElement('a');
      link.href = objectURL;
      link.download = filename;
      document.body.appendChild(link);
      link.click();
      link.remove();
      window.setTimeout(() => URL.revokeObjectURL(objectURL), 60_000);
      state.updateDiagnosticsMessage = '诊断包已生成，请检查后主动分享给开发者。';
    } catch (error) {
      state.updateDiagnosticsMessage = error instanceof Error ? error.message : '诊断导出失败，请尝试启动器离线导出。';
    } finally {
      state.updateDiagnosticsExporting = false;
    }
  }

  function currentUpdateMode() {
    return state.updateStatus?.automatic?.mode || (state.updateStatus?.automatic?.enabled === false ? 'manual' : 'automatic');
  }
  function preparedUpdateID() {
    const id = state.updateStatus?.automatic?.manual_plan_id || state.updateStatus?.automatic?.plan_id || '';
    return state.updateStatus?.pending_plan_ids?.includes(id) ? id : '';
  }
  const updateModeDescriptions = {
    automatic: '后台下载并验签，使用结束且任务空闲后更新。',
    download: '后台下载并验签，安装时间由你决定。',
    notify: '发现新版本时提醒，点击下载后才下载安装包。',
    manual: '仅在你主动操作时检查或下载更新。'
  };
  async function setUpdateMode(control: HTMLSelectElement) {
    if (state.updateLoading) return;
    state.updateLoading = true;
    try {
      const response = await apiFetch('/api/v1/update/automatic', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ mode: control.value }) });
      const body = await response.json() as { status?: UpdateStatus; error?: string };
      if (!response.ok || !body.status) throw new Error(body.error || '无法保存更新方式');
      state.updateStatus = body.status;
      state.updateMessage = '更新方式已保存。';
    } catch (error) { state.updateMessage = error instanceof Error ? error.message : '无法保存更新方式'; }
    finally { control.value = currentUpdateMode(); state.updateLoading = false; }
  }
  async function controlUpdateDownload(action: 'pause' | 'resume' | 'retry' | 'download') {
    if (state.updateLoading) return;
    state.updateLoading = true;
    try {
      const response = await apiFetch('/api/v1/update/control', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action }) });
      const body = await response.json() as { status?: UpdateStatus; error?: string };
      if (!response.ok || !body.status) throw new Error(body.error || '下载操作未完成');
      state.updateStatus = body.status;
      state.updateMessage = action === 'pause' ? '下载已暂停，续传数据会保留。' : action === 'download' ? '已加入后台下载，准备好后由你确认安装。' : '已请求继续下载。';
    } catch (error) { state.updateMessage = error instanceof Error ? error.message : '下载操作未完成'; }
    finally { state.updateLoading = false; }
  }

  async function saveUpdateCleanupRetention() {
    if (!state.updateStatus || state.updateLoading) return;
    if (state.updateCleanupMinutes < (state.updateStatus.state.cleanup_retention_minutes || 1440)) {
      let message = '缩短保留时长会提前结束旧版本的回退期。';
      if (state.updateStatus.state.confirmed_at && state.updateStatus.state.cleanup_after) {
        const deadline = Date.parse(state.updateStatus.state.confirmed_at) + state.updateCleanupMinutes * 60_000;
        message = deadline <= Date.now()
          ? '本次更新已超过新的保留期限，保存后后台将尝试清理旧版本；清理后无法回退。'
          : `本次更新最早可在 ${formatTime(new Date(deadline).toISOString())} 清理旧版本，之后无法回退。`;
      }
      if (!window.confirm(`${message}\n确认保存新的保留时长？`)) return;
    }
    state.updateLoading = true;
    state.updateAction = 'cleanup';
    try {
      const response = await apiFetch('/api/v1/update/cleanup-settings', { method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ retention_minutes: state.updateCleanupMinutes }) });
      const body = await response.json() as { status?: UpdateStatus; error?: string };
      if (!response.ok || !body.status) throw new Error(body.error || '无法保存清理设置');
      state.updateStatus = body.status;
      state.updateCleanupMinutes = body.status.state.cleanup_retention_minutes || 1440;
      state.updateMessage = body.status.state.cleanup_after ? '已保存，当前清理期限已按首次健康确认时间重新计算。' : '已保存，后续更新将使用此保留时长。';
    } catch (error) { state.updateMessage = error instanceof Error ? error.message : '无法保存清理设置'; }
    finally { state.updateLoading = false; state.updateAction = ''; }
  }

  async function checkOnlineUpdate() {
    if (!state.updateStatus?.online_configured || state.updateLoading) return;
    state.updateLoading = true;
    state.updateAction = 'check';
    state.updateMessage = '';
    state.updateCheckError = '';
    try {
      const response = await apiFetch('/api/v1/update/check');
      const body = (await response.json()) as { check?: OnlineCheck; available?: boolean; error?: string };
      if (!response.ok || !body.check) throw new Error(body.error || `在线版本检查失败（HTTP ${response.status}）`);
      state.onlineUpdate = body.check;
      state.updateMessage = '';
    } catch (error) {
      state.onlineUpdate = null;
      state.updateCheckError = error instanceof Error ? error.message : '在线版本检查失败';
      state.updateMessage = state.updateCheckError;
    } finally {
      state.updateLoading = false;
      state.updateAction = '';
    }
  }

  async function saveUpdateProxy() {
    if (!state.updateStatus || state.updateLoading) return;
    state.updateLoading = true;
    state.updateAction = 'proxy';
    state.updateMessage = '';
    try {
      const response = await apiFetch('/api/v1/update/proxy', {
        method: 'PUT',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ proxy_url: state.updateProxyAddress.trim() ? `${state.updateProxyScheme}://${state.updateProxyAddress.trim()}` : '' })
      });
      const body = (await response.json()) as { status?: UpdateStatus; error?: string };
      if (!response.ok || !body.status) throw new Error(body.error || `保存更新代理失败（HTTP ${response.status}）`);
      state.updateStatus = body.status;
      state.updateProxyURL = body.status.online_proxy_url || '';
      if (state.updateProxyURL) {
        const savedProxy = new URL(state.updateProxyURL);
        state.updateProxyScheme = savedProxy.protocol.slice(0, -1);
        state.updateProxyAddress = savedProxy.host;
      }
      state.onlineUpdate = null;
      state.updateMessage = state.updateProxyURL ? '更新代理已保存；仅用于在线更新。' : '已关闭更新代理。';
    } catch (error) {
      state.updateMessage = error instanceof Error ? error.message : '保存更新代理失败';
    } finally {
      state.updateLoading = false;
      state.updateAction = '';
    }
  }

  async function prepareOnlineUpdate() {
    if (!state.onlineUpdate?.available || !state.onlineUpdate.release || state.updateLoading) return;
    await controlUpdateDownload('download');
  }

  async function loadUpdatePreflight() {
    try {
      const response = await apiFetch('/api/v1/health/preflight');
      if (!response.ok) throw new Error(`读取更新安全预检失败（HTTP ${response.status}）`);
      state.updatePreflight = (await response.json()) as UpdatePreflight;
    } catch (error) {
      state.updatePreflight = null;
      state.updateMessage = error instanceof Error ? error.message : '无法读取更新安全预检';
    }
  }

  async function prepareUpdate() {
    if (!state.updateStatus || !state.updateBundleRoot.trim()) {
      state.updateMessage = '请先填写离线安装包目录或 ZIP/TAR 文件';
      return;
    }
    state.updateLoading = true;
    state.updateAction = 'offline';
    state.updateMessage = '';
    try {
      const response = await apiFetch('/api/v1/update/prepare', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ bundle_root: state.updateBundleRoot.trim(), allow_downgrade: false })
      });
      const body = (await response.json()) as { plan?: UpdatePlan; error?: string };
      if (!response.ok || !body.plan) throw new Error(body.error || `更新预检失败（HTTP ${response.status}）`);
      state.updatePlan = body.plan;
      state.updateMessage = `已生成 ${body.plan.version} 版本计划，请审阅后确认切换。`;
      await loadUpdateStatus();
    } catch (error) {
      state.updateMessage = error instanceof Error ? error.message : '更新预检失败';
    } finally {
      state.updateLoading = false;
      state.updateAction = '';
    }
  }

  async function waitForUpdateRestart(expectedVersion: string) {
    state.updateMessage = '正在等待后台任务完成并重新启动，请稍候。端口变化时会自动打开新页面。';
    const deadline = Date.now() + 120_000;
    while (Date.now() < deadline) {
      await new Promise(resolve => setTimeout(resolve, 1000));
      try {
        const response = await window.fetch('/healthz', { cache: 'no-store', signal: AbortSignal.timeout(2000) });
        const health = await response.json() as { status?: string; version?: string };
        if (response.ok && health.status === 'ok' && health.version === expectedVersion) {
          window.location.reload();
          return;
        }
        if (response.ok && health.status === 'ok' && health.version !== expectedVersion) {
          const statusResponse = await apiFetch('/api/v1/update/status');
          const statusBody = await statusResponse.json() as { status?: UpdateStatus };
          if (statusResponse.ok && statusBody.status?.state.last_status === 'startup_rolled_back') { window.location.reload(); return; }
        }
      } catch { /* 旧后台退出与新后台启动之间短暂断开连接是正常现象。 */ }
    }
    state.updateMessage = '此页面尚未连上新版本。后台可能仍在等待任务结束，或已使用新端口打开页面；请查看托盘。重启失败详情见日志目录中的 update-restart.log。';
  }

  async function restartUpdate() {
    if (!state.updateStatus?.state.active_version || state.updateLoading || !window.confirm('现在重新启动应用，使已准备好的版本生效？已有任务会先正常完成。')) return;
    state.updateLoading = true;
    try {
      const response = await apiFetch('/api/v1/update/restart', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ version: state.updateStatus.state.active_version }) });
      const body = await response.json() as { restart_scheduled?: boolean; version?: string; error?: string };
      if (!response.ok || !body.restart_scheduled || !body.version) throw new Error(body.error || '未能安排重启');
      await waitForUpdateRestart(body.version);
    } catch (error) {
      state.updateMessage = error instanceof Error ? error.message : '未能安排重启';
    } finally {
      state.updateLoading = false;
    }
  }

  async function activateUpdate(restart = false, plan: Pick<UpdatePlan, 'id' | 'version'> | null = state.updatePlan) {
    if (!plan || state.updateLoading || !window.confirm(restart ? `更新到 ${plan.version} 并重新启动应用？已有任务会先正常完成。` : `准备更新到 ${plan.version}？稍后重新启动应用时生效。`)) return;
    state.updateLoading = true;
    state.updateMessage = '';
    try {
      const response = await apiFetch('/api/v1/update/activate', {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ plan_id: plan.id, restart })
      });
      const body = (await response.json()) as { result?: { active_version?: string }; error?: string; restart_scheduled?: boolean; restart_error?: string };
      if (!response.ok || !body.result) throw new Error(body.error || `更新切换失败（HTTP ${response.status}）`);
      state.updatePlan = null;
      if (body.restart_scheduled && body.result.active_version) {
        await waitForUpdateRestart(body.result.active_version);
        return;
      }
      state.updateMessage = body.restart_error || `更新已准备好，重新启动应用后将使用 ${body.result.active_version || '新版本'}。`;
      await loadUpdateStatus();
      await loadUpdatePreflight();
    } catch (error) {
      state.updateMessage = error instanceof Error ? error.message : '更新切换失败';
    } finally {
      state.updateLoading = false;
    }
  }

  async function rollbackUpdate() {
    if (!state.updateStatus?.state.previous_version || state.updateLoading || !window.confirm(`确认回滚到 ${state.updateStatus.state.previous_version}？`)) return;
    state.updateLoading = true;
    state.updateMessage = '';
    try {
      const response = await apiFetch('/api/v1/update/rollback', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}' });
      const body = (await response.json()) as { result?: { active_version?: string }; error?: string };
      if (!response.ok || !body.result) throw new Error(body.error || `更新回滚失败（HTTP ${response.status}）`);
      state.updateMessage = `已准备回滚到 ${body.result.active_version || '旧版本'}，重新启动应用后生效。`;
      await loadUpdateStatus();
    } catch (error) {
      state.updateMessage = error instanceof Error ? error.message : '更新回滚失败';
    } finally {
      state.updateLoading = false;
    }
  }


  return {
    state,
    updateCleanupOptions,
    updateModeDescriptions,
    loadUpdateStatus,
    refreshAutomaticUpdateStatus,
    exportUpdateDiagnostics,
    currentUpdateMode,
    preparedUpdateID,
    setUpdateMode,
    controlUpdateDownload,
    saveUpdateCleanupRetention,
    checkOnlineUpdate,
    saveUpdateProxy,
    prepareOnlineUpdate,
    loadUpdatePreflight,
    prepareUpdate,
    waitForUpdateRestart,
    restartUpdate,
    activateUpdate,
    rollbackUpdate,

    get overview() {
      return state.updateStatus ? describeUpdate(state.updateStatus, {
        checking: state.updateAction === 'check', checkFailed: Boolean(state.updateCheckError), blocked: state.updatePreflight?.blocked, restartRequired: state.updateRestartRequired,
        prepared: Boolean(preparedUpdateID()), localPlan: Boolean(state.updatePlan), check: state.onlineUpdate
      }) : null;
    },
    get progressPercent() {
      return state.updateStatus?.download && state.updateStatus.download.total_bytes > 0
        ? Math.max(0, Math.min(100, Math.round(state.updateStatus.download.received_bytes * 100 / state.updateStatus.download.total_bytes))) : null;
    },
    get checkedAt() { return state.onlineUpdate?.checked_at || state.updateStatus?.automatic?.last_checked_at || ''; },
    get targetVersion() { return state.updatePlan?.version || (state.onlineUpdate?.available ? state.onlineUpdate.release?.version : state.updateStatus?.automatic?.target_version) || ''; }
  };
}

export type UpdateController = ReturnType<typeof createUpdateController>;
