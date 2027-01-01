package otelconfig_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/services/otelconfig"
)

func TestPartial(t *testing.T) {
	t.Parallel()
	t.Run("conversion", func(t *testing.T) {
		config := `receivers:
  foo:
processors:
  bar:
exporters:
  baz:
connectors:
  qux:
extensions:
  health:
service:
  pipelines:
    logs:
    metrics:
    traces:`
		partial, err := otelconfig.ConfigBytesToPartial([]byte(config))
		assert.NoError(t, err)

		partial2, err := otelconfig.ConfigBytesToPartial([]byte(config))
		assert.NoError(t, err)

		assert.Equal(t, partial.Hash, partial2.Hash)
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Receivers)), []string{"foo"})
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Processors)), []string{"bar"})
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Exporters)), []string{"baz"})
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Connectors)), []string{"qux"})
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Extensions)), []string{"health"})
		assert.ElementsMatch(t, slices.Collect(maps.Keys(partial.Service.Pipelines)), []string{"logs", "metrics", "traces"})
	})

	t.Run("invalid IDs", func(t *testing.T) {
		for _, config := range []string{
			"receivers: {foo-bar: }",
			"exporters: {foo/: }",
			"extensions: {/foo: }",
			"service: {pipelines: {1logs: }}",
		} {
			_, err := otelconfig.ConfigBytesToPartial([]byte(config))
			assert.Error(t, err, config)
		}
	})
}

func TestMergePartial(t *testing.T) {
	t.Parallel()
	t.Run("disjoint", func(t *testing.T) {
		a, err := otelconfig.ConfigBytesToPartial([]byte("receivers: {foo: }\nextensions: {health: }"))
		require.NoError(t, err)
		b, err := otelconfig.ConfigBytesToPartial([]byte("receivers: {bar: }\nprocessors: {batch: }"))
		require.NoError(t, err)
		merged := otelconfig.MergePartial(a, b)
		assert.ElementsMatch(t, []string{"foo", "bar"}, slices.Collect(maps.Keys(merged.Receivers)))
		assert.ElementsMatch(t, []string{"batch"}, slices.Collect(maps.Keys(merged.Processors)))
		assert.ElementsMatch(t, []string{"health"}, slices.Collect(maps.Keys(merged.Extensions)))
	})

	t.Run("collisions are suffixed and pipelines follow the rename", func(t *testing.T) {
		a, err := otelconfig.ConfigBytesToPartial([]byte(`
receivers: {foo/A: {v: 1}}
processors: {bar: {v: 1}}
exporters: {baz: {v: 1}}
service:
  pipelines:
    logs: {receivers: [foo/A], processors: [bar], exporters: [baz]}
`))
		require.NoError(t, err)
		b, err := otelconfig.ConfigBytesToPartial([]byte(`
receivers: {foo/A: {v: 2}}
processors: {bar: {v: 2}, other: {v: 2}}
exporters: {baz: {v: 2}}
service:
  pipelines:
    logs: {receivers: [foo/A], processors: [other, bar], exporters: [baz]}
`))
		require.NoError(t, err)
		sha := b.Hash[:8]
		v1, v2 := map[string]any{"v": 1}, map[string]any{"v": 2}

		for range 2 {
			merged := otelconfig.MergePartial(a, b)
			assert.Equal(t, map[string]any{"foo/A": v1, "foo/A-" + sha: v2}, merged.Receivers)
			assert.Equal(t, map[string]any{"bar": v1, "bar/" + sha: v2, "other": v2}, merged.Processors)
			assert.Equal(t, map[string]any{"baz": v1, "baz/" + sha: v2}, merged.Exporters)
			assert.Equal(t, map[string]map[string]any{
				"logs": {
					"receivers":  []any{"foo/A"},
					"processors": []any{"bar"},
					"exporters":  []any{"baz"},
				},
				"logs/" + sha: {
					"receivers":  []any{"foo/A-" + sha},
					"processors": []any{"other", "bar/" + sha},
					"exporters":  []any{"baz/" + sha},
				},
			}, merged.Service.Pipelines)
		}
	})

	t.Run("connector colliding with an exporter", func(t *testing.T) {
		a, err := otelconfig.ConfigBytesToPartial([]byte("exporters: {foo: }"))
		require.NoError(t, err)
		b, err := otelconfig.ConfigBytesToPartial([]byte(`
connectors: {foo: }
service:
  pipelines:
    traces: {exporters: [foo]}
    metrics: {receivers: [foo]}
`))
		require.NoError(t, err)
		renamed := "foo/" + b.Hash[:8]
		merged := otelconfig.MergePartial(a, b)
		assert.ElementsMatch(t, []string{"foo"}, slices.Collect(maps.Keys(merged.Exporters)))
		assert.ElementsMatch(t, []string{renamed}, slices.Collect(maps.Keys(merged.Connectors)))
		assert.Equal(t, []any{renamed}, merged.Service.Pipelines["traces"]["exporters"])
		assert.Equal(t, []any{renamed}, merged.Service.Pipelines["metrics"]["receivers"])
	})

	t.Run("references to renamed extensions and pipelines", func(t *testing.T) {
		a, err := otelconfig.ConfigBytesToPartial([]byte(`
extensions: {auth: , store/A: }
service:
  extensions: [auth, store/A]
  pipelines: {logs: , logs/A: }
`))
		require.NoError(t, err)
		b, err := otelconfig.ConfigBytesToPartial([]byte(`
exporters:
  foo:
    auth: {authenticator: auth}
    sending_queue: {storage: store/A}
    body: logs
connectors:
  routing:
    default_pipelines: [logs]
    table: [{pipelines: [logs/A, logs/B]}]
  failover:
    priority_levels: [[logs], [logs/A]]
extensions:
  auth:
  store/A:
  setter: {headers: [{additional_auth: auth}]}
service:
  extensions: [setter, auth, store/A]
  pipelines: {logs: , logs/A: , logs/B: }
`))
		require.NoError(t, err)
		sha := b.Hash[:8]
		auth, store := "auth/"+sha, "store/A-"+sha
		logs, logsA := "logs/"+sha, "logs/A-"+sha

		merged := otelconfig.MergePartial(a, b)
		assert.Equal(t, map[string]any{
			"foo": map[string]any{
				"auth":          map[string]any{"authenticator": auth},
				"sending_queue": map[string]any{"storage": store},
				"body":          "logs",
			},
		}, merged.Exporters)
		assert.Equal(t, map[string]any{
			"routing": map[string]any{
				"default_pipelines": []any{logs},
				"table":             []any{map[string]any{"pipelines": []any{logsA, "logs/B"}}},
			},
			"failover": map[string]any{
				"priority_levels": []any{[]any{logs}, []any{logsA}},
			},
		}, merged.Connectors)
		assert.Equal(t, map[string]any{
			"headers": []any{map[string]any{"additional_auth": auth}},
		}, merged.Extensions["setter"])
		assert.Equal(t, []string{"auth", "store/A", "setter", auth, store}, merged.Service.Extensions)
		assert.ElementsMatch(t, []string{"logs", "logs/A", logs, logsA, "logs/B"}, slices.Collect(maps.Keys(merged.Service.Pipelines)))
	})

	t.Run("identical configs are merged once", func(t *testing.T) {
		a, err := otelconfig.ConfigBytesToPartial([]byte("receivers: {foo: }"))
		require.NoError(t, err)
		assert.Equal(t, otelconfig.MergePartial(a), otelconfig.MergePartial(a, a))
	})
}
