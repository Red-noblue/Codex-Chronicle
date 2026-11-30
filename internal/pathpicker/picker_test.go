// 中文说明：使用临时目录验证路径选择协议、取消及只读行为，不打开用户的系统窗口。
package pathpicker

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalizePickerOptions(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "中文 空格.zip")
	if err := os.WriteFile(file, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, initial := range []string{root, file, filepath.Join(root, "尚未创建", "archive.db")} {
		options, err := Normalize(Options{Kind: "file", InitialPath: initial})
		if err != nil || options.InitialPath != root || options.Title != "选择文件" {
			t.Fatalf("未定位最近的现有目录：%+v %v", options, err)
		}
	}
	if _, err := os.Stat(filepath.Join(root, "尚未创建")); !os.IsNotExist(err) {
		t.Fatal("选择位置不应创建目标目录")
	}
	for _, options := range []Options{{Kind: "unknown"}, {Kind: "file", InitialPath: "bad\x00path"}, {Kind: "directory", Title: strings.Repeat("x", 513)}} {
		if _, err := Normalize(options); err == nil {
			t.Fatalf("接受了无效参数：%+v", options)
		}
	}
}

func TestValidatePickerResult(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "中文 空格 ' $.zip")
	if err := os.WriteFile(file, []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		kind   string
		result Result
		valid  bool
	}{
		{"directory", Result{Path: root}, true},
		{"file", Result{Path: file}, true},
		{"directory", Result{Cancelled: true}, true},
		{"file", Result{Cancelled: true}, true},
		{"file", Result{Path: root}, false},
		{"directory", Result{Path: file}, false},
		{"file", Result{Path: file, Cancelled: true}, false},
		{"file", Result{Path: "relative.zip"}, false},
		{"file", Result{Path: filepath.Join(root, "missing.zip")}, false},
		{"file", Result{Error: "选择失败"}, false},
	} {
		_, err := ValidateResult(Options{Kind: test.kind}, test.result)
		if (err == nil) != test.valid {
			t.Fatalf("结果验证错误：%+v %v", test, err)
		}
	}
	if data, _ := os.ReadFile(file); string(data) != "synthetic" {
		t.Fatal("路径选择修改了文件内容")
	}
}

func TestMissingPickerHelperKeepsManualInput(t *testing.T) {
	if NewClient(filepath.Join(t.TempDir(), "missing-launcher")) != nil {
		t.Fatal("缺少桌面选择组件时不应声明可用")
	}
}
