package logutil

import (
	"context"
	"log/slog"
)

type ctxKey struct{}

var discardLogger = slog.New(slog.DiscardHandler)

func WithContext(ctx context.Context, l *slog.Logger) context.Context {
	return context.WithValue(ctx, ctxKey{}, l)
}

func FromContext(ctx context.Context) *slog.Logger {
	if l, ok := ctx.Value(ctxKey{}).(*slog.Logger); ok {
		return l
	}
	return discardLogger
}
