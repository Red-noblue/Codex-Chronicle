// 中文说明：远端归档与 GitHub 连接请求使用的 API 数据类型。
import type { LocalRestorePlan } from "./copy-types";
export type GitHubAuthSession = {
    id: string;
    status: string;
    account: string;
    user_code: string;
    verification_uri: string;
    verification_uri_complete?: string;
    expires_at: string;
    created_at: string;
    updated_at: string;
    error?: string;
  };
export type GitHubAuthStatus = {
    configured: boolean;
    credential_available: boolean;
    device_flow_available?: boolean;
    cli_available?: boolean;
    session?: GitHubAuthSession;
  };
export type GitHubArchiveSummary = {
    archive_id: string;
    manifest_path: string;
    created_at?: string;
    file_count: number;
    chunk_count: number;
    source_manifest_sha256?: string;
  };
export type RemoteArchiveProviderInfo = {
    id: string;
    name: string;
    target_required: boolean;
    supports_listing: boolean;
    supports_recovery: boolean;
    supports_delete: boolean;
  };
export type GitHubRepositorySummary = {
    owner: string;
    name: string;
    full_name: string;
    description?: string;
    private: boolean;
    default_branch?: string;
    html_url?: string;
  };
export type GitHubDownloadPlan = {
    operation_id: string;
    archive_id: string;
    destination: string;
    output_directory: string;
    expires_at: string;
    archive: GitHubArchiveSummary;
  };
export type RemoteRestorePlan = {
    restore_operation_id: string;
    archive_id: string;
    archive_path: string;
    staging_destination?: string;
    expires_at: string;
    plan: LocalRestorePlan;
  };
export type GitHubDeletePlan = {
    operation_id: string;
    archive_id: string;
    expires_at: string;
    confirmation_required: string;
    archive: GitHubArchiveSummary;
  };

