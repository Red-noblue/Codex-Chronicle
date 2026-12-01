// 中文说明：按资源拆分 API handler；保持原有路由、状态码和 JSON 契约不变。
package api

import (
	"codex-chronicle.local/internal/platform"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
)

func (s *Server) platformCapabilitiesHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only":        true,
		"source_read_only": true,
		"platform":         platform.DetectCapabilities(),
	})
}

func (s *Server) trashDetectionHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodGet {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	settings, err := s.loadTrashSettings(request.Context())
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"read_only": true, "error": err.Error()})
		return
	}
	defaultTrash := platform.DetectSystemTrash()
	trash := defaultTrash
	trash.DefaultPath = defaultTrash.CandidatePath
	if settings.CustomPath != "" {
		trash = platform.DetectTrashAtPath(defaultTrash.OS, defaultTrash.Architecture, settings.CustomPath)
		trash.DefaultPath = defaultTrash.CandidatePath
		trash.Configured = true
	}
	writeJSON(writer, http.StatusOK, map[string]any{
		"read_only":     true,
		"trash":         trash,
		"default_trash": defaultTrash,
		"settings":      settings,
		"settings_path": s.trashSettings.Path(),
	})
}

type trashSettingsRequest struct {
	CustomPath string `json:"custom_path"`
}

func (s *Server) trashSettingsHandler(writer http.ResponseWriter, request *http.Request) {
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 POST")
		return
	}
	s.trashProbeMu.Lock()
	defer s.trashProbeMu.Unlock()
	if s.trashSettingsErr != nil || s.trashSettings == nil {
		errorMessage := "回收站设置存储不可用"
		if s.trashSettingsErr != nil {
			errorMessage = s.trashSettingsErr.Error()
		}
		writeJSON(writer, http.StatusServiceUnavailable, map[string]any{"read_only": true, "blocked": true, "error": errorMessage})
		return
	}
	request.Body = http.MaxBytesReader(writer, request.Body, 64<<10)
	var input trashSettingsRequest
	if err := json.NewDecoder(request.Body).Decode(&input); err != nil {
		writeError(writer, http.StatusBadRequest, "回收站设置不是有效 JSON")
		return
	}
	if len(input.CustomPath) > 32<<10 {
		writeError(writer, http.StatusBadRequest, "回收站路径过长")
		return
	}
	workspace := s.currentWorkspace()
	if strings.TrimSpace(input.CustomPath) != "" {
		if !filepath.IsAbs(strings.TrimSpace(input.CustomPath)) {
			writeError(writer, http.StatusBadRequest, "回收站路径必须是绝对路径")
			return
		}
		customPath, err := filepath.Abs(strings.TrimSpace(input.CustomPath))
		if err != nil {
			writeError(writer, http.StatusBadRequest, "解析回收站路径失败: "+err.Error())
			return
		}
		if strings.TrimSpace(workspace.Definition.Root) != "" && pathsOverlap(workspace.Definition.Root, customPath) {
			writeError(writer, http.StatusBadRequest, "回收站路径不能与当前工作区源目录重叠")
			return
		}
		if err := s.validateTrashPathAgainstLifecycle(customPath, workspace.Definition.Root); err != nil {
			writeError(writer, http.StatusBadRequest, err.Error())
			return
		}
	}
	settings := platform.TrashSettings{Version: 1, CustomPath: input.CustomPath}
	if err := s.trashSettings.Save(request.Context(), settings); err != nil {
		writeJSON(writer, http.StatusBadRequest, map[string]any{"read_only": true, "blocked": true, "error": err.Error()})
		return
	}
	settings, err := s.loadTrashSettings(request.Context())
	if err != nil {
		writeJSON(writer, http.StatusInternalServerError, map[string]any{"read_only": false, "error": err.Error()})
		return
	}
	defaultTrash := platform.DetectSystemTrash()
	trash := defaultTrash
	trash.DefaultPath = defaultTrash.CandidatePath
	if settings.CustomPath != "" {
		trash = platform.DetectTrashAtPath(defaultTrash.OS, defaultTrash.Architecture, settings.CustomPath)
		trash.DefaultPath = defaultTrash.CandidatePath
		trash.Configured = true
	}
	writeJSON(writer, http.StatusOK, map[string]any{"read_only": false, "trash": trash, "default_trash": defaultTrash, "settings": settings})
}

func (s *Server) loadTrashSettings(ctx context.Context) (platform.TrashSettings, error) {
	if s.trashSettingsErr != nil {
		return platform.TrashSettings{}, s.trashSettingsErr
	}
	if s.trashSettings == nil {
		return platform.TrashSettings{}, fmt.Errorf("回收站设置存储不可用")
	}
	return s.trashSettings.Load(ctx)
}

func (s *Server) systemTrashProvider(ctx context.Context, sourceRoot string) (platform.TrashProvider, error) {
	settings, err := s.loadTrashSettings(ctx)
	if err != nil {
		return nil, err
	}
	defaultTrash := platform.DetectSystemTrash()
	if settings.CustomPath == "" {
		if err := s.validateTrashPathAgainstLifecycle(defaultTrash.CandidatePath, sourceRoot); err != nil {
			return nil, err
		}
		return platform.NewNativeSystemTrash()
	}
	detection := platform.DetectTrashAtPath(defaultTrash.OS, defaultTrash.Architecture, settings.CustomPath)
	if !detection.Supported {
		return nil, fmt.Errorf("配置的回收站路径不可用: %s", detection.Reason)
	}
	if err := s.validateTrashPathAgainstLifecycle(settings.CustomPath, sourceRoot); err != nil {
		return nil, err
	}
	return platform.NewFilesystemTrash(settings.CustomPath, detection.OS)
}

func (s *Server) validateConfiguredSystemTrash(ctx context.Context, sourceRoot string) error {
	settings, err := s.loadTrashSettings(ctx)
	if err != nil {
		return err
	}
	defaultTrash := platform.DetectSystemTrash()
	if settings.CustomPath == "" {
		return s.validateTrashPathAgainstLifecycle(defaultTrash.CandidatePath, sourceRoot)
	}
	if err := s.validateTrashPathAgainstLifecycle(settings.CustomPath, sourceRoot); err != nil {
		return err
	}
	detection := platform.DetectTrashAtPath(defaultTrash.OS, defaultTrash.Architecture, settings.CustomPath)
	if !detection.Supported {
		return fmt.Errorf("配置的回收站路径不可用: %s", detection.Reason)
	}
	return nil
}

func (s *Server) validateTrashPathAgainstLifecycle(path, sourceRoot string) error {
	if strings.TrimSpace(path) == "" {
		return fmt.Errorf("系统回收站候选路径为空")
	}
	if strings.TrimSpace(sourceRoot) != "" && pathsOverlap(sourceRoot, path) {
		return fmt.Errorf("系统回收站路径与源目录重叠")
	}
	if s == nil || s.lifecycle == nil {
		return nil
	}
	for _, destination := range []struct {
		label string
		path  string
	}{
		{label: "ArchiveRoot", path: s.lifecycle.ArchiveRoot},
		{label: "JournalRoot", path: s.lifecycle.JournalRoot},
		{label: "TrashRoot", path: s.lifecycle.TrashRoot},
		{label: "RemoteRecoveryRoot", path: s.lifecycle.RemoteRecoveryRoot},
	} {
		if strings.TrimSpace(destination.path) != "" && pathsOverlap(destination.path, path) {
			return fmt.Errorf("系统回收站路径不能与 %s 重叠", destination.label)
		}
	}
	return nil
}

// githubAuthStartHandler 开始 GitHub 设备授权；返回的会话不含 device_code 和 access_token。
