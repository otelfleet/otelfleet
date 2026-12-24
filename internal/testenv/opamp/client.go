package opamp

import (
	"context"
	"encoding/hex"
	"fmt"
	"log/slog"
	"net/http"
	"sync"

	"github.com/open-telemetry/opamp-go/client"
	"github.com/open-telemetry/opamp-go/client/types"
	"github.com/open-telemetry/opamp-go/protobufs"
)

type Configuration struct {
	ServerURL string
	// Header is sent with the connection request, e.g. the X-Token bootstrap token.
	Header       http.Header
	InstanceUID  types.InstanceUid
	Description  *protobufs.AgentDescription
	Capabilities protobufs.AgentCapabilities
	// Health is required when Capabilities includes ReportsHealth.
	Health          *protobufs.ComponentHealth
	EffectiveConfig *protobufs.EffectiveConfig
	Logger          *slog.Logger
	Hooks           Hooks
}

// Hooks left nil fall back to the client's default behaviour.
type Hooks struct {
	OnConnect       func(ctx context.Context)
	OnConnectFailed func(ctx context.Context, err error)
	OnError         func(ctx context.Context, err *protobufs.ServerErrorResponse)
	OnMessage       func(ctx context.Context, msg *types.MessageData)
	OnCommand       func(ctx context.Context, cmd *protobufs.ServerToAgentCommand) error
	// ApplyRemoteConfig returns the effective config that results from applying cfg.
	// The default adopts the remote config map as the effective config.
	ApplyRemoteConfig func(ctx context.Context, cfg *protobufs.AgentRemoteConfig) (*protobufs.EffectiveConfig, error)
}

type Client struct {
	client.OpAMPClient
	uid    types.InstanceUid
	logger *slog.Logger
	hooks  Hooks

	connectOnce sync.Once
	connectedC  chan struct{}

	stopOnce sync.Once
	stopErr  error

	effectiveMu sync.Mutex
	effective   *protobufs.EffectiveConfig
}

func StartClient(ctx context.Context, cfg *Configuration) (*Client, error) {
	logger := cfg.Logger
	if logger == nil {
		logger = slog.Default()
	}
	c := &Client{
		OpAMPClient: client.NewWebSocket(opampLogger{l: logger}),
		uid:         cfg.InstanceUID,
		logger:      logger,
		hooks:       cfg.Hooks,
		connectedC:  make(chan struct{}),
		effective:   cfg.EffectiveConfig,
	}
	if c.hooks.ApplyRemoteConfig == nil {
		c.hooks.ApplyRemoteConfig = adoptRemoteConfig
	}
	if err := c.SetAgentDescription(cfg.Description); err != nil {
		return nil, fmt.Errorf("setting agent description: %w", err)
	}
	if cfg.Health != nil {
		if err := c.SetHealth(cfg.Health); err != nil {
			return nil, fmt.Errorf("setting agent health: %w", err)
		}
	}
	caps := cfg.Capabilities
	if err := c.SetCapabilities(&caps); err != nil {
		return nil, fmt.Errorf("setting agent capabilities: %w", err)
	}
	if err := c.Start(ctx, types.StartSettings{
		OpAMPServerURL: cfg.ServerURL,
		Header:         cfg.Header,
		InstanceUid:    cfg.InstanceUID,
		Callbacks: types.Callbacks{
			OnConnect:          c.onConnect,
			OnConnectFailed:    c.hooks.OnConnectFailed,
			OnError:            c.hooks.OnError,
			OnMessage:          c.onMessage,
			OnCommand:          c.hooks.OnCommand,
			GetEffectiveConfig: c.getEffectiveConfig,
		},
	}); err != nil {
		return nil, fmt.Errorf("starting opamp client: %w", err)
	}
	return c, nil
}

// ID matches the collector ID the otelfleet server assigns to the agent.
func (c *Client) ID() string {
	return hex.EncodeToString(c.uid[:])
}

// Connected is closed after the first successful connection to the server.
func (c *Client) Connected() <-chan struct{} {
	return c.connectedC
}

// Stop is safe to call more than once. The underlying opamp-go client blocks forever on a second Stop.
func (c *Client) Stop(ctx context.Context) error {
	c.stopOnce.Do(func() {
		c.stopErr = c.OpAMPClient.Stop(ctx)
	})
	return c.stopErr
}

func (c *Client) EffectiveConfig() *protobufs.EffectiveConfig {
	c.effectiveMu.Lock()
	defer c.effectiveMu.Unlock()
	return c.effective
}

func (c *Client) onConnect(ctx context.Context) {
	c.connectOnce.Do(func() { close(c.connectedC) })
	if c.hooks.OnConnect != nil {
		c.hooks.OnConnect(ctx)
	}
}

func (c *Client) onMessage(ctx context.Context, msg *types.MessageData) {
	if c.hooks.OnMessage != nil {
		c.hooks.OnMessage(ctx, msg)
	}
	if msg.RemoteConfig != nil {
		c.applyRemoteConfig(ctx, msg.RemoteConfig)
	}
}

func (c *Client) applyRemoteConfig(ctx context.Context, remote *protobufs.AgentRemoteConfig) {
	status := &protobufs.RemoteConfigStatus{
		LastRemoteConfigHash: remote.GetConfigHash(),
		Status:               protobufs.RemoteConfigStatuses_RemoteConfigStatuses_APPLIED,
	}
	effective, err := c.hooks.ApplyRemoteConfig(ctx, remote)
	if err != nil {
		status.Status = protobufs.RemoteConfigStatuses_RemoteConfigStatuses_FAILED
		status.ErrorMessage = err.Error()
	} else {
		c.effectiveMu.Lock()
		c.effective = effective
		c.effectiveMu.Unlock()
	}
	if err := c.SetRemoteConfigStatus(status); err != nil {
		c.logger.ErrorContext(ctx, "failed to set remote config status", "err", err)
	}
	if err := c.UpdateEffectiveConfig(ctx); err != nil {
		c.logger.ErrorContext(ctx, "failed to update effective config", "err", err)
	}
}

func (c *Client) getEffectiveConfig(context.Context) (*protobufs.EffectiveConfig, error) {
	return c.EffectiveConfig(), nil
}

func adoptRemoteConfig(_ context.Context, remote *protobufs.AgentRemoteConfig) (*protobufs.EffectiveConfig, error) {
	return &protobufs.EffectiveConfig{ConfigMap: remote.GetConfig()}, nil
}

type opampLogger struct {
	l *slog.Logger
}

func (l opampLogger) Debugf(ctx context.Context, format string, v ...any) {
	l.l.DebugContext(ctx, fmt.Sprintf(format, v...))
}

func (l opampLogger) Errorf(ctx context.Context, format string, v ...any) {
	l.l.ErrorContext(ctx, fmt.Sprintf(format, v...))
}
