//go:build integration

package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinksNoVictoriaApps(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	require.NoError(t, err)
	for _, pkg := range strings.Fields(string(out)) {
		assert.False(t, strings.HasPrefix(pkg, "github.com/VictoriaMetrics/VictoriaMetrics/app/"), pkg)
		assert.False(t, strings.HasPrefix(pkg, "github.com/VictoriaMetrics/VictoriaLogs/app/"), pkg)
	}
}
