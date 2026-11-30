// 中文说明：定义只返回路径的系统选择协议，并通过独立桌面进程显示窗口，不读取文件正文或增加监听端口。
package pathpicker

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type Options struct {
	Kind        string `json:"kind"`
	InitialPath string `json:"initial_path,omitempty"`
	Title       string `json:"title,omitempty"`
}

type Result struct {
	Path      string `json:"path,omitempty"`
	Cancelled bool   `json:"cancelled,omitempty"`
	Error     string `json:"error,omitempty"`
}

type ChooseFunc func(context.Context, Options) (Result, error)

func Normalize(options Options) (Options, error) {
	if options.Kind != "directory" && options.Kind != "file" {
		return Options{}, errors.New("请选择文件或文件夹")
	}
	if len(options.InitialPath) > 32768 || len(options.Title) > 512 || strings.ContainsRune(options.InitialPath+options.Title, 0) {
		return Options{}, errors.New("路径或窗口标题无效")
	}
	if options.Title == "" {
		options.Title = "选择文件"
		if options.Kind == "directory" {
			options.Title = "选择文件夹"
		}
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return Options{}, errors.New("无法定位用户文件夹")
	}
	initial := options.InitialPath
	if initial == "~" {
		initial = home
	} else if strings.HasPrefix(initial, "~/") || strings.HasPrefix(initial, "~\\") {
		initial = filepath.Join(home, initial[2:])
	}
	options.InitialPath = home
	if filepath.IsAbs(initial) {
		for current, depth := filepath.Clean(initial), 0; depth < 64; depth++ {
			if info, err := os.Stat(current); err == nil && info.IsDir() {
				options.InitialPath = current
				break
			}
			parent := filepath.Dir(current)
			if parent == current {
				break
			}
			current = parent
		}
	}
	return options, nil
}

func ValidateResult(options Options, result Result) (Result, error) {
	if result.Error != "" {
		return Result{}, errors.New(result.Error)
	}
	if result.Cancelled && result.Path == "" {
		return result, nil
	}
	if result.Cancelled || !filepath.IsAbs(result.Path) || len(result.Path) > 32768 || strings.ContainsRune(result.Path, 0) {
		return Result{}, errors.New("系统未返回有效的绝对路径")
	}
	info, err := os.Stat(result.Path)
	if err != nil || options.Kind == "directory" && !info.IsDir() || options.Kind == "file" && !info.Mode().IsRegular() {
		return Result{}, errors.New("所选项目不是可用的文件或文件夹")
	}
	result.Path = filepath.Clean(result.Path)
	return result, nil
}

// NewClient 只启用明确声明支持此协议的同包启动器；旧启动器或无桌面会话时保留手动输入。
func NewClient(executable string) ChooseFunc {
	info, err := os.Lstat(executable)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	command := exec.CommandContext(ctx, executable, "--path-picker-info")
	configureProcess(command)
	output, err := command.Output()
	var capability struct {
		Available bool `json:"available"`
	}
	if err != nil || len(output) > 4096 || json.Unmarshal(output, &capability) != nil || !capability.Available {
		return nil
	}
	return func(ctx context.Context, options Options) (Result, error) {
		options, err := Normalize(options)
		if err != nil {
			return Result{}, err
		}
		payload, err := json.Marshal(options)
		if err != nil {
			return Result{}, err
		}
		command := exec.CommandContext(ctx, executable, "--choose-path")
		command.Stdin = bytes.NewReader(payload)
		configureProcess(command)
		output, runErr := command.Output()
		if ctx.Err() != nil {
			return Result{}, ctx.Err()
		}
		if len(output) > 65536 {
			return Result{}, errors.New("系统选择窗口返回的数据过长")
		}
		var result Result
		decoder := json.NewDecoder(bytes.NewReader(output))
		decoder.DisallowUnknownFields()
		if decoder.Decode(&result) != nil || decoder.Decode(new(any)) != io.EOF {
			return Result{}, errors.New("无法打开系统选择窗口，请继续手动输入路径")
		}
		if runErr != nil && result.Error == "" {
			return Result{}, errors.New("系统选择窗口未能完成，请重试或手动输入路径")
		}
		return ValidateResult(options, result)
	}
}
