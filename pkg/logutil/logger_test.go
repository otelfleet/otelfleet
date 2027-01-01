package logutil

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestNewLoggerWithWriterFiltersByLevel(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		level   string
		dropped []string
		kept    []string
	}{
		{level: "info", dropped: []string{"debug-msg", "trace-msg"}, kept: []string{"info-msg"}},
		{level: "trace", kept: []string{"trace-msg", "debug-msg", "info-msg"}},
	} {
		var buf bytes.Buffer
		l := NewLoggerWithWriter(&buf, tc.level, "text")
		l.Log(t.Context(), LevelTrace, "trace-msg")
		l.Debug("debug-msg")
		l.Info("info-msg")
		for _, m := range tc.dropped {
			assert.NotContains(t, buf.String(), m, tc.level)
		}
		for _, m := range tc.kept {
			assert.Contains(t, buf.String(), m, tc.level)
		}
	}
}
