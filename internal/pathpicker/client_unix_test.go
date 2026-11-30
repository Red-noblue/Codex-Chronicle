//go:build !windows

// 中文说明：用独立进程替身验证选择协议与取消回收，所有路径、子进程和输出均属于临时测试。
package pathpicker

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func pickerHelper(t *testing.T, script string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "picker-helper")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nif [ \"$1\" = '--path-picker-info' ]; then printf '{\"available\":true}'; exit 0; fi\n"+script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestPickerClientUsesStdinWithoutShellInterpolation(t *testing.T) {
	root := t.TempDir()
	selected := filepath.Join(root, "中文 空格 '$()'.zip")
	if err := os.WriteFile(selected, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	capture := filepath.Join(root, "request.json")
	response, _ := json.Marshal(Result{Path: selected})
	t.Setenv("PICKER_REQUEST", capture)
	t.Setenv("PICKER_RESPONSE", string(response))
	helper := pickerHelper(t, "/bin/cat > \"$PICKER_REQUEST\"\nprintf '%s' \"$PICKER_RESPONSE\"\n")
	choose := NewClient(helper)
	if choose == nil {
		t.Fatal("没有识别测试选择协议")
	}
	title := "选择 中文 ' $() 文件"
	result, err := choose(t.Context(), Options{Kind: "file", InitialPath: root, Title: title})
	if err != nil || result.Path != selected {
		t.Fatalf("选择结果错误：%+v %v", result, err)
	}
	data, err := os.ReadFile(capture)
	var options Options
	if err != nil || json.Unmarshal(data, &options) != nil || options.Title != title || options.InitialPath != root {
		t.Fatalf("选择参数没有通过 JSON 传递：%v", err)
	}
}

func TestPickerClientCancellationClosesProcessPipes(t *testing.T) {
	started := filepath.Join(t.TempDir(), "started")
	t.Setenv("PICKER_STARTED", started)
	helper := pickerHelper(t, "printf 'ready' > \"$PICKER_STARTED\"\n/bin/sleep 30 &\nwait\n")
	choose := NewClient(helper)
	if choose == nil {
		t.Fatal("没有识别测试选择协议")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { _, err := choose(ctx, Options{Kind: "directory"}); done <- err }()
	deadline := time.Now().Add(3 * time.Second)
	for {
		if _, err := os.Stat(started); err == nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("测试选择进程没有就绪")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("取消状态错误：%v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("取消后仍在等待选择窗口或子进程的输出")
	}
}
