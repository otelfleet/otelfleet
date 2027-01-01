package logutil_test

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/otelfleet/otelfleet/pkg/logutil"
)

func TestFromContext(t *testing.T) {
	t.Parallel()
	t.Run("no logger set returns a discard logger", func(t *testing.T) {
		l := logutil.FromContext(context.Background())

		assert.False(t, l.Enabled(context.Background(), slog.LevelError))
	})

	t.Run("returns the logger set with WithContext", func(t *testing.T) {
		var buf bytes.Buffer
		l := slog.New(slog.NewTextHandler(&buf, nil))

		got := logutil.FromContext(logutil.WithContext(context.Background(), l))
		got.Info("foo")

		assert.Same(t, l, got)
		assert.Contains(t, buf.String(), "foo")
	})
}
