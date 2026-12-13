package weaver

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const fakeWeaver = `#!/bin/sh
if [ "$1" = "--version" ]; then echo "weaver 0.0.0"; exit 0; fi
cat >/dev/null
env > env
pwd > cwd
if [ -f block ]; then echo $$ > pid.tmp; mv pid.tmp pid; exec sleep 60; fi
echo null
`

func writeFakeWeaver(t *testing.T) string {
	path := filepath.Join(t.TempDir(), "weaver")
	require.NoError(t, os.WriteFile(path, []byte(fakeWeaver), 0o700))
	return path
}

func TestCLIProcess(t *testing.T) {
	t.Run("child environment", func(t *testing.T) {
		t.Setenv("OTEL_FOO", "x")
		cacheDir := t.TempDir()
		_, err := NewCLI(t.Context(), CLIOptions{
			Binary:    writeFakeWeaver(t),
			Registry:  "registry",
			CacheDir:  cacheDir,
			OnFinding: func(Finding) {},
		})
		require.NoError(t, err)

		env, err := os.ReadFile(filepath.Join(cacheDir, "env"))
		require.NoError(t, err)
		lines := strings.Split(string(env), "\n")
		assert.Contains(t, lines, "HOME="+cacheDir)
		assert.NotContains(t, lines, "OTEL_FOO=x")
		cwd, err := os.ReadFile(filepath.Join(cacheDir, "cwd"))
		require.NoError(t, err)
		assert.Equal(t, cacheDir, strings.TrimSpace(string(cwd)))
	})

	t.Run("cancel mid-call", func(t *testing.T) {
		cacheDir := t.TempDir()
		c, err := NewCLI(t.Context(), CLIOptions{
			Binary:    writeFakeWeaver(t),
			Registry:  "registry",
			CacheDir:  cacheDir,
			OnFinding: func(Finding) {},
		})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(filepath.Join(cacheDir, "block"), nil, 0o600))

		ctx, cancel := context.WithCancel(t.Context())
		errC := make(chan error, 1)
		go func() {
			errC <- c.CheckMetrics(ctx, request(resourceMetrics("foo", gauge("foo.requests", "s", attrs()))))
		}()
		var pid int
		require.Eventually(t, func() bool {
			b, err := os.ReadFile(filepath.Join(cacheDir, "pid"))
			if err != nil {
				return false
			}
			pid, err = strconv.Atoi(strings.TrimSpace(string(b)))
			return err == nil
		}, 10*time.Second, 10*time.Millisecond)
		require.NoError(t, syscall.Kill(pid, 0))

		cancel()
		select {
		case err := <-errC:
			assert.ErrorIs(t, err, context.Canceled)
		case <-time.After(waitDelay):
			require.FailNow(t, "CheckMetrics did not return after cancel")
		}
		assert.ErrorIs(t, syscall.Kill(pid, 0), syscall.ESRCH)
		assert.NoError(t, c.Close(t.Context()))
	})
}

func weaverBinary(t *testing.T) string {
	if bin := os.Getenv("WEAVER_BIN"); bin != "" {
		return bin
	}
	bin, err := exec.LookPath("weaver")
	if err != nil {
		t.Skip("set WEAVER_BIN or put weaver on PATH")
	}
	return bin
}

type findingRecorder struct {
	mu       sync.Mutex
	findings []Finding
}

func (r *findingRecorder) record(f Finding) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.findings = append(r.findings, f)
}

func (r *findingRecorder) ids() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	var ids []string
	for _, f := range r.findings {
		ids = append(ids, f.ID)
	}
	return ids
}

func TestCLIWeaver(t *testing.T) {
	bin := weaverBinary(t)
	registry, err := filepath.Abs("testdata/registry")
	require.NoError(t, err)

	t.Run("drift findings", func(t *testing.T) {
		var rec findingRecorder
		c, err := NewCLI(t.Context(), CLIOptions{
			Binary:    bin,
			Registry:  registry,
			CacheDir:  t.TempDir(),
			OnFinding: rec.record,
		})
		require.NoError(t, err)
		version, err := c.Version(t.Context())
		require.NoError(t, err)
		assert.NotEmpty(t, version)

		err = c.CheckMetrics(t.Context(), request(resourceMetrics("foo", gauge("foo.requests", "s", attrs(str("baz", "x"))))))
		require.NoError(t, err)
		assert.Subset(t, rec.ids(), []string{"unit_mismatch", "unexpected_instrument", "missing_attribute", "required_attribute_not_present"})
		for _, f := range rec.findings {
			assert.Equal(t, map[string]string{"service.name": "foo"}, f.Resource, f.ID)
		}
		assert.NoError(t, c.Close(t.Context()))
	})

	t.Run("bad registry", func(t *testing.T) {
		_, err := NewCLI(t.Context(), CLIOptions{
			Binary:    bin,
			Registry:  filepath.Join(t.TempDir(), "missing"),
			CacheDir:  t.TempDir(),
			OnFinding: func(Finding) {},
		})
		assert.Error(t, err)
	})

	t.Run("weaver config above cwd ignored", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, ".weaver.toml"), []byte("not = [valid\n"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "sub"), 0o700))
		t.Chdir(filepath.Join(root, "sub"))

		var rec findingRecorder
		c, err := NewCLI(t.Context(), CLIOptions{
			Binary:    bin,
			Registry:  registry,
			CacheDir:  filepath.Join(root, "cache"),
			OnFinding: rec.record,
		})
		require.NoError(t, err)
		require.NoError(t, c.CheckMetrics(t.Context(), request(resourceMetrics("foo", gauge("foo.requests", "s", attrs())))))
		assert.Contains(t, rec.ids(), "unit_mismatch")
	})
}
