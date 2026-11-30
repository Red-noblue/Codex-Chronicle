// 中文说明：选择窗口走独立启动分支，仅读写受限 JSON 协议，不初始化用户资料、后台实例或托盘。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"time"

	"codex-chronicle.local/internal/desktopui"
	"codex-chronicle.local/internal/pathpicker"
)

func choosePathCommand() int {
	var options pathpicker.Options
	input, err := io.ReadAll(io.LimitReader(os.Stdin, 65537))
	decoder := json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err != nil || len(input) > 65536 || decoder.Decode(&options) != nil || decoder.Decode(new(any)) != io.EOF {
		_ = json.NewEncoder(os.Stdout).Encode(pathpicker.Result{Error: "路径选择参数无效"})
		return 1
	}
	options, err = pathpicker.Normalize(options)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	go func() {
		<-ctx.Done()
		if ctx.Err() == context.DeadlineExceeded {
			os.Exit(1)
		}
	}()
	result := pathpicker.Result{}
	if err == nil {
		result, err = desktopui.ChoosePath(ctx, options)
	}
	if err == nil {
		result, err = pathpicker.ValidateResult(options, result)
	}
	if err != nil {
		_ = json.NewEncoder(os.Stdout).Encode(pathpicker.Result{Error: err.Error()})
		return 1
	}
	_ = json.NewEncoder(os.Stdout).Encode(result)
	return 0
}
