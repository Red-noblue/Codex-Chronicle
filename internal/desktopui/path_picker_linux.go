// 中文说明：Linux 使用现有图形会话中的 Zenity 或 KDialog 选择路径，无图形环境时保留手动输入。
package desktopui

import (
	"context"
	"errors"
	"os/exec"
	"path/filepath"
	"strings"

	"codex-chronicle.local/internal/pathpicker"
)

func PathPickerAvailable() bool {
	if !linuxDisplay() {
		return false
	}
	_, zenityErr := exec.LookPath("zenity")
	_, kdialogErr := exec.LookPath("kdialog")
	return zenityErr == nil || kdialogErr == nil
}

func ChoosePath(ctx context.Context, options pathpicker.Options) (pathpicker.Result, error) {
	if !linuxDisplay() {
		return pathpicker.Result{}, errors.New("没有图形桌面，请继续手动输入路径")
	}
	path, args, err := linuxPathPickerCommand(options)
	if err != nil {
		return pathpicker.Result{}, err
	}
	output, err := exec.CommandContext(ctx, path, args...).Output()
	if err != nil {
		if linuxCanceled(err) {
			return pathpicker.Result{Cancelled: true}, nil
		}
		return pathpicker.Result{}, errors.New("系统选择窗口未能完成，请重试或手动输入路径")
	}
	return pathpicker.Result{Path: strings.TrimSuffix(string(output), "\n")}, nil
}

func linuxPathPickerCommand(options pathpicker.Options) (string, []string, error) {
	if path, err := exec.LookPath("zenity"); err == nil {
		args := []string{"--file-selection", "--title=" + options.Title, "--filename=" + options.InitialPath + string(filepath.Separator), "--ok-label=选择", "--cancel-label=取消"}
		if options.Kind == "directory" {
			args = append(args, "--directory")
		}
		return path, args, nil
	}
	if path, err := exec.LookPath("kdialog"); err == nil {
		mode := "--getopenfilename"
		if options.Kind == "directory" {
			mode = "--getexistingdirectory"
		}
		return path, []string{"--title", options.Title, mode, options.InitialPath}, nil
	}
	return "", nil, errors.New("未找到 Zenity 或 KDialog，请安装后重试，或继续手动输入路径")
}
