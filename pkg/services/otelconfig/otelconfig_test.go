package otelconfig

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"
	"gopkg.in/yaml.v3"
)

func TestDefaultConfig(t *testing.T) {
	t.Parallel()
	var b bytes.Buffer
	require.NoError(t, yaml.Unmarshal([]byte(DefaultOtelConfig), b))
}

func TestDefaultPartialConfig(t *testing.T) {
	t.Parallel()
	out, err := yaml.Marshal(DefaultOtelPartialConfig)
	require.NoError(t, err)
	require.YAMLEq(t, DefaultOtelConfig, string(out))
}
