//go:build integration && (linux || darwin)

package main

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"

	"github.com/otelfleet/otelfleet/pkg/plugin"
	"github.com/otelfleet/otelfleet/pkg/weaver"
)

func TestPlugin(t *testing.T) {
	if _, err := os.Stat("dist/weaver"); errors.Is(err, fs.ErrNotExist) {
		t.Skip("dist/weaver is absent; run make get-weaver")
	}
	bin := filepath.Join(t.TempDir(), "plugin_weaver")
	out, err := exec.Command("go", "build", "-o", bin, ".").CombinedOutput()
	require.NoError(t, err, string(out))

	// relative, because the plugin and weaver have different working directories
	t.Chdir(t.TempDir())
	p, err := plugin.Open(context.Background(), plugin.Options{
		Kind:     plugin.KindWeaver,
		Plugin:   bin,
		DataPath: "data",
		Logger:   slog.New(slog.DiscardHandler),
	})
	require.NoError(t, err)

	var ids []string
	c := weaver.NewClient(p, func(f weaver.Finding) { ids = append(ids, f.ID) })
	t.Cleanup(func() { assert.NoError(t, c.Close(context.Background())) })

	version, err := c.Version(t.Context())
	require.NoError(t, err)
	assert.NotEmpty(t, version)
	extracted, err := filepath.Glob("data/.cache/otelfleet-weaver/*/weaver")
	require.NoError(t, err)
	assert.Len(t, extracted, 1)

	require.NoError(t, c.CheckMetrics(t.Context(), &colmetricspb.ExportMetricsServiceRequest{
		ResourceMetrics: []*metricspb.ResourceMetrics{{ScopeMetrics: []*metricspb.ScopeMetrics{{Metrics: []*metricspb.Metric{{
			Name: "otelcol_process_cpu_seconds",
			Unit: "ms",
			Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{{}}}},
		}}}}}},
	}))
	assert.Contains(t, ids, "unit_mismatch")
}
