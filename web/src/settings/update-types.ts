// 中文说明：应用更新界面沿用现有 API 字段的类型契约。
export type UpdatePlan = {
    id: string;
    version: string;
    previous_version?: string;
    file_count: number;
    total_bytes: number;
    allow_downgrade: boolean;
    created_at: string;
  };
export type UpdateStatus = {
    install_root: string;
    state: {
      active_version?: string;
      previous_version?: string;
      last_status?: string;
      last_error?: string;
      confirmed_at?: string;
      cleanup_after?: string;
      cleanup_retention_minutes?: number;
      updated_at?: string;
    };
    versions: string[];
    pending_plan_ids?: string[];
    recovery_required: boolean;
    recovery_message?: string;
    read_only_source: boolean;
    signature_required: boolean;
    trusted_key_count: number;
    online_configured: boolean;
    online_feed_url?: string;
    online_proxy_url?: string;
    last_cleanup?: { running_version: string; removed_items: number; freed_bytes: number; warnings?: string[]; completed_at: string };
    automatic?: { mode?: "automatic" | "download" | "notify" | "manual"; download_paused?: boolean; manual_plan_id?: string; manual_download?: boolean; enabled: boolean; phase: string; plan_id?: string; target_version?: string; last_error?: string; last_checked_at?: string; next_check_at?: string };
    download?: { version: string; received_bytes: number; total_bytes: number; resumed: boolean };
    last_diagnostic?: { id: string; at: string; stage: string; code?: string; message?: string };
  };
export type OnlineRelease = {
    version: string;
    build_id?: string;
    os: string;
    arch: string;
    url: string;
    sha256: string;
    size_bytes: number;
    notes?: string;
  };
export type OnlineCheck = {
    feed_url: string;
    current_version?: string;
    available: boolean;
    release?: OnlineRelease;
    checked_at: string;
    updates_paused?: boolean;
    pause_reason?: string;
  };
export type UpdatePreflight = {
    status: string;
    blocked: boolean;
    migration_available: boolean;
    migration: { status?: string; current_version?: number; supported_version?: number; future_version?: boolean; requires_migration?: boolean };
    adapter: { valid: boolean; errors?: string[] };
  };
