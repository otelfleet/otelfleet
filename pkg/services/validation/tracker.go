package validation

import (
	"sync"
	"time"

	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
)

const (
	attrServiceName       = "service.name"
	attrServiceInstanceID = "service.instance.id"
)

type Source struct {
	ServiceName       string
	ServiceInstanceID string
}

func (s Source) valid() bool {
	return s.ServiceName != "" || s.ServiceInstanceID != ""
}

func (s Source) String() string {
	if s.ServiceInstanceID == "" {
		return s.ServiceName
	}
	return s.ServiceName + "/" + s.ServiceInstanceID
}

func (s Source) resource() map[string]string {
	r := map[string]string{}
	if s.ServiceName != "" {
		r[attrServiceName] = s.ServiceName
	}
	if s.ServiceInstanceID != "" {
		r[attrServiceInstanceID] = s.ServiceInstanceID
	}
	return r
}

func sourceOfResource(resource map[string]string) Source {
	return Source{
		ServiceName:       resource[attrServiceName],
		ServiceInstanceID: resource[attrServiceInstanceID],
	}
}

func sourceOfAttributes(kvs []*commonpb.KeyValue) Source {
	var s Source
	for _, kv := range kvs {
		switch kv.GetKey() {
		case attrServiceName:
			s.ServiceName = kv.GetValue().GetStringValue()
		case attrServiceInstanceID:
			s.ServiceInstanceID = kv.GetValue().GetStringValue()
		}
	}
	return s
}

type sourceMetric struct {
	Source Source
	Metric string
}

type metricState struct {
	lastSeen  time.Time
	checkedAt time.Time
	missingAt time.Time
}

// checkedAt is the start of the last successful check, so findings of that check always land after it.
func (m *metricState) inRegistry(now time.Time, window time.Duration) bool {
	return !m.checkedAt.IsZero() && now.Sub(m.checkedAt) >= window && m.missingAt.Before(m.checkedAt)
}

type sourceState struct {
	lastChecked time.Time
	metrics     map[string]*metricState
}

type tracker struct {
	sampleInterval time.Duration
	absentAfter    time.Duration
	maxMetrics     int

	mu      sync.Mutex
	sources map[Source]*sourceState
	metrics int
}

func newTracker(sampleInterval, absentAfter time.Duration, maxMetrics int) *tracker {
	return &tracker{
		sampleInterval: sampleInterval,
		absentAfter:    absentAfter,
		maxMetrics:     maxMetrics,
		sources:        map[Source]*sourceState{},
	}
}

// observe records the metrics as seen and reports whether the source is due for a check.
func (t *tracker) observe(src Source, metrics []string, now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	ss, ok := t.sources[src]
	if !ok {
		ss = &sourceState{metrics: map[string]*metricState{}}
		t.sources[src] = ss
	}
	for _, name := range metrics {
		ms, ok := ss.metrics[name]
		if !ok {
			ms = &metricState{}
			ss.metrics[name] = ms
			t.metrics++
		}
		ms.lastSeen = now
	}
	due := now.Sub(ss.lastChecked) >= t.sampleInterval
	for t.metrics > t.maxMetrics {
		t.evictOldestLocked()
	}
	return due
}

func (t *tracker) evictOldestLocked() {
	var (
		oldestSrc  Source
		oldestName string
		oldest     time.Time
	)
	for src, ss := range t.sources {
		for name, ms := range ss.metrics {
			if oldestName == "" || ms.lastSeen.Before(oldest) {
				oldestSrc, oldestName, oldest = src, name, ms.lastSeen
			}
		}
	}
	ss := t.sources[oldestSrc]
	delete(ss.metrics, oldestName)
	t.metrics--
	if len(ss.metrics) == 0 {
		delete(t.sources, oldestSrc)
	}
}

func (t *tracker) markOffered(sources []Source, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, src := range sources {
		if ss, ok := t.sources[src]; ok {
			ss.lastChecked = now
		}
	}
}

func (t *tracker) markChecked(metrics []sourceMetric, startedAt time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, sm := range metrics {
		if ms := t.metricLocked(sm); ms != nil {
			ms.checkedAt = startedAt
		}
	}
}

func (t *tracker) markMissing(sm sourceMetric, now time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if ms := t.metricLocked(sm); ms != nil {
		ms.missingAt = now
	}
}

func (t *tracker) metricLocked(sm sourceMetric) *metricState {
	ss, ok := t.sources[sm.Source]
	if !ok {
		return nil
	}
	return ss.metrics[sm.Metric]
}

type absence struct {
	sourceMetric
	lastSeen time.Time
}

// sweep splits registry metrics into those absent from a source that still sends, and those present.
func (t *tracker) sweep(now time.Time) (absent []absence, present []sourceMetric) {
	t.mu.Lock()
	defer t.mu.Unlock()
	for src, ss := range t.sources {
		sourceActive := false
		for _, ms := range ss.metrics {
			if now.Sub(ms.lastSeen) < t.absentAfter {
				sourceActive = true
				break
			}
		}
		for name, ms := range ss.metrics {
			if !ms.inRegistry(now, t.sampleInterval) {
				continue
			}
			sm := sourceMetric{Source: src, Metric: name}
			if now.Sub(ms.lastSeen) < t.absentAfter {
				present = append(present, sm)
			} else if sourceActive {
				absent = append(absent, absence{sourceMetric: sm, lastSeen: ms.lastSeen})
			}
		}
	}
	return absent, present
}
