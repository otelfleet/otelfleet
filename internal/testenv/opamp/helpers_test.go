package opamp_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/internal/testenv"
	"github.com/otelfleet/otelfleet/internal/testenv/opamp"
	deploymentv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	opampsvc "github.com/otelfleet/otelfleet/pkg/services/opamp"
)

func StartClient(t *testing.T, env *testenv.Environment, cfg *opamp.Configuration) *opamp.Client {
	cfg.ServerURL = env.OpAMPURL()
	token, err := env.CreateBootstrapToken(t.Context())
	require.NoError(t, err)
	cfg.Header = http.Header{opampsvc.TokenHeader: {token}}
	c, err := opamp.StartClient(t.Context(), cfg)
	require.NoError(t, err)
	t.Cleanup(func() {
		ctx, ca := context.WithTimeout(context.Background(), waitFor)
		defer ca()
		assert.NoError(t, c.Stop(ctx))
	})
	select {
	case <-c.Connected():
	case <-time.After(waitFor):
		require.Fail(t, "opamp client did not connect")
	}
	return c
}

func description(serviceName string) *protobufs.AgentDescription {
	return &protobufs.AgentDescription{
		IdentifyingAttributes: []*protobufs.KeyValue{
			{
				Key:   "service.name",
				Value: &protobufs.AnyValue{Value: &protobufs.AnyValue_StringValue{StringValue: serviceName}},
			},
		},
	}
}

func collectorIDs(resp *deploymentv1alpha1.ListCollectorsResponse) []string {
	ids := make([]string, 0, len(resp.GetCollectors()))
	for _, c := range resp.GetCollectors() {
		ids = append(ids, c.GetDesc().GetId())
	}
	return ids
}

func stringAttributes(kvs []*deploymentv1alpha1.KeyValue) map[string]string {
	out := make(map[string]string, len(kvs))
	for _, kv := range kvs {
		out[kv.GetKey()] = kv.GetValue().GetStringValue()
	}
	return out
}
