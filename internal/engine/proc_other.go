//go:build !windows

package engine

import (
	"context"
	"os/exec"
	"syscall"
)

func hideWindow(cmd *exec.Cmd) {}

func suspendProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGSTOP)
}

func resumeProcess(pid int) error {
	return syscall.Kill(pid, syscall.SIGCONT)
}

func killOrphanedRcloneAuthorize(ctx context.Context) {
	cmd := exec.CommandContext(ctx, "pkill", "-f", "rclone authorize")
	_ = cmd.Run()
}
