//go:build !windows

package updater

import "os/exec"

func hideWindow(cmd *exec.Cmd) {
	// Only Windows needs to hide the console window
}
