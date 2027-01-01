package weaver

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"

	"github.com/stretchr/testify/assert"

	"github.com/otelfleet/otelfleet/pkg/testutil/otlptestutil"
)

type fakeCheck struct {
	findings []Finding
	err      error
	block    chan struct{}
	calls    atomic.Int32
}

func (f *fakeCheck) check(context.Context, []sample, []map[string]string) ([]Finding, error) {
	f.calls.Add(1)
	if f.block != nil {
		<-f.block
	}
	return f.findings, f.err
}

func newTestCLI(fake *fakeCheck) *CLI {
	return &CLI{
		check: fake.check,
		sem:   make(chan struct{}, maxConcurrent),
	}
}

func checkFoo(ctx context.Context, c *CLI) error {
	_, err := c.Check(ctx, otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("foo", otlptestutil.Gauge("bar", "s", nil))))
	return err
}

func TestChildEnv(t *testing.T) {
	t.Parallel()
	got := childEnv([]string{"FOO=1", "OTEL_FOO=x", "HOME=/foo"}, "/bar")
	assert.Equal(t, []string{"FOO=1", "HOME=/bar"}, got)
}

func TestCLICheck(t *testing.T) {
	t.Parallel()
	req := otlptestutil.MetricsRequest(otlptestutil.ResourceMetrics("foo", otlptestutil.Gauge("bar", "s", nil)))

	t.Run("returns findings", func(t *testing.T) {
		findings := []Finding{{ID: "foo"}, {ID: "bar"}}
		got, err := newTestCLI(&fakeCheck{findings: findings}).Check(t.Context(), req)
		assert.NoError(t, err)
		assert.Equal(t, findings, got)
	})

	t.Run("failed check", func(t *testing.T) {
		errCheck := errors.New("check failed")
		assert.ErrorIs(t, checkFoo(t.Context(), newTestCLI(&fakeCheck{err: errCheck})), errCheck)
	})

	t.Run("request without metrics is not checked", func(t *testing.T) {
		fake := &fakeCheck{}
		got, err := newTestCLI(fake).Check(t.Context(), otlptestutil.MetricsRequest())
		assert.NoError(t, err)
		assert.Empty(t, got)
		assert.Zero(t, fake.calls.Load())
	})

	t.Run("cancel while waiting for a free slot", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			fake := &fakeCheck{block: make(chan struct{})}
			c := newTestCLI(fake)
			for range maxConcurrent {
				go func() { assert.NoError(t, checkFoo(t.Context(), c)) }()
			}
			synctest.Wait()

			ctx, cancel := context.WithCancel(t.Context())
			errC := make(chan error, 1)
			go func() { errC <- checkFoo(ctx, c) }()
			synctest.Wait()
			assert.Empty(t, errC)

			cancel()
			assert.ErrorIs(t, <-errC, context.Canceled)
			assert.EqualValues(t, maxConcurrent, fake.calls.Load())
			close(fake.block)
			synctest.Wait()
		})
	})
}

func TestCLIClose(t *testing.T) {
	t.Parallel()
	synctest.Test(t, func(t *testing.T) {
		fake := &fakeCheck{block: make(chan struct{})}
		c := newTestCLI(fake)
		checkC := make(chan error, 1)
		go func() { checkC <- checkFoo(t.Context(), c) }()
		synctest.Wait()

		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		assert.ErrorIs(t, c.Close(canceled), context.Canceled)

		closeC := make(chan error, 1)
		go func() { closeC <- c.Close(t.Context()) }()
		synctest.Wait()
		assert.Empty(t, closeC, "Close returned with a check in flight")
		assert.ErrorIs(t, checkFoo(t.Context(), c), errClosed)

		close(fake.block)
		assert.NoError(t, <-checkC)
		assert.NoError(t, <-closeC)
	})
}

func TestStderrLog(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	log := newStderrLog(slog.New(slog.NewTextHandler(&out, &slog.HandlerOptions{Level: slog.LevelDebug})))
	for _, chunk := range []string{"loading ", "registry\n"} {
		_, err := log.Write([]byte(chunk))
		assert.NoError(t, err)
	}
	assert.Contains(t, out.String(), `level=DEBUG msg=weaver stderr="loading registry"`)
}
