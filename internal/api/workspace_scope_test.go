// 中文说明：以两个含相同会话 ID 的合成工作区验证页面隔离、写入互斥、幂等重试及通知连接退出。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"codex-chronicle.local/internal/auth"
	"codex-chronicle.local/internal/compat"
	"codex-chronicle.local/internal/platform"
	"codex-chronicle.local/internal/store"
	updatepkg "codex-chronicle.local/internal/update"
	"codex-chronicle.local/internal/workspace"
	"github.com/coder/websocket"
)

// workspaceTestHandler 表示支持新作用域的测试客户端；测试旧客户端时直接使用 Server.Handler。
func (s *Server) testWorkspaceHandler() http.Handler { return workspaceTestHandler(s) }

func workspaceTestHandler(server *Server) http.Handler {
	handler := server.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r = r.Clone(r.Context())
		if r.Header.Get(workspaceHeader) == "" {
			r.Header.Set(workspaceHeader, server.currentWorkspace().Definition.ID)
		}
		handler.ServeHTTP(w, r)
	})
}

func workspaceClient(server *Server, id string) http.Handler {
	handler := server.Handler()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r.Header.Set(workspaceHeader, id)
		handler.ServeHTTP(w, r)
	})
}

func twoWorkspaces(t *testing.T) (*Server, string, string, []string, string) {
	t.Helper()
	server, ids := executionFixture(t, 2)
	if err := server.configureWorkspaceStore(t.Context(), filepath.Join(t.TempDir(), "workspaces.json")); err != nil {
		t.Fatal(err)
	}
	first := server.currentWorkspace().Definition.ID
	if err := os.WriteFile(filepath.Join(server.currentRoot(), "session_index.jsonl"), []byte("{\"id\":\"execution-00\"}\n{\"id\":\"execution-01\"}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "execution-00.jsonl"), []byte("{\"type\":\"session_meta\",\"payload\":{\"id\":\"execution-00\"}}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	second, err := server.addWorkspace(t.Context(), workspace.Definition{Root: root})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { server.Close(); server.CloseWorkspaceStores() })
	return server, first, second.ID, ids, root
}

func TestWorkspaceScopedPagesAndLegacyWriteRejection(t *testing.T) {
	server, first, second, ids, _ := twoWorkspaces(t)
	if _, err := server.selectWorkspace(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{first, second} {
		response := apiJSON(t, workspaceClient(server, id), http.MethodGet, "/api/v1/conversations/"+ids[0]+"?graph=none", "")
		if response.Code != 200 || response.Header().Get(workspaceHeader) != id {
			t.Fatalf("页面未固定工作区 %s: %s", id, response.Body.String())
		}
	}
	for _, path := range []string{"/api/v1/operations/executions", "/api/v1/operations/executions/", "/api/v1/operations/batch/execute", "/api/v1/archives/local/restore/execute/", "/api/v1/archive-center/backup-example/execute/"} {
		raw := httptest.NewRecorder()
		server.Handler().ServeHTTP(raw, httptest.NewRequest(http.MethodPost, path, strings.NewReader("{}")))
		if raw.Code != 409 || !strings.Contains(raw.Body.String(), "workspace_required") {
			t.Fatalf("旧客户端危险写入未拒绝 %s: %s", path, raw.Body.String())
		}
	}
	bad := apiJSON(t, workspaceClient(server, "missing"), http.MethodGet, "/api/v1/inventory", "")
	if bad.Code != 409 || !strings.Contains(bad.Body.String(), "workspace_unavailable") {
		t.Fatalf("未知工作区发生回退: %s", bad.Body.String())
	}
}

func TestWorkspaceConcurrentRemovalRestoreAndReplay(t *testing.T) {
	server, first, second, ids, otherRoot := twoWorkspaces(t)
	directory, err := platform.NewDirectoryTrash(server.lifecycle.TrashRoot)
	if err != nil {
		t.Fatal(err)
	}
	trash := &controlledTrash{TrashProvider: directory, entered: make(chan struct{}), release: make(chan struct{})}
	server.lifecycle.TrashProvider = trash
	mutation, err := compat.NewSyntheticSQLiteMutation(filepath.Join(server.lifecycle.JournalRoot, "snapshots"))
	if err != nil {
		t.Fatal(err)
	}
	server.lifecycle.ControlPlaneMutation = mutation
	var released bool
	defer func() {
		if !released {
			close(trash.release)
		}
	}()
	client := workspaceClient(server, first)
	confirmation := prepareExecution(t, client, ids[:1], true)
	stale := prepareExecution(t, client, ids[1:], false)
	if confirmation.TaskID == "" || confirmation.WorkspaceID != first {
		t.Fatal("确认未分配稳定任务和工作区")
	}
	accepted := submitExecution(t, client, confirmation)
	if accepted.Code != 202 {
		t.Fatal(accepted.Body.String())
	}
	select {
	case <-trash.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("任务未进入写入")
	}
	if _, err := server.selectWorkspace(t.Context(), second); err != nil {
		t.Fatal(err)
	}
	busy := apiJSON(t, workspaceClient(server, second), http.MethodPost, "/api/v1/archives/local/restore/execute", "{}")
	if busy.Code != 409 || !strings.Contains(busy.Body.String(), "operation_busy") {
		t.Fatalf("恢复绕过统一门禁: %s", busy.Body.String())
	}
	if _, err := server.removeWorkspace(t.Context(), first); err == nil {
		t.Fatal("移除了正在执行的工作区")
	}
	wrong := apiJSON(t, workspaceClient(server, second), http.MethodGet, "/api/v1/operations/executions/"+confirmation.TaskID, "")
	if wrong.Code != 404 {
		t.Fatal("另一个源可读取任务")
	}
	if replay := submitExecution(t, client, confirmation); replay.Code != 200 {
		t.Fatalf("重复提交未返回原任务: %s", replay.Body.String())
	}
	close(trash.release)
	released = true
	finished := awaitExecution(t, client, confirmation.TaskID)
	if finished.State != "completed" || finished.Completed != 1 || finished.WorkspaceID != first {
		if len(finished.Preview.Items) > 0 && finished.Preview.Items[0].Result != nil {
			journal, _ := os.ReadFile(finished.Preview.Items[0].Result.JournalPath)
			t.Logf("journal: %s", journal)
		}
		data, _ := json.Marshal(finished)
		t.Fatalf("切换默认源干扰后台任务: %s", data)
	}
	if _, err := os.Stat(filepath.Join(otherRoot, "execution-00.jsonl")); err != nil {
		t.Fatal("删除串入另一工作区")
	}
	if response := submitExecution(t, client, stale); response.Code != 409 || !strings.Contains(response.Body.String(), "plan_stale") {
		t.Fatalf("旧确认没有失效: %s", response.Body.String())
	}
	if replay := submitExecution(t, client, confirmation); replay.Code != 200 || !strings.Contains(replay.Body.String(), confirmation.TaskID) {
		t.Fatal("终态重复提交没有返回原任务")
	}
}

func TestWorkspaceViewHubFilteringAndSlowClient(t *testing.T) {
	hub := newViewHub()
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	a := hub.subscribe("A", cancel)
	b := hub.subscribe("B", func() {})
	<-a.events
	<-b.events
	hub.publish("A", "tasks_changed")
	select {
	case event := <-a.events:
		if event.WorkspaceID != "A" {
			t.Fatal(event)
		}
	default:
		t.Fatal("缺少通知")
	}
	select {
	case <-b.events:
		t.Fatal("工作区通知串源")
	default:
	}
	for i := 0; i < 65; i++ {
		hub.publish("A", "tasks_changed")
	}
	select {
	case <-ctx.Done():
	default:
		t.Fatal("慢连接没有断开")
	}
	hub.close()
}

func TestWorkspaceWebSocketAuthenticationAndDrain(t *testing.T) {
	server, _ := executionFixture(t, 1)
	security, bootstrap, err := auth.NewManager(auth.Config{})
	if err != nil {
		t.Fatal(err)
	}
	server.SetAuthManager(security)
	bound := apiJSON(t, server.Handler(), http.MethodPost, "/api/v1/auth/bind", `{"code":"`+bootstrap.Code+`","password":"correct horse battery staple","device":"双页面测试"}`)
	var session struct {
		Session struct {
			Token string `json:"token"`
		} `json:"session"`
	}
	if bound.Code != 201 && bound.Code != 200 {
		t.Fatal(bound.Body.String())
	}
	if err := json.Unmarshal(bound.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()
	endpoint := "ws" + strings.TrimPrefix(httpServer.URL, "http") + "/api/v1/events"
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	bad, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://invalid.example"}}})
	if err == nil {
		bad.CloseNow()
		t.Fatal("错误 Origin 被允许")
	}
	invalid, _, invalidErr := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {httpServer.URL}}})
	if invalidErr != nil {
		t.Fatal(invalidErr)
	}
	if err := invalid.Write(ctx, websocket.MessageText, []byte(`{"token":"invalid","workspace_id":"`+server.currentWorkspace().Definition.ID+`"}`)); err != nil {
		t.Fatal(err)
	}
	if _, _, err := invalid.Read(ctx); err == nil {
		t.Fatal("无效令牌收到业务通知")
	}
	invalid.CloseNow()
	conn, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {httpServer.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	payload, _ := json.Marshal(map[string]string{"token": session.Session.Token, "workspace_id": server.currentWorkspace().Definition.ID})
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		t.Fatal(err)
	}
	_, payload, err = conn.Read(ctx)
	if err != nil || !strings.Contains(string(payload), "ready") {
		t.Fatalf("首帧认证失败: %s %v", payload, err)
	}
	pending, _, err := websocket.Dial(ctx, endpoint, &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {httpServer.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer pending.CloseNow()
	if err := server.Drain(ctx); err != nil {
		t.Fatalf("通知连接阻止退出: %v", err)
	}
	if _, _, err := conn.Read(ctx); err == nil {
		t.Fatal("退出没有关闭通知连接")
	}
}

// 显式运行才等待真实五分钟；不篡改时钟或把过去的时间冒充观察结果。
func TestWorkspaceRealIdleWindowWithNotifications(t *testing.T) {
	if os.Getenv("CHRONICLE_REAL_IDLE_TEST") != "1" {
		t.Skip("需要显式启用真实五分钟空闲窗口验收")
	}
	server, _ := executionFixture(t, 1)
	manager, err := updatepkg.NewManager(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	server.SetUpdateManager(manager)
	server.SetAutomaticUpdateRestart(func(context.Context, string) error { return nil })
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan struct{})
	go func() { defer close(done); server.RunAutomaticUpdates(ctx, func() bool { return true }) }()
	defer func() { cancel(); <-done }()
	httpServer := httptest.NewServer(server.Handler())
	defer httpServer.Close()
	conn, _, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(httpServer.URL, "http")+"/api/v1/events", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {httpServer.URL}}})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.CloseNow()
	payload, _ := json.Marshal(map[string]string{"workspace_id": server.currentWorkspace().Definition.ID})
	if err := conn.Write(ctx, websocket.MessageText, payload); err != nil {
		t.Fatal(err)
	}
	_, _, err = conn.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	conn.CloseRead(ctx)
	start := time.Now()
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			response, err := http.Get(httpServer.URL + "/api/v1/view-state")
			if err != nil {
				t.Fatal(err)
			}
			response.Body.Close()
			if time.Since(start) < updateIdleWindow {
				if server.automaticUpdateIdle() {
					t.Fatal("未到五分钟即判空闲")
				}
				continue
			}
			if server.automaticUpdateIdle() {
				t.Logf("真实等待 %s 后通知连接与状态轮询未阻碍空闲", time.Since(start))
				if err := server.Drain(ctx); err != nil {
					t.Fatal(err)
				}
				return
			}
			if time.Since(start) > updateIdleWindow+5*time.Second {
				t.Fatal("通知或状态轮询持续重置空闲窗口")
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}
}

func TestWorkspaceStableLegacyLinkAndStorageBoundaries(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(t.TempDir(), "archive.db")
	archive, err := store.Open(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	first := NewServerWithStore(root, archive)
	defer first.Close()
	second := NewServer(root)
	defer second.Close()
	if first.currentWorkspace().Definition.ID != second.currentWorkspace().Definition.ID {
		t.Fatal("单工作区链接随重启或数据库配置变化")
	}
	if err := first.configureWorkspaceStore(t.Context(), filepath.Join(t.TempDir(), "workspaces.json")); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	for _, target := range []string{database, database + ".search.db", filepath.Join(root, "nested.db")} {
		if _, err := first.addWorkspace(t.Context(), workspace.Definition{Root: other, ArchiveDB: target}); err == nil {
			t.Fatalf("未拒绝交叉数据库: %s", target)
		}
	}
	if _, err := first.addWorkspace(t.Context(), workspace.Definition{Root: filepath.Dir(root)}); err == nil {
		t.Fatal("未拒绝嵌套源目录")
	}
}

func TestWorkspaceLegacyTaskGetsResolvedScope(t *testing.T) {
	server, _ := executionFixture(t, 1)
	task := &executionTask{ID: "execution-batch-00112233445566778899aabb", SourceRoot: server.currentRoot(), State: "completed"}
	server.executionTasks[task.ID] = task
	for _, path := range []string{"/api/v1/operations/executions/" + task.ID, "/api/v1/operations/executions/" + task.ID + "?view=progress"} {
		response := apiJSON(t, server.Handler(), http.MethodGet, path, "")
		var view executionTask
		if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &view) != nil || view.WorkspaceID != server.currentWorkspace().Definition.ID {
			t.Fatalf("旧任务没有解析工作区: %s", response.Body.String())
		}
	}
	if task.WorkspaceID != "" {
		t.Fatal("查询改写了旧记录")
	}
}

func TestWorkspaceRemovalDefersDatabaseCloseAndRejectsLateWrite(t *testing.T) {
	root := t.TempDir()
	database := filepath.Join(t.TempDir(), "archive.db")
	archive, err := store.Open(t.Context(), database)
	if err != nil {
		t.Fatal(err)
	}
	defer archive.Close()
	server, err := NewServerWithWorkspaceConfig(root, archive, nil, filepath.Join(t.TempDir(), "workspaces.json"))
	if err != nil {
		t.Fatal(err)
	}
	defer server.CloseWorkspaceStores()
	defer server.Close()
	first := server.currentWorkspace().Definition.ID
	other, err := server.addWorkspace(t.Context(), workspace.Definition{Root: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.selectWorkspace(t.Context(), other.ID); err != nil {
		t.Fatal(err)
	}
	view, release, err := server.acquireWorkspace(t.Context(), first)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := server.removeWorkspace(t.Context(), first); err != nil {
		release()
		t.Fatalf("短暂读取阻止移除: %v", err)
	}
	if _, err := archive.AssetCount(t.Context()); err != nil {
		release()
		t.Fatal("读取租约尚未结束就关闭了数据库", err)
	}
	if unlock, err := view.acquireWrite("late", "test"); err == nil {
		unlock()
		release()
		t.Fatal("已移除的工作区接受了迟到写入")
	}
	if _, _, err := server.acquireWorkspace(t.Context(), first); err == nil {
		release()
		t.Fatal("移除后接受了新请求")
	}
	release()
	if _, err := archive.AssetCount(t.Context()); err == nil {
		t.Fatal("最后一个租约释放后没有关闭数据库")
	}
}
