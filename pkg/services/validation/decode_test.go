package validation

import (
	"bytes"
	"compress/flate"
	"compress/gzip"
	"io"
	"testing"

	"github.com/klauspost/compress/s2"
	"github.com/klauspost/compress/zstd"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeMetrics(t *testing.T) {
	t.Parallel()
	pb := metricsExport(t, "foo", "a")
	compress := func(newWriter func(io.Writer) io.WriteCloser) []byte {
		var buf bytes.Buffer
		w := newWriter(&buf)
		_, err := w.Write(pb)
		require.NoError(t, err)
		require.NoError(t, w.Close())
		return buf.Bytes()
	}
	zw, err := zstd.NewWriter(nil)
	require.NoError(t, err)

	for _, tc := range []struct {
		encoding string
		body     []byte
	}{
		{encoding: "", body: pb},
		{encoding: "gzip", body: compress(func(w io.Writer) io.WriteCloser { return gzip.NewWriter(w) })},
		{encoding: "deflate", body: compress(func(w io.Writer) io.WriteCloser {
			fw, _ := flate.NewWriter(w, flate.DefaultCompression)
			return fw
		})},
		{encoding: "zstd", body: zw.EncodeAll(pb, nil)},
		{encoding: "snappy", body: s2.EncodeSnappy(nil, pb)},
	} {
		req, err := decodeMetrics(tc.body, tc.encoding)
		if assert.NoError(t, err, tc.encoding) {
			assert.Equal(t, "foo", sourceOfAttributes(req.GetResourceMetrics()[0].GetResource().GetAttributes()).ServiceName, tc.encoding)
		}
	}

	_, err = decodeMetrics(pb, "br")
	assert.Error(t, err)
}
