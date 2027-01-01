package plugin

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	goplugin "github.com/hashicorp/go-plugin"
	"google.golang.org/protobuf/types/known/durationpb"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
)

type Options struct {
	Kind      Kind
	Plugin    string
	DataPath  string
	Retention time.Duration
	Logger    *slog.Logger
}

type Client struct {
	Options
	socketDir string
	transport *http.Transport

	plugin   *goplugin.Client
	protocol goplugin.ClientProtocol
	rpc      pluginv1alpha1.PluginClient
	exitedC  <-chan struct{}
	version  string
}

func Open(ctx context.Context, opts Options) (*Client, error) {
	// The HTTP socket isn't covered by go-plugin's mTLS; this dir's 0700 mode is its only protection.
	socketDir, err := os.MkdirTemp("", fmt.Sprintf("otelfleet-plugin-%s-", opts.Kind))
	if err != nil {
		return nil, fmt.Errorf("create socket dir: %w", err)
	}
	c := &Client{Options: opts, socketDir: socketDir}
	c.transport = c.newTransport()
	if err := c.start(ctx); err != nil {
		c.abort()
		return nil, err
	}
	return c, nil
}

func (c *Client) start(ctx context.Context) error {
	c.plugin = goplugin.NewClient(c.clientConfig())
	protocol, err := c.plugin.Client()
	if err != nil {
		return fmt.Errorf("start %s plugin process: %w", c.Kind, err)
	}
	raw, err := protocol.Dispense(pluginName)
	if err != nil {
		return fmt.Errorf("dispense %s plugin: %w", c.Kind, err)
	}
	remote := raw.(*remotePlugin)
	c.protocol, c.rpc, c.exitedC = protocol, remote.client, remote.exitedC

	resp, err := c.rpc.Start(ctx, &pluginv1alpha1.StartRequest{
		DataPath:   c.DataPath,
		Retention:  durationpb.New(c.Retention),
		SocketPath: c.socketPath(),
	})
	if err != nil {
		return fmt.Errorf("start %s plugin: %w", c.Kind, err)
	}
	c.version = resp.GetVersion()
	c.Logger.With("version", c.version).Info("plugin started")
	return nil
}

func (c *Client) clientConfig() *goplugin.ClientConfig {
	return &goplugin.ClientConfig{
		HandshakeConfig:  Handshake,
		Plugins:          NewPluginSet(nil),
		Cmd:              c.command(),
		AllowedProtocols: []goplugin.Protocol{goplugin.ProtocolGRPC},
		AutoMTLS:         true,
		Logger:           newHCLogger(c.Logger),
		Stderr:           newLogWriter(c.Logger),
		SyncStderr:       newLogWriter(c.Logger),
	}
}

func (c *Client) command() *exec.Cmd {
	cmd := exec.Command(c.Plugin) //nolint:gosec // plugin path comes from server config
	setParentDeathSignal(cmd)
	return cmd
}

func (c *Client) socketPath() string {
	return filepath.Join(c.socketDir, "http.sock")
}

func (c *Client) newTransport() *http.Transport {
	return &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			var d net.Dialer
			return d.DialContext(ctx, "unix", c.socketPath())
		},
	}
}

// Transport dials the plugin's unix socket and ignores the request URL host.
func (c *Client) Transport() http.RoundTripper {
	return c.transport
}

func (c *Client) Exited() <-chan struct{} {
	return c.exitedC
}

// Version is the version the plugin reported on start.
func (c *Client) Version() string {
	return c.version
}

func (c *Client) Ping() error {
	return c.protocol.Ping()
}

// Close stops the plugin before killing its process: goplugin.Client.Kill only
// allows a short grace period before SIGKILL, too short for a storage flush.
func (c *Client) Close(ctx context.Context) error {
	_, err := c.rpc.Stop(ctx, &pluginv1alpha1.StopRequest{})
	if err != nil {
		err = fmt.Errorf("stop %s plugin: %w", c.Kind, err)
	}
	c.plugin.Kill()
	c.transport.CloseIdleConnections()
	return errors.Join(err, os.RemoveAll(c.socketDir))
}

func (c *Client) abort() {
	if c.plugin != nil {
		c.plugin.Kill()
	}
	_ = os.RemoveAll(c.socketDir)
}
