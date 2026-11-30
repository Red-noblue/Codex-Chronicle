// 中文说明：验证系统选择只向本机同源请求开放，支持取消、跨页面互斥，并且不保存或执行用户操作。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"codex-chronicle.local/internal/pathpicker"
)

func pickerRequest(method, body string) *http.Request {
	request := httptest.NewRequest(method, "http://127.0.0.1:8787/api/v1/desktop/path-picker", strings.NewReader(body))
	request.RemoteAddr = "127.0.0.1:51234"
	request.Header.Set("Origin", "http://127.0.0.1:8787")
	request.Header.Set("Content-Type", "application/json")
	return request
}

func TestPathPickerAvailabilityAndManualFallback(t *testing.T) {
	server := NewServer("")
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodGet, ""))
	var info struct {
		Available bool `json:"available"`
	}
	if json.Unmarshal(response.Body.Bytes(), &info) != nil || info.Available || response.Code != 200 {
		t.Fatal("未启用桌面组件时应保留手动输入")
	}
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory"}`))
	if response.Code != http.StatusNotImplemented {
		t.Fatalf("缺少组件状态错误：%d", response.Code)
	}
}

func TestPathPickerFillsPathWithoutCreatingDatabase(t *testing.T) {
	root := t.TempDir()
	server := NewServer("")
	server.SetPathPicker(func(_ context.Context, options pathpicker.Options) (pathpicker.Result, error) {
		if options.Kind != "directory" || options.InitialPath != root {
			t.Fatalf("选择窗口参数错误：%+v", options)
		}
		return pathpicker.Result{Path: root}, nil
	})
	body, _ := json.Marshal(map[string]string{"kind": "directory", "initial_path": root, "append_name": "archive.db"})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, string(body)))
	var result pathpicker.Result
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Path != filepath.Join(root, "archive.db") {
		t.Fatalf("未回填所选位置：%d %s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(result.Path); !os.IsNotExist(err) {
		t.Fatal("选择位置不应创建数据库")
	}
}

func TestPathPickerRejectsRemoteAndCrossOriginRequests(t *testing.T) {
	server := NewServer("")
	var called atomic.Int32
	server.SetPathPicker(func(context.Context, pathpicker.Options) (pathpicker.Result, error) {
		called.Add(1)
		return pathpicker.Result{Cancelled: true}, nil
	})
	for _, test := range []struct {
		name, peer, host, origin, media, forwarded string
		code                                       int
	}{
		{"远程地址", "192.0.2.2:1234", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/json", "", 403},
		{"域名重绑定", "127.0.0.1:1234", "example.invalid:8787", "http://example.invalid:8787", "application/json", "", 403},
		{"跨站页面", "127.0.0.1:1234", "127.0.0.1:8787", "https://example.invalid", "application/json", "", 403},
		{"其他本机端口", "127.0.0.1:1234", "127.0.0.1:8787", "http://127.0.0.1:5173", "application/json", "", 403},
		{"缺少来源", "127.0.0.1:1234", "127.0.0.1:8787", "", "application/json", "", 403},
		{"表单跨站提交", "127.0.0.1:1234", "127.0.0.1:8787", "http://127.0.0.1:8787", "text/plain", "", 415},
		{"代理转发", "127.0.0.1:1234", "127.0.0.1:8787", "http://127.0.0.1:8787", "application/json", "192.0.2.1", 403},
	} {
		t.Run(test.name, func(t *testing.T) {
			request := pickerRequest(http.MethodPost, `{"kind":"directory"}`)
			request.RemoteAddr, request.Host = test.peer, test.host
			request.Header.Set("Origin", test.origin)
			request.Header.Set("Content-Type", test.media)
			request.Header.Set("X-Forwarded-For", test.forwarded)
			response := httptest.NewRecorder()
			server.Handler().ServeHTTP(response, request)
			if response.Code != test.code {
				t.Fatalf("访问限制错误：%d %s", response.Code, response.Body.String())
			}
		})
	}
	if called.Load() != 0 {
		t.Fatal("被拒绝的请求打开了系统选择窗口")
	}
}

func TestPathPickerRejectsInvalidPayload(t *testing.T) {
	server := NewServer("")
	server.SetPathPicker(func(context.Context, pathpicker.Options) (pathpicker.Result, error) {
		t.Error("无效请求不应打开选择窗口")
		return pathpicker.Result{}, nil
	})
	for _, body := range []string{`{}`, `{"kind":"shell"}`, `{"kind":"directory","append_name":"../unsafe"}`, `{"kind":"directory","append_name":".."}`, `{"kind":"file","append_name":"archive.db"}`, `{"kind":"directory","extra":true}`, `{"kind":"directory"}{}`} {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, body))
		if response.Code != 400 {
			t.Fatalf("接受了无效请求：%s %d", body, response.Code)
		}
	}
}

func TestPathPickerCancelAndConcurrentPages(t *testing.T) {
	server := NewServer("")
	entered, done := make(chan struct{}), make(chan *httptest.ResponseRecorder, 1)
	server.SetPathPicker(func(ctx context.Context, _ pathpicker.Options) (pathpicker.Result, error) {
		close(entered)
		<-ctx.Done()
		return pathpicker.Result{}, ctx.Err()
	})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go func() {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory"}`).WithContext(ctx))
		done <- response
	}()
	<-entered
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory"}`))
	if response.Code != 409 {
		t.Fatalf("并发页面应复用互斥保护：%d", response.Code)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("页面取消后选择请求没有结束")
	}
	server.SetPathPicker(func(context.Context, pathpicker.Options) (pathpicker.Result, error) {
		return pathpicker.Result{Cancelled: true}, nil
	})
	response = httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory"}`))
	var result pathpicker.Result
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.Cancelled || result.Path != "" {
		t.Fatalf("取消不应回填路径：%d %s", response.Code, response.Body.String())
	}
}

func TestPathPickerRemoteRecoveryDoesNotCreateDirectories(t *testing.T) {
	parent := t.TempDir()
	root := filepath.Join(parent, "remote-recovery")
	server := NewServerWithOptions("", nil, &LifecycleOptions{RemoteRecoveryRoot: root})
	server.SetPathPicker(func(_ context.Context, options pathpicker.Options) (pathpicker.Result, error) {
		if options.InitialPath != parent {
			t.Fatalf("未打开恢复根的现有父目录：%s", options.InitialPath)
		}
		return pathpicker.Result{Path: parent}, nil
	})
	response := httptest.NewRecorder()
	server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory","location":"remote-recovery"}`))
	var result pathpicker.Result
	if response.Code != 200 || json.Unmarshal(response.Body.Bytes(), &result) != nil || result.Path != root {
		t.Fatalf("恢复根位置选择错误：%d %s", response.Code, response.Body.String())
	}
	if _, err := os.Stat(root); !os.IsNotExist(err) {
		t.Fatal("选择位置时提前创建了恢复目录")
	}
}

func TestPathPickerClosesWhenBackendDrains(t *testing.T) {
	server := NewServer("")
	entered, done := make(chan struct{}), make(chan *httptest.ResponseRecorder, 1)
	server.SetPathPicker(func(ctx context.Context, _ pathpicker.Options) (pathpicker.Result, error) {
		close(entered)
		<-ctx.Done()
		return pathpicker.Result{}, ctx.Err()
	})
	go func() {
		response := httptest.NewRecorder()
		server.Handler().ServeHTTP(response, pickerRequest(http.MethodPost, `{"kind":"directory"}`))
		done <- response
	}()
	<-entered
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if err := server.Drain(ctx); err != nil {
		t.Fatalf("退出没有关闭临时选择窗口：%v", err)
	}
	response := <-done
	var result pathpicker.Result
	if json.Unmarshal(response.Body.Bytes(), &result) != nil || !result.Cancelled {
		t.Fatal("关闭后台时不应回填选择中的路径")
	}
}

func TestPathPickerSelectionCountsAsActivityButCapabilityQueryDoesNot(t *testing.T) {
	server := NewServer("")
	before := time.Now().Add(-10 * time.Minute)
	server.updateLastActivity = before
	server.SetPathPicker(func(context.Context, pathpicker.Options) (pathpicker.Result, error) {
		return pathpicker.Result{Cancelled: true}, nil
	})
	server.Handler().ServeHTTP(httptest.NewRecorder(), pickerRequest(http.MethodGet, ""))
	if !server.updateLastActivity.Equal(before) {
		t.Fatal("能力查询不应推迟自动更新")
	}
	server.Handler().ServeHTTP(httptest.NewRecorder(), pickerRequest(http.MethodPost, `{"kind":"directory"}`))
	if time.Since(server.updateLastActivity) > time.Second {
		t.Fatal("结束系统选择后应重新等待空闲窗口，避免立即打断未保存的输入")
	}
}
