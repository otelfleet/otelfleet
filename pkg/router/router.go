package router

import (
	"context"
	"fmt"
	"maps"

	"github.com/samber/lo"
	"google.golang.org/protobuf/proto"

	"github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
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
	ConfigRef string
	// Names of the routes traversed, from the root to the matched route.
	Path []string
	// Index of each traversed route in its parent's routes, from the root down.
	IndexPath []uint32
	Matched   bool
}

type Matcher interface {
	Match(ctx context.Context, labels map[string]string) MatchResult
}

func NewMatcher(pb *v1alpha1.Router) (Matcher, error) {
	return convert(pb)
}

type noopMatcher struct{}

func (noopMatcher) Match(context.Context, map[string]string) MatchResult {
	return MatchResult{}
}

// NewNoopMatcher returns a Matcher that never matches and has no default config.
func NewNoopMatcher() Matcher {
	return noopMatcher{}
}

func convert(pb *v1alpha1.Router) (matcher, error) {
	defs := pb.GetDefs()
	defsMap := lo.Associate(defs, func(r *v1alpha1.Route) (string, *v1alpha1.Route) {
		return r.GetName(), r
	})
	if len(defs) != len(defsMap) {
		return matcher{}, fmt.Errorf("duplicate defs in Router")
	}

	m := matcher{defaultConfigRef: pb.GetConfigRef()}
	if pb.GetRoot() == nil {
		return m, nil
	}

	root, err := convertNode(pb.GetRoot(), defsMap, map[string]struct{}{})
	if err != nil {
		return matcher{}, err
	}
	m.root = &root
	return m, nil
}

func convertNode(route *v1alpha1.Route, defs map[string]*v1alpha1.Route, activePath map[string]struct{}) (node, error) {
	toConvert := route
	if useRef := route.GetUse(); useRef != "" {
		actualRoute, ok := defs[useRef]
		if !ok {
			return node{}, fmt.Errorf("route %s references a def that doesn't exist %s", route.GetName(), useRef)
		}
		if _, cycle := activePath[useRef]; cycle {
			return node{}, fmt.Errorf("route %s: cyclic reference to def %s", route.GetName(), useRef)
		}
		activePath[useRef] = struct{}{}
		defer delete(activePath, useRef)

		toConvert = proto.Clone(actualRoute).(*v1alpha1.Route)
		toConvert.Name = route.Name
	}

	curNode, err := convertRaw(toConvert)
	if err != nil {
		return node{}, err
	}
	curNode.children = make([]node, len(toConvert.GetRoutes()))
	for idx, nestedRoute := range toConvert.GetRoutes() {
		nestedNode, err := convertNode(nestedRoute, defs, activePath)
		if err != nil {
			return node{}, err
		}
		curNode.children[idx] = nestedNode
	}

	return curNode, nil
}

func convertRaw(route *v1alpha1.Route) (node, error) {
	retMatchers := []compiledMatcher{}
	for _, routeFilter := range route.GetFilters() {
		matchers, err := compileMatcher(routeFilter)
		if err != nil {
			return node{}, err
		}
		retMatchers = append(retMatchers, matchers...)
	}
	return node{
		name:      route.GetName(),
		matchers:  retMatchers,
		configRef: route.ConfigRef,
	}, nil
}

type node struct {
	name      string
	matchers  []compiledMatcher
	configRef string
	children  []node
}

func (n node) Match(ctx context.Context, labels map[string]string) (MatchResult, bool) {
	for idx, child := range n.children {
		res, ok := child.Match(ctx, labels)
		if ok {
			res.Path = append([]string{n.name}, res.Path...)
			res.IndexPath = append([]uint32{uint32(idx)}, res.IndexPath...)
			return res, true
		}
	}

	if n.matchSelf(ctx, labels) {
		return MatchResult{
			ConfigRef: n.configRef,
			Path:      []string{n.name},
			Matched:   true,
		}, true
	}

	return MatchResult{}, false
}

func (n node) matchSelf(ctx context.Context, labels map[string]string) bool {
	for _, matcher := range n.matchers {
		if !matcher.Match(ctx, labels) {
			return false
		}
	}
	return true
}

type matcher struct {
	root             *node
	defaultConfigRef string
}

func (m matcher) Match(ctx context.Context, labels map[string]string) MatchResult {
	if m.root != nil {
		if res, ok := m.root.Match(ctx, labels); ok {
			return res
		}
	}

	return MatchResult{ConfigRef: m.defaultConfigRef}
}
