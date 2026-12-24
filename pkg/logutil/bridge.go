package logutil

import (
	"context"
	"fmt"
	"log/slog"
)

type OpAMPLogger struct {
	*slog.Logger
}

func (s *OpAMPLogger) Debugf(_ context.Context, format string, args ...any) {
	s.Logger.Debug(fmt.Sprintf(format, args...))
}

func (s *OpAMPLogger) Errorf(_ context.Context, format string, args ...any) {
	s.Logger.Error(fmt.Sprintf(format, args...))
}

func NewOpAMPLogger(logger *slog.Logger) *OpAMPLogger {
	return &OpAMPLogger{logger}
}
