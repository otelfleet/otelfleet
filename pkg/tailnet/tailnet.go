package tailnet

import (
	"context"
	"crypto/tls"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"strings"
	"time"

	"tailscale.com/client/local"
	"tailscale.com/ipn"
	"tailscale.com/tsnet"
)

const (
	hostname      = "otelfleet"
	stateDir      = "./otelfleet.tailscale"
	tag           = "tag:otelfleet"
	adminDNSURL   = "https://login.tailscale.com/admin/dns"
	certRetryMin  = 5 * time.Second
	certRetryMax  = time.Minute
	loginTagHint  = "the approving user must own tag:otelfleet in the tailnet policy (tagOwners)"
	httpsSteps    = "enable MagicDNS, then under HTTPS Certificates select Enable HTTPS"
	dnsNameSuffix = "."
)

type Node struct {
	ts     *tsnet.Server
	lc     *local.Client
	logger *slog.Logger

	dnsName string
}

func Up(ctx context.Context, logger *slog.Logger) (*Node, error) {
	ts := &tsnet.Server{
		Hostname:      hostname,
		Dir:           stateDir,
		AdvertiseTags: []string{tag},
		Logf: func(format string, args ...any) {
			if logger.Enabled(ctx, slog.LevelDebug) {
				logger.Debug(fmt.Sprintf(format, args...))
			}
		},
		UserLogf: func(string, ...any) {},
	}
	if err := ts.Start(); err != nil {
		return nil, fmt.Errorf("starting tailscale node: %w", err)
	}
	n, err := newNode(ctx, ts, logger)
	if err != nil {
		ts.Close()
		return nil, err
	}
	return n, nil
}

func newNode(ctx context.Context, ts *tsnet.Server, logger *slog.Logger) (*Node, error) {
	lc, err := ts.LocalClient()
	if err != nil {
		return nil, fmt.Errorf("creating tailscale local client: %w", err)
	}
	n := &Node{ts: ts, lc: lc, logger: logger}

	watcher, err := lc.WatchIPNBus(ctx, ipn.NotifyInitialState)
	if err != nil {
		return nil, fmt.Errorf("watching tailscale state: %w", err)
	}
	defer watcher.Close()

	var loginURL string
	for {
		notify, err := watcher.Next()
		if err != nil {
			return nil, fmt.Errorf("waiting for tailscale node to run: %w", err)
		}
		if notify.ErrMessage != nil {
			return nil, fmt.Errorf("tailscale error: %s", *notify.ErrMessage)
		}
		if notify.BrowseToURL != nil && *notify.BrowseToURL != loginURL {
			loginURL = *notify.BrowseToURL
			logger.With("url", loginURL, "hint", loginTagHint).Info("tailscale login required")
		}
		if notify.State != nil && *notify.State == ipn.Running {
			break
		}
	}

	status, err := ts.Up(ctx)
	if err != nil {
		return nil, fmt.Errorf("reading tailscale node status: %w", err)
	}
	n.dnsName = strings.TrimSuffix(status.Self.DNSName, dnsNameSuffix)
	logger.With("dns_name", n.DNSName(), "ip", n.IPv4().String()).Info("tailscale node running")
	return n, nil
}

func (n *Node) AwaitHTTPS(ctx context.Context) error {
	domain, err := n.awaitCertDomain(ctx)
	if err != nil {
		return err
	}
	delay := certRetryMin
	for {
		_, _, err := n.lc.CertPair(ctx, domain)
		if err == nil {
			return nil
		}
		n.logger.With("err", err, "retry_in", delay).Warn("failed to obtain tailscale certificate; retrying")
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay):
		}
		delay = min(delay*2, certRetryMax)
	}
}

func (n *Node) awaitCertDomain(ctx context.Context) (string, error) {
	if domains := n.ts.CertDomains(); len(domains) > 0 {
		return domains[0], nil
	}
	n.logger.With("admin_url", adminDNSURL, "steps", httpsSteps).
		Warn("tailscale HTTPS certificates are not enabled for this tailnet; waiting for them to be enabled")

	watcher, err := n.lc.WatchIPNBus(ctx, ipn.NotifyInitialState)
	if err != nil {
		return "", fmt.Errorf("watching tailscale state: %w", err)
	}
	defer watcher.Close()
	for {
		if _, err := watcher.Next(); err != nil {
			return "", fmt.Errorf("waiting for tailscale HTTPS certificates: %w", err)
		}
		if domains := n.ts.CertDomains(); len(domains) > 0 {
			n.logger.Info("tailscale HTTPS certificates enabled")
			return domains[0], nil
		}
	}
}

func (n *Node) DNSName() string {
	if domains := n.ts.CertDomains(); len(domains) > 0 {
		return strings.TrimSuffix(domains[0], dnsNameSuffix)
	}
	return n.dnsName
}

func (n *Node) IPv4() netip.Addr {
	ip4, _ := n.ts.TailscaleIPs()
	return ip4
}

func (n *Node) Listen(port string) (net.Listener, error) {
	return n.ts.Listen("tcp", ":"+port)
}

func (n *Node) ListenTLS(port string, nextProtos []string) (net.Listener, error) {
	ln, err := n.Listen(port)
	if err != nil {
		return nil, err
	}
	return tls.NewListener(ln, &tls.Config{
		GetCertificate: n.lc.GetCertificate,
		NextProtos:     nextProtos,
		MinVersion:     tls.VersionTLS12,
	}), nil
}

func (n *Node) Close() error {
	return n.ts.Close()
}
