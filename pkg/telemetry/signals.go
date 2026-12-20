package telemetry

import (
	"context"
	"log/slog"

	"github.com/otelfleet/otelfleet/pkg/logutil"
	"go.opentelemetry.io/contrib/bridges/otelslog"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/trace"
	tracenoop "go.opentelemetry.io/otel/trace/noop"
)

const scopeName = "github.com/otelfleet/otelfleet/pkg/telemetry"

// Logger writes to the process log and, for a valid layer/subject pair with a
// Provider in ctx, exports over OTLP.
func Logger(ctx context.Context, layer Layer, subject Subject) *slog.Logger {
	attrs := Attributes(layer, subject)
	stderr := logutil.FromContext(ctx).Handler().WithAttrs(slogAttrs(attrs))
	lp := layerFromContext(ctx, layer, subject)
	if lp == nil {
		return slog.New(stderr)
	}
	otlp := otelslog.NewHandler(scopeName,
		otelslog.WithLoggerProvider(lp.logs),
		otelslog.WithAttributes(attrs...),
	)
	return slog.New(slog.NewMultiHandler(otlp, stderr))
}

func Meter(ctx context.Context, layer Layer, subject Subject) metric.Meter {
	lp := layerFromContext(ctx, layer, subject)
	if lp == nil {
		return metricnoop.Meter{}
	}
	return lp.metrics.Meter(scopeName, metric.WithInstrumentationAttributes(Attributes(layer, subject)...))
}

func Tracer(ctx context.Context, layer Layer, subject Subject) trace.Tracer {
	lp := layerFromContext(ctx, layer, subject)
	if lp == nil {
		return tracenoop.Tracer{}
	}
	return lp.traces.Tracer(scopeName, trace.WithInstrumentationAttributes(Attributes(layer, subject)...))
}

func layerFromContext(ctx context.Context, layer Layer, subject Subject) *layerProviders {
	if err := Validate(layer, subject); err != nil {
		logutil.FromContext(ctx).Error("dropping layered telemetry",
			"layer", layer,
			"granularity", subject.Granularity(),
			"err", err,
		)
		return nil
	}
	p := providerFromContext(ctx)
	if p == nil {
		return nil
	}
	return p.layers[layer]
}

func slogAttrs(kvs []attribute.KeyValue) []slog.Attr {
	attrs := make([]slog.Attr, len(kvs))
	for i, kv := range kvs {
		attrs[i] = slog.String(string(kv.Key), kv.Value.AsString())
	}
	return attrs
}
