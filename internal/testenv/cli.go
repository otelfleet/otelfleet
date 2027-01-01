package testenv

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/mod/modfile"
	"gopkg.in/yaml.v3"

	"github.com/otelfleet/otelfleet/internal/testenv/freeport"
	"github.com/otelfleet/otelfleet/internal/testenv/tui"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/server"
)

const (
	repoModule = "github.com/otelfleet/otelfleet"
)

type cliT struct {
	ctx     context.Context
	logger  *slog.Logger
	logPath string

	mu       sync.Mutex
	messages []string
}

func (t *cliT) Errorf(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	t.mu.Lock()
	t.messages = append(t.messages, msg)
	t.mu.Unlock()
	t.logger.Error(msg)
}

func (t *cliT) FailNow() {
	fmt.Fprintln(os.Stderr, strings.Join(t.recorded(), "\n"))
	fmt.Fprintln(os.Stderr, "log:", t.logPath)
	os.Exit(1)
}

func (t *cliT) Context() context.Context {
	return t.ctx
}

func (t *cliT) recorded() []string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]string(nil), t.messages...)
}

func BuildEnvCLI() *cobra.Command {
	var configPath string
	var pluginsDir string

	cmd := &cobra.Command{
		Use:          "testenv",
		SilenceUsage: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return run(cmd.Context(), configPath, pluginsDir)
		},
	}
	cmd.Flags().StringVarP(&configPath, "config", "c", "", "filepath to otelfleet configuration")
	cmd.Flags().StringVarP(&pluginsDir, "plugins", "p", "", "filepath to otelfleet dynamic plugins (default <repo>/plugins)")
	return cmd
}

func run(parent context.Context, configPath, pluginsDir string) error {
	ctx, stopSignals := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP)
	defer stopSignals()

	root, err := findRepoRoot()
	if err != nil {
		return err
	}
	if configPath != "" {
		if configPath, err = filepath.Abs(configPath); err != nil {
			return err
		}
	}
	if pluginsDir == "" {
		pluginsDir = filepath.Join(root, "plugins")
	} else if pluginsDir, err = filepath.Abs(pluginsDir); err != nil {
		return err
	}
	if err := os.Chdir(root); err != nil {
		return fmt.Errorf("changing to repo root: %w", err)
	}

	runDir, err := os.MkdirTemp("", "otelfleet-testenv-")
	if err != nil {
		return fmt.Errorf("creating run dir: %w", err)
	}
	defer fmt.Fprintln(os.Stderr, "run dir:", runDir)

	ports, err := freeport.AllocatePorts(3)
	if err != nil {
		return err
	}
	httpAddr := net.JoinHostPort("127.0.0.1", ports[0])
	grpcAddr := net.JoinHostPort("127.0.0.1", ports[1])
	opampAddr := net.JoinHostPort("127.0.0.1", ports[2])

	cfg := &config.Config{}
	if configPath != "" {
		if cfg, err = loadConfig(configPath); err != nil {
			return err
		}
	}
	applyListenAddrs(cfg, httpAddr, grpcAddr, opampAddr)
	if configPath == "" {
		moveStorageToRunDir(cfg.StorageConfig, runDir)
	}
	setPluginDefaults(cfg, pluginsDir)

	logPath := filepath.Join(runDir, "otelfleet.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return fmt.Errorf("creating log file: %w", err)
	}
	defer logFile.Close()
	logger := logutil.NewLoggerWithWriter(logFile, cfg.LogConfig.Level, cfg.LogConfig.Format)

	t := &cliT{ctx: ctx, logger: logger, logPath: logPath}
	env := New(t, NewDefaultConfig(), cfg,
		server.WithLogger(logger),
		server.WithLogWriter(logFile),
	)
	env.Start(t)
	if err := env.WaitForReady(ctx); err != nil {
		return errors.Join(err, stopEnv(env), fmt.Errorf("log: %s", logPath))
	}

	pool := newAgentPool(ctx, env.OpAMPURL(), logger)
	tuiErr := tui.Run(ctx, []tui.Link{
		{Name: "UI", Value: env.HTTPURL() + cfg.UI.PathPrefix + "/"},
		{Name: "HTTP", Value: env.HTTPURL()},
		{Name: "gRPC", Value: env.Listeners().GRPC.String()},
		{Name: "OpAMP", Value: env.OpAMPURL()},
		{Name: "OTLP", Value: env.HTTPURL() + cfg.OTLP.BasePath},
		{Name: "Log", Value: logPath},
	}, env.runEnded(), pool, env.CreateBootstrapToken)

	var serverErr error
	if err := env.runFailure(); err != nil {
		serverErr = fmt.Errorf("otelfleet exited: %w\nlog: %s", err, logPath)
	}
	stopErr := errors.Join(stopAgents(pool, env.envCfg.ShutdownTimeout), stopEnv(env))
	if ctx.Err() != nil || errors.Is(tuiErr, tui.ErrExited) {
		tuiErr = nil
	}
	return errors.Join(tuiErr, serverErr, stopErr)
}

func findRepoRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
		if modfile.ModulePath(data) == repoModule {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("no go.mod declaring %s above the working directory", repoModule)
		}
		dir = parent
	}
}

func loadConfig(path string) (*config.Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading config file: %w", err)
	}
	cfg := &config.Config{}
	if err := yaml.Unmarshal(data, cfg); err != nil {
		return nil, fmt.Errorf("decoding config file: %w", err)
	}
	return cfg, nil
}

func applyListenAddrs(cfg *config.Config, httpAddr, grpcAddr, opampAddr string) {
	cfg.HTTPListenAddr = httpAddr
	cfg.GRPCListenAddr = grpcAddr
	cfg.GatewayAdvertiseAddr = httpAddr
	if cfg.OpAMP == nil {
		cfg.OpAMP = &config.OpAMPConfig{}
	}
	cfg.OpAMP.ListenAddr = opampAddr
	if cfg.OTLP != nil {
		cfg.OTLP.AdvertiseAddr = ""
	}
	cfg.Sanitize()
}

func moveStorageToRunDir(storage *config.StorageConfig, runDir string) {
	if storage.File != nil {
		storage.File.Path = filepath.Join(runDir, "otelfleet.kv")
	}
	if storage.Embedded == nil {
		return
	}
	if storage.Embedded.Metrics != nil {
		storage.Embedded.Metrics.Path = filepath.Join(runDir, "otelfleet.tsdb")
	}
	if storage.Embedded.Logs != nil {
		storage.Embedded.Logs.Path = filepath.Join(runDir, "otelfleet.logs")
	}
	if storage.Embedded.Traces != nil {
		storage.Embedded.Traces.Path = filepath.Join(runDir, "otelfleet.traces")
	}
}

func setPluginDefaults(cfg *config.Config, pluginsDir string) {
	if cfg.Validation != nil && cfg.Validation.Plugin == "" {
		cfg.Validation.Plugin = filepath.Join(pluginsDir, "plugin_weaver")
	}
	embedded := cfg.StorageConfig.Embedded
	if embedded == nil {
		return
	}
	for kind, plugin := range map[string]*config.StorageConfigPlugin{
		"metrics": embedded.Metrics,
		"logs":    embedded.Logs,
		"traces":  embedded.Traces,
	} {
		if plugin != nil && plugin.Plugin == "" {
			plugin.Plugin = filepath.Join(pluginsDir, "plugin_"+kind)
		}
	}
}

func stopEnv(env *Environment) error {
	ctx, cancel := context.WithTimeout(context.Background(), env.envCfg.ShutdownTimeout)
	defer cancel()
	return stopFailure(env.Stop(ctx), env.envCfg.ShutdownTimeout)
}

func stopAgents(pool *agentPool, timeout time.Duration) error {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	if err := pool.stop(ctx); err != nil {
		return fmt.Errorf("stopping agents: %w", err)
	}
	return nil
}

func stopFailure(err error, grace time.Duration) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("otelfleet did not stop within %s, abandoning shutdown", grace)
	case err != nil:
		return fmt.Errorf("stopping otelfleet: %w", err)
	}
	return nil
}
