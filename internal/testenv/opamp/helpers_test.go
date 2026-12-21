package opamp_test

import (
	"context"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/client/types"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/otelfleet/otelfleet/internal/testenv"
	"github.com/otelfleet/otelfleet/internal/testenv/opamp"
	deploymentv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1/v1alpha1connect"
	eventv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/event/v1alpha1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func StartClient(t *testing.T, env *testenv.Environment, cfg *opamp.Configuration) *opamp.Client {
	cfg.ServerURL = env.OpAMPURL()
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

func newInstanceUID() types.InstanceUid {
	return types.InstanceUid(uuid.New())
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

func connState(t *testing.T, c *assert.CollectT, collectors v1alpha1connect.CollectorServiceClient, id string) deploymentv1alpha1.CollectorState {
	resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{
		CollectorId: id,
	}))
	require.NoError(c, err)
	return resp.Msg.GetStatus().GetConnStatus().GetState()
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

func eventReasons(events []*eventv1alpha1.Event, collectorID string) []string {
	var reasons []string
	for _, e := range events {
		for _, ref := range e.GetObjectRefs() {
			if ref.GetKey() == collectorID {
				reasons = append(reasons, e.GetDetails().GetReason())
			}
		}
	}
	return reasons
}
