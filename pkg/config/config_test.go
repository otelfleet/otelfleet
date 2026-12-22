package config_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func writePlugin(t *testing.T, path string, mode os.FileMode) {
	t.Helper()
	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o755))
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), mode))
}

var pluginKinds = []string{"metrics", "logs", "traces"}

func embeddedPlugin(kind string, b *config.StorageConfigPlugin) *config.StorageConfigEmbedded {
	switch kind {
	case "logs":
		return &config.StorageConfigEmbedded{Logs: b}
	case "traces":
		return &config.StorageConfigEmbedded{Traces: b}
	}
	return &config.StorageConfigEmbedded{Metrics: b}
}

func embeddedPluginOf(kind string, cfg *config.StorageConfig) *config.StorageConfigPlugin {
	switch kind {
	case "logs":
		return cfg.EmbeddedLogs()
	case "traces":
		return cfg.EmbeddedTraces()
	}
	return cfg.EmbeddedMetrics()
}

func TestStorageConfigValidateEmbedded(t *testing.T) {
	plugin := filepath.Join(t.TempDir(), "plugin")
	writePlugin(t, plugin, 0o755)
	file := &config.StorageConfigFilesystem{Path: "./kv"}
	for _, kind := range pluginKinds {
		embedded := func(path string, retention time.Duration) *config.StorageConfigEmbedded {
			return embeddedPlugin(kind, &config.StorageConfigPlugin{Path: path, Retention: retention, Plugin: plugin})
		}
		for _, tc := range []struct {
			name    string
			cfg     config.StorageConfig
			wantErr bool
		}{
			{
				name: "valid",
				cfg:  config.StorageConfig{File: file, Embedded: embedded("./data", 24*time.Hour)},
			},
			{
				name: "no plugins",
				cfg:  config.StorageConfig{File: file, Embedded: &config.StorageConfigEmbedded{}},
			},
			{
				name:    "missing file storage",
				cfg:     config.StorageConfig{Client: &config.StorageConfigClient{HttpAddr: "x:1"}, Embedded: embedded("./data", 24*time.Hour)},
				wantErr: true,
			},
			{
				name:    "missing path",
				cfg:     config.StorageConfig{File: file, Embedded: embedded("", 24*time.Hour)},
				wantErr: true,
			},
			{
				name:    "retention below minimum",
				cfg:     config.StorageConfig{File: file, Embedded: embedded("./data", time.Hour)},
				wantErr: true,
			},
		} {
			t.Run(kind+" "+tc.name, func(t *testing.T) {
				err := tc.cfg.Validate()
				if tc.wantErr {
					assert.Error(t, err)
					return
				}
				assert.NoError(t, err)
			})
		}
	}
}

func TestStorageConfigPluginResolution(t *testing.T) {
	for _, kind := range pluginKinds {
		newCfg := func(plugin string) *config.StorageConfig {
			return &config.StorageConfig{
				File: &config.StorageConfigFilesystem{Path: "./kv"},
				Embedded: embeddedPlugin(kind, &config.StorageConfigPlugin{
					Path: "./data", Retention: 24 * time.Hour, Plugin: plugin,
				}),
			}
		}

		t.Run(kind+" empty resolves to cwd plugins dir", func(t *testing.T) {
			dir := t.TempDir()
			t.Chdir(dir)
			cwd, err := os.Getwd()
			require.NoError(t, err)
			want := filepath.Join(cwd, "plugins", "plugin_"+kind)
			writePlugin(t, want, 0o755)

			cfg := newCfg("")
			require.NoError(t, cfg.Validate())
			assert.Equal(t, want, embeddedPluginOf(kind, cfg).Plugin)
		})

		t.Run(kind+" explicit path kept", func(t *testing.T) {
			plugin := filepath.Join(t.TempDir(), "custom")
			writePlugin(t, plugin, 0o755)
			cfg := newCfg(plugin)
			require.NoError(t, cfg.Validate())
			assert.Equal(t, plugin, embeddedPluginOf(kind, cfg).Plugin)
		})

		t.Run(kind+" missing plugin fails", func(t *testing.T) {
			t.Chdir(t.TempDir())
			assert.Error(t, newCfg("").Validate())
			assert.Error(t, newCfg(filepath.Join(t.TempDir(), "missing")).Validate())
		})

		t.Run(kind+" non-executable plugin fails", func(t *testing.T) {
			plugin := filepath.Join(t.TempDir(), "plain")
			writePlugin(t, plugin, 0o644)
			assert.Error(t, newCfg(plugin).Validate())
		})
	}
}

func TestStorageConfigYAML(t *testing.T) {
	t.Run("embedded plugins", func(t *testing.T) {
		cfg := &config.Config{}
		require.NoError(t, yaml.Unmarshal([]byte(`
storage:
  file:
    path: ./kv
  embedded:
    metrics:
      path: ./tsdb
      retention: 720h
    logs:
      path: ./logs
      retention: 168h
      plugin: /opt/plugin_logs
    traces:
      path: ./traces
      retention: 168h
`), cfg))
		assert.Equal(t, &config.StorageConfigPlugin{Path: "./tsdb", Retention: 720 * time.Hour}, cfg.StorageConfig.EmbeddedMetrics())
		assert.Equal(t, &config.StorageConfigPlugin{Path: "./logs", Retention: 168 * time.Hour, Plugin: "/opt/plugin_logs"}, cfg.StorageConfig.EmbeddedLogs())
		assert.Equal(t, &config.StorageConfigPlugin{Path: "./traces", Retention: 168 * time.Hour}, cfg.StorageConfig.EmbeddedTraces())
	})

	t.Run("tsdb rejected", func(t *testing.T) {
		cfg := &config.Config{}
		assert.Error(t, yaml.Unmarshal([]byte(`
storage:
  file:
    path: ./kv
  tsdb:
    path: ./tsdb
`), cfg))
	})
}

func TestSanitizeGatewayDefaults(t *testing.T) {
	for _, tc := range []struct {
		name          string
		cfg           config.Config
		wantAdvertise string
		wantURL       string
	}{
		{
			name:          "unspecified ipv4 listener",
			cfg:           config.Config{},
			wantAdvertise: "localhost:16587",
			wantURL:       "http://localhost:16587",
		},
		{
			name:          "unspecified ipv6 listener",
			cfg:           config.Config{HttpListenAddr: "[::]:8080"},
			wantAdvertise: "localhost:8080",
			wantURL:       "http://localhost:8080",
		},
		{
			name:          "specific listener",
			cfg:           config.Config{HttpListenAddr: "10.0.0.1:8080"},
			wantAdvertise: "10.0.0.1:8080",
			wantURL:       "http://10.0.0.1:8080",
		},
		{
			name:          "explicit advertise with tls",
			cfg:           config.Config{GatewayAdvertiseAddr: "fleet.example.com", Certificates: &config.CertConfig{}},
			wantAdvertise: "fleet.example.com",
			wantURL:       "https://fleet.example.com",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.Sanitize()
			assert.Equal(t, tc.wantAdvertise, tc.cfg.GatewayAdvertiseAddr)
			assert.Equal(t, tc.wantAdvertise, tc.cfg.OTLP.AdvertiseAddr)
			assert.Equal(t, tc.wantURL, tc.cfg.GatewayURL().String())
		})
	}
}

func TestSanitizeAdvertiseTLS(t *testing.T) {
	for _, tc := range []struct {
		name string
		cfg  config.Config
		want bool
	}{
		{name: "no block", cfg: config.Config{}, want: false},
		{name: "certs", cfg: config.Config{Certificates: &config.CertConfig{}}, want: true},
		{name: "tailscale", cfg: config.Config{Tailscale: &config.TailscaleConfig{Auto: true}}, want: true},
	} {
		tc.cfg.Sanitize()
		assert.Equal(t, tc.want, tc.cfg.OTLP.AdvertiseTLS, tc.name)
	}
}

func TestSetTailnetHost(t *testing.T) {
	for _, tc := range []struct {
		name          string
		cfg           config.Config
		host          string
		wantAdvertise string
		wantOTLP      string
		wantURL       string
	}{
		{
			name:          "tailscale tls",
			cfg:           config.Config{Tailscale: &config.TailscaleConfig{Auto: true}},
			host:          "otelfleet.x.ts.net.",
			wantAdvertise: "otelfleet.x.ts.net:16587",
			wantOTLP:      "otelfleet.x.ts.net:16587",
			wantURL:       "https://otelfleet.x.ts.net:16587",
		},
		{
			name: "tailscale with certs",
			cfg: config.Config{
				Tailscale:    &config.TailscaleConfig{Auto: true},
				Certificates: &config.CertConfig{},
			},
			host:          "100.64.0.1",
			wantAdvertise: "100.64.0.1:16587",
			wantOTLP:      "100.64.0.1:16587",
			wantURL:       "https://100.64.0.1:16587",
		},
		{
			name: "explicit gateway address",
			cfg: config.Config{
				Tailscale:            &config.TailscaleConfig{Auto: true},
				GatewayAdvertiseAddr: "fleet.example.com",
			},
			host:          "otelfleet.x.ts.net.",
			wantAdvertise: "fleet.example.com",
			wantOTLP:      "fleet.example.com",
			wantURL:       "https://fleet.example.com",
		},
		{
			name: "explicit otlp address",
			cfg: config.Config{
				Tailscale: &config.TailscaleConfig{Auto: true},
				OTLP:      &config.OTLPConfig{AdvertiseAddr: "otlp.example.com"},
			},
			host:          "otelfleet.x.ts.net.",
			wantAdvertise: "otelfleet.x.ts.net:16587",
			wantOTLP:      "otlp.example.com",
			wantURL:       "https://otelfleet.x.ts.net:16587",
		},
	} {
		tc.cfg.Sanitize()
		tc.cfg.SetTailnetHost(tc.host)
		assert.Equal(t, tc.wantAdvertise, tc.cfg.GatewayAdvertiseAddr, tc.name)
		assert.Equal(t, tc.wantOTLP, tc.cfg.OTLP.AdvertiseAddr, tc.name)
		assert.Equal(t, tc.wantURL, tc.cfg.GatewayURL().String(), tc.name)
	}
}

func TestTailscaleValidate(t *testing.T) {
	valid := func() config.Config {
		return config.Config{
			StorageConfig: &config.StorageConfig{File: &config.StorageConfigFilesystem{Path: "./kv"}},
			Tailscale:     &config.TailscaleConfig{Auto: true},
		}
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*config.Config)
		wantErr string
	}{
		{name: "auto", mutate: func(*config.Config) {}},
		{
			name: "with certs",
			mutate: func(c *config.Config) {
				c.Certificates = &config.CertConfig{
					Server: config.ServerCertConfig{CertFile: "foo", KeyFile: "bar", CaCertFile: "baz"},
					Collectors: config.CollectorCertConfig{
						CaCertFile: "foo", CaKeyFile: "bar", ValidFor: time.Hour, RenewBefore: time.Minute,
					},
				}
			},
		},
		{
			name:    "auto false",
			mutate:  func(c *config.Config) { c.Tailscale.Auto = false },
			wantErr: "not implemented",
		},
		{
			name:    "http port 0",
			mutate:  func(c *config.Config) { c.HttpListenAddr = "0.0.0.0:0" },
			wantErr: "http_listen_addr needs a fixed port",
		},
		{
			name:    "grpc port 0",
			mutate:  func(c *config.Config) { c.GRPCListenAddr = "0.0.0.0:0" },
			wantErr: "grpc_listen_addr needs a fixed port",
		},
		{
			name:    "opamp port 0",
			mutate:  func(c *config.Config) { c.OpAMP = &config.OpAMPConfig{ListenAddr: "0.0.0.0:0"} },
			wantErr: "opamp.listen_address needs a fixed port",
		},
	} {
		cfg := valid()
		tc.mutate(&cfg)
		cfg.Sanitize()
		err := cfg.Validate()
		if tc.wantErr == "" {
			assert.NoError(t, err, tc.name)
			continue
		}
		assert.ErrorContains(t, err, tc.wantErr, tc.name)
	}
}

func TestAuthConfig(t *testing.T) {
	t.Run("sanitize defaults scopes", func(t *testing.T) {
		cfg := &config.AuthConfig{}
		cfg.Sanitize()
		assert.Equal(t, []string{"openid", "profile", "email"}, cfg.IdPScopes)
	})

	t.Run("sanitize keeps explicit scopes", func(t *testing.T) {
		cfg := &config.AuthConfig{IdPScopes: []string{"openid", "groups"}}
		cfg.Sanitize()
		assert.Equal(t, []string{"openid", "groups"}, cfg.IdPScopes)
	})

	valid := func() config.AuthConfig {
		return config.AuthConfig{
			IdPIssuer:       "https://idp.example.com",
			IdPClientID:     "foo",
			IdPClientSecret: "bar",
			IdPScopes:       []string{"openid"},
		}
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*config.AuthConfig)
		wantErr string
	}{
		{
			name:   "valid",
			mutate: func(*config.AuthConfig) {},
		},
		{
			name:    "missing issuer",
			mutate:  func(c *config.AuthConfig) { c.IdPIssuer = "" },
			wantErr: "idp_issuer",
		},
		{
			name:    "missing client id",
			mutate:  func(c *config.AuthConfig) { c.IdPClientID = "" },
			wantErr: "idp_client_id",
		},
		{
			name:    "missing client secret",
			mutate:  func(c *config.AuthConfig) { c.IdPClientSecret = "" },
			wantErr: "idp_client_secret",
		},
		{
			name:    "missing openid scope",
			mutate:  func(c *config.AuthConfig) { c.IdPScopes = []string{"profile"} },
			wantErr: "openid",
		},
	} {
		cfg := valid()
		tc.mutate(&cfg)
		err := cfg.Validate()
		if tc.wantErr == "" {
			assert.NoError(t, err, tc.name)
			continue
		}
		assert.ErrorContains(t, err, tc.wantErr, tc.name)
	}
}

func TestSanitizeStorageDefaults(t *testing.T) {
	t.Run("zero config enables embedded plugins", func(t *testing.T) {
		t.Chdir(t.TempDir())
		cwd, err := os.Getwd()
		require.NoError(t, err)
		for _, kind := range pluginKinds {
			writePlugin(t, filepath.Join(cwd, "plugins", "plugin_"+kind), 0o755)
		}

		cfg := &config.Config{}
		cfg.Sanitize()
		require.NotNil(t, cfg.StorageConfig.EmbeddedMetrics())
		require.NotNil(t, cfg.StorageConfig.EmbeddedLogs())
		assert.Equal(t, "./otelfleet.logs", cfg.StorageConfig.EmbeddedLogs().Path)
		assert.Equal(t, 7*24*time.Hour, cfg.StorageConfig.EmbeddedLogs().Retention)
		require.NotNil(t, cfg.StorageConfig.EmbeddedTraces())
		assert.Equal(t, "./otelfleet.traces", cfg.StorageConfig.EmbeddedTraces().Path)
		assert.Equal(t, 7*24*time.Hour, cfg.StorageConfig.EmbeddedTraces().Retention)
		assert.NoError(t, cfg.StorageConfig.Validate())
	})

	t.Run("explicit storage without embedded disables it", func(t *testing.T) {
		cfg := &config.Config{StorageConfig: &config.StorageConfig{File: &config.StorageConfigFilesystem{Path: "./kv"}}}
		cfg.Sanitize()
		assert.Nil(t, cfg.StorageConfig.EmbeddedMetrics())
		assert.Nil(t, cfg.StorageConfig.EmbeddedLogs())
		assert.Nil(t, cfg.StorageConfig.EmbeddedTraces())
	})

	t.Run("explicit embedded without logs or traces disables them", func(t *testing.T) {
		cfg := &config.Config{StorageConfig: &config.StorageConfig{
			File:     &config.StorageConfigFilesystem{Path: "./kv"},
			Embedded: &config.StorageConfigEmbedded{Metrics: &config.StorageConfigPlugin{Path: "./tsdb", Retention: 24 * time.Hour}},
		}}
		cfg.Sanitize()
		assert.NotNil(t, cfg.StorageConfig.EmbeddedMetrics())
		assert.Nil(t, cfg.StorageConfig.EmbeddedLogs())
		assert.Nil(t, cfg.StorageConfig.EmbeddedTraces())
	})
}

func chdirWithWeaverPlugin(t *testing.T, mode os.FileMode) string {
	t.Helper()
	t.Chdir(t.TempDir())
	cwd, err := os.Getwd()
	require.NoError(t, err)
	plugin := filepath.Join(cwd, "plugins", "plugin_weaver")
	writePlugin(t, plugin, mode)
	return plugin
}

func TestValidationConfig(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		var cfg config.Config
		require.NoError(t, yaml.Unmarshal([]byte("validation: {}\n"), &cfg))
		cfg.Sanitize()
		assert.Equal(t, time.Minute, cfg.Validation.SampleInterval)
		assert.Equal(t, 10*time.Minute, cfg.Validation.AbsentAfter)
	})

	t.Run("zero config enables validation", func(t *testing.T) {
		var cfg config.Config
		cfg.Sanitize()
		require.NotNil(t, cfg.Validation)
	})

	t.Run("explicit storage without validation disables it", func(t *testing.T) {
		cfg := config.Config{StorageConfig: &config.StorageConfig{File: &config.StorageConfigFilesystem{Path: "./kv"}}}
		cfg.Sanitize()
		assert.Nil(t, cfg.Validation)
	})

	t.Run("plugin resolves to absolute cwd path", func(t *testing.T) {
		plugin := chdirWithWeaverPlugin(t, 0o755)
		v := &config.ValidationConfig{}
		v.Sanitize()
		require.NoError(t, v.Validate())
		assert.Equal(t, plugin, v.Plugin())
		assert.True(t, filepath.IsAbs(v.Plugin()))
	})

	t.Run("missing plugin fails", func(t *testing.T) {
		t.Chdir(t.TempDir())
		v := &config.ValidationConfig{}
		v.Sanitize()
		assert.Error(t, v.Validate())
	})

	t.Run("non-executable plugin fails", func(t *testing.T) {
		chdirWithWeaverPlugin(t, 0o644)
		v := &config.ValidationConfig{}
		v.Sanitize()
		assert.Error(t, v.Validate())
	})

	t.Run("interval bounds", func(t *testing.T) {
		for _, tc := range []struct {
			name           string
			sampleInterval time.Duration
			absentAfter    time.Duration
			wantErr        bool
		}{
			{name: "sample below min", sampleInterval: 10*time.Second - 1, absentAfter: time.Minute, wantErr: true},
			{name: "sample at min", sampleInterval: 10 * time.Second, absentAfter: 20 * time.Second},
			{name: "absent below 2x", sampleInterval: time.Minute, absentAfter: 2*time.Minute - 1, wantErr: true},
			{name: "absent at 2x", sampleInterval: time.Minute, absentAfter: 2 * time.Minute},
		} {
			chdirWithWeaverPlugin(t, 0o755)
			v := &config.ValidationConfig{
				SampleInterval: tc.sampleInterval,
				AbsentAfter:    tc.absentAfter,
			}
			v.Sanitize()
			err := v.Validate()
			if tc.wantErr {
				assert.Error(t, err, tc.name)
			} else {
				assert.NoError(t, err, tc.name)
			}
		}
	})
}

func TestOpAMPConfig(t *testing.T) {
	t.Run("defaults", func(t *testing.T) {
		cfg := &config.Config{}
		cfg.Sanitize()
		assert.Equal(t, &config.OpAMPConfig{
			ListenAddr: "0.0.0.0:4320",
			ListenPath: "/v1/opamp",
		}, cfg.OpAMP)
	})

	t.Run("yaml", func(t *testing.T) {
		cfg := &config.Config{}
		require.NoError(t, yaml.Unmarshal([]byte("opamp:\n  listen_address: 127.0.0.1:0\n  listen_path: /foo\n"), cfg))
		cfg.Sanitize()
		assert.Equal(t, &config.OpAMPConfig{
			ListenAddr: "127.0.0.1:0",
			ListenPath: "/foo",
		}, cfg.OpAMP)
	})

	t.Run("validate", func(t *testing.T) {
		for _, tc := range []struct {
			name    string
			cfg     config.OpAMPConfig
			wantErr bool
		}{
			{
				name: "valid",
				cfg:  config.OpAMPConfig{ListenAddr: "127.0.0.1:0", ListenPath: "/v1/opamp"},
			},
			{
				name:    "missing port",
				cfg:     config.OpAMPConfig{ListenAddr: "127.0.0.1", ListenPath: "/v1/opamp"},
				wantErr: true,
			},
			{
				name:    "relative path",
				cfg:     config.OpAMPConfig{ListenAddr: "127.0.0.1:0", ListenPath: "v1/opamp"},
				wantErr: true,
			},
		} {
			err := tc.cfg.Validate()
			if tc.wantErr {
				assert.Error(t, err, tc.name)
			} else {
				assert.NoError(t, err, tc.name)
			}
		}
	})
}
