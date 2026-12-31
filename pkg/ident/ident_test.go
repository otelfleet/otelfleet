package ident_test

import (
	"crypto/sha256"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/ident"
)

func TestIdentFromMAC(t *testing.T) {
	t.Parallel()
	provider, err := ident.IDFromMac(sha256.New(), "foo")
	require.NoError(t, err)

	id1 := provider.UniqueIdentifier().UUID
	require.NotEmpty(t, id1)
	id2 := provider.UniqueIdentifier().UUID
	require.NotEmpty(t, id2)
	require.Equal(t, id1, id2)
}
