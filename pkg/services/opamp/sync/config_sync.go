package sync

import (
	"context"
	"log/slog"
	"sync/atomic"
	"time"

	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	routev1alpha1 "github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/router"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

// TODO : replace with watch
const DefaultConfigFilterSyncInterval = 1 * time.Second

type AgentLabels struct {
	Identifying    map[string]string
	NonIdentifying map[string]string
	Otelfleet      map[string]string
}

type ConfigFilterSyncOptions struct {
	TracerProvider trace.TracerProvider
	Logger         *slog.Logger
	Storage        object.TypeURLStore
	Interval       time.Duration
}

type ConfigFilterSync struct {
	tracer trace.Tracer
	ConfigFilterSyncOptions

	routerKV object.KeyValue[*routev1alpha1.Router]

	curRouter atomic.Pointer[router.Matcher]
}

func NewConfigFilterSync(opts ConfigFilterSyncOptions) *ConfigFilterSync {
	if opts.TracerProvider == nil {
		opts.TracerProvider = noop.NewTracerProvider()
	}
	s := &ConfigFilterSync{
		tracer:                  opts.TracerProvider.Tracer("github.com/otelfleet/otelfleet/opamp"),
		ConfigFilterSyncOptions: opts,
		routerKV:                object.NewKeyValueAdapter[*routev1alpha1.Router](opts.Storage),
	}

	s.curRouter.Store(nil)
	return s
}

func (s *ConfigFilterSync) Start(ctx context.Context) error {
	// TODO : we should definitely do a backoff.Retry here for starting.
	return s.sync(ctx)
}

func (s *ConfigFilterSync) Stopping() {
}

func (s *ConfigFilterSync) Running(ctx context.Context) error {
	// TODO : this should be a a watch
	t := time.NewTicker(s.Interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
			if err := s.sync(ctx); err != nil {
				s.Logger.With("err", err).Error("failed to sync config filters")
			}
		}
	}
}

func (s *ConfigFilterSync) sync(ctx context.Context) error {
	ctx, span := s.tracer.Start(ctx, "OpAmp.ConfigFilterSync")
	defer span.End()
	pbRouter, err := s.routerKV.Get(ctx, "global")
	if grpcutil.IsError(codes.NotFound, err) {
		// TODO : should we bootstrap a router when its not found?
		// TODO : do we need to enforce a default global config?
		matcher := router.NewNoopMatcher()
		s.curRouter.Store(&matcher)
		return nil
	}
	if err != nil {
		return err
	}

	matcher, err := router.NewMatcher(pbRouter)
	if err != nil {
		return err
	}
	s.curRouter.Store(&matcher)

	return nil
}

func (s *ConfigFilterSync) Match(ctx context.Context, labels map[string]string) (*router.MatchResult, error) {
	matcher := s.curRouter.Load()
	if matcher == nil {
		return nil, status.Error(codes.NotFound, "no router loaded")
	}
	m := *matcher
	res := m.Match(ctx, labels)
	if !res.Config.IsSet {
		return nil, status.Error(codes.NotFound, "no router match")
	}
	return &res, nil
}
