// 中文说明：本地访问绑定与会话状态的 HTTP 响应类型。
export type LocalAuthStatus = {
    enabled: boolean;
    bound: boolean;
    password_configured: boolean;
    active_session_count: number;
    binding_expires_at?: string;
  };
