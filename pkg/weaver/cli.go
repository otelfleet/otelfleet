package weaver

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

const (
	maxConcurrent = 2
	waitDelay     = 5 * time.Second
	startTimeout  = 2 * time.Minute
	stderrTailLen = 4 << 10
)

var errClosed = errors.New("weaver: checker closed")

type CLIOptions struct {
	Binary         string
	Registry       string
	AdvicePolicies string
	WeaverConfig   string
	CacheDir       string
	OnFinding      func(Finding)
	Logger         *slog.Logger
}

func (o CLIOptions) validate() error {
	var errs []error
	for name, v := range map[string]string{"Binary": o.Binary, "Registry": o.Registry, "CacheDir": o.CacheDir} {
		if v == "" {
			errs = append(errs, fmt.Errorf("%s is required", name))
		}
	}
	if o.OnFinding == nil {
		errs = append(errs, errors.New("OnFinding is required"))
	}
	return errors.Join(errs...)
}

// CLI runs one weaver live-check process per CheckMetrics call.
type CLI struct {
	CLIOptions
	configPath string
	env        []string
	sem        chan struct{}
	emitMu     sync.Mutex

	closeMu  sync.Mutex
	closed   bool
	inflight sync.WaitGroup
}

var _ Checker = (*CLI)(nil)

// NewCLI writes CacheDir/.weaver.toml and runs weaver once with no samples.
func NewCLI(ctx context.Context, opts CLIOptions) (*CLI, error) {
	if err := opts.validate(); err != nil {
		return nil, err
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	var err error
	if opts.Binary, err = exec.LookPath(opts.Binary); err != nil {
		return nil, err
	}
	if opts.Binary, err = filepath.Abs(opts.Binary); err != nil {
		return nil, err
	}
	if opts.CacheDir, err = filepath.Abs(opts.CacheDir); err != nil {
		return nil, err
	}
	// The child's cwd is CacheDir.
	for _, p := range []*string{&opts.Registry, &opts.AdvicePolicies} {
		if _, statErr := os.Stat(*p); statErr != nil {
			continue
		}
		if *p, err = filepath.Abs(*p); err != nil {
			return nil, err
		}
	}
	if err := os.MkdirAll(opts.CacheDir, 0o700); err != nil {
		return nil, err
	}

	config := []byte("[live-check]\n")
	if opts.WeaverConfig != "" {
		if config, err = os.ReadFile(opts.WeaverConfig); err != nil {
			return nil, err
		}
	}
	c := &CLI{
		CLIOptions: opts,
		configPath: filepath.Join(opts.CacheDir, ".weaver.toml"),
		env:        childEnv(os.Environ(), opts.CacheDir),
		sem:        make(chan struct{}, maxConcurrent),
	}
	if err := os.WriteFile(c.configPath, config, 0o600); err != nil {
		return nil, err
	}

	version, err := c.Version(ctx)
	if err != nil {
		return nil, err
	}
	startCtx, cancel := context.WithTimeout(ctx, startTimeout)
	defer cancel()
	if _, err := c.liveCheck(startCtx, []sample{}, nil); err != nil {
		return nil, fmt.Errorf("weaver %s: checking registry %s: %w", version, opts.Registry, err)
	}
	return c, nil
}

func childEnv(environ []string, home string) []string {
	env := make([]string, 0, len(environ)+1)
	for _, kv := range environ {
		if strings.HasPrefix(kv, "OTEL_") || strings.HasPrefix(kv, "HOME=") {
			continue
		}
		env = append(env, kv)
	}
	return append(env, "HOME="+home)
}

func (c *CLI) Version(ctx context.Context) (string, error) {
	cmd := c.command(ctx, "--version")
	stderr := newStderrLog(c.Logger)
	cmd.Stderr = stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("weaver --version: %w: %s", err, stderr.tail)
	}
	return strings.TrimPrefix(strings.TrimSpace(string(out)), "weaver "), nil
}

func (c *CLI) CheckMetrics(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) error {
	c.closeMu.Lock()
	if c.closed {
		c.closeMu.Unlock()
		return errClosed
	}
	c.inflight.Add(1)
	c.closeMu.Unlock()
	defer c.inflight.Done()

	samples, resources := toSamples(req)
	if len(samples) == 0 {
		return nil
	}
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	findings, err := c.liveCheck(ctx, samples, resources)
	<-c.sem
	if err != nil {
		return err
	}

	c.emitMu.Lock()
	defer c.emitMu.Unlock()
	for _, f := range findings {
		c.OnFinding(f)
	}
	return nil
}

// Close waits for in-flight CheckMetrics calls.
func (c *CLI) Close(ctx context.Context) error {
	c.closeMu.Lock()
	c.closed = true
	c.closeMu.Unlock()

	done := make(chan struct{})
	go func() {
		c.inflight.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (c *CLI) liveCheck(ctx context.Context, samples []sample, resources []map[string]string) ([]Finding, error) {
	input, err := json.Marshal(samples)
	if err != nil {
		return nil, err
	}
	args := []string{
		"registry", "live-check",
		"-r", c.Registry,
		"--config", c.configPath,
		"--input-source", "stdin",
		"--input-format", "json",
		"--format", "jsonl",
		"--no-stats",
	}
	if c.AdvicePolicies != "" {
		args = append(args, "--advice-policies", c.AdvicePolicies)
	}

	procCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := c.command(procCtx, args...)
	cmd.Stdin = bytes.NewReader(input)
	stderr := newStderrLog(c.Logger)
	cmd.Stderr = stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	findings, parseErr := parseReport(stdout, resources)
	if parseErr != nil {
		cancel()
	}
	waitErr := cmd.Wait()
	switch {
	case ctx.Err() != nil:
		return nil, ctx.Err()
	case parseErr != nil:
		return nil, fmt.Errorf("parsing weaver output: %w: %s", parseErr, stderr.tail)
	case waitErr != nil:
		return nil, fmt.Errorf("weaver live-check: %w: %s", waitErr, stderr.tail)
	}
	return findings, nil
}

func (c *CLI) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, c.Binary, args...) //nolint:gosec // binary path comes from server config
	cmd.Dir = c.CacheDir
	cmd.Env = c.env
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = waitDelay
	setParentDeathSignal(cmd)
	return cmd
}

type stderrLog struct {
	logger  *slog.Logger
	partial []byte
	tail    []byte
}

func newStderrLog(logger *slog.Logger) *stderrLog {
	return &stderrLog{logger: logger}
}

func (s *stderrLog) Write(p []byte) (int, error) {
	s.tail = append(s.tail, p...)
	if over := len(s.tail) - stderrTailLen; over > 0 {
		s.tail = append([]byte(nil), s.tail[over:]...)
	}
	s.partial = append(s.partial, p...)
	for {
		i := bytes.IndexByte(s.partial, '\n')
		if i < 0 {
			break
		}
		s.logger.Debug("weaver", "stderr", string(s.partial[:i]))
		s.partial = s.partial[i+1:]
	}
	return len(p), nil
}
