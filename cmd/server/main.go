package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"os"
	"os/signal"
	"syscall"

	"github.com/gin-gonic/gin"
	_ "github.com/mattn/go-sqlite3"
	"github.com/otelfleet/otelfleet/pkg/config"
	_ "github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/server"
	"github.com/otelfleet/otelfleet/pkg/tailnet"
	"github.com/otelfleet/otelfleet/pkg/util/traceutil"
	"github.com/otelfleet/otelfleet/pkg/version"
	"github.com/spf13/cobra"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/propagation"
	"gopkg.in/yaml.v3"
)

func init() {
	gin.SetMode(gin.ReleaseMode)
}

func BuildRootCommand() *cobra.Command {
	var configFilePath string
	cmd := &cobra.Command{
		Use: "otelfleet",
		Run: func(cmd *cobra.Command, args []string) {
			logger := slog.Default()
			cfg := &config.Config{}
			if configFilePath != "" {
				configData, err := os.ReadFile(configFilePath)
				if err != nil {
					logger.With("err", err).Error("failed to read config file")
					os.Exit(1)
				}
				if err := yaml.Unmarshal(configData, &cfg); err != nil {
					logger.With("err", err).Error("failed to decode config file")
					os.Exit(1)
				}
			}
			cfg.Sanitize()
			serverLogger := cfg.SetupLogger()
			slog.SetDefault(serverLogger)

			if err := cfg.Validate(); err != nil {
				logger.With("err", err).Error("invalid config")
				os.Exit(1)
			}

			var node *tailnet.Node
			var listen tailnetListenFunc
			if cfg.Tailscale != nil {
				var err error
				node, listen, err = joinTailnet(cmd.Context(), serverLogger, cfg)
				if err != nil {
					logger.With("err", err).Error("failed to join tailnet")
					os.Exit(1)
				}
				defer node.Close()
			}
			logger.With("version", version.FullVersion()).Info("starting otelfleet")

			tracers, err := traceutil.InitTracer(cmd.Context())
			if err != nil {
				logger.With("err", err).Error("failed to setup tracer provider")
				os.Exit(1)
			}
			otel.SetTracerProvider(tracers.Provider("server"))
			otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
				propagation.TraceContext{},
				propagation.Baggage{},
			))
			defer func() {
				if err := tracers.Shutdown(context.Background()); err != nil {
					logger.With("err", err).Error("failed to shut down tracing")
				}
			}()

			srv, err := server.New(*cfg, tracers, server.WithLogger(serverLogger))
			if err != nil {
				logger.With("err", err).Error("failed to construct server")
				os.Exit(1)
			}

			if node != nil {
				forwarders, err := exposeOnTailnet(listen, cfg, serverLogger)
				if err != nil {
					logger.With("err", err).Error("failed to expose gateway on the tailnet")
					os.Exit(1)
				}
				defer closeForwarders(forwarders)
			}

			if err := srv.Run(context.Background()); err != nil {
				logger.With("err", err).Error("failed to run server")
				os.Exit(1)
			}
		},
		Version: version.FullVersion(),
	}
	cmd.Flags().StringVarP(&configFilePath, "config", "c", "", "path to config file")
	return cmd
}

type tailnetListenFunc func(port string, nextProtos []string) (net.Listener, error)

func joinTailnet(ctx context.Context, logger *slog.Logger, cfg *config.Config) (*tailnet.Node, tailnetListenFunc, error) {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	node, err := tailnet.Up(ctx, logger)
	if err != nil {
		return nil, nil, err
	}
	if cfg.Certificates == nil {
		if err := node.AwaitHTTPS(ctx); err != nil {
			node.Close()
			return nil, nil, err
		}
		cfg.SetTailnetHost(node.DNSName())
		return node, node.ListenTLS, nil
	}

	cfg.SetTailnetHost(node.IPv4().String())
	warnIfCertificateUncovered(logger, cfg.Certificates.Server.CertFile, node.IPv4())
	return node, func(port string, _ []string) (net.Listener, error) { return node.Listen(port) }, nil
}

func warnIfCertificateUncovered(logger *slog.Logger, certFile string, ip netip.Addr) {
	covered, err := tailnet.CertCovers(certFile, ip)
	if err != nil {
		logger.With("err", err).Warn("failed to check whether the server certificate covers the tailnet address")
		return
	}
	if !covered {
		logger.With(
			"ip", ip.String(),
			"hint", "add the address as an IP SAN to certs.server.cert_file, or set gateway_advertise_addr to a name the certificate covers",
		).Warn("server certificate does not cover the tailnet address; collectors connecting over the tailnet will fail verification")
	}
}

func exposeOnTailnet(listen tailnetListenFunc, cfg *config.Config, logger *slog.Logger) ([]*tailnet.Forwarder, error) {
	var forwarders []*tailnet.Forwarder
	for _, p := range []struct {
		listenAddr string
		nextProtos []string
	}{
		{cfg.HttpListenAddr, []string{"h2", "http/1.1"}},
		{cfg.GRPCListenAddr, []string{"h2"}},
		{cfg.OpAMP.ListenAddr, []string{"http/1.1"}},
	} {
		_, port, err := net.SplitHostPort(p.listenAddr)
		if err != nil {
			closeForwarders(forwarders)
			return nil, fmt.Errorf("parsing listen address %q: %w", p.listenAddr, err)
		}
		ln, err := listen(port, p.nextProtos)
		if err != nil {
			closeForwarders(forwarders)
			return nil, fmt.Errorf("listening on tailnet port %s: %w", port, err)
		}
		forwarders = append(forwarders, tailnet.Forward(ln, p.listenAddr, logger))
	}
	return forwarders, nil
}

func closeForwarders(forwarders []*tailnet.Forwarder) {
	for _, f := range forwarders {
		f.Close()
	}
}

func main() {
	root := BuildRootCommand()

	if err := root.Execute(); err != nil {
		slog.With("err", err).Error("failed to run otelfleet")
	}
}
