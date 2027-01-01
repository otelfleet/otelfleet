package opamp_test

import (
	"context"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"connectrpc.com/connect"
	"github.com/open-telemetry/opamp-go/client/types"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/internal/testenv"
	"github.com/otelfleet/otelfleet/internal/testenv/opamp"
	deploymentv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/config"
	opampsvc "github.com/otelfleet/otelfleet/pkg/services/opamp"
	"github.com/otelfleet/otelfleet/pkg/util"
)

const (
	waitFor = 10 * time.Second
	tick    = 50 * time.Millisecond
)

func TestClient(t *testing.T) {
	cfg := &config.Config{
		HTTPListenAddr: "127.0.0.1:0",
		GRPCListenAddr: "127.0.0.1:0",
		Services:       []string{"gateway"},
		StorageConfig: &config.StorageConfig{
			File: &config.StorageConfigFilesystem{Path: "memory://"},
		},
		OpAMP: &config.OpAMPConfig{
			ListenAddr: "127.0.0.1:0",
		},
	}
	cfg.Sanitize()

	env := testenv.New(t, testenv.NewDefaultConfig(), cfg)
	env.Start(t)
	require.NoError(t, env.WaitForReady(t.Context()))
	t.Cleanup(func() {
		assert.NoError(t, env.Stop(context.Background()))
	})

	collectors := v1alpha1connect.NewCollectorServiceClient(env.HTTPClient(), env.HTTPURL())

	t.Run("registers the agent as a collector", func(t *testing.T) {
		t.Parallel()
		agent := StartClient(t, env, &opamp.Configuration{
			InstanceUID: util.NewInstanceUUID(),
			Description: description("foo"),
		})

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.ListCollectors(t.Context(), connect.NewRequest(&deploymentv1alpha1.ListCollectorsRequest{}))
			require.NoError(c, err)
			assert.Contains(c, collectorIDs(resp.Msg), agent.ID())

			collector, err := collectors.GetCollector(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorRequest{
				CollectorId: agent.ID(),
			}))
			require.NoError(c, err)
			assert.Equal(c, agent.ID(), collector.Msg.GetCollector().GetId())
			assert.NotEmpty(c, collector.Msg.GetCollector().GetFriendlyName())
			assert.Equal(c, map[string]string{"service.name": "foo"}, stringAttributes(collector.Msg.GetCollector().GetIdentifyingAttributes()))
		}, waitFor, tick)
	})

	t.Run("reports connection state", func(t *testing.T) {
		t.Parallel()
		agent := StartClient(t, env, &opamp.Configuration{
			InstanceUID: util.NewInstanceUUID(),
			Description: description("foo"),
		})

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{CollectorId: agent.ID()}))
			require.NoError(c, err)
			assert.Equal(c, deploymentv1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED, resp.Msg.GetStatus().GetConnStatus().GetState())
		}, waitFor, tick)

		require.NoError(t, agent.Stop(t.Context()))
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{CollectorId: agent.ID()}))
			require.NoError(c, err)
			assert.Equal(c, deploymentv1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED, resp.Msg.GetStatus().GetConnStatus().GetState())
		}, waitFor, tick)
	})

	t.Run("persists reported health", func(t *testing.T) {
		t.Parallel()
		agent := StartClient(t, env, &opamp.Configuration{
			InstanceUID:  util.NewInstanceUUID(),
			Description:  description("foo"),
			Capabilities: protobufs.AgentCapabilities_AgentCapabilities_ReportsHealth,
			Health: &protobufs.ComponentHealth{
				Healthy: false,
				Status:  "starting",
			},
		})
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{
				CollectorId: agent.ID(),
			}))
			require.NoError(c, err)
			assert.Equal(c, "starting", resp.Msg.GetStatus().GetHealth().GetStatus())
		}, waitFor, tick)

		require.NoError(t, agent.SetHealth(&protobufs.ComponentHealth{
			Healthy: true,
			Status:  "running",
		}))
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{
				CollectorId: agent.ID(),
			}))
			require.NoError(c, err)
			assert.True(c, resp.Msg.GetStatus().GetHealth().GetHealthy())
			assert.Equal(c, "running", resp.Msg.GetStatus().GetHealth().GetStatus())
		}, waitFor, tick)
	})

	t.Run("persists reported effective config", func(t *testing.T) {
		t.Parallel()
		body := []byte("receivers: {}\n")
		agent := StartClient(t, env, &opamp.Configuration{
			InstanceUID:  util.NewInstanceUUID(),
			Description:  description("foo"),
			Capabilities: protobufs.AgentCapabilities_AgentCapabilities_ReportsEffectiveConfig,
			EffectiveConfig: &protobufs.EffectiveConfig{
				ConfigMap: &protobufs.AgentConfigMap{
					ConfigMap: map[string]*protobufs.AgentConfigFile{
						"config.yaml": {Body: body, ContentType: "text/yaml"},
					},
				},
			},
		})

		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := collectors.Status(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorStatusRequest{
				CollectorId: agent.ID(),
			}))
			require.NoError(c, err)
			file := resp.Msg.GetStatus().GetEffectiveConfig().GetConfigMap().GetConfigMap()["config.yaml"]
			assert.Equal(c, body, file.GetBody())
			assert.Equal(c, "text/yaml", file.GetContentType())
		}, waitFor, tick)
	})

	t.Run("pushes an unchanged config once to agents that do not report remote config status", func(t *testing.T) {
		t.Parallel()
		var messages, pushes atomic.Int64
		agent := StartClient(t, env, &opamp.Configuration{
			InstanceUID: util.NewInstanceUUID(),
			Description: description("foo"),
			Capabilities: protobufs.AgentCapabilities_AgentCapabilities_AcceptsRemoteConfig |
				protobufs.AgentCapabilities_AgentCapabilities_ReportsEffectiveConfig |
				protobufs.AgentCapabilities_AgentCapabilities_ReportsHealth,
			Health:          &protobufs.ComponentHealth{Status: "starting"},
			EffectiveConfig: &protobufs.EffectiveConfig{},
			Hooks: opamp.Hooks{
				OnMessage: func(_ context.Context, msg *types.MessageData) {
					if msg.RemoteConfig != nil {
						pushes.Add(1)
					}
					messages.Add(1)
				},
			},
		})

		require.Eventually(t, func() bool { return messages.Load() >= 2 }, waitFor, tick)
		before := messages.Load()
		require.NoError(t, agent.SetHealth(&protobufs.ComponentHealth{Status: "running"}))
		require.Eventually(t, func() bool { return messages.Load() > before }, waitFor, tick)
		assert.Equal(t, int64(1), pushes.Load())
	})

	t.Run("rejects connections without a current bootstrap token", func(t *testing.T) {
		t.Parallel()
		token, err := env.CreateBootstrapToken(t.Context())
		require.NoError(t, err)
		id, _, _ := strings.Cut(token, ".")
		for name, header := range map[string]http.Header{
			"missing":      {},
			"malformed":    {opampsvc.TokenHeader: {"not-a-token"}},
			"wrong secret": {opampsvc.TokenHeader: {id + "." + strings.Repeat("0", 52)}},
		} {
			t.Run(name, func(t *testing.T) {
				t.Parallel()
				failed := make(chan error, 1)
				c, err := opamp.StartClient(t.Context(), &opamp.Configuration{
					ServerURL:   env.OpAMPURL(),
					Header:      header,
					InstanceUID: util.NewInstanceUUID(),
					Description: description("foo"),
					Hooks: opamp.Hooks{
						OnConnectFailed: func(_ context.Context, err error) {
							select {
							case failed <- err:
							default:
							}
						},
					},
				})
				require.NoError(t, err)
				t.Cleanup(func() {
					ctx, ca := context.WithTimeout(context.Background(), waitFor)
					defer ca()
					assert.NoError(t, c.Stop(ctx))
				})

				select {
				case err := <-failed:
					assert.Error(t, err)
				case <-c.Connected():
					assert.Fail(t, "agent connected without a valid token")
				case <-time.After(waitFor):
					assert.Fail(t, "connect failed hook was not called")
				}
			})
		}
	})

	t.Run("rejected connections get a 401", func(t *testing.T) {
		t.Parallel()
		httpURL := "http" + strings.TrimPrefix(env.OpAMPURL(), "ws")
		resp, err := env.HTTPClient().Post(httpURL, "application/x-protobuf", http.NoBody)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
	})

	t.Run("calls the connect failed hook when the server is unreachable", func(t *testing.T) {
		t.Parallel()
		failed := make(chan error, 1)
		c, err := opamp.StartClient(t.Context(), &opamp.Configuration{
			ServerURL:   "ws://127.0.0.1:1/v1/opamp",
			InstanceUID: util.NewInstanceUUID(),
			Description: description("foo"),
			Hooks: opamp.Hooks{
				OnConnectFailed: func(_ context.Context, err error) {
					select {
					case failed <- err:
					default:
					}
				},
			},
		})
		require.NoError(t, err)
		t.Cleanup(func() {
			ctx, ca := context.WithTimeout(context.Background(), waitFor)
			defer ca()
			assert.NoError(t, c.Stop(ctx))
		})

		select {
		case err := <-failed:
			assert.Error(t, err)
		case <-time.After(waitFor):
			assert.Fail(t, "connect failed hook was not called")
		}
	})

	t.Run("returns not found for an unknown collector", func(t *testing.T) {
		t.Parallel()
		_, err := collectors.GetCollector(t.Context(), connect.NewRequest(&deploymentv1alpha1.GetCollectorRequest{
			CollectorId: "foo",
		}))
		assert.Equal(t, connect.CodeNotFound, connect.CodeOf(err))
	})
}
