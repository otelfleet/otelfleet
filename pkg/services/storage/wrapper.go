package storage

import (
	"context"
	"sync/atomic"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/anypb"

	keyvalue_v1alpha1 "github.com/otelfleet/otelfleet/pkg/api/keyvalue/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
)

type stoppingWrapper struct {
	underlying        object.TypeURLStore
	shutdownRequested atomic.Bool
}

func (w *stoppingWrapper) SignalShutdown() {
	w.shutdownRequested.Store(true)
}

var _ object.TypeURLStore = (*stoppingWrapper)(nil)

func (w *stoppingWrapper) checkShutdown(context.Context) error {
	if w.shutdownRequested.Load() {
		return status.Error(codes.Unavailable, "shutting down")
	}
	return nil
}

func (w *stoppingWrapper) Put(ctx context.Context, typeURL, key string, revision uint64, obj *anypb.Any) (*keyvalue_v1alpha1.KeyValueObject, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.Put(ctx, typeURL, key, revision, obj)
}

func (w *stoppingWrapper) Get(ctx context.Context, typeURL, key string) (*keyvalue_v1alpha1.KeyValueObject, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.Get(ctx, typeURL, key)
}

func (w *stoppingWrapper) GetRevision(ctx context.Context, typeURL, key string, revision uint64) (*keyvalue_v1alpha1.KeyValueObject, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.GetRevision(ctx, typeURL, key, revision)
}

func (w *stoppingWrapper) ListKeys(ctx context.Context, typeURL string) ([]string, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.ListKeys(ctx, typeURL)
}

func (w *stoppingWrapper) List(ctx context.Context, typeURL string) ([]*keyvalue_v1alpha1.KeyValueObject, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.List(ctx, typeURL)
}

func (w *stoppingWrapper) Delete(ctx context.Context, typeURL, key string) error {
	if err := w.checkShutdown(ctx); err != nil {
		return err
	}
	return w.underlying.Delete(ctx, typeURL, key)
}

func (w *stoppingWrapper) History(ctx context.Context, typeURL, key string, offset, limit uint64) (*keyvalue_v1alpha1.GetHistoryResponse, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.History(ctx, typeURL, key, offset, limit)
}

func (w *stoppingWrapper) Watch(ctx context.Context, typeURL, prefix string) (<-chan *keyvalue_v1alpha1.WatchEvent, error) {
	if err := w.checkShutdown(ctx); err != nil {
		return nil, err
	}
	return w.underlying.Watch(ctx, typeURL, prefix)
}
