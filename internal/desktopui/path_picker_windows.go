// 中文说明：Windows 使用现代 IFileOpenDialog 选择本机文件或文件夹，保持 COM 单线程模型且不新建终端。
package desktopui

import (
	"context"
	"fmt"
	"runtime"
	"syscall"
	"unsafe"

	"codex-chronicle.local/internal/pathpicker"
	"golang.org/x/sys/windows"
)

var (
	pickerOle32          = windows.NewLazySystemDLL("ole32.dll")
	pickerInitialize     = pickerOle32.NewProc("CoInitializeEx")
	pickerUninitialize   = pickerOle32.NewProc("CoUninitialize")
	pickerCreateInstance = pickerOle32.NewProc("CoCreateInstance")
	pickerFreeMemory     = pickerOle32.NewProc("CoTaskMemFree")
	pickerShellItem      = shell32.NewProc("SHCreateItemFromParsingName")
	pickerOpenClass      = windows.GUID{Data1: 0xdc1c5a9c, Data2: 0xe88a, Data3: 0x4dde, Data4: [8]byte{0xa5, 0xa1, 0x60, 0xf8, 0x2a, 0x20, 0xae, 0xf7}}
	pickerOpenInterface  = windows.GUID{Data1: 0xd57c7288, Data2: 0xd4ad, Data3: 0x4768, Data4: [8]byte{0xbe, 0x02, 0x9d, 0x96, 0x95, 0x32, 0xd9, 0x60}}
	pickerItemInterface  = windows.GUID{Data1: 0x43826d1e, Data2: 0xe718, Data3: 0x42ee, Data4: [8]byte{0xbc, 0x55, 0xa1, 0xe2, 0x61, 0xc3, 0x7b, 0xfe}}
)

// vtable 下标遵循 Windows SDK 的 IFileDialog 与 IShellItem 继承顺序。
type pickerObject struct{ methods *[29]uintptr }

func pickerFailed(code uintptr) bool { return int32(uint32(code)) < 0 }

func pickerError(code uintptr) error {
	return fmt.Errorf("系统选择窗口未能完成（0x%08X），可继续手动输入路径", uint32(code))
}

func (object *pickerObject) release() {
	if object != nil {
		syscall.SyscallN(object.methods[2], uintptr(unsafe.Pointer(object)))
	}
}

func pickerSetText(object *pickerObject, method int, value string) error {
	text, err := windows.UTF16PtrFromString(value)
	if err != nil {
		return err
	}
	code, _, _ := syscall.SyscallN(object.methods[method], uintptr(unsafe.Pointer(object)), uintptr(unsafe.Pointer(text)))
	runtime.KeepAlive(text)
	if pickerFailed(code) {
		return pickerError(code)
	}
	return nil
}

func PathPickerAvailable() bool { return true }

func ChoosePath(_ context.Context, options pathpicker.Options) (pathpicker.Result, error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	code, _, _ := pickerInitialize.Call(0, 2|4) // 单线程 COM，禁用旧 OLE DDE。
	if pickerFailed(code) {
		return pathpicker.Result{}, pickerError(code)
	}
	defer pickerUninitialize.Call()
	var dialog *pickerObject
	code, _, _ = pickerCreateInstance.Call(uintptr(unsafe.Pointer(&pickerOpenClass)), 0, 1, uintptr(unsafe.Pointer(&pickerOpenInterface)), uintptr(unsafe.Pointer(&dialog)))
	if pickerFailed(code) || dialog == nil {
		return pathpicker.Result{}, pickerError(code)
	}
	defer dialog.release()
	var flags uint32
	code, _, _ = syscall.SyscallN(dialog.methods[10], uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&flags)))
	if pickerFailed(code) {
		return pathpicker.Result{}, pickerError(code)
	}
	flags |= 0x40 | 0x800 | 0x02000000 // 仅文件系统、路径必须存在、不加入最近项目。
	if options.Kind == "directory" {
		flags |= 0x20
	} else {
		flags |= 0x1000
	}
	code, _, _ = syscall.SyscallN(dialog.methods[9], uintptr(unsafe.Pointer(dialog)), uintptr(flags))
	if pickerFailed(code) {
		return pathpicker.Result{}, pickerError(code)
	}
	if err := pickerSetText(dialog, 17, options.Title); err != nil {
		return pathpicker.Result{}, err
	}
	if err := pickerSetText(dialog, 18, "选择"); err != nil {
		return pathpicker.Result{}, err
	}
	initial, err := windows.UTF16PtrFromString(options.InitialPath)
	if err != nil {
		return pathpicker.Result{}, err
	}
	var folder *pickerObject
	code, _, _ = pickerShellItem.Call(uintptr(unsafe.Pointer(initial)), 0, uintptr(unsafe.Pointer(&pickerItemInterface)), uintptr(unsafe.Pointer(&folder)))
	runtime.KeepAlive(initial)
	if !pickerFailed(code) && folder != nil {
		syscall.SyscallN(dialog.methods[12], uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(folder)))
		folder.release()
	}
	code, _, _ = syscall.SyscallN(dialog.methods[3], uintptr(unsafe.Pointer(dialog)), 0)
	if uint32(code) == 0x800704c7 {
		return pathpicker.Result{Cancelled: true}, nil
	}
	if pickerFailed(code) {
		return pathpicker.Result{}, pickerError(code)
	}
	var selected *pickerObject
	code, _, _ = syscall.SyscallN(dialog.methods[20], uintptr(unsafe.Pointer(dialog)), uintptr(unsafe.Pointer(&selected)))
	if pickerFailed(code) || selected == nil {
		return pathpicker.Result{}, pickerError(code)
	}
	defer selected.release()
	var name *uint16
	code, _, _ = syscall.SyscallN(selected.methods[5], uintptr(unsafe.Pointer(selected)), 0x80058000, uintptr(unsafe.Pointer(&name)))
	if pickerFailed(code) || name == nil {
		return pathpicker.Result{}, pickerError(code)
	}
	defer pickerFreeMemory.Call(uintptr(unsafe.Pointer(name)))
	return pathpicker.Result{Path: windows.UTF16PtrToString(name)}, nil
}
