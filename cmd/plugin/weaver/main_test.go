//go:build integration && (linux || darwin)

package main

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLinksNoOtelfleetPackages(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").Output()
	require.NoError(t, err)
	for pkg := range strings.FieldsSeq(string(out)) {
		assert.False(t, strings.HasPrefix(pkg, "github.com/otelfleet/otelfleet/pkg/"), pkg)
	}
}

// buildLauncher embeds script as dist/weaver. An empty script embeds nothing.
func buildLauncher(t *testing.T, script string) string {
	src := t.TempDir()
	main, err := os.ReadFile("main.go")
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(src, "main.go"), main, 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(src, "go.mod"), []byte("module launcher\n\ngo 1.24\n"), 0o600))
	require.NoError(t, os.MkdirAll(filepath.Join(src, "dist"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(src, "dist", ".gitkeep"), nil, 0o600))
	if script != "" {
		require.NoError(t, os.WriteFile(filepath.Join(src, "dist", "weaver"), []byte(script), 0o700))
	}

	bin := filepath.Join(t.TempDir(), "plugin_weaver")
	cmd := exec.Command("go", "build", "-o", bin, ".")
	cmd.Dir = src
	cmd.Env = append(os.Environ(), "GOWORK=off", "GOFLAGS=")
	out, err := cmd.CombinedOutput()
	require.NoError(t, err, string(out))
	return bin
}

type result struct {
	pid      int
	stdout   string
	stderr   string
	exitCode int
}

func run(t *testing.T, bin, cacheHome, stdin string, args ...string) result {
	cmd := exec.Command(bin, args...)
	cmd.Env = append(os.Environ(), "XDG_CACHE_HOME="+cacheHome, "HOME="+cacheHome)
	cmd.Stdin = strings.NewReader(stdin)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	var exitErr *exec.ExitError
	if err != nil && !errors.As(err, &exitErr) {
		require.NoError(t, err)
	}
	return result{
		pid:      cmd.Process.Pid,
		stdout:   stdout.String(),
		stderr:   stderr.String(),
		exitCode: cmd.ProcessState.ExitCode(),
	}
}

func extractedPaths(t *testing.T, cacheHome string) []string {
	var paths []string
	err := filepath.WalkDir(cacheHome, func(path string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && d.Name() == "weaver" && filepath.Base(filepath.Dir(filepath.Dir(path))) == "otelfleet-weaver" {
			paths = append(paths, path)
		}
		return err
	})
	require.NoError(t, err)
	return paths
}

func TestLauncher(t *testing.T) {
	t.Run("built without weaver", func(t *testing.T) {
		bin := buildLauncher(t, "")
		got := run(t, bin, t.TempDir(), "", "--version")
		assert.Equal(t, 1, got.exitCode)
		assert.Equal(t, "plugin_weaver built without weaver; run make build-plugin-weaver\n", got.stderr)
	})

	t.Run("passes through to weaver", func(t *testing.T) {
		bin := buildLauncher(t, "#!/bin/sh\necho \"pid=$$ args=$*\"\ncat\nexit 3\n")
		cacheHome := t.TempDir()

		got := run(t, bin, cacheHome, "foo\n", "registry", "live-check")
		assert.Equal(t, result{
			pid:      got.pid,
			stdout:   "pid=" + strconv.Itoa(got.pid) + " args=registry live-check\nfoo\n",
			stderr:   "",
			exitCode: 3,
		}, got)

		paths := extractedPaths(t, cacheHome)
		require.Len(t, paths, 1)
		require.NoError(t, os.WriteFile(paths[0], []byte("#!/bin/sh\necho reused\n"), 0o700))
		got = run(t, bin, cacheHome, "", "--version")
		assert.Equal(t, "reused\n", got.stdout)
		assert.Equal(t, 0, got.exitCode)
	})
}
