package testenv

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"sync"

	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/client/types"
	"github.com/open-telemetry/opamp-go/protobufs"

	"github.com/otelfleet/otelfleet/internal/testenv/opamp"
	"github.com/otelfleet/otelfleet/internal/testenv/tui"
	opampsvc "github.com/otelfleet/otelfleet/pkg/services/opamp"
)

type pooledAgent struct {
	client    *opamp.Client
	connected bool
}

type agentPool struct {
	ctx       context.Context
	serverURL string
	logger    *slog.Logger
	changed   chan struct{}

	mu      sync.Mutex
	agents  map[types.InstanceUid]*pooledAgent
	stopped bool
}

func newAgentPool(ctx context.Context, serverURL string, logger *slog.Logger) *agentPool {
	return &agentPool{
		ctx:       context.WithoutCancel(ctx),
		serverURL: serverURL,
		logger:    logger,
		changed:   make(chan struct{}, 1),
		agents:    map[types.InstanceUid]*pooledAgent{},
	}
}

// Add starts an agent that connects with the token returned by createToken.
func (p *agentPool) Add(ctx context.Context, createToken tui.CreateTokenFunc) error {
	uid := types.InstanceUid(uuid.New())
	logger := p.logger.With("instance_uid", uuid.UUID(uid).String())
	agent := &pooledAgent{}
	token, err := createToken(ctx)
	if err != nil {
		logger.Error("agent token failed", "err", err)
		return err
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		return errors.New("agent pool is stopped")
	}
	client, err := opamp.StartClient(p.ctx, &opamp.Configuration{
		ServerURL:   p.serverURL,
		Header:      http.Header{opampsvc.TokenHeader: {token}},
		InstanceUID: uid,
		Description: &protobufs.AgentDescription{
			IdentifyingAttributes: []*protobufs.KeyValue{{
				Key:   "service.name",
				Value: &protobufs.AnyValue{Value: &protobufs.AnyValue_StringValue{StringValue: "testenv-agent"}},
			}},
		},
		Capabilities: protobufs.AgentCapabilities_AgentCapabilities_ReportsStatus |
			protobufs.AgentCapabilities_AgentCapabilities_ReportsEffectiveConfig |
			protobufs.AgentCapabilities_AgentCapabilities_AcceptsRemoteConfig |
			protobufs.AgentCapabilities_AgentCapabilities_ReportsRemoteConfig |
			protobufs.AgentCapabilities_AgentCapabilities_ReportsHealth,
		Health:          &protobufs.ComponentHealth{Healthy: true},
		EffectiveConfig: &protobufs.EffectiveConfig{},
		Logger:          logger,
		Hooks: opamp.Hooks{
			OnConnect: func(context.Context) {
				logger.Info("agent connected")
				p.setConnected(agent, true)
			},
			OnConnectFailed: func(_ context.Context, err error) {
				logger.Error("agent connect failed", "err", err)
				p.setConnected(agent, false)
			},
		},
	})
	if err != nil {
		logger.Error("agent start failed", "err", err)
		return err
	}
	agent.client = client
	p.agents[uid] = agent
	p.signal()
	logger.Info("agent started")
	return nil
}

func (p *agentPool) Count() (connected, requested int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, a := range p.agents {
		if a.connected {
			connected++
		}
	}
	return connected, len(p.agents)
}

func (p *agentPool) Changed() <-chan struct{} {
	return p.changed
}

func (p *agentPool) stop(ctx context.Context) error {
	var errs []error
	for _, c := range p.markStopped() {
		errs = append(errs, c.Stop(ctx))
	}
	return errors.Join(errs...)
}

func (p *agentPool) markStopped() []*opamp.Client {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.stopped = true
	clients := make([]*opamp.Client, 0, len(p.agents))
	for _, a := range p.agents {
		clients = append(clients, a.client)
	}
	return clients
}

func (p *agentPool) setConnected(agent *pooledAgent, connected bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	agent.connected = connected
	p.signal()
}

func (p *agentPool) signal() {
	select {
	case p.changed <- struct{}{}:
	default:
	}
}
