// 中文说明：Windows 选择窗口在独立 GUI 进程中运行，不创建额外的终端窗口。
package pathpicker

import (
	"os/exec"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

func configureProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.CREATE_NO_WINDOW}
	command.WaitDelay = 2 * time.Second
}
