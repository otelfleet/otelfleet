package validation

import (
	"bytes"
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"connectrpc.com/connect"
	"github.com/grafana/dskit/services"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"

	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/testutil"
	"github.com/otelfleet/otelfleet/pkg/weaver"
)

func TestServiceSampling(t *testing.T) {
	t.Parallel()
	t.Run("one check per source per interval", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo"}, checker.checkedServices())

			time.Sleep(sampleInterval)
			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo", "foo"}, checker.checkedServices())
		})
	})

	t.Run("sources sampled independently", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			svc.Observe(metricsExport(t, "bar", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo", "bar"}, checker.checkedServices())
		})
	})

	t.Run("busy check worker skips and the next export retries", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			block := make(chan struct{})
			checker := &fakeChecker{block: block}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			svc.Observe(metricsExport(t, "bar", "a"), "")
			synctest.Wait()
			svc.Observe(metricsExport(t, "baz", "a"), "")
			synctest.Wait()
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			assert.Equal(t, uint64(1), resp.Msg.GetStatus().GetCheckSkipped())

			checker.set(func(f *fakeChecker) { f.block = nil })
			close(block)
			synctest.Wait()
			assert.Equal(t, []string{"foo", "bar"}, checker.checkedServices())

			svc.Observe(metricsExport(t, "baz", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo", "bar", "baz"}, checker.checkedServices())
		})
	})

	t.Run("full queue drops without blocking", func(t *testing.T) {
		svc := newService(t, openWith(&fakeChecker{}))
		for range queueSize + 1 {
			svc.Observe(metricsExport(t, "foo", "a"), "")
		}
		resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
		require.NoError(t, err)
		assert.Equal(t, uint64(1), resp.Msg.GetStatus().GetObserveDropped())
	})

	t.Run("observed body is copied", func(t *testing.T) {
		svc := newService(t, openWith(&fakeChecker{}))
		body := metricsExport(t, "foo", "a")
		want := bytes.Clone(body)
		svc.Observe(body, "gzip")
		clear(body)
		assert.Equal(t, export{body: want, encoding: "gzip"}, <-svc.queue)
	})
}

func TestServiceChecker(t *testing.T) {
	t.Parallel()
	t.Run("open failure retries with backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{}
			var calls atomic.Int32
			svc := newService(t, func(ctx context.Context, onFinding func(weaver.Finding)) (Checker, error) {
				if calls.Add(1) < 4 {
					return nil, errWeaver
				}
				return openWith(checker)(ctx, onFinding)
			})
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			st := resp.Msg.GetStatus()
			assert.Equal(t, v1alpha1.CheckerState_CHECKER_STATE_STARTING, st.GetState())
			assert.Equal(t, errWeaver.Error(), st.GetLastError())
			assert.Equal(t, int32(1), calls.Load())

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Empty(t, checker.checkedServices())

			time.Sleep(999 * time.Millisecond)
			assert.Equal(t, int32(1), calls.Load())
			time.Sleep(time.Second + time.Millisecond)
			assert.Equal(t, int32(2), calls.Load())
			time.Sleep(4 * time.Second)
			assert.Equal(t, int32(3), calls.Load())
			time.Sleep(8 * time.Second)
			synctest.Wait()
			assert.Equal(t, int32(4), calls.Load())
			resp, err = svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			st = resp.Msg.GetStatus()
			assert.Equal(t, v1alpha1.CheckerState_CHECKER_STATE_RUNNING, st.GetState())
			assert.Equal(t, "0.28.0", st.GetWeaverVersion())

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo"}, checker.checkedServices())
		})
	})

	t.Run("exited checker is closed and reopened with backoff", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			opened := make(chan *fakeChecker, 4)
			svc := newService(t, func(ctx context.Context, onFinding func(weaver.Finding)) (Checker, error) {
				c := &fakeChecker{exited: make(chan struct{})}
				opened <- c
				return openWith(c)(ctx, onFinding)
			})
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			first := <-opened
			close(first.exited)
			synctest.Wait()
			assert.True(t, first.closed.Load())
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			st := resp.Msg.GetStatus()
			assert.Equal(t, v1alpha1.CheckerState_CHECKER_STATE_STARTING, st.GetState())
			assert.Empty(t, st.GetWeaverVersion())

			time.Sleep(openMinBackoff - time.Millisecond)
			assert.Empty(t, opened)
			time.Sleep(openMinBackoff + time.Millisecond)
			synctest.Wait()
			require.Len(t, opened, 1)
			resp, err = svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			assert.Equal(t, v1alpha1.CheckerState_CHECKER_STATE_RUNNING, resp.Msg.GetStatus().GetState())

			// an immediate exit doubles the delay
			close((<-opened).exited)
			time.Sleep(2*openMinBackoff - time.Millisecond)
			assert.Empty(t, opened)
			time.Sleep(2*openMinBackoff + time.Millisecond)
			synctest.Wait()
			require.Len(t, opened, 1)

			// a long run resets the delay
			third := <-opened
			time.Sleep(openMaxBackoff)
			close(third.exited)
			time.Sleep(2 * openMinBackoff)
			synctest.Wait()
			require.Len(t, opened, 1)

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Equal(t, []string{"foo"}, (<-opened).checkedServices())
		})
	})

	t.Run("batch queued before the checker exits is skipped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			block := make(chan struct{})
			checker := &fakeChecker{block: block, exited: make(chan struct{})}
			var calls atomic.Int32
			svc := newService(t, func(ctx context.Context, onFinding func(weaver.Finding)) (Checker, error) {
				if calls.Add(1) > 1 {
					return nil, errWeaver
				}
				return openWith(checker)(ctx, onFinding)
			})
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			svc.Observe(metricsExport(t, "bar", "a"), "")
			synctest.Wait()
			close(checker.exited)
			synctest.Wait()
			close(block)
			synctest.Wait()

			assert.Equal(t, []string{"foo"}, checker.checkedServices())
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			assert.Equal(t, uint64(1), resp.Msg.GetStatus().GetCheckSkipped())
		})
	})

	t.Run("stop closes the checker", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{}
			svc := newService(t, openWith(checker))
			require.NoError(t, services.StartAndAwaitRunning(context.Background(), svc))
			synctest.Wait()

			require.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc))
			assert.True(t, checker.closed.Load())
		})
	})

	t.Run("close error of a live checker fails the service", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{closeErr: errClose}
			svc := newService(t, openWith(checker))
			require.NoError(t, services.StartAndAwaitRunning(context.Background(), svc))
			synctest.Wait()

			assert.Error(t, services.StopAndAwaitTerminated(context.Background(), svc))
			assert.ErrorIs(t, svc.FailureCase(), errClose)
		})
	})

	t.Run("checker exiting while stopping does not fail the service", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			drain := make(chan struct{})
			checker := &fakeChecker{drain: drain, exited: make(chan struct{}), closeErr: errClose}
			svc := newService(t, openWith(checker))
			require.NoError(t, services.StartAndAwaitRunning(context.Background(), svc))
			synctest.Wait()
			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()

			// the in-flight check holds stopping while the checker exits
			svc.StopAsync()
			synctest.Wait()
			close(checker.exited)
			close(drain)

			require.NoError(t, svc.AwaitTerminated(context.Background()))
			assert.True(t, checker.closed.Load())
		})
	})

	t.Run("check error counts and leaves the index unchanged", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{
				err: errWeaver,
				respond: func(*metricspb.ResourceMetrics) []weaver.Finding {
					return []weaver.Finding{unitMismatch("foo", "a")}
				},
			}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			st := resp.Msg.GetStatus()
			assert.Equal(t, uint64(1), st.GetCheckFailed())
			assert.Equal(t, errWeaver.Error(), st.GetLastError())
			assert.Nil(t, st.GetLastChecked())
			assert.Empty(t, listFindings(t, svc))
		})
	})
}

func TestServiceFindings(t *testing.T) {
	t.Parallel()
	t.Run("attributed by resource", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{respond: func(rm *metricspb.ResourceMetrics) []weaver.Finding {
				return []weaver.Finding{unitMismatch(sourceOfAttributes(rm.GetResource().GetAttributes()).ServiceName, "a")}
			}}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			svc.Observe(metricsExport(t, "bar", "a"), "")
			synctest.Wait()
			assert.ElementsMatch(t, []findingView{
				{Service: "foo", Metric: "a", ID: "unit_mismatch", Origin: OriginWeaver, Count: 1},
				{Service: "bar", Metric: "a", ID: "unit_mismatch", Origin: OriginWeaver, Count: 1},
			}, listFindings(t, svc))
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			assert.NotNil(t, resp.Msg.GetStatus().GetLastChecked())
		})
	})

	t.Run("unattributed finding is counted and dropped", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{respond: func(*metricspb.ResourceMetrics) []weaver.Finding {
				f := unitMismatch("foo", "a")
				f.Resource = map[string]string{}
				return []weaver.Finding{f}
			}}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a"), "")
			synctest.Wait()
			assert.Empty(t, listFindings(t, svc))
			resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
			require.NoError(t, err)
			assert.Equal(t, uint64(1), resp.Msg.GetStatus().GetFindingsUnattributed())
		})
	})

	t.Run("late missing_metric is indexed and prevents absence", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a", "b"), "")
			synctest.Wait()
			time.Sleep(time.Second)
			checker.onFinding(missingMetric("foo", "a"))
			assert.Equal(t, []findingView{
				{Service: "foo", Metric: "a", ID: idMissingMetric, Origin: OriginWeaver, Count: 1},
			}, listFindings(t, svc))

			sendFor(t, svc, absentAfter+2*sampleInterval, "foo", "b")
			for _, f := range listFindings(t, svc) {
				assert.NotEqual(t, idMetricAbsent, f.ID)
			}
		})
	})
}

// sendFor exports the metrics from service once per sample interval for d.
func sendFor(t *testing.T, svc *Service, d time.Duration, service string, metrics ...string) {
	t.Helper()
	for range d / sampleInterval {
		time.Sleep(sampleInterval)
		svc.Observe(metricsExport(t, service, metrics...), "")
		synctest.Wait()
	}
}

func TestServiceAbsent(t *testing.T) {
	t.Parallel()
	t.Run("metric stops while source continues, then reappears", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := newService(t, openWith(&fakeChecker{}))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a", "b"), "")
			synctest.Wait()
			sendFor(t, svc, absentAfter-sampleInterval, "foo", "b")
			assert.Empty(t, listFindings(t, svc))

			sendFor(t, svc, sampleInterval, "foo", "b")
			time.Sleep(time.Second)
			assert.Equal(t, []findingView{
				{Service: "foo", Metric: "a", ID: idMetricAbsent, Origin: OriginOtelfleet, Count: 1},
			}, listFindings(t, svc))

			svc.Observe(metricsExport(t, "foo", "a", "b"), "")
			synctest.Wait()
			time.Sleep(sampleInterval)
			synctest.Wait()
			assert.Equal(t, []findingView{
				{Service: "foo", Metric: "a", ID: idMetricAbsent, Origin: OriginOtelfleet, Count: 1, Resolved: true},
			}, listFindings(t, svc))
		})
	})

	t.Run("source stops entirely", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			svc := newService(t, openWith(&fakeChecker{}))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a", "b"), "")
			synctest.Wait()
			time.Sleep(2 * absentAfter)
			synctest.Wait()
			assert.Empty(t, listFindings(t, svc))
		})
	})

	t.Run("metric outside the registry is never absent", func(t *testing.T) {
		synctest.Test(t, func(t *testing.T) {
			checker := &fakeChecker{respond: func(*metricspb.ResourceMetrics) []weaver.Finding {
				return []weaver.Finding{missingMetric("foo", "a")}
			}}
			svc := newService(t, openWith(checker))
			testutil.StartService(t, context.Background(), svc)
			synctest.Wait()

			svc.Observe(metricsExport(t, "foo", "a", "b"), "")
			synctest.Wait()
			sendFor(t, svc, absentAfter+2*sampleInterval, "foo", "b")
			for _, f := range listFindings(t, svc) {
				assert.NotEqual(t, idMetricAbsent, f.ID)
			}
		})
	})
}

func TestServiceDisabled(t *testing.T) {
	t.Parallel()
	svc, err := New(Options{})
	require.NoError(t, err)
	assert.Nil(t, svc.Observer())
}
