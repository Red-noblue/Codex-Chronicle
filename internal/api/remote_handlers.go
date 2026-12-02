// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/archive"
	"codex-chronicle.local/internal/lifecycle"
	maintenancepkg "codex-chronicle.local/internal/maintenance"
	"codex-chronicle.local/internal/operation"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func (s *Server) githubAuthStartHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	service := s.githubAuthService()
	if !service.DeviceFlowAvailable() {
		writeError(writer, http.StatusServiceUnavailable, "本版本尚未配置项目登录应用；可使用已登录的 GitHub CLI，或在高级设置中配置公开 Client ID")
		return
	}
	session, err := service.Start(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, err.Error())
		return
	}
	writeJSON(writer, http.StatusAccepted, map[string]any{
		"read_only": true, "source_read_only": true, "session": session,
	})
}

// githubAuthStatusHandler 返回设备授权状态和凭证是否存在，但不返回凭证内容。
func (s *Server) githubAuthStatusHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	service := s.githubAuthService()
	if service == nil {
		writeJSON(writer, http.StatusOK, map[string]any{
			"read_only": true, "source_read_only": true, "configured": false, "credential_available": false,
		})
		return
	}
	var session *archive.GitHubDeviceAuthSession
	sessionID := strings.TrimSpace(request.URL.Query().Get("session_id"))
	var snapshot archive.GitHubDeviceAuthSession
	var sessionErr error
	if sessionID != "" {
		snapshot, sessionErr = service.Get(sessionID)
	} else {
		snapshot, sessionErr = service.Latest()
	}
	if sessionErr == nil {
		session = &snapshot
	} else if sessionID != "" || !errors.Is(sessionErr, archive.ErrGitHubDeviceSessionNotFound) {
		if errors.Is(sessionErr, archive.ErrGitHubDeviceSessionNotFound) {
			writeError(writer, http.StatusNotFound, sessionErr.Error())
		} else {
			writeError(writer, http.StatusInternalServerError, sessionErr.Error())
		}
		return
	}
	// 先读取会话再检查凭证，避免授权恰好完成时组合出「已授权但无凭证」的瞬时状态。
	available, err := service.CredentialAvailable(request.Context())
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "读取 GitHub 凭证状态失败: "+err.Error())
		return
	}
	response := map[string]any{
		"read_only": true, "source_read_only": true, "configured": true, "credential_available": available,
		"device_flow_available": service.DeviceFlowAvailable(), "cli_available": s.githubSettings.cliAvailable(),
	}
	if session != nil {
		response["session"] = session
	}
	writeJSON(writer, http.StatusOK, response)
}

// githubAuthRevokeHandler 删除已保存的 GitHub 凭证，不触碰源资产和远端归档。
func (s *Server) githubAuthRevokeHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	service := s.githubAuthService()
	if service == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 设备授权未配置")
		return
	}
	if err := service.Revoke(request.Context()); err != nil {
		writeError(writer, http.StatusInternalServerError, "删除 GitHub 凭证失败: "+err.Error())
		return
	}
	s.invalidateRemotePreviews()
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": true, "source_read_only": true, "credential_revoked": true,
	})
}

func (s *Server) githubAuthService() *archive.GitHubDeviceAuthService {
	if s.githubSettings != nil && s.githubSettings.editable {
		return s.githubSettings.auth
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	return s.lifecycle.GitHubAuth
}

// remoteArchivesHandler 是 provider 无关的远端归档列表入口。
// GitHub 旧路径由 githubArchivesHandler 继续提供兼容访问。
func (s *Server) remoteArchivesHandler(writer http.ResponseWriter, request *http.Request) {
	s.githubArchivesHandler(writer, request)
}

// githubArchivesHandler 列出当前远端 provider 的归档清单；不下载正文。
func (s *Server) githubArchivesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	providerInfo, providerConfigured := s.remoteArchiveInfo()
	var providerPayload any
	if providerConfigured {
		providerPayload = providerInfo
	}
	catalog := s.githubArchiveCatalog()
	if catalog == nil {
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "configured": false, "provider_configured": providerConfigured, "provider": providerPayload, "target_required": providerInfo.TargetRequired, "archives": []archive.GitHubArchiveSummary{}})
		return
	}
	if selector := s.githubArchiveSelector(); selector != nil {
		target, configured, targetErr := selector.SelectedArchiveRepository(request.Context())
		if targetErr != nil {
			writeError(writer, http.StatusInternalServerError, "读取远端归档目标失败: "+targetErr.Error())
			return
		}
		if !configured {
			credentialAvailable := false
			if auth := s.githubAuthService(); auth != nil {
				available, credentialErr := auth.CredentialAvailable(request.Context())
				if credentialErr != nil {
					writeError(writer, http.StatusInternalServerError, "读取远端凭证状态失败: "+credentialErr.Error())
					return
				}
				credentialAvailable = available
			}
			writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "configured": false, "provider_configured": providerConfigured, "provider": providerPayload, "credential_available": credentialAvailable, "target_required": providerInfo.TargetRequired, "archives": []archive.GitHubArchiveSummary{}})
			return
		}
		_ = target
	}
	if auth := s.githubAuthService(); auth != nil {
		available, credentialErr := auth.CredentialAvailable(request.Context())
		if credentialErr != nil {
			writeError(writer, http.StatusInternalServerError, "读取远端凭证状态失败: "+credentialErr.Error())
			return
		}
		if !available {
			writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "configured": true, "provider_configured": providerConfigured, "provider": providerPayload, "credential_available": false, "target_required": providerInfo.TargetRequired, "archives": []archive.GitHubArchiveSummary{}})
			return
		}
	}
	items, err := catalog.ListArchives(request.Context())
	if err != nil {
		writeError(writer, http.StatusBadGateway, "读取远端归档列表失败: "+err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "configured": true, "provider_configured": providerConfigured, "provider": providerPayload, "credential_available": true, "target_required": providerInfo.TargetRequired, "archives": items})
}

// remoteArchiveDetailHandler 是 provider 无关的单个归档操作入口。
func (s *Server) remoteArchiveDetailHandler(writer http.ResponseWriter, request *http.Request) {
	s.githubArchiveDetailHandler(writer, request)
}

// githubArchiveDetailHandler 保留历史函数名，实际只提供当前远端 provider 的只读校验、下载和删除流程。
func (s *Server) githubArchiveDetailHandler(writer http.ResponseWriter, request *http.Request) {
	if selector := s.githubArchiveSelector(); selector != nil {
		_, configured, targetErr := selector.SelectedArchiveRepository(request.Context())
		if targetErr != nil {
			writeError(writer, http.StatusInternalServerError, "读取远端归档目标失败: "+targetErr.Error())
			return
		}
		if !configured {
			writeError(writer, http.StatusConflict, "尚未选择远端归档目标")
			return
		}
	}
	suffix := remoteArchivePathSuffix(request.URL.Path)
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) >= 2 && parts[1] == "download" {
		s.githubArchiveDownloadHandler(writer, request, parts[0])
		return
	}
	if len(parts) >= 2 && parts[1] == "restore" {
		s.remoteArchiveRestoreHandler(writer, request, parts[0])
		return
	}
	if len(parts) >= 2 && parts[1] == "delete" {
		s.githubArchiveDeleteHandler(writer, request, parts[0])
		return
	}
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	catalog := s.githubArchiveCatalog()
	if catalog == nil {
		writeError(writer, http.StatusServiceUnavailable, "远端归档 provider 未配置")
		return
	}
	if len(parts) != 2 || parts[1] != "verify" || strings.TrimSpace(parts[0]) == "" {
		writeError(writer, http.StatusBadRequest, "远端归档校验路径无效")
		return
	}
	result, err := catalog.VerifyArchive(request.Context(), parts[0])
	if err != nil {
		writeError(writer, http.StatusBadGateway, "远端归档校验失败: "+err.Error())
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "verified": true, "archive": result})
}

type remoteDownloadPlan struct {
	OperationID string
	ArchiveID   string
	Destination string
	Preview     archive.RemoteArchiveResult
	CreatedAt   time.Time
	ExpiresAt   time.Time
	Executing   bool
}

type remoteDownloadRequest struct {
	Destination string `json:"destination,omitempty"`
	OperationID string `json:"operation_id,omitempty"`
}

// remoteRestorePlan 保存远端归档下载后的本地恢复预览；下载目录位于独立 ArchiveRoot 下。
type remoteRestorePlan struct {
	WorkspaceID        string
	Generation         uint64
	OperationID        string
	ArchiveID          string
	ArchivePath        string
	StagingDestination string
	Restore            operation.ArchiveRestorePlan
	Download           archive.RemoteArchiveResult
	CreatedAt          time.Time
	ExpiresAt          time.Time
	Executing          bool
}

type remoteRestoreRequest struct {
	TargetRoot        string `json:"target_root,omitempty"`
	SourceOperationID string `json:"source_operation_id,omitempty"`
	ArchivePassword   string `json:"archive_password,omitempty"`
	OperationID       string `json:"operation_id,omitempty"`
}

type remoteDeletePlan struct {
	OperationID string
	ArchiveID   string
	Preview     archive.RemoteArchiveResult
	CreatedAt   time.Time
	ExpiresAt   time.Time
	Executing   bool
}

type remoteDeleteRequest struct {
	OperationID      string `json:"operation_id,omitempty"`
	ConfirmArchiveID string `json:"confirm_archive_id,omitempty"`
}

// githubArchiveDownloadHandler 提供两阶段远端归档恢复：preview 只校验远端，execute 才写入隔离目录。
func (s *Server) githubArchiveDownloadHandler(writer http.ResponseWriter, request *http.Request, archiveID string) {
	recovery := s.githubArchiveRecovery()
	if recovery == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 远端归档恢复未配置")
		return
	}
	if strings.TrimSpace(archiveID) == "" {
		writeError(writer, http.StatusBadRequest, "远端归档 ID 不能为空")
		return
	}
	suffix := remoteArchivePathSuffix(request.URL.Path)
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) != 3 || parts[1] != "download" {
		writeError(writer, http.StatusBadRequest, "远端归档恢复路径无效")
		return
	}
	switch parts[2] {
	case "preview":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.githubArchiveDownloadPreview(writer, request, recovery, archiveID)
	case "execute":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.githubArchiveDownloadExecute(writer, request, recovery, archiveID)
	default:
		writeError(writer, http.StatusBadRequest, "远端归档恢复动作无效")
	}
}

func (s *Server) githubArchiveDownloadPreview(writer http.ResponseWriter, request *http.Request, recovery archive.RemoteArchiveRecovery, archiveID string) {
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	var input remoteDownloadRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "远端归档恢复预览请求不是有效 JSON")
		return
	}
	destination, err := s.validateRemoteRecoveryDestination(input.Destination, archiveID)
	if err != nil {
		writeError(writer, http.StatusConflict, err.Error())
		return
	}
	catalog := s.githubArchiveCatalog()
	if catalog == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 远端归档校验未配置")
		return
	}
	preview, err := catalog.VerifyArchive(request.Context(), archiveID)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "远端归档校验失败: "+err.Error())
		return
	}
	operationID, err := archive.NewGitHubArchiveID()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "生成恢复操作 ID 失败: "+err.Error())
		return
	}
	now := time.Now().UTC()
	plan := &remoteDownloadPlan{OperationID: operationID, ArchiveID: archiveID, Destination: destination, Preview: preview, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}
	s.remoteDownloadMu.Lock()
	s.pruneRemoteDownloadPlansLocked(now)
	s.remoteDownloads[operationID] = plan
	s.remoteDownloadMu.Unlock()
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": true, "source_read_only": true, "blocked": false,
		"operation_id": operationID, "archive_id": archiveID, "destination": destination,
		"output_directory": filepath.Join(destination, archiveID), "expires_at": plan.ExpiresAt,
		"archive": preview,
	})
}

func (s *Server) githubArchiveDownloadExecute(writer http.ResponseWriter, request *http.Request, recovery archive.RemoteArchiveRecovery, archiveID string) {
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	var input remoteDownloadRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "远端归档恢复执行请求不是有效 JSON")
		return
	}
	operationID := strings.TrimSpace(input.OperationID)
	if operationID == "" {
		writeError(writer, http.StatusBadRequest, "恢复操作 ID 不能为空")
		return
	}
	now := time.Now().UTC()
	s.remoteDownloadMu.Lock()
	s.pruneRemoteDownloadPlansLocked(now)
	plan, exists := s.remoteDownloads[operationID]
	if !exists || plan.ArchiveID != archiveID {
		s.remoteDownloadMu.Unlock()
		writeError(writer, http.StatusNotFound, "恢复预览不存在或已过期")
		return
	}
	if plan.Executing {
		s.remoteDownloadMu.Unlock()
		writeError(writer, http.StatusConflict, "恢复操作正在执行")
		return
	}
	plan.Executing = true
	destination := plan.Destination
	s.remoteDownloadMu.Unlock()

	result, err := recovery.DownloadArchive(request.Context(), archiveID, destination)
	s.remoteDownloadMu.Lock()
	delete(s.remoteDownloads, operationID)
	s.remoteDownloadMu.Unlock()
	if err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]any{"read_only": false, "source_read_only": true, "blocked": true, "operation_id": operationID, "error": "远端归档恢复失败: " + err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "operation_id": operationID, "archive": result, "output_directory": filepath.Join(destination, archiveID)})
}

// remoteArchiveRestoreHandler 将远端归档接入本地恢复核心；preview 会把已校验归档下载到独立 ArchiveRoot staging。
func (s *Server) remoteArchiveRestoreHandler(writer http.ResponseWriter, request *http.Request, archiveID string) {
	recovery := s.githubArchiveRecovery()
	if recovery == nil {
		writeError(writer, http.StatusServiceUnavailable, "远端归档恢复未配置")
		return
	}
	if strings.TrimSpace(archiveID) == "" {
		writeError(writer, http.StatusBadRequest, "远端归档 ID 不能为空")
		return
	}
	suffix := remoteArchivePathSuffix(request.URL.Path)
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) != 3 || parts[1] != "restore" {
		writeError(writer, http.StatusBadRequest, "远端归档本地恢复路径无效")
		return
	}
	switch parts[2] {
	case "preview":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.remoteArchiveRestorePreview(writer, request, recovery, archiveID)
	case "execute":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.remoteArchiveRestoreExecute(writer, request, archiveID)
	default:
		writeError(writer, http.StatusBadRequest, "远端归档本地恢复动作无效")
	}
}

func (s *Server) remoteArchiveRestorePreview(writer http.ResponseWriter, request *http.Request, recovery archive.RemoteArchiveRecovery, archiveID string) {
	if s == nil || s.lifecycle == nil || !s.lifecycleWriteEnabled() {
		writeJSON(writer, http.StatusForbidden, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "远端归档接入本地恢复需要显式启用生命周期写执行"})
		return
	}
	if strings.TrimSpace(s.lifecycle.ArchiveRoot) == "" || strings.TrimSpace(s.lifecycle.JournalRoot) == "" {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "远端归档本地恢复必须配置独立 ArchiveRoot 和 JournalRoot"})
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	var input remoteRestoreRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "远端归档本地恢复预览请求不是有效 JSON")
		return
	}
	target, err := validateLocalRestoreTarget(input.TargetRoot)
	if err != nil || target == "" {
		if err == nil {
			err = fmt.Errorf("远端归档本地恢复必须明确提供目标目录")
		}
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": err.Error()})
		return
	}
	if root := s.currentRoot(); strings.TrimSpace(root) != "" && pathsOverlap(root, target) {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "恢复目标不能与当前扫描根重叠"})
		return
	}
	sourceJournal, err := s.resolveLocalRestoreSourceJournal(input.SourceOperationID)
	if err != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": err.Error()})
		return
	}
	operationID, err := lifecycle.NewRestoreOperationID()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "生成远端恢复操作 ID 失败: "+err.Error())
		return
	}
	staging, err := s.remoteRestoreStagingRoot(operationID)
	if err != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": err.Error()})
		return
	}
	if registerArtifact := s.cleanupArtifactRegistrar(); registerArtifact != nil {
		if _, registerErr := registerArtifact(request.Context(), maintenancepkg.ArtifactManifest{
			Kind: maintenancepkg.ArtifactStaging, TargetPath: staging, CreatedAt: time.Now().UTC(), Owner: "remote-restore",
			OperationID: operationID, LeaseUntil: time.Now().UTC().Add(30 * time.Minute), Source: "远端归档恢复 staging",
			Rebuildable: true, Risk: "high", RetentionReason: "远端归档恢复预览完成或失败后再判断", WorkspaceRoot: s.currentRoot(),
		}); registerErr != nil {
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "登记远端恢复 staging 失败: " + registerErr.Error()})
			return
		}
	}
	keepStaging := false
	defer func() {
		if !keepStaging {
			// 预览失败时 staging 没有恢复 journal 绑定，不能把无用派生归档留在本地。
			_ = os.RemoveAll(staging)
		}
	}()
	catalog := s.githubArchiveCatalog()
	if catalog == nil {
		writeError(writer, http.StatusServiceUnavailable, "远端归档校验未配置")
		return
	}
	if _, err := catalog.VerifyArchive(request.Context(), archiveID); err != nil {
		writeError(writer, http.StatusBadGateway, "远端归档校验失败: "+err.Error())
		return
	}
	download, err := recovery.DownloadArchive(request.Context(), archiveID, staging)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "远端归档下载失败: "+err.Error())
		return
	}
	archivePath := filepath.Join(staging, archiveID)
	if _, err := s.validateLocalArchivePath(archivePath); err != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "下载后的远端归档不在安全 ArchiveRoot 内: " + err.Error()})
		return
	}
	if err := s.validateWorkspaceDestination(target); err != nil {
		scopeError(writer, "workspace_mismatch", err.Error())
		return
	}
	plan, err := operation.PreviewDownloadedArchiveRestore(request.Context(), archivePath, target, sourceJournal, input.ArchivePassword)
	if err != nil {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "archive_path": archivePath, "download": download, "error": err.Error()})
		return
	}
	if sourceJournal != "" && !samePath(plan.SourcePlan.Root, s.currentRoot()) {
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "archive_path": archivePath, "download": download, "error": "来源 journal 所属源根与当前工作区不一致"})
		return
	}
	now := time.Now().UTC()
	stored := &remoteRestorePlan{WorkspaceID: s.currentWorkspace().Definition.ID, Generation: s.writeGeneration(), OperationID: plan.RestoreOperationID, ArchiveID: archiveID, ArchivePath: archivePath, StagingDestination: staging, Restore: plan, Download: download, CreatedAt: now, ExpiresAt: now.Add(15 * time.Minute)}
	s.remoteRestoreMu.Lock()
	s.pruneRemoteRestorePlansLocked(now)
	s.remoteRestores[plan.RestoreOperationID] = stored
	s.remoteRestoreMu.Unlock()
	keepStaging = true
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": false, "source_read_only": true, "derived_write": true, "blocked": !plan.Preview.Ready,
		"restore_operation_id": plan.RestoreOperationID, "archive_id": archiveID, "archive_path": archivePath,
		"staging_destination": staging, "expires_at": stored.ExpiresAt, "download": download, "plan": plan,
	})
}

func (s *Server) remoteArchiveRestoreExecute(writer http.ResponseWriter, request *http.Request, archiveID string) {
	if s == nil || s.lifecycle == nil || !s.lifecycleWriteEnabled() {
		writeJSON(writer, http.StatusForbidden, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "当前 daemon 未启用生命周期写执行；默认只读"})
		return
	}
	if pathHasCodexComponent(s.currentRoot()) {
		writeJSON(writer, http.StatusForbidden, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "恢复器拒绝真实 .codex 根目录"})
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	var input remoteRestoreRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "远端归档本地恢复执行请求不是有效 JSON")
		return
	}
	operationID := strings.TrimSpace(input.OperationID)
	if !safeRestoreOperationID(operationID) {
		writeError(writer, http.StatusBadRequest, "恢复操作 ID 无效")
		return
	}
	now := time.Now().UTC()
	s.remoteRestoreMu.Lock()
	s.pruneRemoteRestorePlansLocked(now)
	stored, exists := s.remoteRestores[operationID]
	if !exists || stored.ArchiveID != archiveID {
		s.remoteRestoreMu.Unlock()
		writeError(writer, http.StatusNotFound, "远端恢复预览不存在或已过期")
		return
	}
	if stored.WorkspaceID != s.currentWorkspace().Definition.ID {
		s.remoteRestoreMu.Unlock()
		scopeError(writer, "workspace_mismatch", "恢复预览属于其他工作区")
		return
	}
	if stored.Generation+1 != s.writeGeneration() {
		s.remoteRestoreMu.Unlock()
		scopeError(writer, "plan_stale", "源数据操作已变化，请重新预览恢复计划")
		return
	}
	if stored.Executing {
		s.remoteRestoreMu.Unlock()
		writeError(writer, http.StatusConflict, "远端恢复操作正在执行")
		return
	}
	stored.Executing = true
	plan := stored.Restore
	s.remoteRestoreMu.Unlock()
	if plan.SourceJournalPath != "" && !samePath(plan.SourcePlan.Root, s.currentRoot()) {
		s.remoteRestoreMu.Lock()
		stored.Executing = false
		s.remoteRestoreMu.Unlock()
		writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "error": "执行时当前工作区已切换，拒绝恢复到错误控制面"})
		return
	}
	if err := s.validateWorkspaceDestination(plan.TargetRoot); err != nil {
		scopeError(writer, "workspace_mismatch", err.Error())
		return
	}
	result, restoreErr := operation.ExecuteArchiveRestore(request.Context(), plan, s.lifecycle.JournalRoot, operation.RestoreExecutionOptions{ArchivePassword: input.ArchivePassword, ControlPlaneMutation: s.lifecycle.ControlPlaneMutation})
	s.remoteRestoreMu.Lock()
	delete(s.remoteRestores, operationID)
	s.remoteRestoreMu.Unlock()
	if restoreErr != nil {
		status := http.StatusInternalServerError
		if result.NeedsReview {
			status = http.StatusConflict
		}
		writeJSON(writer, status, map[string]any{"read_only": false, "source_read_only": true, "blocked": result.NeedsReview, "restore_operation_id": operationID, "archive_path": stored.ArchivePath, "error": restoreErr.Error(), "result": result})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "restore_operation_id": operationID, "archive_path": stored.ArchivePath, "result": result})
}

// githubArchiveDeleteHandler 提供远端归档删除的两阶段人工确认流程；不会删除本地归档或源资产。
func (s *Server) githubArchiveDeleteHandler(writer http.ResponseWriter, request *http.Request, archiveID string) {
	deletion := s.githubArchiveDeletion()
	if deletion == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 远端归档删除未配置")
		return
	}
	if strings.TrimSpace(archiveID) == "" {
		writeError(writer, http.StatusBadRequest, "远端归档 ID 不能为空")
		return
	}
	suffix := remoteArchivePathSuffix(request.URL.Path)
	parts := strings.Split(strings.Trim(suffix, "/"), "/")
	if len(parts) != 3 || parts[1] != "delete" {
		writeError(writer, http.StatusBadRequest, "远端归档删除路径无效")
		return
	}
	switch parts[2] {
	case "preview":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.githubArchiveDeletePreview(writer, request, archiveID)
	case "execute":
		if request.Method != http.MethodPost {
			writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
			return
		}
		s.githubArchiveDeleteExecute(writer, request, deletion, archiveID)
	default:
		writeError(writer, http.StatusBadRequest, "远端归档删除动作无效")
	}
}

func (s *Server) githubArchiveDeletePreview(writer http.ResponseWriter, request *http.Request, archiveID string) {
	catalog := s.githubArchiveCatalog()
	if catalog == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 远端归档校验未配置")
		return
	}
	preview, err := catalog.VerifyArchive(request.Context(), archiveID)
	if err != nil {
		writeError(writer, http.StatusBadGateway, "远端归档校验失败: "+err.Error())
		return
	}
	operationID, err := archive.NewGitHubArchiveID()
	if err != nil {
		writeError(writer, http.StatusInternalServerError, "生成删除操作 ID 失败: "+err.Error())
		return
	}
	now := time.Now().UTC()
	plan := &remoteDeletePlan{OperationID: operationID, ArchiveID: archiveID, Preview: preview, CreatedAt: now, ExpiresAt: now.Add(10 * time.Minute)}
	s.remoteDeletesMu.Lock()
	s.pruneRemoteDeletePlansLocked(now)
	s.remoteDeletes[operationID] = plan
	s.remoteDeletesMu.Unlock()
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only": true, "source_read_only": true, "blocked": false,
		"operation_id": operationID, "archive_id": archiveID, "expires_at": plan.ExpiresAt,
		"archive": preview, "confirmation_required": archiveID,
	})
}

func (s *Server) githubArchiveDeleteExecute(writer http.ResponseWriter, request *http.Request, deletion archive.RemoteArchiveDeletion, archiveID string) {
	request.Body = http.MaxBytesReader(writer, request.Body, 32<<10)
	var input remoteDeleteRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "远端归档删除请求不是有效 JSON")
		return
	}
	operationID := strings.TrimSpace(input.OperationID)
	if operationID == "" || strings.TrimSpace(input.ConfirmArchiveID) != archiveID {
		writeError(writer, http.StatusConflict, "删除操作 ID 或归档 ID 确认不匹配")
		return
	}
	now := time.Now().UTC()
	s.remoteDeletesMu.Lock()
	s.pruneRemoteDeletePlansLocked(now)
	plan, exists := s.remoteDeletes[operationID]
	if !exists || plan.ArchiveID != archiveID {
		s.remoteDeletesMu.Unlock()
		writeError(writer, http.StatusNotFound, "删除预览不存在或已过期")
		return
	}
	if plan.Executing {
		s.remoteDeletesMu.Unlock()
		writeError(writer, http.StatusConflict, "删除操作正在执行")
		return
	}
	plan.Executing = true
	s.remoteDeletesMu.Unlock()

	if catalog := s.githubArchiveCatalog(); catalog != nil {
		if _, verifyErr := catalog.VerifyArchive(request.Context(), archiveID); verifyErr != nil {
			s.remoteDeletesMu.Lock()
			delete(s.remoteDeletes, operationID)
			s.remoteDeletesMu.Unlock()
			writeJSON(writer, http.StatusConflict, map[string]any{"read_only": true, "source_read_only": true, "blocked": true, "operation_id": operationID, "error": "删除前远端校验失败，拒绝删除: " + verifyErr.Error()})
			return
		}
	}
	err := deletion.DeleteArchive(request.Context(), archiveID)
	s.remoteDeletesMu.Lock()
	delete(s.remoteDeletes, operationID)
	s.remoteDeletesMu.Unlock()
	if err != nil {
		writeJSON(writer, http.StatusBadGateway, map[string]any{"read_only": false, "source_read_only": true, "blocked": true, "operation_id": operationID, "error": "远端归档删除失败: " + err.Error()})
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "blocked": false, "operation_id": operationID, "archive_id": archiveID, "deleted": true})
}

// remoteArchivePathSuffix 同时解析通用归档路径和历史 GitHub 归档路径。
func remoteArchivePathSuffix(pathValue string) string {
	for _, prefix := range []string{"/api/v1/archives/", "/api/v1/github/archives/"} {
		if strings.HasPrefix(pathValue, prefix) {
			return strings.TrimPrefix(pathValue, prefix)
		}
	}
	return strings.TrimPrefix(pathValue, "/")
}

func (s *Server) pruneRemoteDeletePlansLocked(now time.Time) {
	for id, plan := range s.remoteDeletes {
		if plan == nil || now.After(plan.ExpiresAt) {
			delete(s.remoteDeletes, id)
		}
	}
}

func (s *Server) pruneRemoteDownloadPlansLocked(now time.Time) {
	for id, plan := range s.remoteDownloads {
		if plan == nil || now.After(plan.ExpiresAt) {
			delete(s.remoteDownloads, id)
		}
	}
}

func (s *Server) pruneRemoteRestorePlansLocked(now time.Time) {
	for id, plan := range s.remoteRestores {
		if plan == nil {
			delete(s.remoteRestores, id)
			continue
		}
		if !plan.Executing && now.After(plan.ExpiresAt) {
			// 过期计划没有 restore journal 绑定，staging 不再具备续接价值。
			_ = os.RemoveAll(plan.StagingDestination)
			delete(s.remoteRestores, id)
		}
	}
}

func (s *Server) remoteRestoreStagingRoot(operationID string) (string, error) {
	if s == nil || s.lifecycle == nil || strings.TrimSpace(s.lifecycle.ArchiveRoot) == "" {
		return "", fmt.Errorf("未配置独立 ArchiveRoot")
	}
	if !safeRestoreOperationID(operationID) {
		return "", fmt.Errorf("远端恢复操作 ID 无效")
	}
	root, err := filepath.Abs(s.lifecycle.ArchiveRoot)
	if err != nil {
		return "", fmt.Errorf("解析 ArchiveRoot 失败: %w", err)
	}
	root = filepath.Clean(root)
	if pathHasCodexComponent(root) {
		return "", fmt.Errorf("ArchiveRoot 不能位于 .codex 路径")
	}
	if current := s.currentRoot(); strings.TrimSpace(current) != "" {
		current, currentErr := filepath.Abs(current)
		if currentErr == nil && pathsOverlap(root, current) {
			return "", fmt.Errorf("ArchiveRoot 不能与当前扫描根重叠")
		}
	}
	if err := ensureExistingParentsAreSafe(filepath.Dir(root), root); err != nil {
		return "", err
	}
	staging := filepath.Join(root, ".remote-restore-staging", operationID)
	if !pathWithinOrEqual(root, staging) || pathHasCodexComponent(staging) {
		return "", fmt.Errorf("远端恢复 staging 路径不安全")
	}
	if info, statErr := os.Lstat(staging); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("远端恢复 staging 已存在且不是普通目录")
		}
		return "", fmt.Errorf("远端恢复 staging 已存在: %s", staging)
	} else if !os.IsNotExist(statErr) {
		return "", fmt.Errorf("检查远端恢复 staging 失败: %w", statErr)
	}
	return staging, nil
}

func (s *Server) validateRemoteRecoveryDestination(value, archiveID string) (string, error) {
	if s == nil || s.lifecycle == nil || strings.TrimSpace(s.lifecycle.RemoteRecoveryRoot) == "" {
		return "", fmt.Errorf("未配置独立的远端归档恢复目录")
	}
	if strings.TrimSpace(value) == "" || strings.TrimSpace(archiveID) == "" {
		return "", fmt.Errorf("恢复目录和归档 ID 不能为空")
	}
	destination, err := filepath.Abs(value)
	if err != nil {
		return "", fmt.Errorf("解析恢复目录失败: %w", err)
	}
	recoveryRoot, err := filepath.Abs(s.lifecycle.RemoteRecoveryRoot)
	if err != nil {
		return "", fmt.Errorf("解析恢复根目录失败: %w", err)
	}
	if !pathWithinOrEqual(recoveryRoot, destination) {
		return "", fmt.Errorf("恢复目录必须位于配置的独立恢复根目录内")
	}
	root := s.currentRoot()
	if strings.TrimSpace(root) != "" {
		root, rootErr := filepath.Abs(root)
		if rootErr == nil && pathsOverlap(root, destination) {
			return "", fmt.Errorf("恢复目录不能与源扫描根重叠")
		}
	}
	if pathHasCodexComponent(destination) {
		return "", fmt.Errorf("恢复目录不能位于 .codex 路径")
	}
	if err := ensureExistingParentsAreSafe(recoveryRoot, destination); err != nil {
		return "", err
	}
	final := filepath.Join(destination, archiveID)
	if info, statErr := os.Lstat(final); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return "", fmt.Errorf("恢复目标已存在且不是普通目录")
		}
		return "", fmt.Errorf("恢复目标已存在: %s", final)
	} else if !os.IsNotExist(statErr) {
		return "", fmt.Errorf("检查恢复目标失败: %w", statErr)
	}
	return destination, nil
}

func ensureExistingParentsAreSafe(root, destination string) error {
	current := filepath.Clean(root)
	relative, err := filepath.Rel(current, filepath.Clean(destination))
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) || filepath.IsAbs(relative) {
		return fmt.Errorf("恢复目录越出恢复根")
	}
	if info, statErr := os.Lstat(current); statErr == nil && (info.Mode()&os.ModeSymlink != 0 || !info.IsDir()) {
		return fmt.Errorf("恢复根不是普通目录")
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return fmt.Errorf("检查恢复根失败: %w", statErr)
	}
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		if part == "." || part == "" {
			continue
		}
		current = filepath.Join(current, part)
		info, statErr := os.Lstat(current)
		if os.IsNotExist(statErr) {
			continue
		}
		if statErr != nil {
			return fmt.Errorf("检查恢复目录失败: %w", statErr)
		}
		if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
			return fmt.Errorf("恢复目录包含符号链接或非目录")
		}
	}
	return nil
}

func pathWithinOrEqual(root, candidate string) bool {
	root = filepath.Clean(root)
	candidate = filepath.Clean(candidate)
	if root == candidate {
		return true
	}
	return pathWithin(root, candidate)
}

func (s *Server) githubArchiveRecovery() archive.RemoteArchiveRecovery {
	if s.githubSettings != nil && s.githubSettings.editable {
		if s.githubSettings.provider == nil {
			return nil
		}
		return s.githubSettings.provider
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	if recovery, ok := s.lifecycle.RemoteArchive.(archive.RemoteArchiveRecovery); ok {
		return recovery
	}
	if recovery, ok := s.lifecycle.RemoteArchiveCatalog.(archive.RemoteArchiveRecovery); ok {
		return recovery
	}
	return nil
}

// remoteArchiveInfo 返回当前注入 provider 的公开身份；没有 provider 时返回 false。
func (s *Server) remoteArchiveInfo() (archive.RemoteArchiveProviderInfo, bool) {
	if s == nil {
		return archive.RemoteArchiveProviderInfo{}, false
	}
	var candidate any = s.remoteArchiveProvider()
	if candidate == nil {
		candidate = s.githubArchiveCatalog()
	}
	describer, ok := candidate.(archive.RemoteArchiveDescriber)
	if !ok {
		if candidate == nil {
			return archive.RemoteArchiveProviderInfo{}, false
		}
		return archive.RemoteArchiveProviderInfo{
			ID: "custom", Name: "自定义远端", TargetRequired: false,
			SupportsListing:  s.githubArchiveCatalog() != nil,
			SupportsRecovery: s.githubArchiveRecovery() != nil,
			SupportsDelete:   s.githubArchiveDeletion() != nil,
		}, true
	}
	info := describer.ProviderInfo()
	if strings.TrimSpace(info.ID) == "" {
		info.ID = "custom"
	}
	if strings.TrimSpace(info.Name) == "" {
		info.Name = info.ID
	}
	return info, true
}

func (s *Server) githubArchiveDeletion() archive.RemoteArchiveDeletion {
	if s.githubSettings != nil && s.githubSettings.editable {
		if s.githubSettings.provider == nil {
			return nil
		}
		return s.githubSettings.provider
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	if deletion, ok := s.lifecycle.RemoteArchive.(archive.RemoteArchiveDeletion); ok {
		return deletion
	}
	return nil
}

func (s *Server) githubArchiveCatalog() archive.RemoteArchiveCatalog {
	if s.githubSettings != nil && s.githubSettings.editable {
		if s.githubSettings.provider == nil {
			return nil
		}
		return s.githubSettings.provider
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	if s.lifecycle.RemoteArchiveCatalog != nil {
		return s.lifecycle.RemoteArchiveCatalog
	}
	if catalog, ok := s.lifecycle.RemoteArchive.(archive.RemoteArchiveCatalog); ok {
		return catalog
	}
	return nil
}

func (s *Server) githubArchiveSelector() archive.GitHubArchiveSelector {
	if s.githubSettings != nil && s.githubSettings.editable {
		if s.githubSettings.provider == nil {
			return nil
		}
		return s.githubSettings.provider
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	if selector, ok := s.lifecycle.RemoteArchive.(archive.GitHubArchiveSelector); ok {
		return selector
	}
	if selector, ok := s.lifecycle.RemoteArchiveCatalog.(archive.GitHubArchiveSelector); ok {
		return selector
	}
	return nil
}

type githubArchiveTargetRequest struct {
	Owner      string `json:"owner"`
	Repository string `json:"repository"`
}

// githubArchiveTargetHandler 管理当前 GitHub 归档目标；只改变本地配置，不删除远端内容。
func (s *Server) githubArchiveTargetHandler(writer http.ResponseWriter, request *http.Request) {
	selector := s.githubArchiveSelector()
	if selector == nil {
		writeError(writer, http.StatusServiceUnavailable, "GitHub 归档目标管理未配置")
		return
	}
	switch request.Method {
	case http.MethodGet:
		target, configured, err := selector.SelectedArchiveRepository(request.Context())
		if err != nil {
			writeError(writer, http.StatusInternalServerError, "读取 GitHub 归档目标失败: "+err.Error())
			return
		}
		// 保存的选择只有身份，不等于实时可见性；不把 bool 零值伪报为公开仓库。
		repository := map[string]any{"owner": target.Owner, "name": target.Name, "full_name": target.FullName}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "configured": configured, "repository": repository, "visibility_verified": false})

	case http.MethodPut:
		request.Body = http.MaxBytesReader(writer, request.Body, 16<<10)
		var input githubArchiveTargetRequest
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			writeError(writer, http.StatusBadRequest, "GitHub 归档目标请求不是有效 JSON")
			return
		}
		if catalog := s.githubRepositoryCatalog(); catalog != nil {
			repositories, listErr := catalog.ListRepositories(request.Context())
			if listErr != nil {
				writeError(writer, http.StatusBadGateway, "校验 GitHub 归档仓库失败: "+listErr.Error())
				return
			}
			found := false
			private := false
			for _, repository := range repositories {
				if repository.Owner == strings.TrimSpace(input.Owner) && repository.Name == strings.TrimSpace(input.Repository) {
					found = true
					private = repository.Private
					break
				}
			}
			if !found {
				writeError(writer, http.StatusNotFound, "GitHub 账户中不存在指定仓库")
				return
			}
			if !private {
				writeError(writer, http.StatusConflict, "归档目标必须是私有 GitHub 仓库")
				return
			}
		}
		target, err := selector.SelectArchiveRepository(request.Context(), input.Owner, input.Repository)
		if err != nil {
			writeError(writer, http.StatusBadRequest, "选择 GitHub 归档仓库失败: "+err.Error())
			return
		}
		if s.githubRepositoryCatalog() != nil {
			target.Private = true
		}
		s.invalidateRemotePreviews()
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "configured": true, "repository": target})
	case http.MethodDelete:
		if err := selector.ClearArchiveRepository(request.Context()); err != nil {
			writeError(writer, http.StatusInternalServerError, "清除 GitHub 归档目标失败: "+err.Error())
			return
		}
		s.invalidateRemotePreviews()
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "source_read_only": true, "configured": false, "cleared": true})
	default:
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET、PUT 或 DELETE")
	}
}

type githubRepositoryCreateRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
}

// githubRepositoriesHandler 列出或创建用户自己的 GitHub 仓库；源 .codex 和本地归档不受该请求修改。
func (s *Server) githubRepositoriesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet && request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET 或 POST")
		return
	}
	catalog := s.githubRepositoryCatalog()
	if catalog == nil {
		if request.Method == http.MethodPost {
			writeError(writer, http.StatusServiceUnavailable, "GitHub 仓库管理未配置")
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "configured": false, "repositories": []archive.GitHubRepositorySummary{}})
		return
	}
	if auth := s.githubAuthService(); auth != nil {
		available, credentialErr := auth.CredentialAvailable(request.Context())
		if credentialErr != nil {
			writeError(writer, http.StatusInternalServerError, "读取 GitHub 凭证状态失败: "+credentialErr.Error())
			return
		}
		if !available {
			if request.Method == http.MethodPost {
				writeError(writer, http.StatusConflict, "请先完成 GitHub 设备绑定")
				return
			}
			writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "configured": true, "credential_available": false, "repositories": []archive.GitHubRepositorySummary{}})
			return
		}
	}
	switch request.Method {
	case http.MethodGet:
		items, err := catalog.ListRepositories(request.Context())
		if err != nil {
			writeError(writer, http.StatusBadGateway, "读取 GitHub 仓库失败: "+err.Error())
			return
		}
		writeJSON(writer, http.StatusOK, map[string]any{"read_only": true, "source_read_only": true, "configured": true, "repositories": items})
	case http.MethodPost:
		request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
		var input githubRepositoryCreateRequest
		if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
			writeError(writer, http.StatusBadRequest, "仓库创建请求不是有效 JSON")
			return
		}
		item, err := catalog.CreatePrivateRepository(request.Context(), input.Name, input.Description)
		if err != nil {
			writeError(writer, http.StatusBadGateway, "创建 GitHub 私有仓库失败: "+err.Error())
			return
		}
		writeJSON(writer, http.StatusCreated, map[string]any{"read_only": false, "source_read_only": true, "created": true, "repository": item})
	}
}

func (s *Server) githubRepositoryCatalog() archive.GitHubRepositoryCatalog {
	if s.githubSettings != nil && s.githubSettings.editable {
		return s.githubSettings.repositories
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	return s.lifecycle.GitHubRepositories
}
