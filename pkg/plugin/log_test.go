package plugin

import (
	"bytes"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestLogWriter(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		writes []string
		want   []string
	}{
		{
			name:   "victoria json",
			writes: []string{`{"ts":"2026-01-02T03:04:05.000Z","level":"warn","caller":"lib/x.go:1","msg":"disk low"}`, "\n"},
			want:   []string{"level=WARN", `msg="disk low"`, "caller=lib/x.go:1", "time=2026-01-02T03:04:05.000Z"},
		},
		{
			name:   "slog json",
			writes: []string{`{"time":"2026-01-02T03:04:05Z","level":"INFO","msg":"foo","stderr":"loading registry"}` + "\n"},
			want:   []string{"time=2026-01-02T03:04:05.000Z level=INFO msg=foo stderr=\"loading registry\"\n"},
		},
		{
			name:   "hclog json",
			writes: []string{`{"@level":"error","@message":"plugin failed","@timestamp":"2026-01-02T03:04:05.000Z"}` + "\n"},
			want:   []string{"level=ERROR", `msg="plugin failed"`},
		},
		{
			name:   "line split across writes",
			writes: []string{`{"level":"info",`, `"msg":"split"}`, "\n"},
			want:   []string{"level=INFO", "msg=split"},
		},
		{
			name:   "panic line kept verbatim",
			writes: []string{"panic: boom\n"},
			want:   []string{"level=ERROR", `msg="panic: boom"`},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			w := newLogWriter(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
			for _, chunk := range tc.writes {
				_, err := w.Write([]byte(chunk))
				assert.NoError(t, err)
			}
			for _, want := range tc.want {
				assert.Contains(t, out.String(), want)
			}
		})
	}

	t.Run("below logger level dropped", func(t *testing.T) {
		var out bytes.Buffer
		w := newLogWriter(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelWarn})))
		_, err := w.Write([]byte(`{"level":"info","msg":"quiet"}` + "\n"))
		assert.NoError(t, err)
		assert.Empty(t, out.String())
	})
}
