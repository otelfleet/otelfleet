package validation_test

import (
	"bytes"
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/gorilla/mux"
	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/services/otlp"
	"github.com/otelfleet/otelfleet/pkg/services/validation"
	"github.com/otelfleet/otelfleet/pkg/util/serviceutil"
	"github.com/otelfleet/otelfleet/pkg/weaver"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
	resourcepb "go.opentelemetry.io/proto/otlp/resource/v1"
	"google.golang.org/protobuf/proto"
)

type noopTracers struct{}

func (noopTracers) Provider(serviceutil.Module) trace.TracerProvider {
	return noop.NewTracerProvider()
}

func validationConfig(t *testing.T) *config.ValidationConfig {
	t.Helper()
	registry, err := filepath.Abs("../../weaver/testdata/registry")
	require.NoError(t, err)
	t.Chdir("../../..")
	if _, err := os.Stat("plugins/plugin_weaver"); err != nil {
		t.Skip("plugins/plugin_weaver not built; run make build-plugin-weaver")
	}
	cfg := &config.ValidationConfig{Registry: registry, CacheDir: t.TempDir()}
	cfg.Sanitize()
	require.NoError(t, cfg.Validate())
	return cfg
}

func unitDriftExport(t *testing.T) []byte {
	t.Helper()
	body, err := proto.Marshal(&colmetricspb.ExportMetricsServiceRequest{ResourceMetrics: []*metricspb.ResourceMetrics{{
		Resource: &resourcepb.Resource{Attributes: []*commonpb.KeyValue{{
			Key:   "service.name",
			Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "foo"}},
		}}},
		ScopeMetrics: []*metricspb.ScopeMetrics{{Metrics: []*metricspb.Metric{{
			Name: "foo.requests",
			Unit: "s",
			Data: &metricspb.Metric_Sum{Sum: &metricspb.Sum{
				IsMonotonic: true,
				DataPoints: []*metricspb.NumberDataPoint{{Attributes: []*commonpb.KeyValue{{
					Key:   "foo.kind",
					Value: &commonpb.AnyValue{Value: &commonpb.AnyValue_StringValue{StringValue: "bar"}},
				}}}},
			}},
		}}}},
	}}})
	require.NoError(t, err)
	return body
}

func TestUnitDriftEndToEnd(t *testing.T) {
	cfg := validationConfig(t)
	logger := slog.Default()

	svc, err := validation.New(validation.Options{
		Config: cfg,
		Logger: logger,
		OpenChecker: func(ctx context.Context, onFinding func(weaver.Finding)) (validation.Checker, error) {
			return weaver.NewCLI(ctx, weaver.CLIOptions{
				Binary:    cfg.Plugin(),
				Registry:  cfg.Registry,
				CacheDir:  cfg.CacheDir,
				OnFinding: onFinding,
				Logger:    logger,
			})
		},
	})
	require.NoError(t, err)
	otlpCfg := &config.OTLPConfig{}
	otlpCfg.Sanitize("localhost:0")
	otlpSvc := otlp.NewServer(otlpCfg, authenticator.NewNoop(), otlp.Sinks{MetricsObserver: svc.Observer()})

	router := mux.NewRouter()
	inst := otelfleet_svc.NewHTTPInstrumentation(router, logger, noopTracers{})
	inst.Authenticator = authenticator.NewNoop()
	otlpSvc.ConfigureHTTP(inst.ForService(serviceutil.OTLP))
	svc.ConfigureHTTP(inst.ForService(serviceutil.Validation))
	srv := httptest.NewServer(router)
	t.Cleanup(srv.Close)

	require.NoError(t, services.StartAndAwaitRunning(t.Context(), svc))
	t.Cleanup(func() { assert.NoError(t, services.StopAndAwaitTerminated(context.Background(), svc)) })

	client := v1alpha1connect.NewValidationServiceClient(http.DefaultClient, srv.URL)
	body := unitDriftExport(t)
	var findings []*v1alpha1.Finding
	require.Eventually(t, func() bool {
		resp, err := http.Post(srv.URL+"/otlp/v1/metrics", "application/x-protobuf", bytes.NewReader(body))
		require.NoError(t, err)
		_ = resp.Body.Close()
		require.Equal(t, http.StatusOK, resp.StatusCode)

		list, err := client.ListFindings(t.Context(), connect.NewRequest(&v1alpha1.ListFindingsRequest{SignalName: "foo.requests"}))
		require.NoError(t, err)
		findings = list.Msg.GetFindings()
		return len(findings) > 0
	}, 2*time.Minute, 500*time.Millisecond)

	var unitMismatch *v1alpha1.Finding
	for _, f := range findings {
		if f.GetId() == "unit_mismatch" {
			unitMismatch = f
		}
	}
	require.NotNil(t, unitMismatch, "findings: %v", findings)
	assert.Equal(t, "foo", unitMismatch.GetServiceName())
	assert.Equal(t, validation.OriginWeaver, unitMismatch.GetOrigin())
}
