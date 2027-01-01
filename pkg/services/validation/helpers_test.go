package validation

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/grafana/dskit/services"
	"github.com/stretchr/testify/require"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/proto"

	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/weaver"
)

const (
	sampleInterval = time.Minute
	absentAfter    = 10 * time.Minute
)

var (
	errWeaver = errors.New("weaver failed")
	errClose  = errors.New("close failed")
)

func testConfig() *config.ValidationConfig {
	return &config.ValidationConfig{
		SampleInterval: sampleInterval,
		AbsentAfter:    absentAfter,
	}
}

// fakeChecker calls onFinding before CheckMetrics returns, as weaver.Client does.
type fakeChecker struct {
	onFinding func(weaver.Finding)

	mu       sync.Mutex
	respond  func(*metricspb.ResourceMetrics) []weaver.Finding
	err      error
	block    chan struct{}
	drain    chan struct{}
	requests []*colmetricspb.ExportMetricsServiceRequest

	exited   chan struct{}
	closed   atomic.Bool
	closeErr error
}

func (f *fakeChecker) CheckMetrics(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) error {
	f.mu.Lock()
	f.requests = append(f.requests, proto.Clone(req).(*colmetricspb.ExportMetricsServiceRequest))
	block, drain, respond, err := f.block, f.drain, f.respond, f.err
	f.mu.Unlock()
	if drain != nil {
		<-drain
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	if err != nil {
		return err
	}
	if respond != nil {
		for _, rm := range req.GetResourceMetrics() {
			for _, finding := range respond(rm) {
				f.onFinding(finding)
			}
		}
	}
	return nil
}

func (f *fakeChecker) Close(context.Context) error {
	f.closed.Store(true)
	return f.closeErr
}

func (f *fakeChecker) Exited() <-chan struct{} { return f.exited }

func (f *fakeChecker) Version(context.Context) (string, error) { return "0.28.0", nil }

// checkedServices returns the service.name of every ResourceMetrics checked so far, in order.
func (f *fakeChecker) checkedServices() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for _, req := range f.requests {
		for _, rm := range req.GetResourceMetrics() {
			out = append(out, sourceOfAttributes(rm.GetResource().GetAttributes()).ServiceName)
		}
	}
	return out
}

func (f *fakeChecker) set(fn func(*fakeChecker)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func openWith(c *fakeChecker) OpenChecker {
	return func(_ context.Context, onFinding func(weaver.Finding)) (Checker, error) {
		c.onFinding = onFinding
		return c, nil
	}
}

func newService(t *testing.T, open OpenChecker) *Service {
	t.Helper()
	svc, err := New(Options{Config: testConfig(), Logger: slog.New(slog.DiscardHandler), OpenChecker: open})
	require.NoError(t, err)
	return svc
}

func startService(t *testing.T, svc *Service) {
	t.Helper()
	require.NoError(t, services.StartAndAwaitRunning(context.Background(), svc))
	t.Cleanup(func() { require.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc)) })
}

func metricsExport(t *testing.T, service string, metrics ...string) []byte {
	t.Helper()
	rm := &metricspb.ResourceMetrics{
		Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{
			Key:   attrServiceName,
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: service}},
		}}},
		ScopeMetrics: []*metricspb.ScopeMetrics{{}},
	}
	for _, name := range metrics {
		rm.ScopeMetrics[0].Metrics = append(rm.ScopeMetrics[0].Metrics, &metricspb.Metric{
			Name: name,
			Unit: "s",
			Data: &metricspb.Metric_Gauge{Gauge: &metricspb.Gauge{DataPoints: []*metricspb.NumberDataPoint{{}}}},
		})
	}
	body, err := proto.Marshal(&colmetricspb.ExportMetricsServiceRequest{ResourceMetrics: []*metricspb.ResourceMetrics{rm}})
	require.NoError(t, err)
	return body
}

func missingMetric(service, metric string) weaver.Finding {
	return weaver.Finding{
		Resource:   map[string]string{attrServiceName: service},
		SampleType: weaver.SampleTypeMetric,
		SignalType: "metric",
		SignalName: metric,
		ID:         idMissingMetric,
		Level:      weaver.LevelViolation,
		Message:    "Metric does not exist in the registry.",
		Count:      1,
	}
}

func unitMismatch(service, metric string) weaver.Finding {
	return weaver.Finding{
		Resource:   map[string]string{attrServiceName: service},
		SampleType: weaver.SampleTypeMetric,
		SignalType: "metric",
		SignalName: metric,
		ID:         "unit_mismatch",
		Level:      weaver.LevelViolation,
		Message:    "Unit should be '{request}', but found 's'.",
		Context:    map[string]string{"expected": "{request}", "unit": "s"},
		Count:      1,
	}
}

func undefinedEnumVariant(service, metric, value string) weaver.Finding {
	return weaver.Finding{
		Resource:   map[string]string{attrServiceName: service},
		SampleType: weaver.SampleTypeAttribute,
		SignalType: "metric",
		SignalName: metric,
		ID:         "undefined_enum_variant",
		Level:      weaver.LevelInformation,
		Message:    "Enum attribute 'foo.size' has value '" + value + "' which is not documented.",
		Context:    map[string]string{ctxAttributeKey: "foo.size", "attribute_value": value},
		Count:      1,
	}
}

type findingView struct {
	Service  string
	Metric   string
	ID       string
	Origin   string
	Count    uint64
	Resolved bool
}

func listFindings(t *testing.T, svc *Service) []findingView {
	t.Helper()
	resp, err := svc.ListFindings(context.Background(), connect.NewRequest(&v1alpha1.ListFindingsRequest{IncludeResolved: true}))
	require.NoError(t, err)
	var out []findingView
	for _, f := range resp.Msg.GetFindings() {
		out = append(out, findingView{
			Service:  f.GetServiceName(),
			Metric:   f.GetSignalName(),
			ID:       f.GetId(),
			Origin:   f.GetOrigin(),
			Count:    f.GetCount(),
			Resolved: f.GetResolved(),
		})
	}
	return out
}

func getStatus(t *testing.T, svc *Service) *v1alpha1.ValidationStatus {
	t.Helper()
	resp, err := svc.GetStatus(context.Background(), connect.NewRequest(&v1alpha1.GetStatusRequest{}))
	require.NoError(t, err)
	return resp.Msg.GetStatus()
}
