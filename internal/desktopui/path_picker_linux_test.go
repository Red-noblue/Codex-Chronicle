// 中文说明：用图形工具替身验证 Linux 目录、文件、取消和缺失依赖，不连接真实桌面。
package desktopui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"codex-chronicle.local/internal/pathpicker"
)

func TestLinuxPathPicker(t *testing.T) {
	for _, kind := range []string{"file", "directory"} {
		t.Run(kind, func(t *testing.T) {
			bin, root := t.TempDir(), t.TempDir()
			capture := filepath.Join(root, "arguments")
			t.Setenv("PATH", bin)
			t.Setenv("DISPLAY", ":chronicle-test")
			t.Setenv("PICKER_ARGS", capture)
			t.Setenv("PICKER_RESULT", root)
			if err := os.WriteFile(filepath.Join(bin, "zenity"), []byte("#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$PICKER_ARGS\"\nprintf '%s\\n' \"$PICKER_RESULT\"\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if !PathPickerAvailable() {
				t.Fatal("没有识别图形选择工具")
			}
			result, err := ChoosePath(context.Background(), pathpicker.Options{Kind: kind, Title: "选择中文路径", InitialPath: root})
			if err != nil || result.Path != root || result.Cancelled {
				t.Fatalf("选择结果错误：%+v %v", result, err)
			}
			arguments, _ := os.ReadFile(capture)
			if strings.Contains(string(arguments), "--directory") != (kind == "directory") || !strings.Contains(string(arguments), root) {
				t.Fatalf("原生选择参数错误：%s", arguments)
			}
		})
	}
}

func TestLinuxPathPickerCancelAndUnavailable(t *testing.T) {
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	t.Setenv("DISPLAY", ":chronicle-test")
	t.Setenv("WAYLAND_DISPLAY", "")
	if PathPickerAvailable() {
		t.Fatal("缺少工具时不应显示可用")
	}
	if err := os.WriteFile(filepath.Join(bin, "kdialog"), []byte("#!/bin/sh\nexit 1\n"), 0700); err != nil {
		t.Fatal(err)
	}
	result, err := ChoosePath(context.Background(), pathpicker.Options{Kind: "directory", InitialPath: bin})
	if err != nil || !result.Cancelled || result.Path != "" {
		t.Fatalf("取消应保留原输入：%+v %v", result, err)
	}
	t.Setenv("DISPLAY", "")
	if PathPickerAvailable() {
		t.Fatal("无图形桌面时应保留手动输入")
	}
}
