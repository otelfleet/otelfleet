package telemetry

import (
	"context"
	"crypto/tls"
	"errors"
	"path"

	"go.opentelemetry.io/otel/exporters/otlp/otlplog/otlploghttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	sdklog "go.opentelemetry.io/otel/sdk/log"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
)

const DefaultBasePath = "/internal"

// TODO: authenticate otelfleet services against the internal endpoint.
type Config struct {
	Endpoint string
	BasePath string
	// nil sends plaintext HTTP.
	TLS      *tls.Config
	Resource *resource.Resource
}

func (c Config) urlPath(layer Layer, signal string) string {
	base := c.BasePath
	if base == "" {
		base = DefaultBasePath
	}
	return path.Join(base, string(layer), "v1", signal)
}

type layerProviders struct {
	logs    *sdklog.LoggerProvider
	metrics *sdkmetric.MeterProvider
	traces  *sdktrace.TracerProvider
}

type Provider struct {
	layers map[Layer]*layerProviders
}

func NewProvider(ctx context.Context, cfg Config) (*Provider, error) {
	p := &Provider{layers: make(map[Layer]*layerProviders, len(Layers))}
	for _, layer := range Layers {
		lp, err := newLayerProviders(ctx, cfg, layer)
		if err != nil {
			return nil, errors.Join(err, p.Shutdown(ctx))
		}
		p.layers[layer] = lp
	}
	return p, nil
}

func newLayerProviders(ctx context.Context, cfg Config, layer Layer) (*layerProviders, error) {
	res := cfg.Resource
	if res == nil {
		res = resource.Default()
	}

	logOpts := []otlploghttp.Option{
		otlploghttp.WithEndpoint(cfg.Endpoint),
		otlploghttp.WithURLPath(cfg.urlPath(layer, "logs")),
	}
	metricOpts := []otlpmetrichttp.Option{
		otlpmetrichttp.WithEndpoint(cfg.Endpoint),
		otlpmetrichttp.WithURLPath(cfg.urlPath(layer, "metrics")),
	}
	traceOpts := []otlptracehttp.Option{
		otlptracehttp.WithEndpoint(cfg.Endpoint),
		otlptracehttp.WithURLPath(cfg.urlPath(layer, "traces")),
	}
	if cfg.TLS != nil {
		logOpts = append(logOpts, otlploghttp.WithTLSClientConfig(cfg.TLS))
		metricOpts = append(metricOpts, otlpmetrichttp.WithTLSClientConfig(cfg.TLS))
		traceOpts = append(traceOpts, otlptracehttp.WithTLSClientConfig(cfg.TLS))
	} else {
		logOpts = append(logOpts, otlploghttp.WithInsecure())
		metricOpts = append(metricOpts, otlpmetrichttp.WithInsecure())
		traceOpts = append(traceOpts, otlptracehttp.WithInsecure())
	}

	logExporter, err := otlploghttp.New(ctx, logOpts...)
	if err != nil {
		return nil, err
	}
	metricExporter, err := otlpmetrichttp.New(ctx, metricOpts...)
	if err != nil {
		return nil, err
	}
	traceExporter, err := otlptracehttp.New(ctx, traceOpts...)
	if err != nil {
		return nil, err
	}
	return newLayerProvidersFromExporters(res, logExporter, metricExporter, traceExporter), nil
}

func newLayerProvidersFromExporters(
	res *resource.Resource,
	logs sdklog.Exporter,
	metrics sdkmetric.Exporter,
	traces sdktrace.SpanExporter,
) *layerProviders {
	return &layerProviders{
		logs: sdklog.NewLoggerProvider(
			sdklog.WithResource(res),
			sdklog.WithProcessor(scopeLogStamper{}),
			sdklog.WithProcessor(sdklog.NewBatchProcessor(logs)),
		),
		metrics: sdkmetric.NewMeterProvider(
			sdkmetric.WithResource(res),
			sdkmetric.WithReader(sdkmetric.NewPeriodicReader(scopeMetricStamper{metrics})),
		),
		traces: sdktrace.NewTracerProvider(
			sdktrace.WithResource(res),
			sdktrace.WithSpanProcessor(scopeSpanStamper{}),
			sdktrace.WithBatcher(traces),
		),
	}
}

func (p *Provider) Shutdown(ctx context.Context) error {
	var errs []error
	for _, lp := range p.layers {
		errs = append(errs,
			lp.logs.Shutdown(ctx),
			lp.metrics.Shutdown(ctx),
			lp.traces.Shutdown(ctx),
		)
	}
	return errors.Join(errs...)
}

type ctxKey struct{}

func WithProvider(ctx context.Context, p *Provider) context.Context {
	return context.WithValue(ctx, ctxKey{}, p)
}

func providerFromContext(ctx context.Context) *Provider {
	p, _ := ctx.Value(ctxKey{}).(*Provider)
	return p
}
