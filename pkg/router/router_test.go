package router_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	commonv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/common/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/router"
	"github.com/otelfleet/otelfleet/pkg/services/otelconfig"
)

const (
	eq  = commonv1alpha1.MatchType_MATCH_TYPE_EQ
	neq = commonv1alpha1.MatchType_MATCH_TYPE_NEQ
	re  = commonv1alpha1.MatchType_MATCH_TYPE_RE
	nre = commonv1alpha1.MatchType_MATCH_TYPE_NRE
)

func filter(mt commonv1alpha1.MatchType, key, value string) *commonv1alpha1.LabelFilter {
	return &commonv1alpha1.LabelFilter{
		Filters: []*commonv1alpha1.KeyPairFilter{
			{
				MatchType: mt,
				Label:     &commonv1alpha1.Label{Key: key, Value: value},
			},
		},
	}
}

func config(content string) *commonv1alpha1.CollectorConfig {
	return &commonv1alpha1.CollectorConfig{
		ContentType: "text/yaml",
		Content:     []byte(content),
	}
}

func route(name string, filters ...*commonv1alpha1.LabelFilter) *v1alpha1.Route {
	return &v1alpha1.Route{
		Name:    name,
		Filters: filters,
		Config:  config("receivers: {" + name + ": }"),
	}
}

func receivers(res router.MatchResult) []string {
	return slices.Collect(maps.Keys(res.Config.Or(otelconfig.Partial{}).Receivers))
}

func TestRouter_Match(t *testing.T) {
	t.Parallel()
	m, err := router.NewMatcher(&v1alpha1.Router{
		DefaultConfig: config("receivers: {default: }"),
		Matchers: []*v1alpha1.Route{
			route("eq", filter(eq, "k1", "v1")),
			route("neq", filter(neq, "k2", "v2")),
			route("re", filter(re, "k3", `^v3-\d+$`)),
			route("nre", filter(nre, "k4", `^v4-\d+$`)),
			route("and", filter(eq, "k5", "v5"), filter(eq, "k6", "v6")),
		},
	})
	require.NoError(t, err)

	for _, tc := range []struct {
		name   string
		labels map[string]string
		want   []string
	}{
		{
			name:   "no labels",
			labels: map[string]string{},
		},
		{
			name:   "eq",
			labels: map[string]string{"k1": "v1"},
			want:   []string{"eq"},
		},
		{
			name:   "eq with another value",
			labels: map[string]string{"k1": "other"},
		},
		{
			name:   "neq",
			labels: map[string]string{"k2": "other"},
			want:   []string{"neq"},
		},
		{
			name:   "neq with an equal value",
			labels: map[string]string{"k2": "v2"},
		},
		{
			name:   "re",
			labels: map[string]string{"k3": "v3-01"},
			want:   []string{"re"},
		},
		{
			name:   "re anchored",
			labels: map[string]string{"k3": "xx-v3-01"},
		},
		{
			name:   "nre",
			labels: map[string]string{"k4": "other"},
			want:   []string{"nre"},
		},
		{
			name:   "nre with a matching value",
			labels: map[string]string{"k4": "v4-01"},
		},
		{
			name:   "filters on one route are ANDed",
			labels: map[string]string{"k5": "v5", "k6": "v6"},
			want:   []string{"and"},
		},
		{
			name:   "one of two filters",
			labels: map[string]string{"k5": "v5"},
		},
		{
			name:   "every matching route applies",
			labels: map[string]string{"k3": "v3-01", "k1": "v1"},
			want:   []string{"eq", "re"},
		},
	} {
		res := m.Match(t.Context(), tc.labels)
		assert.Equal(t, tc.want, res.Matched, tc.name)
		assert.ElementsMatch(t, append([]string{"default"}, tc.want...), receivers(res), tc.name)
	}
}

func TestRouter_Config(t *testing.T) {
	t.Parallel()
	labels := map[string]string{"foo": "bar"}

	t.Run("default keeps its name on collision", func(t *testing.T) {
		m, err := router.NewMatcher(&v1alpha1.Router{
			DefaultConfig: config("receivers: {foo: {v: 1}}"),
			Matchers: []*v1alpha1.Route{
				{
					Name:    "bar",
					Filters: []*commonv1alpha1.LabelFilter{filter(eq, "foo", "bar")},
					Config:  config("receivers: {foo: {v: 2}}"),
				},
			},
		})
		require.NoError(t, err)

		res := m.Match(t.Context(), labels)
		assert.Len(t, res.Config.Or(otelconfig.Partial{}).Receivers, 2)
		assert.Equal(t, map[string]any{"v": 1}, res.Config.Or(otelconfig.Partial{}).Receivers["foo"])
	})

	t.Run("no default", func(t *testing.T) {
		m, err := router.NewMatcher(&v1alpha1.Router{
			Matchers: []*v1alpha1.Route{route("foo", filter(eq, "foo", "bar"))},
		})
		require.NoError(t, err)

		assert.ElementsMatch(t, []string{"foo"}, receivers(m.Match(t.Context(), labels)))
		assert.False(t, m.Match(t.Context(), nil).Config.IsSet)
	})

	t.Run("matched route without a config", func(t *testing.T) {
		m, err := router.NewMatcher(&v1alpha1.Router{
			Matchers: []*v1alpha1.Route{
				{
					Name:    "foo",
					Filters: []*commonv1alpha1.LabelFilter{filter(eq, "foo", "bar")},
				},
			},
		})
		require.NoError(t, err)

		res := m.Match(t.Context(), labels)
		assert.Equal(t, []string{"foo"}, res.Matched)
		assert.False(t, res.Config.IsSet)
	})

	t.Run("noop", func(t *testing.T) {
		assert.Equal(t, router.MatchResult{}, router.NewNoopMatcher().Match(t.Context(), labels))
	})
}

func TestRouter_Invalid(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name string
		pb   *v1alpha1.Router
	}{
		{
			name: "regex",
			pb: &v1alpha1.Router{
				Matchers: []*v1alpha1.Route{route("foo", filter(re, "foo", "[invalid"))},
			},
		},
		{
			name: "default config",
			pb:   &v1alpha1.Router{DefaultConfig: config("receivers: {foo-bar: }")},
		},
		{
			name: "route config",
			pb: &v1alpha1.Router{
				Matchers: []*v1alpha1.Route{{Name: "foo", Config: config("receivers: [")}},
			},
		},
	} {
		_, err := router.NewMatcher(tc.pb)
		assert.Error(t, err, tc.name)
	}
}

func TestCollectorLabels_AsLabels(t *testing.T) {
	t.Parallel()
	labels := router.CollectorLabels{
		Identifying:    map[string]string{"shared": "identifying", "a": "1"},
		NonIdentifying: map[string]string{"shared": "non_identifying", "b": "2", "c": "non_identifying"},
		Otelfleet:      map[string]string{"shared": "otelfleet", "c": "otelfleet", "d": "4"},
	}

	assert.Equal(t, map[string]string{
		"shared": "identifying",
		"a":      "1",
		"b":      "2",
		"c":      "non_identifying",
		"d":      "4",
	}, labels.AsLabels())
}
