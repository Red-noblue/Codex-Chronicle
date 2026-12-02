// 中文说明：管理本地绑定、密码登录与浏览器会话令牌；工作区请求仍由应用 API 客户端负责。
import type { LocalAuthStatus } from './auth-types';

export function createAuthController(apiFetch: typeof fetch, startApplication: () => Promise<void>, setConnectionError: (message: string) => void) {
  const state = $state({
    authConfigured: false,
    authRequired: false,
    authBound: false,
    authBindingExpiresAt: '',
    authDevice: '浏览器',
    authCode: '',
    authPassword: '',
    authMessage: '',
    authLoading: false,
    sessionToken: '',
  });
  async function initializeAuth(): Promise<boolean> {
    try {
      state.sessionToken = sessionStorage.getItem('codex-chronicle-session') || '';
    } catch {
      state.sessionToken = '';
    }
    try {
      const response = await apiFetch('/api/v1/auth/status');
      if (response.status === 404) {
        clearSessionToken();
        state.authConfigured = false;
        state.authRequired = false;
        return true;
      }
      if (!response.ok) throw new Error(`读取认证状态失败（HTTP ${response.status}）`);
      const body = (await response.json()) as { auth?: LocalAuthStatus };
      state.authConfigured = body.auth?.enabled ?? true;
      state.authBound = body.auth?.bound ?? false;
      state.authBindingExpiresAt = body.auth?.binding_expires_at ?? '';
      if (!state.authConfigured) return true;
      if (!state.authBound || !state.sessionToken) {
        state.authRequired = true;
        state.authMessage = state.authBound ? '请输入本地账户密码登录。' : '请输入 daemon 启动时显示的一次性绑定码。';
        return false;
      }
      const capabilityResponse = await apiFetch('/api/v1/capabilities');
      if (capabilityResponse.status === 401) {
        clearSessionToken();
        state.authRequired = true;
        state.authMessage = '会话已失效，请重新登录。';
        return false;
      }
      if (!capabilityResponse.ok) throw new Error(`验证会话失败（HTTP ${capabilityResponse.status}）`);
      state.authRequired = false;
      return true;
    } catch (error) {
      if (error instanceof TypeError) {
        state.authConfigured = false;
        state.authRequired = false;
        setConnectionError('无法连接本地 daemon');
        return true;
      }
      state.authMessage = error instanceof Error ? error.message : '无法读取认证状态';
      state.authRequired = true;
      return false;
    }
  }

  function clearSessionToken() {
    state.sessionToken = '';
    try {
      sessionStorage.removeItem('codex-chronicle-session');
    } catch {
      // 浏览器禁用 sessionStorage 时仍允许本次页面会话继续工作。
    }
  }

  async function bindRemote() {
    state.authLoading = true;
    state.authMessage = '';
    try {
      const response = await apiFetch('/api/v1/auth/bind', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ code: state.authCode.trim(), device: state.authDevice.trim(), password: state.authPassword })
      });
      const body = (await response.json()) as { error?: string; session?: { token?: string } };
      if (!response.ok || !body.session?.token) throw new Error(body.error || `绑定失败（HTTP ${response.status}）`);
      await activateSession(body.session.token);
    } catch (error) {
      state.authMessage = error instanceof Error ? error.message : '远程绑定失败';
    } finally {
      state.authLoading = false;
    }
  }

  async function loginRemote() {
    state.authLoading = true;
    state.authMessage = '';
    try {
      const response = await apiFetch('/api/v1/auth/login', {
        method: 'POST',
        headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ device: state.authDevice.trim(), password: state.authPassword })
      });
      const body = (await response.json()) as { error?: string; session?: { token?: string } };
      if (!response.ok || !body.session?.token) throw new Error(body.error || `登录失败（HTTP ${response.status}）`);
      await activateSession(body.session.token);
    } catch (error) {
      state.authMessage = error instanceof Error ? error.message : '登录失败';
    } finally {
      state.authLoading = false;
    }
  }

  async function reissueBinding() {
    state.authLoading = true;
    state.authMessage = '';
    try {
      const response = await apiFetch('/api/v1/auth/reissue-binding', { method: 'POST' });
      const body = (await response.json()) as { error?: string; binding_code?: string; expires_at?: string };
      if (!response.ok || !body.binding_code) throw new Error(body.error || `重新生成绑定码失败（HTTP ${response.status}）`);
      state.authCode = body.binding_code;
      state.authBindingExpiresAt = body.expires_at ?? '';
      state.authMessage = '已生成新的绑定码，请确认当前请求来自本机回环地址。';
    } catch (error) {
      state.authMessage = error instanceof Error ? error.message : '重新生成绑定码失败';
    } finally {
      state.authLoading = false;
    }
  }

  function bindingExpired() {
    return Boolean(state.authBindingExpiresAt && Date.parse(state.authBindingExpiresAt) <= Date.now());
  }

  async function activateSession(token: string) {
    state.sessionToken = token;
    try {
      sessionStorage.setItem('codex-chronicle-session', token);
    } catch {
      // 页面仍可使用内存中的令牌；刷新后需要重新绑定或登录。
    }
    state.authRequired = false;
    state.authMessage = '';
    await startApplication();
  }


  return { state, initializeAuth, clearSessionToken, bindRemote, loginRemote, reissueBinding, bindingExpired };
}

export type AuthController = ReturnType<typeof createAuthController>;
