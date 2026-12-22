package tailnet

import (
	"net/netip"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCertCovers(t *testing.T) {
	_, certPEM := selfSigned(t, "100.64.0.1")
	file := writeCert(t, certPEM)

	covered, err := CertCovers(file, netip.MustParseAddr("100.64.0.1"))
	require.NoError(t, err)
	assert.True(t, covered)

	covered, err = CertCovers(file, netip.MustParseAddr("100.64.0.2"))
	require.NoError(t, err)
	assert.False(t, covered)

	_, err = CertCovers(filepath.Join(t.TempDir(), "missing.pem"), netip.MustParseAddr("100.64.0.1"))
	assert.Error(t, err)
}
