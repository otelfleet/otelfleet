// Package plugin runs embedded plugins as go-plugin processes.
// go-plugin gRPC carries lifecycle only; data crosses as the plugin's
// native HTTP API on a unix socket owned by otelfleet.
package plugin

import (
	"context"

	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/grpc"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
)

type Kind string

const (
	KindMetrics Kind = "metrics"
	KindLogs    Kind = "logs"
	KindTraces  Kind = "traces"
	KindWeaver  Kind = "weaver"
)

// Handshake.ProtocolVersion must be bumped on any breaking change to plugin.proto.
var Handshake = goplugin.HandshakeConfig{
	ProtocolVersion:  1,
	MagicCookieKey:   "OTELFLEET_PLUGIN",
	MagicCookieValue: "c6583513-7e82-41fe-a0fc-2917d2df7737",
}

const pluginName = "plugin"

func NewPluginSet(server pluginv1alpha1.PluginServer) goplugin.PluginSet {
	return goplugin.PluginSet{pluginName: &grpcPlugin{server: server}}
}

type grpcPlugin struct {
	goplugin.NetRPCUnsupportedPlugin
	server pluginv1alpha1.PluginServer
}

type remotePlugin struct {
	client  pluginv1alpha1.PluginClient
	exitedC <-chan struct{}
}

func (p *grpcPlugin) GRPCServer(_ *goplugin.GRPCBroker, s *grpc.Server) error {
	pluginv1alpha1.RegisterPluginServer(s, p.server)
	return nil
}

// GRPCClient's ctx is canceled by go-plugin when the plugin process exits.
func (p *grpcPlugin) GRPCClient(ctx context.Context, _ *goplugin.GRPCBroker, cc *grpc.ClientConn) (any, error) {
	return &remotePlugin{
		client:  pluginv1alpha1.NewPluginClient(cc),
		exitedC: ctx.Done(),
	}, nil
}
