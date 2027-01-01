//go:build integration

package main

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildOmitsVictoriaBackends(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	require.NoError(t, err)
	for pkg := range strings.FieldsSeq(string(out)) {
		assert.False(t, strings.HasPrefix(pkg, "github.com/VictoriaMetrics/"), pkg)
		assert.False(t, strings.HasPrefix(pkg, "github.com/VictoriaLogs/"), pkg)
		assert.False(t, strings.HasPrefix(pkg, "github.com/VictoriaTraces/"), pkg)
	}

	out, err = exec.Command("go", "list", "-m", "-f", "{{.Path}}", "all").Output()
	require.NoError(t, err)
	for mod := range strings.FieldsSeq(string(out)) {
		assert.False(t, strings.HasPrefix(mod, "github.com/VictoriaMetrics/"), mod)
	}
}
