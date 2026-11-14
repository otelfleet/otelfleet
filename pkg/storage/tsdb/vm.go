package tsdb

import (
	"runtime"

	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect/promql"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/memory"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/syncwg"
)

const (
	defaultMaxTagKeys          = 100e3
	defaultMaxTagValues        = 100e3
	defaultMaxTagValueSuffixes = 100e3
	bytesPerUniqueSeries       = 200
	maxConcurrentRequestsCap   = 16
)

// vmStore is a port of app/vmstorage.VMStorage.
type vmStore struct {
	s                             *storage.Storage
	maxTagKeys                    int
	maxTagValues                  int
	maxTagValueSuffixes           int
	maxUniqueTimeseries           int
	maxUniqueTimeseriesCalculated int
	resetCacheIfNeeded            func(mrs []storage.MetricRow)

	wg syncwg.WaitGroup
}

var _ DB = (*vmStore)(nil)

func newVMStore(s *storage.Storage) *vmStore {
	return &vmStore{
		s:                             s,
		maxTagKeys:                    defaultMaxTagKeys,
		maxTagValues:                  defaultMaxTagValues,
		maxTagValueSuffixes:           defaultMaxTagValueSuffixes,
		maxUniqueTimeseriesCalculated: calculateMaxUniqueTimeseries(),
		resetCacheIfNeeded:            promql.ResetRollupResultCacheIfNeeded,
	}
}

func calculateMaxUniqueTimeseries() int {
	return memory.Remaining() / bytesPerUniqueSeries / defaultMaxConcurrentRequests()
}

func defaultMaxConcurrentRequests() int {
	return min(2*runtime.GOMAXPROCS(0), maxConcurrentRequestsCap)
}

func (v *vmStore) DebugFlush() {
	v.s.DebugFlush()
}

func (v *vmStore) Close() error {
	v.wg.WaitAndBlock()
	v.s.MustClose()
	return nil
}
