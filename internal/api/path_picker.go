// 中文说明：只允许本机同源页面显式打开系统选择窗口；结果仅填表，不保存设置或执行文件操作。
package api

import (
	"context"
	"encoding/json"
	"io"
	"mime"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"codex-chronicle.local/internal/pathpicker"
)

func (s *Server) SetPathPicker(choose pathpicker.ChooseFunc) { s.pathPicker = choose }

func localPickerRequest(request *http.Request) bool {
	peer, _, err := net.SplitHostPort(request.RemoteAddr)
	if err != nil || net.ParseIP(peer) == nil || !net.ParseIP(peer).IsLoopback() {
		return false
	}
	host := request.Host
	if parsed, _, err := net.SplitHostPort(host); err == nil {
		host = parsed
	}
	host = strings.Trim(host, "[]")
	ip := net.ParseIP(host)
	return (strings.EqualFold(host, "localhost") || ip != nil && ip.IsLoopback()) && request.Header.Get("Forwarded") == "" && request.Header.Get("X-Forwarded-For") == ""
}

func (s *Server) pathPickerHandler(writer http.ResponseWriter, request *http.Request) {
	writer.Header().Set("Cache-Control", "no-store")
	local := localPickerRequest(request)
	if request.Method == http.MethodGet {
		reason := "当前服务没有系统选择窗口，可继续手动输入路径"
		if !local {
			reason = "请在运行应用的设备上选择，或手动输入服务设备的路径"
		}
		if local && s.pathPicker != nil {
			reason = ""
		}
		writeJSON(writer, http.StatusOK, map[string]any{"available": local && s.pathPicker != nil, "platform": runtime.GOOS, "reason": reason})
		return
	}
	if request.Method != http.MethodPost {
		writeError(writer, http.StatusMethodNotAllowed, "只支持 GET 和 POST")
		return
	}
	origin, err := url.Parse(request.Header.Get("Origin"))
	scheme := "http"
	if request.TLS != nil {
		scheme = "https"
	}
	if !local || err != nil || origin.User != nil || origin.Scheme != scheme || !strings.EqualFold(origin.Host, request.Host) || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
		writeError(writer, http.StatusForbidden, "系统选择窗口只允许本机同源页面打开")
		return
	}
	mediaType, _, err := mime.ParseMediaType(request.Header.Get("Content-Type"))
	if err != nil || mediaType != "application/json" {
		writeError(writer, http.StatusUnsupportedMediaType, "请选择有效的路径请求")
		return
	}
	var input struct {
		pathpicker.Options
		AppendName string `json:"append_name,omitempty"`
		Location   string `json:"location,omitempty"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(writer, request.Body, 65536))
	decoder.DisallowUnknownFields()
	if decoder.Decode(&input) != nil || decoder.Decode(new(any)) != io.EOF || input.Location != "" && input.Location != "remote-recovery" || input.AppendName != "" && (input.Kind != "directory" || input.AppendName == "." || input.AppendName == ".." || len(input.AppendName) > 255 || strings.ContainsAny(input.AppendName, "/\\\x00")) {
		writeError(writer, http.StatusBadRequest, "路径选择参数无效")
		return
	}
	if input.Location == "remote-recovery" {
		if input.Kind != "directory" || s.lifecycle == nil || s.lifecycle.RemoteRecoveryRoot == "" {
			writeError(writer, http.StatusConflict, "尚未配置应用恢复目录，请先配置后重试")
			return
		}
		if input.InitialPath == "" {
			input.InitialPath = s.lifecycle.RemoteRecoveryRoot
		}
	}
	options, err := pathpicker.Normalize(input.Options)
	if err != nil {
		writeError(writer, http.StatusBadRequest, err.Error())
		return
	}
	if s.pathPicker == nil {
		writeError(writer, http.StatusNotImplemented, "当前服务没有系统选择窗口，可继续手动输入路径")
		return
	}
	if !s.pathPickerMu.TryLock() {
		writeError(writer, http.StatusConflict, "已有选择窗口，请先完成或取消")
		return
	}
	defer s.pathPickerMu.Unlock()
	ctx, cancel := context.WithTimeout(request.Context(), 10*time.Minute)
	defer cancel()
	s.drainMu.Lock()
	if s.draining {
		s.drainMu.Unlock()
		writeError(writer, http.StatusServiceUnavailable, "后台正在退出，请稍后重新选择")
		return
	}
	s.pathPickerCancel = cancel
	s.updateLastActivity = time.Now()
	s.drainMu.Unlock()
	defer func() {
		s.drainMu.Lock()
		s.pathPickerCancel = nil
		s.updateLastActivity = time.Now()
		s.drainMu.Unlock()
	}()
	result, err := s.pathPicker(ctx, options)
	if err == nil {
		result, err = pathpicker.ValidateResult(options, result)
	}
	if err != nil {
		if ctx.Err() != nil {
			if request.Context().Err() == nil {
				if ctx.Err() == context.DeadlineExceeded {
					writeError(writer, http.StatusRequestTimeout, "选择窗口已超时，请重试或手动输入路径")
				} else {
					writeJSON(writer, http.StatusOK, pathpicker.Result{Cancelled: true})
				}
			}
			return
		}
		writeError(writer, http.StatusServiceUnavailable, err.Error())
		return
	}
	if !result.Cancelled && input.AppendName != "" {
		result.Path = filepath.Join(result.Path, input.AppendName)
	}
	if !result.Cancelled && input.Location == "remote-recovery" {
		root, rootErr := filepath.Abs(s.lifecycle.RemoteRecoveryRoot)
		if rootErr != nil {
			writeError(writer, http.StatusBadRequest, "应用恢复目录无效")
			return
		}
		// 首次使用时可选择恢复根的现存父目录；这里只回填位置，不提前创建目录。
		if _, statErr := os.Stat(root); os.IsNotExist(statErr) && samePath(result.Path, filepath.Dir(root)) {
			result.Path = root
		}
		if _, err := s.validateRemoteRecoveryDestination(result.Path, "picker-"+randomHex(8)); err != nil {
			writeError(writer, http.StatusBadRequest, "请选择应用恢复目录或其中的文件夹")
			return
		}
	}
	writeJSON(writer, http.StatusOK, result)
}
