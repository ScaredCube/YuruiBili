//go:build windows

package bili

import (
	"os/exec"
	"syscall"
)

func configureHideWindow(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
}
