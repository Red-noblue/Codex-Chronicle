// 中文说明：管理 GitHub 身份、远端仓库和归档操作；沿用现有 API 与确认流程。
import type { GitHubAuthSession, GitHubAuthStatus, GitHubArchiveSummary, GitHubDeletePlan, GitHubDownloadPlan, GitHubRepositorySummary, RemoteArchiveProviderInfo, RemoteRestorePlan } from './remote-types';

export function createRemoteController(apiFetch: typeof fetch, reloadLocalRecovery: () => Promise<unknown>, loadCapabilities: () => Promise<void>) {
  const state = $state({
    githubStatus: (null) as GitHubAuthStatus | null,
    githubSession: (null) as GitHubAuthSession | null,
    githubAccount: (null) as { login: string; name?: string } | null,
    githubAccountLoading: false,
    githubAccountMessage: '',
    githubCodeMessage: '',
    githubLoading: false,
    githubMessage: '',
    githubPollTimer: (null) as ReturnType<typeof setTimeout> | null,
    githubStatusLoading: false,
    githubArchives: ([]) as GitHubArchiveSummary[],
    remoteProvider: (null) as RemoteArchiveProviderInfo | null,
    remoteProviderConfigured: false,
    remoteTargetRequired: false,
    githubArchivesConfigured: false,
    githubArchivesCredentialAvailable: false,
    githubArchivesLoading: false,
    githubArchiveMessage: '',
    githubArchiveVerifying: '',
    githubArchiveDownloading: '',
    githubDownloadDestination: '',
    githubDownloadPlan: (null) as GitHubDownloadPlan | null,
    remoteRestoreTargetRoot: '',
    remoteRestoreSourceOperationID: '',
    remoteRestorePassword: '',
    remoteRestorePlan: (null) as RemoteRestorePlan | null,
    githubArchiveRestoring: '',
    githubDeletePlan: (null) as GitHubDeletePlan | null,
    githubDeleteConfirmation: '',
    githubArchiveDeleting: '',
    githubRepositories: ([]) as GitHubRepositorySummary[],
    githubRepositoryQuery: '',
    githubRepositoryLimit: 20,
    githubArchiveLimit: 20,
    githubArchiveTargetSaving: false,
    githubRepositoriesConfigured: false,
    githubRepositoriesCredentialAvailable: false,
    githubRepositoriesLoading: false,
    githubRepositoryCreating: false,
    githubRepositoryName: 'codex-chronicle-archive',
    githubRepositoryDescription: '',
    githubCreatedRepository: (null) as GitHubRepositorySummary | null,
    githubRepositoryMessage: '',
    githubArchiveTarget: (null) as GitHubRepositorySummary | null,
    githubArchiveTargetLoading: false,
  });
  async function loadRemoteSetup() {
    await loadCapabilities();
    await loadGitHubStatus();
    if (state.remoteProvider?.id === 'github') {
      await Promise.all([loadGitHubArchives(), loadGitHubRepositories(), loadGitHubArchiveTarget()]);
    } else {
      state.githubArchiveTarget = null;
      state.githubRepositories = [];
      await loadGitHubArchives();
    }
  }


  async function loadGitHubArchives() {
    state.githubArchivesLoading = true;
    state.githubArchiveMessage = '';
    try {
      const response = await apiFetch('/api/v1/archives');
      if (!response.ok) throw new Error(`读取远端归档列表失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { configured: boolean; provider_configured?: boolean; provider?: RemoteArchiveProviderInfo; target_required?: boolean; credential_available?: boolean; archives: GitHubArchiveSummary[] };
      state.remoteProvider = body.provider ?? state.remoteProvider;
      state.remoteProviderConfigured = body.provider_configured ?? body.configured;
      state.remoteTargetRequired = body.target_required ?? state.remoteProvider?.target_required ?? false;
      state.githubArchivesConfigured = body.configured;
      state.githubArchivesCredentialAvailable = body.credential_available ?? body.configured;
      state.githubArchives = body.archives ?? [];
    } catch (error) {
      state.githubArchives = [];
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法读取远端归档列表';
    } finally {
      state.githubArchivesLoading = false;
    }
  }

  async function verifyGitHubArchive(archiveID: string) {
    state.githubArchiveVerifying = archiveID;
    state.githubArchiveMessage = '';
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(archiveID)}/verify`);
      if (!response.ok) throw new Error(`远端归档校验失败（HTTP ${response.status}）`);
      state.githubArchiveMessage = `${archiveID} 已通过远端清单和分片校验`;
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法校验远端归档';
    } finally {
      state.githubArchiveVerifying = '';
    }
  }

  async function previewGitHubArchiveDownload(archiveID: string) {
    state.githubArchiveDownloading = archiveID;
    state.githubArchiveMessage = '';
    state.githubDownloadPlan = null;
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(archiveID)}/download/preview`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ destination: state.githubDownloadDestination })
      });
      const body = await response.json() as GitHubDownloadPlan & { error?: string };
      if (!response.ok) throw new Error(body.error || `生成下载预览失败（HTTP ${response.status}）`);
      state.githubDownloadPlan = body;
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法生成远端归档下载预览';
    } finally {
      state.githubArchiveDownloading = '';
    }
  }

  async function executeGitHubArchiveDownload() {
    if (!state.githubDownloadPlan) return;
    state.githubArchiveDownloading = state.githubDownloadPlan.archive_id;
    state.githubArchiveMessage = '';
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(state.githubDownloadPlan.archive_id)}/download/execute`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ operation_id: state.githubDownloadPlan.operation_id })
      });
      const body = await response.json() as { error?: string; output_directory?: string };
      if (!response.ok) throw new Error(body.error || `下载归档失败（HTTP ${response.status}）`);
      state.githubArchiveMessage = `远端归档已下载到 ${body.output_directory || state.githubDownloadPlan.output_directory}`;
      state.githubDownloadPlan = null;
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法下载远端归档';
    } finally {
      state.githubArchiveDownloading = '';
    }
  }

  async function previewRemoteArchiveRestore(archiveID: string) {
    if (!state.remoteRestoreTargetRoot.trim()) {
      state.githubArchiveMessage = '请先填写本机恢复目标目录';
      return;
    }
    state.githubArchiveRestoring = archiveID;
    state.githubArchiveMessage = '';
    state.remoteRestorePlan = null;
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(archiveID)}/restore/preview`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ target_root: state.remoteRestoreTargetRoot.trim(), source_operation_id: state.remoteRestoreSourceOperationID.trim(), archive_password: state.remoteRestorePassword })
      });
      const body = await response.json() as RemoteRestorePlan & { error?: string };
      if (!response.ok || !body.plan) throw new Error(body.error || `生成远端恢复预览失败（HTTP ${response.status}）`);
      state.remoteRestorePlan = body;
      state.githubArchiveMessage = body.plan.preview.ready ? `远端归档已下载并通过恢复预览：${body.plan.preview.files.length} 个文件待恢复。` : `远端恢复存在目标冲突：${(body.plan.preview.conflicts || []).join('；')}`;
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法生成远端恢复预览';
    } finally {
      state.githubArchiveRestoring = '';
    }
  }

  async function executeRemoteArchiveRestore() {
    if (!state.remoteRestorePlan || state.githubArchiveRestoring || !window.confirm(`确认恢复远端归档 ${state.remoteRestorePlan.archive_id}？目标中的既有文件不会被覆盖。`)) return;
    state.githubArchiveRestoring = state.remoteRestorePlan.archive_id;
    state.githubArchiveMessage = '';
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(state.remoteRestorePlan.archive_id)}/restore/execute`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ operation_id: state.remoteRestorePlan.restore_operation_id, archive_password: state.remoteRestorePassword })
      });
      const body = await response.json() as { result?: { phase?: string; needs_review?: boolean }; error?: string };
      if (!response.ok || body.result?.needs_review) throw new Error(body.error || '远端恢复已进入人工复核');
      state.githubArchiveMessage = `远端归档恢复完成：${body.result?.phase || 'committed'}。本地 staging 归档仍保留，可用于复核。`;
      state.remoteRestorePlan = null;
      state.remoteRestorePassword = '';
      await reloadLocalRecovery();
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '远端归档恢复失败';
      await reloadLocalRecovery();
    } finally {
      state.githubArchiveRestoring = '';
    }
  }

  async function previewGitHubArchiveDelete(archiveID: string) {
    state.githubArchiveDeleting = archiveID;
    state.githubArchiveMessage = '';
    state.githubDeletePlan = null;
    state.githubDeleteConfirmation = '';
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(archiveID)}/delete/preview`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' }, body: '{}'
      });
      const body = await response.json() as GitHubDeletePlan & { error?: string };
      if (!response.ok) throw new Error(body.error || `生成删除预览失败（HTTP ${response.status}）`);
      state.githubDeletePlan = body;
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法生成远端归档删除预览';
    } finally {
      state.githubArchiveDeleting = '';
    }
  }

  async function executeGitHubArchiveDelete() {
    if (!state.githubDeletePlan || state.githubDeleteConfirmation !== state.githubDeletePlan.confirmation_required) return;
    state.githubArchiveDeleting = state.githubDeletePlan.archive_id;
    state.githubArchiveMessage = '';
    try {
      const response = await apiFetch(`/api/v1/archives/${encodeURIComponent(state.githubDeletePlan.archive_id)}/delete/execute`, {
        method: 'POST', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ operation_id: state.githubDeletePlan.operation_id, confirm_archive_id: state.githubDeleteConfirmation })
      });
      const body = await response.json() as { error?: string };
      if (!response.ok) throw new Error(body.error || `删除远端归档失败（HTTP ${response.status}）`);
      state.githubArchiveMessage = `远端归档 ${state.githubDeletePlan.archive_id} 已删除`;
      state.githubDeletePlan = null;
      state.githubDeleteConfirmation = '';
      await loadGitHubArchives();
    } catch (error) {
      state.githubArchiveMessage = error instanceof Error ? error.message : '无法删除远端归档';
    } finally {
      state.githubArchiveDeleting = '';
    }
  }

  async function loadGitHubRepositories() {
    state.githubRepositoriesLoading = true;
    state.githubRepositoryMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/repositories');
      if (!response.ok) { const body = await response.json(); throw new Error(body.error || `读取 GitHub 仓库失败（HTTP ${response.status}）`); }
      const body = (await response.json()) as { configured: boolean; credential_available?: boolean; repositories: GitHubRepositorySummary[] };
      state.githubRepositoriesConfigured = body.configured;
      state.githubRepositoriesCredentialAvailable = body.credential_available ?? body.configured;
      state.githubRepositories = body.repositories ?? [];
    } catch (error) {
      state.githubRepositories = [];
      state.githubRepositoriesCredentialAvailable = false;
      state.githubRepositoryMessage = error instanceof Error ? error.message : '无法读取 GitHub 仓库';
    } finally {
      state.githubRepositoriesLoading = false;
    }
  }

  async function loadGitHubArchiveTarget() {
    state.githubArchiveTargetLoading = true;
    try {
      const response = await apiFetch('/api/v1/github/archive-target');
      if (!response.ok) throw new Error(`读取归档仓库选择失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { configured: boolean; repository?: GitHubRepositorySummary };
      state.githubArchiveTarget = body.configured ? (body.repository ?? null) : null;
    } catch (error) {
      state.githubRepositoryMessage = error instanceof Error ? error.message : '无法读取归档仓库选择';
    } finally {
      state.githubArchiveTargetLoading = false;
    }
  }

  async function selectGitHubArchiveTarget(repository: GitHubRepositorySummary) {
    state.githubArchiveTargetSaving = true;
    state.githubRepositoryMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/archive-target', {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ owner: repository.owner, repository: repository.name })
      });
      if (!response.ok) { const body = await response.json(); throw new Error(body.error || `选择归档仓库失败（HTTP ${response.status}）`); }
      state.githubDownloadPlan = null;
      state.githubDeletePlan = null;
      state.remoteRestorePlan = null;
      state.githubArchiveTarget = repository;
      state.githubRepositoryMessage = `已选择 ${repository.full_name} 作为归档仓库`;
      await loadGitHubArchives();
      return true;
    } catch (error) {
      state.githubRepositoryMessage = error instanceof Error ? error.message : '无法选择归档仓库';
      return false;
    } finally {
      state.githubArchiveTargetSaving = false;
    }
  }

  async function createGitHubRepository() {
    state.githubRepositoryCreating = true;
    state.githubRepositoryMessage = '';
    try {
      let repository = state.githubCreatedRepository ?? state.githubRepositories.find(item => item.name === state.githubRepositoryName.trim() && item.owner === state.githubAccount?.login);
      if (!repository) {
        const response = await apiFetch('/api/v1/github/repositories', {
          method: 'POST', headers: { 'Content-Type': 'application/json' },
          body: JSON.stringify({ name: state.githubRepositoryName, description: state.githubRepositoryDescription })
        });
        const body = await response.json() as { error?: string; repository?: GitHubRepositorySummary };
        if (!response.ok) throw new Error(body.error || `创建私有仓库失败（HTTP ${response.status}）`);
        if (!body.repository?.private) throw new Error('未返回可用的私有仓库；请刷新仓库列表检查创建结果');
        repository = body.repository;
        state.githubCreatedRepository = repository;
      }
      if (!repository.private) throw new Error('同名仓库是公开仓库，请使用其他名称');
      if (await selectGitHubArchiveTarget(repository)) {
        state.githubCreatedRepository = null;
        await loadGitHubRepositories();
        state.githubRepositoryMessage = `已使用 ${repository.full_name}，下次启动会恢复此选择`;
      } else if (state.githubCreatedRepository) {
        state.githubRepositoryMessage = `私有仓库 ${repository.full_name} 已创建，但未能设为归档目标。${state.githubRepositoryMessage}。点击“重试使用已创建仓库”即可继续。`;
      }
    } catch (error) {
      state.githubRepositoryMessage = error instanceof Error ? error.message : '无法创建 GitHub 私有仓库';
    } finally {
      state.githubRepositoryCreating = false;
    }
  }


  async function loadGitHubStatus() {
    if (state.githubStatusLoading) return;
    state.githubStatusLoading = true;
    if (state.githubPollTimer) clearTimeout(state.githubPollTimer);
    state.githubPollTimer = null;
    try {
      const response = await apiFetch('/api/v1/github/auth/status');
      if (!response.ok) {
        const body = await response.json();
        throw new Error(body.error || `读取 GitHub 绑定状态失败（HTTP ${response.status}）`);
      }
      const status = (await response.json()) as GitHubAuthStatus;
      const newlyBound = status.credential_available && !state.githubStatus?.credential_available;
      state.githubStatus = status;
      state.githubSession = status.configured ? (status.session ?? null) : null;
      state.githubMessage = state.githubSession?.status === 'authorized' && !status.credential_available
        ? 'GitHub 已完成授权，但本地凭证不可用，请重新连接。' : '';
      if (!status.credential_available) {
        state.githubAccount = null;
        state.githubAccountMessage = '';
      } else if (newlyBound || !state.githubAccount) {
        await loadGitHubAccount();
      }
      if (newlyBound && state.remoteProvider?.id === 'github') {
        await Promise.all([loadGitHubRepositories(), loadGitHubArchiveTarget(), loadGitHubArchives()]);
      }
    } catch (error) {
      state.githubMessage = error instanceof Error ? error.message : '无法读取 GitHub 绑定状态';
    } finally {
      state.githubStatusLoading = false;
      if (state.githubSession?.status === 'pending') startGitHubPolling();
    }
  }

  function startGitHubPolling() {
    if (state.githubPollTimer) clearTimeout(state.githubPollTimer);
    state.githubPollTimer = setTimeout(() => { state.githubPollTimer = null; void loadGitHubStatus(); }, 1000);
  }

  async function loadGitHubAccount() {
    if (state.githubAccountLoading) return;
    state.githubAccountLoading = true;
    state.githubAccountMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/account');
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || '账户核验失败');
      state.githubAccount = body.account;
    } catch (error) {
      state.githubAccount = null;
      state.githubAccountMessage = error instanceof Error ? error.message : '账户核验失败';
    } finally { state.githubAccountLoading = false; }
  }

  async function bindGitHubCLI() {
    state.githubLoading = true;
    state.githubMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/auth/cli', { method: 'POST' });
      const body = await response.json();
      if (!response.ok) throw new Error(body.error || '无法使用 GitHub CLI 登录');
      state.githubSession = null;
      state.githubAccount = body.account;
      state.githubCreatedRepository = null;
      state.githubDownloadPlan = null;
      state.githubDeletePlan = null;
      state.remoteRestorePlan = null;
      await loadRemoteSetup();
    } catch (error) {
      state.githubMessage = error instanceof Error ? error.message : '无法使用 GitHub CLI 登录';
    } finally { state.githubLoading = false; }
  }

  async function copyGitHubCodeAndOpen() {
    if (!state.githubSession) return;
    const url = state.githubSession.verification_uri_complete || state.githubSession.verification_uri;
    const copying = navigator.clipboard?.writeText(state.githubSession.user_code);
    window.open(url, '_blank', 'noopener,noreferrer');
    try {
      if (!copying) throw new Error('浏览器不支持自动复制');
      await copying;
      state.githubCodeMessage = '授权码已复制，请在 GitHub 页面粘贴；授权完成后会自动连接。';
    } catch {
      state.githubCodeMessage = '浏览器未允许自动复制，请手动复制上方授权码。若未打开新页面，请点击“打开授权页面”。';
    }
  }

  async function startGitHubBinding() {
    state.githubLoading = true;
    state.githubMessage = '';
    state.githubCodeMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/auth/start', { method: 'POST' });
      if (!response.ok) { const body = await response.json(); throw new Error(body.error || `启动 GitHub 设备绑定失败（HTTP ${response.status}）`); }
      const body = (await response.json()) as { session: GitHubAuthSession };
      state.githubSession = body.session;
      state.githubStatus = { ...state.githubStatus, configured: true, credential_available: state.githubStatus?.credential_available ?? false, session: state.githubSession };
      startGitHubPolling();
    } catch (error) {
      state.githubMessage = error instanceof Error ? error.message : '无法启动 GitHub 设备绑定';
    } finally {
      state.githubLoading = false;
    }
  }

  async function revokeGitHubBinding() {
    state.githubLoading = true;
    state.githubMessage = '';
    try {
      const response = await apiFetch('/api/v1/github/auth/revoke', { method: 'POST' });
      if (!response.ok) throw new Error(`解除 GitHub 绑定失败（HTTP ${response.status}）`);
      state.githubSession = null;
      state.githubAccount = null;
      state.githubCreatedRepository = null;
      state.githubDownloadPlan = null;
      state.githubDeletePlan = null;
      state.remoteRestorePlan = null;
      await loadGitHubStatus();
      await Promise.all([loadGitHubArchives(), loadGitHubRepositories()]);
    } catch (error) {
      state.githubMessage = error instanceof Error ? error.message : '无法解除 GitHub 绑定';
    } finally {
      state.githubLoading = false;
    }
  }


  function resetBindingState() {
    state.githubSession = null;
    state.githubAccount = null;
    state.githubCreatedRepository = null;
    state.githubDownloadPlan = null;
    state.githubDeletePlan = null;
    state.remoteRestorePlan = null;
  }

  function stopPolling() {
    if (state.githubPollTimer) clearTimeout(state.githubPollTimer);
    state.githubPollTimer = null;
  }

  return {
    state, resetBindingState, stopPolling,
    loadRemoteSetup,
    loadGitHubArchives,
    verifyGitHubArchive,
    previewGitHubArchiveDownload,
    executeGitHubArchiveDownload,
    previewRemoteArchiveRestore,
    executeRemoteArchiveRestore,
    previewGitHubArchiveDelete,
    executeGitHubArchiveDelete,
    loadGitHubRepositories,
    loadGitHubArchiveTarget,
    selectGitHubArchiveTarget,
    createGitHubRepository,
    loadGitHubStatus,
    startGitHubPolling,
    loadGitHubAccount,
    bindGitHubCLI,
    copyGitHubCodeAndOpen,
    startGitHubBinding,
    revokeGitHubBinding,
    get repositoryMatches() { return state.githubRepositories.filter(repository => repository.full_name.toLocaleLowerCase().includes(state.githubRepositoryQuery.trim().toLocaleLowerCase())); }
  };
}

export type RemoteController = ReturnType<typeof createRemoteController>;
