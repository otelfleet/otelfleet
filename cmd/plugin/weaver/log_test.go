//go:build linux || darwin

package main

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewLogger(t *testing.T) {
	t.Parallel()
	var out bytes.Buffer
	newLogger(&out).Debug("weaver", "stderr", "loading registry")

	var line struct {
		Level  string `json:"level"`
		Stderr string `json:"stderr"`
	}
	require.NoError(t, json.Unmarshal(out.Bytes(), &line))
	assert.Equal(t, "DEBUG", line.Level)
	assert.Equal(t, "loading registry", line.Stderr)
}
