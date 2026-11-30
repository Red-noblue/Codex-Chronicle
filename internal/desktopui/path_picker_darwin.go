//go:build darwin && cgo

// 中文说明：独立选择进程在 AppKit 主线程显示系统文件窗口，支持隐藏的 .codex 目录和中文路径。
package desktopui

/*
#include <stdlib.h>
char *chroniclePickPath(const char *directory, const char *title, int folders, int *cancelled);
*/
import "C"

import (
	"context"
	"errors"
	"unsafe"

	"codex-chronicle.local/internal/pathpicker"
)

func PathPickerAvailable() bool { return true }

func ChoosePath(_ context.Context, options pathpicker.Options) (pathpicker.Result, error) {
	directory, title := C.CString(options.InitialPath), C.CString(options.Title)
	defer C.free(unsafe.Pointer(directory))
	defer C.free(unsafe.Pointer(title))
	folders := C.int(0)
	if options.Kind == "directory" {
		folders = 1
	}
	var cancelled C.int
	value := C.chroniclePickPath(directory, title, folders, &cancelled)
	if cancelled != 0 {
		return pathpicker.Result{Cancelled: true}, nil
	}
	if value == nil {
		return pathpicker.Result{}, errors.New("无法打开系统选择窗口，请重试或手动输入路径")
	}
	defer C.free(unsafe.Pointer(value))
	return pathpicker.Result{Path: C.GoString(value)}, nil
}
