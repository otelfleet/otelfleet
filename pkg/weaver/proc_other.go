//go:build !linux

package weaver

import "os/exec"

// TODO: stop weaver when its parent process exits on non-Linux platforms.
func setParentDeathSignal(*exec.Cmd) {}
