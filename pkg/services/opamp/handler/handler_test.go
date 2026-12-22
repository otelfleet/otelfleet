package handler

import (
	"context"
	"testing"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBuildTelemetryOptionsScheme(t *testing.T) {
	for _, tc := range []struct {
		name         string
		advertiseTLS bool
		want         string
	}{
		{name: "plain", advertiseTLS: false, want: "http://foo:1/otlp/v1/metrics"},
		{name: "advertise tls", advertiseTLS: true, want: "https://foo:1/otlp/v1/metrics"},
	} {
		otlp := &config.OTLPConfig{}
		otlp.Sanitize("foo:1")
		otlp.AdvertiseTLS = tc.advertiseTLS
		h := &CollectorHandler{otlpConfig: otlp}

		offers, err := h.buildTelemetryOptions(context.Background(), nil, &protobufs.AgentToServer{
			Capabilities: uint64(protobufs.AgentCapabilities_AgentCapabilities_ReportsOwnMetrics),
		})

		require.NoError(t, err, tc.name)
		assert.Equal(t, tc.want, offers.OwnMetrics.DestinationEndpoint, tc.name)
		assert.Nil(t, offers.OwnMetrics.Certificate, tc.name)
		assert.Nil(t, offers.OwnMetrics.Tls, tc.name)
	}
}
