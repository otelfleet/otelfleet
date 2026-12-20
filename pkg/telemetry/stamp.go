package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

// The layer and subject live on the instrumentation scope. The stampers copy
// them onto every record, overwriting caller-set attributes with the same key.

type scopeLogStamper struct{}

func (scopeLogStamper) OnEmit(_ context.Context, r *sdklog.Record) error {
	scope := r.InstrumentationScope().Attributes
	r.AddAttributes(scope.ToSlice()...)
	return nil
}

func (scopeLogStamper) Enabled(context.Context, sdklog.EnabledParameters) bool { return true }
func (scopeLogStamper) Shutdown(context.Context) error                         { return nil }
func (scopeLogStamper) ForceFlush(context.Context) error                       { return nil }

type scopeSpanStamper struct{}

func (scopeSpanStamper) OnStart(_ context.Context, s sdktrace.ReadWriteSpan) {
	scope := s.InstrumentationScope().Attributes
	s.SetAttributes(scope.ToSlice()...)
}

func (scopeSpanStamper) OnEnd(sdktrace.ReadOnlySpan)      {}
func (scopeSpanStamper) Shutdown(context.Context) error   { return nil }
func (scopeSpanStamper) ForceFlush(context.Context) error { return nil }

type scopeMetricStamper struct{ sdkmetric.Exporter }

func (e scopeMetricStamper) Export(ctx context.Context, rm *metricdata.ResourceMetrics) error {
	for _, sm := range rm.ScopeMetrics {
		scope := sm.Scope.Attributes.ToSlice()
		if len(scope) == 0 {
			continue
		}
		for _, m := range sm.Metrics {
			stampAggregation(m.Data, scope)
		}
	}
	return e.Exporter.Export(ctx, rm)
}

func stampAggregation(data metricdata.Aggregation, scope []attribute.KeyValue) {
	switch d := data.(type) {
	case metricdata.Sum[int64]:
		stamp(d.DataPoints, pointAttrs[int64], scope)
	case metricdata.Sum[float64]:
		stamp(d.DataPoints, pointAttrs[float64], scope)
	case metricdata.Gauge[int64]:
		stamp(d.DataPoints, pointAttrs[int64], scope)
	case metricdata.Gauge[float64]:
		stamp(d.DataPoints, pointAttrs[float64], scope)
	case metricdata.Histogram[int64]:
		stamp(d.DataPoints, histogramAttrs[int64], scope)
	case metricdata.Histogram[float64]:
		stamp(d.DataPoints, histogramAttrs[float64], scope)
	case metricdata.ExponentialHistogram[int64]:
		stamp(d.DataPoints, expHistogramAttrs[int64], scope)
	case metricdata.ExponentialHistogram[float64]:
		stamp(d.DataPoints, expHistogramAttrs[float64], scope)
	case metricdata.Summary:
		stamp(d.DataPoints, summaryAttrs, scope)
	}
}

func stamp[P any](points []P, attrs func(*P) *attribute.Set, scope []attribute.KeyValue) {
	for i := range points {
		set := attrs(&points[i])
		*set = attribute.NewSet(append(set.ToSlice(), scope...)...)
	}
}

func pointAttrs[N int64 | float64](p *metricdata.DataPoint[N]) *attribute.Set { return &p.Attributes }

func histogramAttrs[N int64 | float64](p *metricdata.HistogramDataPoint[N]) *attribute.Set {
	return &p.Attributes
}

func expHistogramAttrs[N int64 | float64](p *metricdata.ExponentialHistogramDataPoint[N]) *attribute.Set {
	return &p.Attributes
}

func summaryAttrs(p *metricdata.SummaryDataPoint) *attribute.Set { return &p.Attributes }
