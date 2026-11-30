//go:build !windows && !linux && (!darwin || !cgo)

// 中文说明：缺少原生界面的构建明确保留手动输入，不伪装为浏览器文件上传。
package desktopui

import (
	"context"
	"errors"

	"codex-chronicle.local/internal/pathpicker"
)

func PathPickerAvailable() bool { return false }

func ChoosePath(context.Context, pathpicker.Options) (pathpicker.Result, error) {
	return pathpicker.Result{}, errors.New("当前构建没有系统选择窗口，请继续手动输入路径")
}
