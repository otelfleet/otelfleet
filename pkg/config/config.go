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

	"github.com/otelfleet/otelfleet/pkg/logutil"
	"gopkg.in/yaml.v3"
)

type Config struct {
	LogConfig      *LogConfig `yaml:"log,omitempty"`
	Services       []string   `yaml:"services"`
	HttpListenAddr string     `yaml:"http_listen_addr"`
	// Public endpoint for API entrypoints. Collectors, UI and oauth flows go through this address.
	GatewayAdvertiseAddr string            `yaml:"gateway_advertise_addr"`
	HttpListenNetwork    string            `yaml:"http_listen_network"`
	GRPCListenAddr       string            `yaml:"grpc_listen_addr"`
	Certificates         *CertConfig       `yaml:"certs,omitempty"`
	StorageConfig        *StorageConfig    `yaml:"storage,omitempty"`
	UI                   *UIConfig         `yaml:"ui,omitempty"`
	OTLP                 *OTLPConfig       `yaml:"otlp,omitempty"`
	LSP                  *LSPConfig        `yaml:"lsp,omitempty"`
	Oauth                *OauthConfig      `yaml:"oauth,omitempty"`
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
	if c.HttpListenAddr == "" {
		c.HttpListenAddr = "0.0.0.0:16587"
	}
	if c.HttpListenNetwork == "" {
		c.HttpListenNetwork = "tcp4"
	}
	if c.GRPCListenAddr == "" {
		c.GRPCListenAddr = "0.0.0.0:16586"
	}
	if c.GatewayAdvertiseAddr == "" {
		c.GatewayAdvertiseAddr = defaultAdvertiseAddr(c.HttpListenAddr)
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

	c.UI.Sanitize()
	c.LSP.Sanitize()
	c.OTLP.Sanitize(c.GatewayAdvertiseAddr)
	if c.Oauth != nil {
		c.Oauth.Sanitize(c.GatewayScheme(), c.GatewayAdvertiseAddr)
	}
	if c.Validation != nil {
		c.Validation.Sanitize()
	}
}

func (c *Config) TLSEnabled() bool {
	return c.Certificates != nil
}

func (c *Config) GatewayScheme() string {
	if c.TLSEnabled() {
		return "https"
	}
	return "http"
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
	if c.HttpListenAddr == "" {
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
	if c.Certificates != nil {
		if err := c.Certificates.Validate(); err != nil {
			return err
		}
	}
	if c.Oauth != nil {
		if err := c.Oauth.Validate(); err != nil {
			return err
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

type CertConfig struct {
	Server     ServerCertConfig    `yaml:"server"`
	Collectors CollectorCertConfig `yaml:"collectors"`
}

func (c *CertConfig) Validate() error {
	if err := c.Server.Validate(); err != nil {
		return err
	}
	if err := c.Collectors.Validate(); err != nil {
		return err
	}
	return nil
}

type ServerCertConfig struct {
	CertFile string `yaml:"cert_file"`
	KeyFile  string `yaml:"key_file"`
	// CaCertFile supplies the required public server trust roots to agents.
	CaCertFile string `yaml:"ca_cert_file"`
}

func (c *ServerCertConfig) Validate() error {
	if c.CertFile == "" || c.KeyFile == "" || c.CaCertFile == "" {
		return errors.New("server certificate, key, and CA certificate are required")
	}
	return nil
}

type CollectorCertConfig struct {
	CaCertFile  string        `yaml:"ca_cert_file"`
	CaKeyFile   string        `yaml:"ca_key_file"`
	ValidFor    time.Duration `yaml:"valid_for"`
	RenewBefore time.Duration `yaml:"renew_before"`
}

func (c *CollectorCertConfig) Validate() error {
	if c.CaCertFile == "" || c.CaKeyFile == "" {
		return errors.New("collector CA certificate and key are required")
	}
	if c.ValidFor <= 0 {
		return errors.New("collector certificate valid_for must be positive")
	}
	if c.RenewBefore <= 0 || c.RenewBefore >= c.ValidFor {
		return errors.New("renew_before must be positive and less than valid_for")
	}
	return nil
}

type UIConfig struct {
	ApiURL     string `yaml:"api_url,omitempty"`
	PathPrefix string `yaml:"path_prefix,omitempty"`
}

func (u *UIConfig) Sanitize() {
	if u.PathPrefix == "" {
		u.PathPrefix = "/ui"
	}
}

func (u *UIConfig) Validate() error {
	if u.ApiURL != "" {
		parsed, err := url.Parse(u.ApiURL)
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
	if err := s.resolvePlugin(kind); err != nil {
		return err
	}
	return checkExecutable(s.Plugin)
}

func (s *StorageConfigPlugin) resolvePlugin(kind string) error {
	if s.Plugin != "" {
		return nil
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve plugin: %w", err)
	}
	s.Plugin = filepath.Join(cwd, "plugins", "plugin_"+kind)
	return nil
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

const (
	DefaultValidationRegistry = "https://github.com/open-telemetry/semantic-conventions.git@v1.40.0[model]"
	minSampleInterval         = 10 * time.Second
)

type ValidationConfig struct {
	Registry       string        `yaml:"registry"`
	SampleInterval time.Duration `yaml:"sample_interval"`
	AbsentAfter    time.Duration `yaml:"absent_after"`
	CacheDir       string        `yaml:"cache_dir"`

	plugin string
}

func (v *ValidationConfig) Sanitize() {
	if v.Registry == "" {
		v.Registry = DefaultValidationRegistry
	}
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

// Validate resolves the plugin to <cwd>/plugins/plugin_weaver.
func (v *ValidationConfig) Validate() error {
	if err := validateRegistryPinned(v.Registry); err != nil {
		return err
	}
	if v.SampleInterval < minSampleInterval {
		return fmt.Errorf("sample_interval must be at least %s, got %s", minSampleInterval, v.SampleInterval)
	}
	if v.AbsentAfter < 2*v.SampleInterval {
		return fmt.Errorf("absent_after must be at least 2 × sample_interval (%s), got %s", 2*v.SampleInterval, v.AbsentAfter)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("resolve plugin: %w", err)
	}
	v.plugin = filepath.Join(cwd, "plugins", "plugin_weaver")
	return checkExecutable(v.plugin)
}

func (v *ValidationConfig) Plugin() string {
	return v.plugin
}

// validateRegistryPinned requires git registries (<url>.git[@ref][[subdir]]) to carry a non-empty @ref.
func validateRegistryPinned(registry string) error {
	if registry == "" {
		return errors.New("registry must be set")
	}
	repo := registry
	if i := strings.LastIndex(repo, "["); i >= 0 && strings.HasSuffix(repo, "]") {
		repo = repo[:i]
	}
	i := strings.LastIndex(repo, ".git")
	if i < 0 {
		return nil
	}
	rest := repo[i+len(".git"):]
	if rest != "" && !strings.HasPrefix(rest, "@") {
		return nil
	}
	if len(rest) <= 1 {
		return fmt.Errorf("git registry %q must be pinned with @<refspec>", registry)
	}
	return nil
}

type StorageConfigClient struct {
	HttpAddr string `yaml:"http_addr"`
	// TODO : other client stuff
}

func (s *StorageConfigClient) Validate() error {
	if s.HttpAddr == "" {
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

// Options contains the fields required for an OAuth 2.0 (inc. OIDC) auth flow.
//
// https://tools.ietf.org/html/rfc6749
// https://openid.net/specs/openid-connect-core-1_0.html#AuthRequest
type OauthConfig struct {
	ProviderName string `yaml:"provider_name"`

	// ProviderURL is the endpoint to look for .well-known/openid-configuration
	// OAuth2 related endpoints and will be autoconfigured based off this URL
	ProviderURL string `yaml:"provider_url"`

	// ClientID is the application's ID.
	ClientID string `yaml:"client_id"`
	// ClientSecret is the application's secret.
	ClientSecret string `yaml:"client_secret"`

	// RedirectURL is the URL to redirect users going through
	// the OAuth flow, after the resource owner's URLs.
	RedirectURL string

	// Scope specifies optional requested permissions.
	Scopes []string `yaml:"scopes,omitempty"`

	// RequestParams specifies additional key value pairs query params to add
	// to the request flow signin url.
	RequestParams map[string]string `yaml:"request_params,omitempty"`

	// When set validates the audience in access tokens.
	AccessTokenAllowedAudiences *[]string `yaml:"access_token_allowed_audiences"`

	// When set to true, any existing ID token will always be overwritten
	// (replaced or cleared) after a successful session refresh.
	OverwriteIDTokenOnRefresh bool `yaml:"overwrite_id_token_on_refresh"`
}

func (c *OauthConfig) Sanitize(scheme, gatewayAddr string) {
	// FIXME: hack. Fix when redesigning a better config system.
	c.RedirectURL = (&url.URL{Scheme: scheme, Host: gatewayAddr, Path: "/auth/callback"}).String()
}

func (c *OauthConfig) Validate() error {
	if c.ClientID == "" {
		return errors.New("client_id is required")
	}
	if c.ClientSecret == "" {
		return errors.New("client_secret is required")
	}
	if c.ProviderURL == "" {
		return errors.New("provider_url is required")
	}
	if c.ProviderName == "" {
		return errors.New("provider_name is required")
	}
	if c.RedirectURL == "" {
		return errors.New("redirect_url not set")
	} else {
		if _, err := url.Parse(c.RedirectURL); err != nil {
			return fmt.Errorf("invalid redirect_url : %w", err)
		}
	}
	return nil
}
