//go:build !linux

package plugin

import "os/exec"

// TODO: terminate plugin processes when otelfleet dies, outside Linux.
func setParentDeathSignal(*exec.Cmd) {}
