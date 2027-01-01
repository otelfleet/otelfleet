// Package validation samples OTLP metrics received by otelfleet, checks them
// against a semantic convention registry and indexes the findings in memory.
package validation

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/grafana/dskit/backoff"
	"github.com/grafana/dskit/services"
	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"

	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/services/otlp"
	"github.com/otelfleet/otelfleet/pkg/weaver"
)

const (
	queueSize      = 64
	checkTimeout   = 30 * time.Second
	closeTimeout   = 30 * time.Second
	maxFindings    = 10_000
	maxSeenMetrics = 10_000
	resolvedTTL    = 24 * time.Hour
	openMinBackoff = time.Second
	openMaxBackoff = time.Minute
)

type Checker interface {
	weaver.Checker
	Version(ctx context.Context) (string, error)
	// Exited is closed when the checker can no longer check.
	Exited() <-chan struct{}
}

type OpenChecker func(ctx context.Context, onFinding func(weaver.Finding)) (Checker, error)

type AgentLookup interface {
	Exists(ctx context.Context, id string) (bool, error)
}

// Options with a nil Config yield a disabled Service: nil Observer, no routes.
type Options struct {
	Config      *config.ValidationConfig
	Logger      *slog.Logger
	OpenChecker OpenChecker
	Agents      AgentLookup
}

type export struct {
	body     []byte
	encoding string
}

type checkBatch struct {
	req     *colmetricspb.ExportMetricsServiceRequest
	sources []Source
	metrics []sourceMetric
}

type Service struct {
	Options
	services.Service

	tracker *tracker
	index   *index
	queue   chan export
	checks  chan checkBatch
	workers sync.WaitGroup

	observeDropped       atomic.Uint64
	checkSkipped         atomic.Uint64
	checkFailed          atomic.Uint64
	findingsUnattributed atomic.Uint64

	statusMu    sync.Mutex
	checker     Checker
	version     string
	lastChecked time.Time
	lastError   string
}

var (
	_ otelfleet_svc.HTTPService = (*Service)(nil)
	_ otlp.Observer             = (*Service)(nil)
)

func New(opts Options) (*Service, error) {
	s := &Service{Options: opts}
	if opts.Config == nil {
		s.Service = services.NewIdleService(nil, nil)
		return s, nil
	}
	s.tracker = newTracker(opts.Config.SampleInterval, opts.Config.AbsentAfter, maxSeenMetrics)
	s.index = newIndex(maxFindings, 3*opts.Config.SampleInterval, resolvedTTL)
	s.queue = make(chan export, queueSize)
	s.checks = make(chan checkBatch, 1)
	s.Service = services.NewBasicService(s.starting, s.running, s.stopping)
	return s, nil
}

func (s *Service) enabled() bool {
	return s.Config != nil
}

func (s *Service) Observer() otlp.Observer {
	if !s.enabled() {
		return nil
	}
	return s
}

// Observe copies body and never blocks; a full queue drops the export.
func (s *Service) Observe(body []byte, encoding string) {
	select {
	case s.queue <- export{body: bytes.Clone(body), encoding: encoding}:
	default:
		s.observeDropped.Add(1)
	}
}

func (s *Service) starting(ctx context.Context) error {
	s.workers.Go(func() { s.runObserver(ctx) })
	s.workers.Go(func() { s.runChecks(ctx) })
	s.workers.Go(func() { s.runSweeper(ctx) })
	return nil
}

func (s *Service) running(ctx context.Context) error {
	b := backoff.New(ctx, backoff.Config{MinBackoff: openMinBackoff, MaxBackoff: openMaxBackoff})
	for b.Ongoing() {
		c, err := s.OpenChecker(ctx, s.onFinding)
		if err != nil {
			s.Logger.Warn("opening weaver checker", "err", err, "retries", b.NumRetries())
			s.setLastError(err)
			b.Wait()
			continue
		}
		s.publish(ctx, c)
		opened := time.Now()
		select {
		case <-ctx.Done():
			return nil
		case <-c.Exited():
		}
		s.Logger.Warn("weaver checker exited")
		s.discard(c)
		if time.Since(opened) >= openMaxBackoff {
			b.Reset()
		}
		b.Wait()
	}
	return nil
}

func (s *Service) publish(ctx context.Context, c Checker) {
	version, err := c.Version(ctx)
	if err != nil {
		s.Logger.Warn("reading weaver version", "err", err)
	}
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	s.checker, s.version = c, version
}

func (s *Service) discard(c Checker) {
	s.statusMu.Lock()
	s.checker, s.version = nil, ""
	s.statusMu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	if err := c.Close(ctx); err != nil {
		s.Logger.Debug("closing exited weaver checker", "err", err)
	}
}

func (s *Service) stopping(error) error {
	s.workers.Wait()
	c := s.loadChecker()
	if c == nil {
		return nil
	}
	select {
	case <-c.Exited():
		s.discard(c)
		return nil
	default:
	}
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	return c.Close(ctx)
}

func (s *Service) loadChecker() Checker {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	return s.checker
}

func (s *Service) setLastError(err error) {
	s.statusMu.Lock()
	defer s.statusMu.Unlock()
	s.lastError = err.Error()
}

func (s *Service) runObserver(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case ex := <-s.queue:
			s.observe(ex)
		}
	}
}

func (s *Service) observe(ex export) {
	req, err := decodeMetrics(ex.body, ex.encoding)
	if err != nil {
		s.Logger.Debug("decoding observed metrics", "err", err)
		return
	}
	now := time.Now()
	checkable := s.loadChecker() != nil
	b := checkBatch{req: &colmetricspb.ExportMetricsServiceRequest{}}
	for _, rm := range req.GetResourceMetrics() {
		src := sourceOfAttributes(rm.GetResource().GetAttributes())
		if !src.valid() {
			continue
		}
		names := metricNames(rm)
		if !s.tracker.observe(src, names, now) || !checkable {
			continue
		}
		b.req.ResourceMetrics = append(b.req.ResourceMetrics, rm)
		if !slices.Contains(b.sources, src) {
			b.sources = append(b.sources, src)
		}
		for _, name := range names {
			b.metrics = append(b.metrics, sourceMetric{Source: src, Metric: name})
		}
	}
	if len(b.req.ResourceMetrics) == 0 {
		return
	}
	select {
	case s.checks <- b:
		s.tracker.markOffered(b.sources, now)
	default:
		s.checkSkipped.Add(1)
	}
}

func metricNames(rm *metricspb.ResourceMetrics) []string {
	var names []string
	for _, sm := range rm.GetScopeMetrics() {
		for _, m := range sm.GetMetrics() {
			names = append(names, m.GetName())
		}
	}
	return names
}

func (s *Service) runChecks(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case b := <-s.checks:
			s.check(ctx, b)
		}
	}
}

func (s *Service) check(ctx context.Context, b checkBatch) {
	checker := s.loadChecker()
	if checker == nil {
		s.checkSkipped.Add(1)
		return
	}
	started := time.Now()
	checkCtx, cancel := context.WithTimeout(ctx, checkTimeout)
	err := checker.CheckMetrics(checkCtx, b.req)
	cancel()
	if ctx.Err() != nil {
		return
	}
	if err != nil {
		s.checkFailed.Add(1)
		s.setLastError(err)
		s.Logger.Warn("checking metrics", "err", err)
		return
	}
	s.tracker.markChecked(b.metrics, started)
	s.statusMu.Lock()
	s.lastChecked = time.Now()
	s.statusMu.Unlock()
}

func (s *Service) onFinding(f weaver.Finding) {
	src := sourceOfResource(f.Resource)
	if !src.valid() {
		s.findingsUnattributed.Add(1)
		return
	}
	now := time.Now()
	if f.ID == idMissingMetric {
		s.tracker.markMissing(sourceMetric{Source: src, Metric: f.SignalName}, now)
	}
	s.index.upsert(src, f, OriginWeaver, now)
}

func (s *Service) runSweeper(ctx context.Context) {
	ticker := time.NewTicker(s.Config.SampleInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case now := <-ticker.C:
			s.sweep(now)
		}
	}
}

func (s *Service) sweep(now time.Time) {
	s.index.sweep(now)
	absent, present := s.tracker.sweep(now)
	for _, a := range absent {
		s.index.upsert(a.Source, absentFinding(a, now), OriginOtelfleet, now)
	}
	for _, sm := range present {
		s.index.resolve(keyOf(sm.Source, absentFinding(absence{sourceMetric: sm}, now)))
	}
}

func absentFinding(a absence, now time.Time) weaver.Finding {
	return weaver.Finding{
		Resource:   a.Source.resource(),
		SampleType: weaver.SampleTypeMetric,
		SignalType: "metric",
		SignalName: a.Metric,
		ID:         idMetricAbsent,
		Level:      weaver.LevelViolation,
		Message:    fmt.Sprintf("metric %s not received from %s for %s", a.Metric, a.Source, now.Sub(a.lastSeen).Truncate(time.Second)),
		Count:      1,
	}
}
