package telemetry

import (
	"context"
	"slices"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func TestValidate(t *testing.T) {
	subjects := map[Granularity]Subject{
		GranularityGlobal:    Global(),
		GranularityNamespace: Namespace("ns"),
		GranularityCollector: Collector("ns", "inst"),
		GranularityComponent: Component("ns", "inst", "receiver/otlp"),
	}
	want := map[Layer][]Granularity{
		LayerInternal:  {GranularityGlobal, GranularityNamespace},
		LayerFleet:     {GranularityGlobal, GranularityNamespace, GranularityCollector},
		LayerCollector: {GranularityNamespace, GranularityCollector, GranularityComponent},
	}
	for _, layer := range Layers {
		for g, subject := range subjects {
			assert.Equal(t, subject.Granularity(), g)
			err := Validate(layer, subject)
			if slices.Contains(want[layer], g) {
				assert.NoError(t, err, "%s/%s", layer, g)
			} else {
				assert.Error(t, err, "%s/%s", layer, g)
			}
		}
	}
}

func TestValidateMissingIDs(t *testing.T) {
	assert.Error(t, Validate(LayerCollector, Collector("", "inst")))
	assert.Error(t, Validate(LayerCollector, Component("ns", "", "receiver/otlp")))
	assert.Error(t, Validate(LayerCollector, Component("", "inst", "receiver/otlp")))
	assert.Error(t, Validate(Layer("bogus"), Global()))
}

func TestSignalsCarrySubject(t *testing.T) {
	logs := &logRecorder{}
	metrics := &metricRecorder{}
	traces := tracetest.NewInMemoryExporter()
	lp := newLayerProvidersFromExporters(resource.Empty(), logs, metrics, traces)
	p := &Provider{layers: map[Layer]*layerProviders{LayerCollector: lp}}
	ctx := WithProvider(t.Context(), p)

	subject := Component("ns", "inst", "receiver/otlp")
	want := attribute.NewSet(Attributes(LayerCollector, subject)...)

	Logger(ctx, LayerCollector, subject).Info("hello", string(AttrInstanceID), "spoofed")

	counter, err := Meter(ctx, LayerCollector, subject).Int64Counter("requests")
	require.NoError(t, err)
	counter.Add(ctx, 1, metric.WithAttributes(attribute.String("route", "/v1/logs")))

	_, span := Tracer(ctx, LayerCollector, subject).Start(ctx, "op")
	span.End()

	require.NoError(t, lp.logs.ForceFlush(ctx))
	require.NoError(t, lp.metrics.ForceFlush(ctx))
	require.NoError(t, lp.traces.ForceFlush(ctx))

	require.Len(t, logs.records, 1)
	var logAttrs []attribute.KeyValue
	logs.records[0].WalkAttributes(func(kv attribute.KeyValue) bool {
		logAttrs = append(logAttrs, kv)
		return true
	})
	assertSubset(t, want, attribute.NewSet(logAttrs...))

	spans := traces.GetSpans()
	require.Len(t, spans, 1)
	assertSubset(t, want, attribute.NewSet(spans[0].Attributes...))

	require.Len(t, metrics.exported, 1)
	sum := metrics.exported[0].ScopeMetrics[0].Metrics[0].Data.(metricdata.Sum[int64])
	pointAttrs := sum.DataPoints[0].Attributes
	assertSubset(t, want, pointAttrs)
	route, _ := pointAttrs.Value("route")
	assert.Equal(t, "/v1/logs", route.AsString())
}

func TestInvalidPairExportsNothing(t *testing.T) {
	traces := tracetest.NewInMemoryExporter()
	lp := newLayerProvidersFromExporters(resource.Empty(), &logRecorder{}, &metricRecorder{}, traces)
	p := &Provider{layers: map[Layer]*layerProviders{LayerCollector: lp}}
	ctx := WithProvider(t.Context(), p)

	_, span := Tracer(ctx, LayerCollector, Global()).Start(ctx, "op")
	span.End()
	require.NoError(t, lp.traces.ForceFlush(ctx))
	assert.Empty(t, traces.GetSpans())
}

func assertSubset(t *testing.T, want, got attribute.Set) {
	t.Helper()
	for iter := want.Iter(); iter.Next(); {
		kv := iter.Attribute()
		v, ok := got.Value(kv.Key)
		if assert.True(t, ok, "missing %s", kv.Key) {
			assert.Equal(t, kv.Value.AsString(), v.AsString(), "%s", kv.Key)
		}
	}
}

type logRecorder struct {
	mu      sync.Mutex
	records []sdklog.Record
}

func (r *logRecorder) Export(_ context.Context, records []sdklog.Record) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, rec := range records {
		r.records = append(r.records, rec.Clone())
	}
	return nil
}

func (*logRecorder) Shutdown(context.Context) error   { return nil }
func (*logRecorder) ForceFlush(context.Context) error { return nil }

type metricRecorder struct {
	mu       sync.Mutex
	exported []metricdata.ResourceMetrics
}

func (*metricRecorder) Temporality(k sdkmetric.InstrumentKind) metricdata.Temporality {
	return sdkmetric.DefaultTemporalitySelector(k)
}

func (*metricRecorder) Aggregation(k sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(k)
}

func (r *metricRecorder) Export(_ context.Context, rm *metricdata.ResourceMetrics) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.exported = append(r.exported, *rm)
	return nil
}

func (*metricRecorder) Shutdown(context.Context) error   { return nil }
func (*metricRecorder) ForceFlush(context.Context) error { return nil }
