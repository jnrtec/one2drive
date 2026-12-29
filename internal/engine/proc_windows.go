//go:build windows

package engine

import (
	"context"
	"fmt"
	"os/exec"
	"syscall"
)

var (
	ntdll                = syscall.NewLazyDLL("ntdll.dll")
	procNtSuspendProcess = ntdll.NewProc("NtSuspendProcess")
	procNtResumeProcess  = ntdll.NewProc("NtResumeProcess")
)

const processSuspendResume = 0x0800

func hideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}

func suspendProcess(pid int) error {
	handle, err := syscall.OpenProcess(processSuspendResume, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("abrir processo para pausa: %w", err)
	}
	defer syscall.CloseHandle(handle)
	r1, _, _ := procNtSuspendProcess.Call(uintptr(handle))
	if r1 != 0 {
		return fmt.Errorf("NtSuspendProcess falhou (status 0x%x)", r1)
	}
	return nil
}

func resumeProcess(pid int) error {
	handle, err := syscall.OpenProcess(processSuspendResume, false, uint32(pid))
	if err != nil {
		return fmt.Errorf("abrir processo para retomada: %w", err)
	}
	defer syscall.CloseHandle(handle)
	r1, _, _ := procNtResumeProcess.Call(uintptr(handle))
	if r1 != 0 {
		return fmt.Errorf("NtResumeProcess falhou (status 0x%x)", r1)
	}
	return nil
}

// killOrphanedRcloneAuthorize terminates stale "rclone authorize" processes
// that may hold port 53682. It never touches "rclone copy" transfers.
func killOrphanedRcloneAuthorize(ctx context.Context) {
	script := `Get-CimInstance Win32_Process -Filter "Name='rclone.exe'" | Where-Object { $_.CommandLine -match '\bauthorize\b' } | ForEach-Object { Stop-Process -Id $_.ProcessId -Force -ErrorAction SilentlyContinue }`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-Command", script)
	hideWindow(cmd)
	_ = cmd.Run()
}
