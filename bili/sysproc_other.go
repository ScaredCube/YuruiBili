//go:build !windows

package bili

import "os/exec"

func configureHideWindow(cmd *exec.Cmd) {}
