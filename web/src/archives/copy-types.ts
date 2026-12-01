// 中文说明：本地归档恢复与稳定副本沿用现有 API 字段结构。
export type LocalRestorePlan = {
    restore_operation_id: string;
    source_journal_path?: string;
    source_operation_id?: string;
    archive_path: string;
    target_root: string;
    control_plane_bound: boolean;
    preview: {
      encrypted: boolean;
      ready: boolean;
      files: Array<{ relative_path: string; target_path: string; size_bytes: number; sha256: string }>;
      conflicts?: string[];
      control_plane_snapshot: boolean;
    };
  };
export type LocalArchiveItem = {
    path: string;
    name: string;
    operation_id: string;
    conversation_id?: string;
    created_at: string;
    encrypted: boolean;
    asset_count: number;
    control_plane_snapshot: boolean;
    declared_payload_bytes: number;
    staging: boolean;
  };
export type LocalRestoreRecoveryItem = {
    restore_operation_id: string;
    source_operation_id?: string;
    archive_path: string;
    target_root: string;
    phase: string;
    updated_at: string;
    asset_count: number;
    error_code?: string;
    error_message?: string;
    recovery_note?: string;
    has_control_plane_snapshot: boolean;
  };
export type LocalRestoreRecoveryResponse = { available: boolean; items: LocalRestoreRecoveryItem[]; errors?: string[] };
export type CopyTask = {
    id: string;
    kind: string;
    status: string;
    phase?: string;
    source_root?: string;
    destination_root?: string;
    files_done?: number;
    files_total?: number;
    bytes_done?: number;
    bytes_total?: number;
    plan?: {
      source_root: string;
      destination_root: string;
      file_count: number;
      total_bytes: number;
      source_manifest_sha256: string;
      marker?: { kind?: string; adapter_id?: string; schema_sha256?: string; sqlite_semantics_sha256?: string };
      excluded_paths?: string[];
      warnings?: string[];
      activity?: {
        process_probe_available?: boolean;
        process_probe_reason?: string;
        lock_probe_available?: boolean;
        lock_probe_reason?: string;
        lock_file_count?: number;
        lock_ids?: string[];
        blocked_count?: number;
        results?: Array<{ relative_path: string; status: string; activity_status?: string; evidence?: { reason?: string; observed_states?: string[]; mutation_blocked?: boolean } }>;
      };
    };
    result?: { published?: boolean; verified?: boolean; destination_root?: string; file_count?: number; total_bytes?: number; source_manifest_sha256?: string };
    error?: string;
  };
