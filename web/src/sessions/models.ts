// 中文说明：会话浏览、运行状态、工作区与操作预览使用的数据模型。
import type { RoutePage } from '../router';
import type { AnalyticsReport } from '../analytics/types';
import type { MaintenanceReport } from '../maintenance/types';
import type { ArchivePreview } from '../archives/types';
import type { IndexContentNode } from '../settings/IndexContentTree.svelte';
import type { ExecutionConfirmation, ExecutionTask } from './execution';
import type { OperationDestinations } from './destinations';
import type { FilterSnapshot, SearchScope } from './view-state';
import type { RestrictedImpact } from './impact';
import type { ReaderLocation } from './reader-state';
import type { HomeTrendPoint } from '../analytics/home-trend';
import type { SettingsCategory } from '../settings/catalog';
import type { RecoveryItem, PendingOperation } from './pending-types';
export type AssetStatus = 'stable' | 'active_writing' | 'growing' | 'pending_jsonl_line' | 'open_by_process' | 'writer_lock_observed' | 'stale_lock' | 'sqlite_wal_present' | 'source_changed_during_probe' | 'blocked_for_mutation' | 'unknown' | 'conflict' | 'unsupported';
export type CompactPane = 'workspace' | 'sessions' | 'detail';
export type WorkspaceView = RoutePage;
export type DetailView = 'reading' | 'technical';
export type TokenUsage = {
    input_tokens: number;
    cached_input_tokens: number;
    output_tokens: number;
    reasoning_output_tokens: number;
    total_tokens: number;
  };
export type Diagnostic = {
    code: string;
    severity: string;
    message: string;
    line?: number;
    evidence?: string;
    read_only: boolean;
  };
export type FileInventory = {
    relative_path: string;
    kind: string;
    size_bytes: number;
    mod_time: string;
    status: AssetStatus;
    error?: string;
    changed_during_scan: boolean;
    jsonl?: {
      line_count: number;
      invalid_json_lines: number;
      invalid_utf8_lines: number;
      pending_lines: number;
      max_line_bytes: number;
      top_level_types: Record<string, number>;
    };
    rollout?: {
      conversation_id: string;
      diagnostics?: Diagnostic[];
    };
  };
export type ConversationSummary = {
    id: string;
    thread_kind?: string;
    automation_kind?: string;
    parent_thread_id?: string;
    parent_conversation_id?: string;
    child_conversation_ids?: string[];
    descendant_count?: number;
    parent_missing?: boolean;
    family_conflict?: boolean;
    agent_path?: string;
    agent_nickname?: string;
    forked_from_id?: string;
    source_id?: string;
    title?: string;
    first_user_text?: string;
    cwd?: string;
    model?: string;
    model_provider?: string;
    cli_version?: string;
    started_at?: string;
    updated_at?: string;
    rollout_paths: string[];
    event_count: number;
    user_messages: number;
    assistant_messages: number;
    turn_count: number;
    token_usage: TokenUsage;
    status: AssetStatus;
    diagnostics?: Diagnostic[];
    orphan: boolean;
    asset_graph?: ConversationAssetGraph;
    asset_set_hash?: string;
    related_asset_paths?: string[];
  };
export type SavedFilter = {
    id: string;
    name: string;
    filters: FilterSnapshot;
  };
export type ConversationAnnotation = {
  conversation_id: string;
  favorite: boolean;
  tags: string[];
  note: string;
  updated_at?: string;
};
export type InventoryReport = {
    root: string;
    read_only: boolean;
    mode?: string;
    source_read_only?: boolean;
    generated_at: string;
    snapshot_status?: 'missing' | 'fresh' | 'stale';
    stale?: boolean;
    scan_task_id?: string;
    last_successful_scan_at?: string;
    refresh_requested?: boolean;
    freshness_check_error?: string;
    files: FileInventory[];
    conversations: ConversationSummary[];
    file_total?: number;
    conversation_total?: number;
    errors?: string[];
    analytics?: AnalyticsReport;
    maintenance?: MaintenanceReport;
    adapter?: {
      identity?: { version?: string; schema_fingerprint?: string; schema_fingerprints?: string[] };
      descriptor?: { id: string; read_only_reason?: string; capabilities?: Record<string, boolean> };
      matched: boolean;
      reason: string;
    };
  };
export type WorkspaceDefinition = {
    id: string;
    name: string;
    root: string;
    archive_db?: string;
    created_at: string;
    updated_at: string;
  };
export type WorkspaceResponse = {
    persisted: boolean;
    registry_path?: string;
    current_id?: string;
    current?: WorkspaceDefinition;
    workspaces: WorkspaceDefinition[];
  };
export type SearchIndexCoverage = {
    available: boolean;
    root?: string;
    index?: {
      settings: { content?: string[]; recent_context?: boolean };
      rebuild_required?: boolean;
      documents: number;
      indexed_files: number;
      partial_files?: number;
      catalog_files: number;
    };
    content_tree?: IndexContentNode[];
  };
export type SearchMatchOrigin = 'index' | 'source';
export type SearchHit = {
    conversation_id?: string;
    relative_path: string;
    line: number;
    start: number;
    end: number;
    snippet: string;
    top_type: string;
    match_origin?: SearchMatchOrigin;
    source_status?: AssetStatus;
    activity_status?: AssetStatus;
    live_consistency?: string;
    read_only: boolean;
  };
export type SearchStreamEvent =
    | { type: 'catalog'; files_seen?: number }
    | { type: 'search'; stage?: SearchMatchOrigin; files_done?: number; files_total?: number; snapshot_generated_at?: string; hits?: SearchHit[]; items?: ConversationSummary[] }
    | { type: 'done'; candidate_limit_reached?: boolean }
    | { type: 'error'; error: string };
export type ActivityEvidence = {
    probed_at: string;
    interval_ms: number;
    window_index?: number;
    window_count?: number;
    before_size_bytes: number;
    after_size_bytes: number;
    before_mod_time?: string;
    after_mod_time?: string;
    changed_during_probe: boolean;
    source_changed_during_probe?: boolean;
    source_identity_before?: string;
    source_identity_after?: string;
    source_hash_before?: string;
    source_hash_after?: string;
    source_hash_algorithm?: string;
    source_hash_compared?: boolean;
    jsonl_pending_line?: boolean;
    sqlite_wal_present?: boolean;
    sqlite_shm_present?: boolean;
    sqlite_auxiliary?: string[];
    open_by_process?: Array<{ pid: number; command?: string }>;
    matching_lock_ids?: string[];
    lock_age_seconds?: number;
    sqlite_busy?: boolean;
    process_probe_available: boolean;
    process_probe_reason?: string;
    lock_probe_available: boolean;
    lock_probe_reason?: string;
    sqlite_probe_reason?: string;
    observed_states?: AssetStatus[];
    mutation_blocked: boolean;
    readable: boolean;
    lifecycle_blocked: boolean;
    history?: Array<{ probed_at: string; status: AssetStatus; observed_states?: AssetStatus[]; changed: boolean; reason?: string }>;
    reason?: string;
  };
export type ActivityResult = {
    relative_path: string;
    kind: string;
    status: AssetStatus;
    activity_status?: AssetStatus;
    mutation_blocked: boolean;
    evidence: ActivityEvidence;
    error?: string;
  };
export type ActivityResponse = {
    read_only: boolean;
    root: string;
    conversation_id?: string;
    snapshot_status?: string;
    snapshot_stale?: boolean;
    snapshot_generated_at?: string;
    readable: boolean;
    lifecycle_blocked: boolean;
    activity: {
      generated_at: string;
      interval_ms: number;
      window_count: number;
      windows?: Array<{ index: number; probed_at: string; stable_count: number; active_count: number; blocked_count: number; changed_count: number }>;
      process_probe_available: boolean;
      process_probe_reason?: string;
      lock_probe_available: boolean;
      lock_probe_reason?: string;
      lock_file_count: number;
      results: ActivityResult[];
    };
  };
export type ConversationEvent = {
    id: string;
    role?: string;
    kind: string;
    top_level_type: string;
    payload_type?: string;
    text: string;
    truncated: boolean;
    line: number;
    start_offset: number;
    end_offset: number;
    timestamp?: string;
  };
export type AssetGraphNode = {
    id: string;
    kind: string;
    label?: string;
    relative_path?: string;
    asset_kind?: string;
    thread_id?: string;
    table?: string;
    column?: string;
    row_key?: string;
    row_key_kind?: string;
    line?: number;
    status: AssetStatus;
    size_bytes?: number;
    mod_time?: string;
    source?: string;
  };
export type AssetGraphEdge = {
    from: string;
    to: string;
    relation: string;
    evidence: string;
    confidence: string;
  };
export type ConversationAssetGraph = {
    version: number;
    conversation_id: string;
    completeness: string;
    nodes: AssetGraphNode[];
    edges: AssetGraphEdge[];
    diagnostics?: Diagnostic[];
    hash: string;
  };
export type ConversationDetail = {
    conversation: ConversationSummary;
    files: FileInventory[];
  };
export type AssetGraphPageResponse = {
    asset_graph?: ConversationAssetGraph;
    node_total: number;
    node_offset: number;
    node_limit: number;
    node_has_more: boolean;
    edge_total: number;
    edge_offset: number;
    edge_limit: number;
    edge_has_more: boolean;
    has_more: boolean;
    error?: string;
  };
export type ProjectFileSummary = {
    relative_path: string;
    kind: string;
    size_bytes: number;
    mod_time: string;
  };
export type ProjectRelationReport = {
    conversation_id: string;
    requested_path?: string;
    project_root?: string;
    git_root?: string;
    git_branch?: string;
    git_remote?: string;
    working_directory_relative?: string;
    status: string;
    confidence: string;
    file_count: number;
    ignored_file_count: number;
    symlink_count: number;
    total_bytes: number;
    truncated: boolean;
    top_level_dirs?: string[];
    key_files?: ProjectFileSummary[];
    recent_files?: ProjectFileSummary[];
    evidence?: Array<{ kind: string; value: string; confidence: string }>;
    limitations?: string[];
    read_only: boolean;
    generated_at: string;
  };
export type SummaryEvidence = { kind: string; label: string };
export type ConversationSummaryResult = {
    conversation_id: string;
    provider_id: string;
    text: string;
    generated_at: string;
    confidence: string;
    evidence?: SummaryEvidence[];
    limitations?: string[];
    redacted: boolean;
    redaction_count?: number;
  };
export type SummaryTask = {
    id: string;
    kind: string;
    root: string;
    provider_id: string;
    status: string;
    created_at: string;
    started_at?: string;
    completed_at?: string;
    requested: number;
    matched: number;
    completed: number;
    failed: number;
    current_conversation_id?: string;
    results?: ConversationSummaryResult[];
    errors?: Array<{ conversation_id: string; error: string }>;
    error?: string;
  };
export type ImpactPreview = {
    items?: BatchOperationPreview['items'];
    preview_id?: string;
    source_root?: string;
    restricted_preview?: RestrictedImpact;
    archive_preview?: ArchivePreview;
    execution_scope?: string;
    blocked: boolean;
    error?: string;
    asset_graph?: ConversationAssetGraph;
    plan?: {
      operation_id: string;
      status: string;
      requires_confirmation?: boolean;
      assets: Array<{ relative_path: string; size_bytes: number; sha256: string }>;
      actions: string[];
      verification: string[];
    };
    activity?: {
      process_probe_available: boolean;
      process_probe_reason?: string;
      lock_probe_available: boolean;
      lock_probe_reason?: string;
      results: Array<{
        relative_path: string;
        status: AssetStatus;
        error?: string;
        evidence: {
          changed_during_probe: boolean;
          open_by_process?: Array<{ pid: number; command?: string }>;
          matching_lock_ids?: string[];
          sqlite_busy?: boolean;
          observed_states?: AssetStatus[];
          source_changed_during_probe?: boolean;
          source_hash_compared?: boolean;
          jsonl_pending_line?: boolean;
          sqlite_wal_present?: boolean;
          mutation_blocked?: boolean;
          readable?: boolean;
          lifecycle_blocked?: boolean;
          reason?: string;
        };
      }>;
    };
    adapter?: InventoryReport['adapter'];
  };
export type BatchOperationPreview = {
    preview_id?: string;
    restricted_preview?: RestrictedImpact;
    archive_preview?: ArchivePreview;
    execution_scope?: string;
    read_only: boolean;
    source_read_only: boolean;
    blocked: boolean;
    error?: string;
    batch_id: string;
    source_root?: string;
    summary: {
      requested_conversations: number;
      conversations: number;
      prepared: number;
      blocked: number;
      assets: number;
      bytes: number;
    };
    items: Array<{
      automatically_included?: boolean;
      parent_source_id?: string;
      thread_kind?: string;
      conversation_id: string;
      source_id?: string;
      title?: string;
      discovered_assets?: Array<{ relative_path: string; kind: string; size_bytes: number; status: AssetStatus; owners: number }>;
      blocked: boolean;
      error?: string;
      completed?: boolean;
      activity?: ImpactPreview['activity'];
      asset_graph?: ConversationAssetGraph;
      plan?: ImpactPreview['plan'];
      result?: { needs_review?: boolean; phase?: string; journal_path?: string };
    }>;
  };
export type OperationOptions = {
    archive: boolean;
    archive_local?: boolean;
    archive_remote?: boolean;
    encrypted: boolean;
    trash: boolean;
    permanent_delete: boolean;
  };
export type TrashDetection = {
    os: string;
    architecture: string;
    candidate_path?: string;
    default_path?: string;
    configured: boolean;
    exists: boolean;
    is_directory: boolean;
    writable: boolean;
    supported: boolean;
    read_only: boolean;
    reason: string;
  };
export type PlatformCapability = {
    id: string;
    name: string;
    status: 'available' | 'limited' | 'unavailable' | 'unverified' | string;
    read_only: boolean;
    reason: string;
  };
export type PlatformCapabilitiesResponse = {
    read_only: boolean;
    source_read_only: boolean;
    platform: {
      os: string;
      architecture: string;
      read_only: boolean;
      capabilities: PlatformCapability[];
    };
  };

