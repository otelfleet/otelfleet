package serve

import (
	"flag"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/durationpb"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
)

var (
	testRetentionFlag = flag.String("serveTest.retention", "", "")
	testPathFlag      = flag.String("serveTest.path", "", "")
)

func TestApplyFlags(t *testing.T) {
	req := &pluginv1alpha1.StartRequest{
		DataPath:  "/data/logs",
		Retention: durationpb.New(168 * time.Hour),
	}

	t.Run("sets table values", func(t *testing.T) {
		require.NoError(t, ApplyFlags(req, []Flag{
			{"serveTest.retention", Retention},
			{"serveTest.path", DataPath},
		}))
		assert.Equal(t, "604800000ms", *testRetentionFlag)
		assert.Equal(t, "/data/logs", *testPathFlag)
	})

	t.Run("constant", func(t *testing.T) {
		require.NoError(t, ApplyFlags(req, []Flag{{"serveTest.path", Constant("json")}}))
		assert.Equal(t, "json", *testPathFlag)
	})

	t.Run("unknown flag", func(t *testing.T) {
		err := ApplyFlags(req, []Flag{{"serveTest.missing", Constant("x")}})
		assert.ErrorContains(t, err, "-serveTest.missing")
	})
}
