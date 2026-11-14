// Package tsdb embeds VictoriaMetrics single-node storage.
//
// Only one DB may be open per process: lib/storage keeps global tunables, and
// the VictoriaMetrics query layer reads the store through package variables.
package tsdb

import (
	"context"
	"flag"
	"fmt"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/querytracer"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/vminsertapi"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/vmselectapi"
)

type Searcher interface {
	GetSearch(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery) (*storage.Search, int, error)
	PutSearch(sr *storage.Search)
}

type Querier interface {
	vmselectapi.API
	Searcher
}

type Appender = vminsertapi.API

type DB interface {
	Querier
	Appender
	// DebugFlush makes recently written rows searchable.
	DebugFlush()
	Close() error
}

type Options struct {
	Path      string
	Retention time.Duration
}

const (
	dedupInterval   = time.Millisecond
	futureRetention = 2 * 24 * time.Hour
)

// Open opens the storage at opts.Path, panicking if it cannot be opened.
// Only one DB may be open per process.
func Open(opts Options) (DB, error) {
	if err := markFlagsParsed(); err != nil {
		return nil, fmt.Errorf("mark flags parsed: %w", err)
	}
	storage.SetDedupInterval(dedupInterval)
	s := storage.MustOpenStorage(opts.Path, storage.OpenOptions{
		Retention:       opts.Retention,
		FutureRetention: futureRetention,
	})
	return newVMStore(s), nil
}

// victoria metrics storage will panic unless flags are parsed, since it uses these to
// usually determine how the backend is configured.
// we don't parse anything from our config/process to these flags, so they are set to
// the defaults.
func markFlagsParsed() error {
	if flag.Parsed() {
		return nil
	}
	return flag.CommandLine.Parse(nil)
}
