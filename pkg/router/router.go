package router

import (
	"context"
	"fmt"
	"maps"

	commonv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/common/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/services/otelconfig"
	"github.com/otelfleet/otelfleet/pkg/util/nullable"
)

type CollectorLabels struct {
	Identifying    map[string]string
	NonIdentifying map[string]string
	Otelfleet      map[string]string
}

// AsLabels returns a flat map of all the attributes of an OpAmp instance.
// The precedence is Identifying > NonIdentifying > Otelfleet
func (c CollectorLabels) AsLabels() map[string]string {
	ret := map[string]string{}
	maps.Copy(ret, c.Otelfleet)
	maps.Copy(ret, c.NonIdentifying)
	maps.Copy(ret, c.Identifying)
	return ret
}

type MatchResult struct {
	// Config is nil when neither the default nor any matched route has a config.
	Config nullable.Value[otelconfig.Partial]
	// Matched holds the names of the matched routes, in router order.
	Matched []string
}

type Matcher interface {
	Match(ctx context.Context, labels map[string]string) MatchResult
}

// NewNoopMatcher returns a Matcher that never matches and has no default config.
func NewNoopMatcher() Matcher {
	return matcher{}
}

type matcher struct {
	defaultConfig *otelconfig.Partial
	routes        []route
}

type route struct {
	name     string
	matchers []compiledMatcher
	config   *otelconfig.Partial
}

func NewMatcher(pb *v1alpha1.Router) (Matcher, error) {
	defaultConfig, err := parseConfig(pb.GetDefaultConfig())
	if err != nil {
		return nil, fmt.Errorf("default config: %w", err)
	}
	m := matcher{
		defaultConfig: defaultConfig,
		routes:        make([]route, len(pb.GetMatchers())),
	}
	for i, r := range pb.GetMatchers() {
		m.routes[i], err = newRoute(r)
		if err != nil {
			return nil, fmt.Errorf("route %q: %w", r.GetName(), err)
		}
	}
	return m, nil
}

func newRoute(pb *v1alpha1.Route) (route, error) {
	config, err := parseConfig(pb.GetConfig())
	if err != nil {
		return route{}, err
	}
	r := route{name: pb.GetName(), config: config}
	for _, filter := range pb.GetFilters() {
		matchers, err := compileMatcher(filter)
		if err != nil {
			return route{}, err
		}
		r.matchers = append(r.matchers, matchers...)
	}
	return r, nil
}

func parseConfig(pb *commonv1alpha1.CollectorConfig) (*otelconfig.Partial, error) {
	if len(pb.GetContent()) == 0 {
		return nil, nil
	}
	partial, err := otelconfig.ConfigBytesToPartial(pb.GetContent())
	if err != nil {
		return nil, err
	}
	return &partial, nil
}

// Match merges the default config with the config of every matching route.
func (m matcher) Match(ctx context.Context, labels map[string]string) MatchResult {
	var res MatchResult
	var configs []otelconfig.Partial
	if m.defaultConfig != nil {
		configs = append(configs, *m.defaultConfig)
	}
	for _, r := range m.routes {
		if !r.match(ctx, labels) {
			continue
		}
		res.Matched = append(res.Matched, r.name)
		if r.config != nil {
			configs = append(configs, *r.config)
		}
	}
	if len(configs) > 0 {
		merged := otelconfig.MergePartial(configs...)
		res.Config = nullable.From(merged)
	}
	return res
}

func (r route) match(ctx context.Context, labels map[string]string) bool {
	for _, matcher := range r.matchers {
		if !matcher.Match(ctx, labels) {
			return false
		}
	}
	return true
}
