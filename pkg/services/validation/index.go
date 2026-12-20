package validation

import (
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/otelfleet/otelfleet/pkg/weaver"
)

const (
	OriginWeaver    = "weaver"
	OriginOtelfleet = "otelfleet"

	idMissingMetric = "missing_metric"
	idMetricAbsent  = "metric_absent"
	ctxAttributeKey = "attribute_key"
)

type entry struct {
	Source    Source
	Finding   weaver.Finding
	Origin    string
	Count     uint64
	FirstSeen time.Time
	LastSeen  time.Time
	Resolved  bool
}

type entryKey struct {
	source       Source
	signalName   string
	id           string
	sampleType   string
	attributeKey string
}

func keyOf(src Source, f weaver.Finding) entryKey {
	return entryKey{
		source:       src,
		signalName:   f.SignalName,
		id:           f.ID,
		sampleType:   f.SampleType,
		attributeKey: f.Context[ctxAttributeKey],
	}
}

type filter struct {
	levels            []string
	serviceInstanceID string
	signalName        string
	includeResolved   bool
}

func (f filter) matches(e *entry) bool {
	switch {
	case !f.includeResolved && e.Resolved:
		return false
	case len(f.levels) > 0 && !slices.Contains(f.levels, string(e.Finding.Level)):
		return false
	case f.serviceInstanceID != "" && e.Source.ServiceInstanceID != f.serviceInstanceID:
		return false
	case f.signalName != "" && e.Finding.SignalName != f.signalName:
		return false
	}
	return true
}

type index struct {
	maxEntries   int
	resolveAfter time.Duration
	resolvedTTL  time.Duration

	mu      sync.Mutex
	entries map[entryKey]*entry
}

func newIndex(maxEntries int, resolveAfter, resolvedTTL time.Duration) *index {
	return &index{
		maxEntries:   maxEntries,
		resolveAfter: resolveAfter,
		resolvedTTL:  resolvedTTL,
		entries:      map[entryKey]*entry{},
	}
}

func (x *index) upsert(src Source, f weaver.Finding, origin string, now time.Time) {
	x.mu.Lock()
	defer x.mu.Unlock()
	key := keyOf(src, f)
	e, ok := x.entries[key]
	if !ok {
		e = &entry{Source: src, Origin: origin, FirstSeen: now}
		x.entries[key] = e
	}
	e.Finding = f
	e.Count += uint64(f.Count)
	e.LastSeen = now
	e.Resolved = false
	for len(x.entries) > x.maxEntries {
		x.evictOldestLocked()
	}
}

func (x *index) evictOldestLocked() {
	var (
		oldestKey entryKey
		oldest    *entry
	)
	for k, e := range x.entries {
		if oldest == nil || e.LastSeen.Before(oldest.LastSeen) {
			oldestKey, oldest = k, e
		}
	}
	delete(x.entries, oldestKey)
}

func (x *index) resolve(key entryKey) {
	x.mu.Lock()
	defer x.mu.Unlock()
	if e, ok := x.entries[key]; ok {
		e.Resolved = true
	}
}

func (x *index) sweep(now time.Time) {
	x.mu.Lock()
	defer x.mu.Unlock()
	for k, e := range x.entries {
		age := now.Sub(e.LastSeen)
		if age >= x.resolveAfter {
			e.Resolved = true
		}
		if e.Resolved && age >= x.resolvedTTL {
			delete(x.entries, k)
		}
	}
}

func (x *index) list(f filter) []entry {
	x.mu.Lock()
	var out []entry
	for _, e := range x.entries {
		if f.matches(e) {
			c := *e
			c.Finding.Context = maps.Clone(e.Finding.Context)
			out = append(out, c)
		}
	}
	x.mu.Unlock()
	slices.SortFunc(out, func(a, b entry) int {
		if d := levelRank(a.Finding.Level) - levelRank(b.Finding.Level); d != 0 {
			return d
		}
		return b.LastSeen.Compare(a.LastSeen)
	})
	return out
}

func levelRank(l weaver.Level) int {
	switch l {
	case weaver.LevelViolation:
		return 0
	case weaver.LevelImprovement:
		return 1
	case weaver.LevelInformation:
		return 2
	default:
		return 3
	}
}
