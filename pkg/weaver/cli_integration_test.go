//go:build integration

package weaver

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"

	"github.com/otelfleet/otelfleet/pkg/testutil/otlptestutil"
)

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

func ids(findings []Finding) []string {
	var ids []string
	for _, f := range findings {
		ids = append(ids, f.ID)
	}
	return ids
}

func TestCLIWeaver(t *testing.T) {
	bin := weaverBinary(t)
	registry, err := filepath.Abs("testdata/registry")
	require.NoError(t, err)

	t.Run("drift findings", func(t *testing.T) {
		c, err := NewCLI(t.Context(), CLIOptions{
			Binary:   bin,
			Registry: registry,
			CacheDir: t.TempDir(),
		})
		require.NoError(t, err)
		version, err := c.Version(t.Context())
		require.NoError(t, err)
		assert.NotEmpty(t, version)

		findings, err := c.Check(t.Context(), otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("foo", otlptestutil.Gauge("foo.requests", "s", []*commonpb.KeyValue{otlptestutil.StringAttribute("baz", "x")}))))
		require.NoError(t, err)
		assert.Subset(t, ids(findings), []string{"unit_mismatch", "unexpected_instrument", "missing_attribute", "required_attribute_not_present"})
		for _, f := range findings {
			assert.Equal(t, map[string]string{"service.name": "foo"}, f.Resource, f.ID)
		}
		assert.NoError(t, c.Close(t.Context()))
	})

	t.Run("bad registry", func(t *testing.T) {
		_, err := NewCLI(t.Context(), CLIOptions{
			Binary:   bin,
			Registry: filepath.Join(t.TempDir(), "missing"),
			CacheDir: t.TempDir(),
		})
		assert.Error(t, err)
	})

	t.Run("weaver config above cwd ignored", func(t *testing.T) {
		root := t.TempDir()
		require.NoError(t, os.WriteFile(filepath.Join(root, ".weaver.toml"), []byte("not = [valid\n"), 0o600))
		require.NoError(t, os.MkdirAll(filepath.Join(root, "sub"), 0o700))
		t.Chdir(filepath.Join(root, "sub"))

		c, err := NewCLI(t.Context(), CLIOptions{
			Binary:   bin,
			Registry: registry,
			CacheDir: filepath.Join(root, "cache"),
		})
		require.NoError(t, err)
		findings, err := c.Check(t.Context(), otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("foo", otlptestutil.Gauge("foo.requests", "s", nil))))
		require.NoError(t, err)
		assert.Contains(t, ids(findings), "unit_mismatch")
	})
}
