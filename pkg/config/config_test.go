package config_test

import (
	"testing"
	"time"

	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/stretchr/testify/assert"
)

func TestStorageConfigValidateTSDB(t *testing.T) {
	file := &config.StorageConfigFilesystem{Path: "./kv"}
	for _, tc := range []struct {
		name    string
		cfg     config.StorageConfig
		wantErr bool
	}{
		{
			name: "valid",
			cfg:  config.StorageConfig{File: file, TSDB: &config.StorageConfigTSDB{Path: "./tsdb", Retention: 24 * time.Hour}},
		},
		{
			name:    "missing file storage",
			cfg:     config.StorageConfig{Client: &config.StorageConfigClient{HttpAddr: "x:1"}, TSDB: &config.StorageConfigTSDB{Path: "./tsdb", Retention: 24 * time.Hour}},
			wantErr: true,
		},
		{
			name:    "missing path",
			cfg:     config.StorageConfig{File: file, TSDB: &config.StorageConfigTSDB{Retention: 24 * time.Hour}},
			wantErr: true,
		},
		{
			name:    "retention below minimum",
			cfg:     config.StorageConfig{File: file, TSDB: &config.StorageConfigTSDB{Path: "./tsdb", Retention: time.Hour}},
			wantErr: true,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if tc.wantErr {
				assert.Error(t, err)
				return
			}
			assert.NoError(t, err)
		})
	}
}

func TestSanitizeGatewayDefaults(t *testing.T) {
	oauth := func() *config.OauthConfig { return &config.OauthConfig{} }
	for _, tc := range []struct {
		name          string
		cfg           config.Config
		wantAdvertise string
		wantRedirect  string
	}{
		{
			name:          "unspecified ipv4 listener",
			cfg:           config.Config{Oauth: oauth()},
			wantAdvertise: "localhost:16587",
			wantRedirect:  "http://localhost:16587/auth/callback",
		},
		{
			name:          "unspecified ipv6 listener",
			cfg:           config.Config{HttpListenAddr: "[::]:8080", Oauth: oauth()},
			wantAdvertise: "localhost:8080",
			wantRedirect:  "http://localhost:8080/auth/callback",
		},
		{
			name:          "specific listener",
			cfg:           config.Config{HttpListenAddr: "10.0.0.1:8080", Oauth: oauth()},
			wantAdvertise: "10.0.0.1:8080",
			wantRedirect:  "http://10.0.0.1:8080/auth/callback",
		},
		{
			name:          "explicit advertise with tls",
			cfg:           config.Config{GatewayAdvertiseAddr: "fleet.example.com", Certificates: &config.CertConfig{}, Oauth: oauth()},
			wantAdvertise: "fleet.example.com",
			wantRedirect:  "https://fleet.example.com/auth/callback",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tc.cfg.Sanitize()
			assert.Equal(t, tc.wantAdvertise, tc.cfg.GatewayAdvertiseAddr)
			assert.Equal(t, tc.wantAdvertise, tc.cfg.OTLP.AdvertiseAddr)
			assert.Equal(t, tc.wantRedirect, tc.cfg.Oauth.RedirectURL)
		})
	}
}

func TestSanitizeEnablesTSDB(t *testing.T) {
	cfg := &config.Config{}
	cfg.Sanitize()
	assert.True(t, cfg.StorageConfig.TSDBEnabled())
	assert.NoError(t, cfg.StorageConfig.Validate())
}
