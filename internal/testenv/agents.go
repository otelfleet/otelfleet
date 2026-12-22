package testenv

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/google/uuid"
	"github.com/open-telemetry/opamp-go/client/types"
	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/otelfleet/otelfleet/internal/testenv/opamp"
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

func (p *agentPool) Add(context.Context) error {
	uid := types.InstanceUid(uuid.New())
	logger := p.logger.With("instance_uid", uuid.UUID(uid).String())
	agent := &pooledAgent{}

	p.mu.Lock()
	defer p.mu.Unlock()
	if p.stopped {
		return errors.New("agent pool is stopped")
	}
	client, err := opamp.StartClient(p.ctx, &opamp.Configuration{
		ServerURL:   p.serverURL,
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
