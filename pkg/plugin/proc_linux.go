package plugin

import (
	"os/exec"
	"syscall"
)

// setParentDeathSignal stops an orphaned plugin process from holding the data dir lock.
func setParentDeathSignal(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Pdeathsig: syscall.SIGTERM}
}
