// 中文说明：同端口推送轻量失效通知；断线后读取快照，不向慢连接等待，也不传送会话正文。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"
)

type viewEvent struct {
	Type        string `json:"type"`
	WorkspaceID string `json:"workspace_id,omitempty"`
	Epoch       string `json:"server_epoch"`
	Revision    uint64 `json:"revision"`
}

type viewSubscription struct {
	workspace string
	events    chan viewEvent
	stop      context.CancelFunc
}

type viewConnection struct{ cancel context.CancelFunc }

type viewHub struct {
	connections         map[*viewConnection]struct{}
	mu                  sync.Mutex
	epoch               string
	revision            uint64
	closed              bool
	annotationRevisions map[string]uint64
	clients             map[*viewSubscription]struct{}
}

func newViewHub() *viewHub {
	return &viewHub{epoch: randomHex(16), clients: map[*viewSubscription]struct{}{}, connections: map[*viewConnection]struct{}{}, annotationRevisions: map[string]uint64{}}
}

func (h *viewHub) annotationRevision(workspace string) uint64 {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.annotationRevisions[workspace]
}

func (h *viewHub) state() (string, uint64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.epoch, h.revision
}

func (h *viewHub) subscribe(workspace string, cancel context.CancelFunc) *viewSubscription {
	h.mu.Lock()
	defer h.mu.Unlock()
	sub := &viewSubscription{workspace: workspace, events: make(chan viewEvent, 64), stop: cancel}
	if h.closed {
		cancel()
		return sub
	}
	h.clients[sub] = struct{}{}
	sub.events <- viewEvent{Type: "ready", WorkspaceID: workspace, Epoch: h.epoch, Revision: h.revision}
	return sub
}

func (h *viewHub) publish(workspace, kind string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.revision++
	if kind == "annotations_changed" {
		h.annotationRevisions[workspace]++
	}
	event := viewEvent{Type: kind, WorkspaceID: workspace, Epoch: h.epoch, Revision: h.revision}
	for sub := range h.clients {
		if workspace != "" && workspace != sub.workspace {
			continue
		}
		select {
		case sub.events <- event:
		default:
			sub.stop()
			delete(h.clients, sub)
		}
	}
}

// track 也记录尚未发送认证首帧的连接，退出时不能留下被劫持的 socket。
func (h *viewHub) track(cancel context.CancelFunc) func() {
	h.mu.Lock()
	connection := &viewConnection{cancel: cancel}
	if h.closed {
		cancel()
	} else {
		h.connections[connection] = struct{}{}
	}
	h.mu.Unlock()
	return func() { h.mu.Lock(); delete(h.connections, connection); h.mu.Unlock(); cancel() }
}

func (h *viewHub) close() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.closed = true
	for connection := range h.connections {
		connection.cancel()
		delete(h.connections, connection)
	}
	for sub := range h.clients {
		sub.stop()
		delete(h.clients, sub)
	}
}

func (s *Server) viewStateHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	epoch, revision := s.views.state()
	workspace := s.currentWorkspace().Definition
	s.writeMu.Lock()
	var active *writeOperation
	if s.activeWrite != nil {
		copy := *s.activeWrite
		active = &copy
	}
	generation := s.writeGenerations[workspace.Root]
	s.writeMu.Unlock()
	s.executionMu.Lock()
	tasks := make([]map[string]any, 0)
	recovery := s.sourceRecoveryRequiredLocked(r.Context())
	for _, task := range s.executionTasks {
		if task.SourceRoot == workspace.Root {
			tasks = append(tasks, map[string]any{"id": task.ID, "workspace_id": workspace.ID, "state": task.State, "completed": task.Completed, "updated_at": task.UpdatedAt})

		}
	}
	s.executionMu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"workspace_id": workspace.ID, "server_epoch": epoch, "revision": revision,
		"running_version": s.version, "write_generation": generation, "annotation_revision": s.views.annotationRevision(workspace.ID), "active_operation": active, "tasks": tasks, "recovery_required": recovery})
}

// eventsHandler 只为此端点在首帧认证；其他 API 继续使用现有 Bearer 中间件。
func (s *Server) eventsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		writeError(w, http.StatusMethodNotAllowed, "只支持 GET")
		return
	}
	origin, err := url.Parse(r.Header.Get("Origin"))
	scheme := "http"
	if r.TLS != nil {
		scheme = "https"
	}
	if err != nil || !strings.EqualFold(origin.Host, r.Host) || origin.Scheme != scheme || origin.User != nil {
		writeError(w, http.StatusForbidden, "通知连接仅允许同源页面")
		return
	}
	conn, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer conn.CloseNow()
	conn.SetReadLimit(8192)
	ctx, cancel := context.WithCancel(context.Background())
	defer s.views.track(cancel)()
	authCtx, authCancel := context.WithTimeout(ctx, 5*time.Second)
	_, data, err := conn.Read(authCtx)
	authCancel()
	var auth struct {
		Token       string `json:"token"`
		WorkspaceID string `json:"workspace_id"`
	}
	if err != nil || json.Unmarshal(data, &auth) != nil || auth.WorkspaceID == "" {
		_ = conn.Close(websocket.StatusPolicyViolation, "认证信息无效")
		return
	}
	valid := func() bool {
		if s.authManager == nil {
			return true
		}
		_, err := s.authManager.Authenticate(auth.Token)
		return err == nil
	}
	if !valid() {
		_ = conn.Close(websocket.StatusPolicyViolation, "会话已失效")
		return
	}
	_, release, err := s.acquireWorkspace(r.Context(), auth.WorkspaceID)
	if err != nil {
		_ = conn.Close(websocket.StatusPolicyViolation, "工作区不可用")
		return
	}
	release() // 订阅不使用数据库，不能用长连接阻止移除工作区。
	sub := s.views.subscribe(auth.WorkspaceID, cancel)
	defer func() { s.views.mu.Lock(); delete(s.views.clients, sub); s.views.mu.Unlock() }()
	// 持续读取控制帧，使 Ping、客户端关闭和后台退出都能及时结束连接。
	readCtx := conn.CloseRead(ctx)
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-readCtx.Done():
			return
		case event := <-sub.events:
			if !valid() {
				_ = conn.Close(websocket.StatusPolicyViolation, "会话已失效")
				return
			}
			payload, _ := json.Marshal(event)
			writeCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Write(writeCtx, websocket.MessageText, payload)
			stop()
			if err != nil {
				return
			}
		case <-ticker.C:
			if !valid() {
				_ = conn.Close(websocket.StatusPolicyViolation, "会话已失效")
				return
			}
			pingCtx, stop := context.WithTimeout(ctx, 5*time.Second)
			err := conn.Ping(pingCtx)
			stop()
			if err != nil {
				return
			}
		}
	}
}
