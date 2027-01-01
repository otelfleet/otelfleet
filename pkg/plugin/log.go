package plugin

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/hashicorp/go-hclog"
)

// pluginLogLine holds the Victoria logger, slog and go-plugin hclog JSON keys.
type pluginLogLine struct {
	Timestamp time.Time `json:"ts"`
	Level     string    `json:"level"`
	Caller    string    `json:"caller"`
	Msg       string    `json:"msg"`

	SlogTimestamp time.Time `json:"time"`

	HCLogTimestamp time.Time `json:"@timestamp"`
	HCLogLevel     string    `json:"@level"`
	HCLogMsg       string    `json:"@message"`
}

func (l *pluginLogLine) normalize() {
	if l.Msg == "" {
		l.Timestamp, l.Level, l.Msg = l.HCLogTimestamp, l.HCLogLevel, l.HCLogMsg
	}
	if l.Timestamp.IsZero() {
		l.Timestamp = l.SlogTimestamp
	}
	if l.Timestamp.IsZero() {
		l.Timestamp = time.Now()
	}
}

var pluginLogKeys = []string{"ts", "time", "level", "caller", "msg", "@timestamp", "@level", "@message"}

// extraAttrs returns the fields of line that pluginLogLine does not hold, sorted by key.
func extraAttrs(line []byte) []slog.Attr {
	var fields map[string]any
	if err := json.Unmarshal(line, &fields); err != nil {
		return nil
	}
	for _, k := range pluginLogKeys {
		delete(fields, k)
	}
	attrs := make([]slog.Attr, 0, len(fields))
	for _, k := range slices.Sorted(maps.Keys(fields)) {
		attrs = append(attrs, slog.Any(k, fields[k]))
	}
	return attrs
}

// logWriter decodes the plugin's JSON log lines into slog records.
// Undecodable lines, such as panics, are logged at Error as-is.
type logWriter struct {
	logger *slog.Logger

	mu  sync.Mutex
	buf []byte
}

func newLogWriter(logger *slog.Logger) *logWriter {
	return &logWriter{logger: logger}
}

func (w *logWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.logLine(w.buf[:i])
		w.buf = append(w.buf[:0], w.buf[i+1:]...)
	}
	return len(p), nil
}

func (w *logWriter) logLine(line []byte) {
	line = bytes.TrimSpace(line)
	if len(line) == 0 {
		return
	}
	var entry pluginLogLine
	if err := json.Unmarshal(line, &entry); err != nil {
		w.logger.Error(string(line))
		return
	}
	entry.normalize()
	if entry.Msg == "" {
		w.logger.Error(string(line))
		return
	}
	level := pluginLogLevel(entry.Level)
	if !w.logger.Enabled(context.Background(), level) {
		return
	}
	r := slog.NewRecord(entry.Timestamp, level, entry.Msg, 0)
	if entry.Caller != "" {
		r.AddAttrs(slog.String("caller", entry.Caller))
	}
	r.AddAttrs(extraAttrs(line)...)
	_ = w.logger.Handler().Handle(context.Background(), r)
}

func pluginLogLevel(level string) slog.Level {
	switch strings.ToLower(level) {
	case "info":
		return slog.LevelInfo
	case "warn":
		return slog.LevelWarn
	case "error", "fatal", "panic":
		return slog.LevelError
	default:
		return slog.LevelDebug
	}
}

// newHCLogger is Off at its base level so go-plugin skips its own stderr
// parsing; go-plugin's client logs at Warn and above reach slog through a sink.
func newHCLogger(logger *slog.Logger) hclog.Logger {
	l := hclog.NewInterceptLogger(&hclog.LoggerOptions{Level: hclog.Off, Output: io.Discard})
	l.RegisterSink(hclogSink{logger: logger})
	return l
}

type hclogSink struct {
	logger *slog.Logger
}

func (s hclogSink) Accept(name string, level hclog.Level, msg string, args ...any) {
	if level < hclog.Warn || level == hclog.Off {
		return
	}
	slogLevel := slog.LevelWarn
	if level >= hclog.Error {
		slogLevel = slog.LevelError
	}
	s.logger.Log(context.Background(), slogLevel, msg, append([]any{"logger", name}, args...)...)
}
