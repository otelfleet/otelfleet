package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/url"
	"os"
	stdpath "path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"gopkg.in/yaml.v3"

	"github.com/otelfleet/otelfleet/pkg/logutil"
)

type Config struct {
	LogConfig      *LogConfig `yaml:"log,omitempty"`
	Services       []string   `yaml:"services"`
	HTTPListenAddr string     `yaml:"http_listen_addr"`
	// Public endpoint for API entrypoints. Collectors, UI and oauth flows go through this address.
	GatewayAdvertiseAddr string            `yaml:"gateway_advertise_addr"`
	HTTPListenNetwork    string            `yaml:"http_listen_network"`
	GRPCListenAddr       string            `yaml:"grpc_listen_addr"`
	StorageConfig        *StorageConfig    `yaml:"storage,omitempty"`
	UI                   *UIConfig         `yaml:"ui,omitempty"`
	OTLP                 *OTLPConfig       `yaml:"otlp,omitempty"`
	OpAMP                *OpAMPConfig      `yaml:"opamp,omitempty"`
	LSP                  *LSPConfig        `yaml:"lsp,omitempty"`
	OIDC                 *OIDCConfig       `yaml:"oidc,omitempty"`
	Validation           *ValidationConfig `yaml:"validation,omitempty"`
}

// Sanitize sets sane required defaults if none are present
func (c *Config) Sanitize() {
	if c.LogConfig == nil {
		c.LogConfig = &LogConfig{
			Level:  "info",
			Format: "json",
		}
	}
	c.LogConfig.Sanitize()
	if c.HTTPListenAddr == "" {
		c.HTTPListenAddr = "0.0.0.0:16587"
	}
	if c.HTTPListenNetwork == "" {
		c.HTTPListenNetwork = "tcp4"
	}
	if c.GRPCListenAddr == "" {
		c.GRPCListenAddr = "0.0.0.0:16586"
	}
	if c.GatewayAdvertiseAddr == "" {
		c.GatewayAdvertiseAddr = defaultAdvertiseAddr(c.HTTPListenAddr)
	}
	if len(c.Services) == 0 {
		c.Services = []string{"all"}
	}
	if c.StorageConfig == nil {
		c.StorageConfig = &StorageConfig{
			File: &StorageConfigFilesystem{
				Path: "./otelfleet.kv",
			},
			// FIXME: revisit whether defaults should assume plugin binaries are available.
			Embedded: &StorageConfigEmbedded{
				Metrics: &StorageConfigPlugin{
					Path:      "./otelfleet.tsdb",
					Retention: defaultMetricsRetention,
				},
				Logs: &StorageConfigPlugin{
					Path:      "./otelfleet.logs",
					Retention: defaultLogsRetention,
				},
				Traces: &StorageConfigPlugin{
					Path:      "./otelfleet.traces",
					Retention: defaultTracesRetention,
				},
			},
		}
		// FIXME: revisit whether defaults should assume plugin_weaver is available.
		if c.Validation == nil {
			c.Validation = &ValidationConfig{}
		}
	}
	if c.UI == nil {
		c.UI = &UIConfig{}
	}
	if c.OTLP == nil {
		c.OTLP = &OTLPConfig{}
	}
	if c.LSP == nil {
		c.LSP = &LSPConfig{}
	}
	if c.OpAMP == nil {
		c.OpAMP = &OpAMPConfig{}
	}

	c.UI.Sanitize()
	c.LSP.Sanitize()
	c.OpAMP.Sanitize()
	c.OTLP.Sanitize(c.GatewayAdvertiseAddr)
	if c.OIDC != nil {
		c.OIDC.Sanitize()
	}
	if c.Validation != nil {
		c.Validation.Sanitize()
	}
}

func (c *Config) GatewayScheme() string {
	return "http"
}

func (c *Config) GatewayURL() *url.URL {
	return &url.URL{Scheme: c.GatewayScheme(), Host: c.GatewayAdvertiseAddr}
}

func defaultAdvertiseAddr(listenAddr string) string {
	host, port, err := net.SplitHostPort(listenAddr)
	if err != nil || !isUnspecifiedHost(host) {
		return listenAddr
	}
	return net.JoinHostPort("localhost", port)
}

func isUnspecifiedHost(host string) bool {
	if host == "" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsUnspecified()
}

func (c *Config) SetupLogger() *slog.Logger {
	return logutil.NewLogger(c.LogConfig.Level, c.LogConfig.Format)
}

func (c *Config) Validate() error {
	if err := c.LogConfig.Validate(); err != nil {
		return err
	}
	if c.HTTPListenAddr == "" {
		return errors.New("http listen address must be set")
	}

	if c.GRPCListenAddr == "" {
		return errors.New("grpc listen addr must be set")
	}

	if c.StorageConfig == nil {
		return errors.New("storage must be set")
	}
	if err := c.StorageConfig.Validate(); err != nil {
		return err
	}
	if c.UI != nil {
		if err := c.UI.Validate(); err != nil {
			return err
		}
	}
	if c.OpAMP != nil {
		if err := c.OpAMP.Validate(); err != nil {
			return fmt.Errorf("opamp: %w", err)
		}
	}
	if c.OIDC != nil {
		if err := c.OIDC.Validate(); err != nil {
			return fmt.Errorf("auth: %w", err)
		}
	}
	if c.Validation != nil {
		if err := c.Validation.Validate(); err != nil {
			return fmt.Errorf("validation: %w", err)
		}
	}
	return nil
}

type LogConfig struct {
	Level  string
	Format string
	// TODO : as otelfleet gets closer to a stable version, have per service/ service component logger configurations.
}

func (c *LogConfig) Sanitize() {
	c.Level = strings.ToLower(c.Level)
	c.Format = strings.ToLower(c.Format)
}

func (c *LogConfig) Validate() error {
	if !slices.Contains([]string{
		"debug",
		"info",
		"warn",
		"error",
	}, c.Level) {
		return fmt.Errorf("invalid log level : %s", c.Level)
	}
	if !slices.Contains([]string{
		"color",
		"json",
		"none",
	}, c.Format) {
		return fmt.Errorf("invalid log format : %s", c.Format)
	}
	return nil
}

type UIConfig struct {
	APIURL     string `yaml:"api_url,omitempty"`
	PathPrefix string `yaml:"path_prefix,omitempty"`
}

func (u *UIConfig) Sanitize() {
	if u.PathPrefix == "" {
		u.PathPrefix = "/ui"
	}
}

func (u *UIConfig) Validate() error {
	if u.APIURL != "" {
		parsed, err := url.Parse(u.APIURL)
		if err != nil {
			return errors.New("ui upstream is not a valid URL")
		}
		if parsed.Scheme == "" || parsed.Host == "" {
			return errors.New("ui upstream must be an absolute URL (scheme and host)")
		}
	}
	return nil
}

type StorageConfig struct {
	File     *StorageConfigFilesystem `yaml:"file,omitempty"`
	Client   *StorageConfigClient     `yaml:"client,omitempty"`
	Embedded *StorageConfigEmbedded   `yaml:"embedded,omitempty"`
}

func (s *StorageConfig) UnmarshalYAML(node *yaml.Node) error {
	if hasMappingKey(node, "tsdb") {
		return errors.New("storage.tsdb is no longer supported, use storage.embedded.metrics")
	}
	type plain StorageConfig
	return node.Decode((*plain)(s))
}

func hasMappingKey(node *yaml.Node, key string) bool {
	if node.Kind != yaml.MappingNode {
		return false
	}
	for i := 0; i < len(node.Content); i += 2 {
		if node.Content[i].Value == key {
			return true
		}
	}
	return false
}

func (s *StorageConfig) EmbeddedMetrics() *StorageConfigPlugin {
	if s.Embedded == nil {
		return nil
	}
	return s.Embedded.Metrics
}

func (s *StorageConfig) EmbeddedLogs() *StorageConfigPlugin {
	if s.Embedded == nil {
		return nil
	}
	return s.Embedded.Logs
}

func (s *StorageConfig) EmbeddedTraces() *StorageConfigPlugin {
	if s.Embedded == nil {
		return nil
	}
	return s.Embedded.Traces
}

func (s *StorageConfig) Validate() error {
	if s.File == nil && s.Client == nil {
		return errors.New("storage must be set")
	}
	if s.File != nil && s.Client != nil {
		return errors.New("file must be set")
	}
	if s.File != nil {
		if err := s.File.Validate(); err != nil {
			return err
		}
	}
	if s.Client != nil {
		if err := s.Client.Validate(); err != nil {
			return err
		}
	}
	if s.Embedded != nil {
		if s.File == nil {
			return errors.New("storage embedded requires file storage")
		}
		if err := s.Embedded.Validate(); err != nil {
			return err
		}
	}
	return nil
}

type StorageConfigFilesystem struct {
	Path string `yaml:"path"`
}

func (s *StorageConfigFilesystem) Validate() error {
	if s.Path == "" {
		return errors.New("storage file path must be set")
	}
	return nil
}

// StorageConfigEmbedded runs storage plugins as processes of otelfleet.
// Quick start only, not for production.
type StorageConfigEmbedded struct {
	Metrics *StorageConfigPlugin `yaml:"metrics,omitempty"`
	Logs    *StorageConfigPlugin `yaml:"logs,omitempty"`
	Traces  *StorageConfigPlugin `yaml:"traces,omitempty"`
}

func (s *StorageConfigEmbedded) Validate() error {
	if s.Metrics != nil {
		if err := s.Metrics.validate("metrics"); err != nil {
			return fmt.Errorf("storage embedded metrics: %w", err)
		}
	}
	if s.Logs != nil {
		if err := s.Logs.validate("logs"); err != nil {
			return fmt.Errorf("storage embedded logs: %w", err)
		}
	}
	if s.Traces != nil {
		if err := s.Traces.validate("traces"); err != nil {
			return fmt.Errorf("storage embedded traces: %w", err)
		}
	}
	return nil
}

const (
	defaultMetricsRetention = 30 * 24 * time.Hour
	defaultLogsRetention    = 7 * 24 * time.Hour
	defaultTracesRetention  = 7 * 24 * time.Hour
	minPluginRetention      = 24 * time.Hour
)

type StorageConfigPlugin struct {
	Path      string        `yaml:"path"`
	Retention time.Duration `yaml:"retention"`
	Plugin    string        `yaml:"plugin,omitempty"`
}

// validate resolves an empty Plugin to <cwd>/plugins/plugin_<kind>
// and stores it back, so a later chdir does not change it.
func (s *StorageConfigPlugin) validate(kind string) error {
	if s.Path == "" {
		return errors.New("path must be set")
	}
	if s.Retention < minPluginRetention {
		return fmt.Errorf("retention must be at least %s, got %s", minPluginRetention, s.Retention)
	}
	plugin, err := resolvePlugin(s.Plugin, kind)
	if err != nil {
		return err
	}
	s.Plugin = plugin
	return checkExecutable(s.Plugin)
}

func resolvePlugin(path, kind string) (string, error) {
	if path != "" {
		return path, nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve plugin: %w", err)
	}
	return filepath.Join(cwd, "plugins", "plugin_"+kind), nil
}

func checkExecutable(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("plugin: %w", err)
	}
	if !info.Mode().IsRegular() || info.Mode().Perm()&0o111 == 0 {
		return fmt.Errorf("plugin %s is not an executable file", path)
	}
	return nil
}

const minSampleInterval = 10 * time.Second

type ValidationConfig struct {
	SampleInterval time.Duration `yaml:"sample_interval"`
	AbsentAfter    time.Duration `yaml:"absent_after"`
	CacheDir       string        `yaml:"cache_dir"`
	Plugin         string        `yaml:"plugin,omitempty"`
}

func (v *ValidationConfig) Sanitize() {
	if v.SampleInterval == 0 {
		v.SampleInterval = time.Minute
	}
	if v.AbsentAfter == 0 {
		v.AbsentAfter = 10 * time.Minute
	}
	if v.CacheDir == "" {
		v.CacheDir = "./otelfleet.weaver"
	}
}

// Validate resolves an empty Plugin to <cwd>/plugins/plugin_weaver
// and stores it back, so a later chdir does not change it.
func (v *ValidationConfig) Validate() error {
	if v.SampleInterval < minSampleInterval {
		return fmt.Errorf("sample_interval must be at least %s, got %s", minSampleInterval, v.SampleInterval)
	}
	if v.AbsentAfter < 2*v.SampleInterval {
		return fmt.Errorf("absent_after must be at least 2 × sample_interval (%s), got %s", 2*v.SampleInterval, v.AbsentAfter)
	}
	plugin, err := resolvePlugin(v.Plugin, "weaver")
	if err != nil {
		return err
	}
	v.Plugin = plugin
	return checkExecutable(v.Plugin)
}

type StorageConfigClient struct {
	HTTPAddr string `yaml:"http_addr"`
	// TODO : other client stuff
}

func (s *StorageConfigClient) Validate() error {
	if s.HTTPAddr == "" {
		return errors.New("http address must be set")
	}
	return nil
}

type OTLPConfig struct {
	ListenAddr     string `yaml:"listen_address"`
	AdvertiseAddr  string `yaml:"advertise_addr,omitempty"`
	BasePath       string `yaml:"base_path"`
	MetricsAPIPath string `yaml:"metrics_api_path"`
	LogsAPIPath    string `yaml:"logs_api_path"`
	TraceAPIPath   string `yaml:"trace_api_path"`
}

func (c *OTLPConfig) Sanitize(gatewayAdvertiseAddress string) {
	if c.ListenAddr == "" {
		c.ListenAddr = "127.0.0.1:10200"
	}
	if c.AdvertiseAddr == "" {
		c.AdvertiseAddr = gatewayAdvertiseAddress
	}
	if c.BasePath == "" {
		c.BasePath = "/otlp"
	}
	if c.MetricsAPIPath == "" {
		c.MetricsAPIPath = "/v1/metrics"
	}
	if c.LogsAPIPath == "" {
		c.LogsAPIPath = "/v1/logs"
	}
	if c.TraceAPIPath == "" {
		c.TraceAPIPath = "/v1/traces"
	}
}

func (c *OTLPConfig) Validate() error {
	if err := validateAPIPath(c.BasePath); err != nil {
		return fmt.Errorf("base api path : %w", err)
	}
	if err := validateAPIPath(c.MetricsAPIPath); err != nil {
		return fmt.Errorf("metrics api path: %w", err)
	}
	if err := validateAPIPath(c.LogsAPIPath); err != nil {
		return fmt.Errorf("logs api path: %w", err)
	}
	if err := validateAPIPath(c.TraceAPIPath); err != nil {
		return fmt.Errorf("trace api path: %w", err)
	}
	if c.MetricsAPIPath == c.LogsAPIPath ||
		c.MetricsAPIPath == c.TraceAPIPath ||
		c.LogsAPIPath == c.TraceAPIPath {
		return errors.New("otlp api paths must be distinct")
	}
	return nil
}

type OpAMPConfig struct {
	ListenAddr string `yaml:"listen_address"`
	ListenPath string `yaml:"listen_path"`
}

func (c *OpAMPConfig) Sanitize() {
	if c.ListenAddr == "" {
		c.ListenAddr = "0.0.0.0:4320"
	}
	if c.ListenPath == "" {
		c.ListenPath = "/v1/opamp"
	}
}

func (c *OpAMPConfig) Validate() error {
	if _, _, err := net.SplitHostPort(c.ListenAddr); err != nil {
		return fmt.Errorf("listen address: %w", err)
	}
	if err := validateAPIPath(c.ListenPath); err != nil {
		return fmt.Errorf("listen path: %w", err)
	}
	return nil
}

func validateAPIPath(path string) error {
	if !strings.HasPrefix(path, "/") {
		return errors.New("must start with '/'")
	}
	if strings.ContainsAny(path, "?#") {
		return errors.New("must not contain a query or fragment")
	}
	if strings.ContainsFunc(path, func(r rune) bool {
		return r <= ' ' || r == 0x7f
	}) {
		return errors.New("must not contain whitespace or control characters")
	}
	unescaped, err := url.PathUnescape(path)
	if err != nil {
		return errors.New("contains an invalid percent-encoded sequence")
	}
	if unescaped != path {
		return errors.New("must not be percent-encoded")
	}
	if cleaned := stdpath.Clean(path); cleaned != path {
		return fmt.Errorf("must be a clean path (did you mean %q?)", cleaned)
	}
	return nil
}

type LSPConfig struct {
	// DistCache path to the dist cache required by the otelcol-lsp
	DistCache string `yaml:"dist_cache"`
	// Default distribution for LSP if none is specified. i.e. otelcol
	DefaultDistributionName string `yaml:"default_distribution"`
	// Default distribution version for LSP if none is specified i.e. 0.156.0
	DefaultDistributionVersion string `yaml:"default_version"`
}

func (c *LSPConfig) Validate() error {
	return nil
}

func (c *LSPConfig) Sanitize() {
	if c.DistCache == "" {
		c.DistCache = "/var/lib/cache/otelconf"
	}
	if c.DefaultDistributionName == "" {
		c.DefaultDistributionName = "otelcol-contrib"
	}
	if c.DefaultDistributionVersion == "" {
		c.DefaultDistributionVersion = "0.157.0"
	}
}

type OIDCConfig struct {
	IDPIssuer       string   `yaml:"idp_issuer"`
	IDPClientID     string   `yaml:"idp_client_id"`
	IDPClientSecret string   `yaml:"idp_client_secret"`
	IDPScopes       []string `yaml:"idp_scopes,omitempty"`
}

func (c *OIDCConfig) Sanitize() {
	if len(c.IDPScopes) == 0 {
		c.IDPScopes = []string{"openid", "profile", "email"}
	}
}

func (c *OIDCConfig) Validate() error {
	if c.IDPIssuer == "" {
		return errors.New("idp_issuer is required")
	}
	if c.IDPClientID == "" {
		return errors.New("idp_client_id is required")
	}
	if c.IDPClientSecret == "" {
		return errors.New("idp_client_secret is required")
	}
	if !slices.Contains(c.IDPScopes, "openid") {
		return errors.New("idp_scopes must include openid")
	}
	return nil
}
