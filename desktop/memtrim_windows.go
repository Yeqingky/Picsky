//go:build windows

package main

import "syscall"

var (
	kernel32DLL              = syscall.NewLazyDLL("kernel32.dll")
	procGetCurrentProcess    = kernel32DLL.NewProc("GetCurrentProcess")
	procSetProcessWorkingSet = kernel32DLL.NewProc("SetProcessWorkingSetSize")
)

// trimWorkingSet 把进程工作集还给系统.
// Go 在 Windows 上只做软回收, 已释放的堆页仍计入私有工作集,
// 任务管理器里的内存数字不会下降; 这里显式通知系统回收.
func trimWorkingSet() {
	handle, _, _ := procGetCurrentProcess.Call()
	if handle == 0 {
		return
	}
	const sizeMax = ^uintptr(0) // (SIZE_T)-1
	_, _, _ = procSetProcessWorkingSet.Call(handle, sizeMax, sizeMax)
}
