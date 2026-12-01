// 中文说明：待处理队列、需关注会话和恢复记录的 API 数据结构。
export type OperationOptions = {
  archive: boolean;
  archive_local?: boolean;
  archive_remote?: boolean;
  encrypted: boolean;
  trash: boolean;
  permanent_delete: boolean;
};

export type PendingConversation = {
  id: string;
  title?: string;
  status: string;
  cwd?: string;
  updated_at?: string;
  started_at?: string;
  diagnostics?: Array<{ message: string }>;
  first_user_text?: string;
  token_usage: { total_tokens: number };
};

export type RecoveryItem = {
  operation_id: string;
  conversation_id?: string;
  source_id?: string;
  phase: string;
  created_at: string;
  updated_at: string;
  asset_count: number;
  bytes: number;
  receipt_count: number;
  error_code?: string;
  error_message?: string;
  recovery_note?: string;
  has_control_plane_snapshot: boolean;
  disposition: string;
  can_retry: boolean;
  can_rollback: boolean;
  external_state_unknown: boolean;
  reason?: string;
};

export type RecoveryResponse = {
  read_only: boolean;
  available: boolean;
  items: RecoveryItem[];
  terminal_items?: RecoveryItem[];
  errors?: string[];
};

export type PendingSourceAsset = {
  relative_path: string;
  kind: string;
  size_bytes: number;
  mod_time: string;
  sha256?: string;
};

export type PendingOperation = {
  operation_id: string;
  workspace: string;
  source_root: string;
  conversation_id: string;
  asset_set: PendingSourceAsset[];
  asset_set_hash: string;
  strategy: OperationOptions;
  created_at: string;
  expires_at?: string;
  state: string;
  block_reasons?: string[];
  last_probe_at?: string;
  last_reconfirmed_at?: string;
  probe_window_count?: number;
  required_window_count?: number;
  last_activity?: { window_count?: number; results?: Array<{ relative_path: string; status: string; evidence?: { reason?: string; open_by_process?: Array<{ pid: number; command?: string }>; matching_lock_ids?: string[] } }> };
  preview?: { operation_id?: string; status?: string; requires_confirmation?: boolean; actions?: string[]; assets?: Array<{ relative_path: string; size_bytes: number; sha256: string }>; verification?: string[]; shared_asset_paths?: string[] };
};

export type PendingOperationResponse = {
  read_only: boolean;
  source_read_only: boolean;
  expired?: boolean;
  requires_review?: boolean;
  operation: PendingOperation;
  idempotent?: boolean;
  error?: string;
};
