package tsdb

import (
	"context"
	"errors"
	"fmt"
	"sync"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/querytracer"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage/metricnamestats"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage/metricsmetadata"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/vmselectapi"
)

const graphiteTagKey = "__graphite__"

var errMissingTagFilters = errors.New("missing tag filters")

func (v *vmStore) InitSearch(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery) (vmselectapi.BlockIterator, error) {
	v.wg.Add(1)

	tr := sq.GetTimeRange()
	maxMetrics := v.getMaxMetrics(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		v.wg.Done()
		return nil, err
	}
	if len(tfss) == 0 {
		v.wg.Done()
		return nil, errMissingTagFilters
	}
	bi := getBlockIterator()
	bi.wgDone = v.wg.Done
	bi.sr.Init(ctx, qt, v.s, tfss, tr, maxMetrics)
	if err := bi.sr.Error(); err != nil {
		bi.MustClose()
		return nil, err
	}
	return bi, nil
}

// GetSearch holds the store open until the returned search is passed to PutSearch.
func (v *vmStore) GetSearch(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery) (*storage.Search, int, error) {
	v.wg.Add(1)

	tr := sq.GetTimeRange()
	maxMetrics := v.getMaxMetrics(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		v.wg.Done()
		return nil, 0, err
	}
	sr := getSearch()
	maxSeriesCount := sr.Init(ctx, qt, v.s, tfss, tr, sq.MaxMetrics)
	return sr, maxSeriesCount, nil
}

func (v *vmStore) PutSearch(sr *storage.Search) {
	putSearch(sr)
	v.wg.Done()
}

func (v *vmStore) SearchMetricNames(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery) ([]string, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	tr := sq.GetTimeRange()
	maxMetrics := v.maxMetricsOrDefault(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		return nil, err
	}
	if len(tfss) == 0 {
		return nil, errMissingTagFilters
	}
	return v.s.SearchMetricNames(ctx, qt, tfss, tr, maxMetrics)
}

func (v *vmStore) LabelValues(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery, labelName string, maxLabelValues int) ([]string, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	tr := sq.GetTimeRange()
	maxLabelValues = capLimit(maxLabelValues, v.maxTagValues)
	maxMetrics := v.maxMetricsOrDefault(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		return nil, err
	}
	return v.s.SearchLabelValues(ctx, qt, labelName, tfss, tr, maxLabelValues, maxMetrics)
}

// FIXME: single tenant, accountID/projectID ignored.
func (v *vmStore) TagValueSuffixes(ctx context.Context, qt *querytracer.Tracer, _, _ uint32, tr storage.TimeRange, tagKey, tagValuePrefix string, delimiter byte, maxSuffixes int) ([]string, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	maxSuffixes = capLimit(maxSuffixes, v.maxTagValueSuffixes)
	suffixes, err := v.s.SearchTagValueSuffixes(ctx, qt, tr, tagKey, tagValuePrefix, delimiter, maxSuffixes)
	if err != nil {
		return nil, err
	}
	if len(suffixes) >= maxSuffixes {
		return nil, fmt.Errorf("more than %d tag value suffixes returned; narrow down the search", maxSuffixes)
	}
	return suffixes, nil
}

func (v *vmStore) LabelNames(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery, maxLabelNames int) ([]string, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	tr := sq.GetTimeRange()
	maxLabelNames = capLimit(maxLabelNames, v.maxTagKeys)
	maxMetrics := v.maxMetricsOrDefault(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		return nil, err
	}
	return v.s.SearchLabelNames(ctx, qt, tfss, tr, maxLabelNames, maxMetrics)
}

// FIXME: single tenant, accountID/projectID ignored.
func (v *vmStore) SeriesCount(ctx context.Context, _ *querytracer.Tracer, _, _ uint32) (uint64, error) {
	v.wg.Add(1)
	defer v.wg.Done()
	return v.s.GetSeriesCount(ctx)
}

func (v *vmStore) TSDBStatus(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery, focusLabel string, topN int) (*storage.TSDBStatus, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	tr := sq.GetTimeRange()
	maxMetrics := v.maxMetricsOrDefault(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		return nil, err
	}
	date := uint64(sq.MinTimestamp) / (24 * 3600 * 1000)
	return v.s.GetTSDBStatus(ctx, qt, tfss, date, focusLabel, topN, maxMetrics)
}

func (v *vmStore) DeleteSeries(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery) (int, error) {
	v.wg.Add(1)
	defer v.wg.Done()

	tr := sq.GetTimeRange()
	maxMetrics := v.maxMetricsOrDefault(sq.MaxMetrics)
	tfss, err := v.setupTfss(ctx, qt, sq, tr, maxMetrics)
	if err != nil {
		return 0, err
	}
	if len(tfss) == 0 {
		return 0, errMissingTagFilters
	}
	return v.s.DeleteSeries(ctx, qt, tfss, maxMetrics)
}

func (v *vmStore) RegisterMetricNames(context.Context, *querytracer.Tracer, []storage.MetricRow) error {
	return errors.ErrUnsupported
}

func (v *vmStore) Tenants(context.Context, *querytracer.Tracer, storage.TimeRange) ([]string, error) {
	return nil, errors.ErrUnsupported
}

// FIXME: single tenant, accountID/projectID ignored.
func (v *vmStore) GetMetricNamesUsageStats(ctx context.Context, qt *querytracer.Tracer, _ *storage.TenantToken, limit, le int, matchPattern string) (metricnamestats.StatsResult, error) {
	v.wg.Add(1)
	defer v.wg.Done()
	return v.s.GetMetricNamesStats(ctx, qt, limit, le, matchPattern), nil
}

func (v *vmStore) ResetMetricNamesUsageStats(_ context.Context, qt *querytracer.Tracer) error {
	v.wg.Add(1)
	defer v.wg.Done()
	v.s.ResetMetricNamesStats(qt)
	return nil
}

// FIXME: single tenant, accountID/projectID ignored.
func (v *vmStore) GetMetadataRecords(ctx context.Context, qt *querytracer.Tracer, _ *storage.TenantToken, limit int, metricName string) ([]*metricsmetadata.Row, error) {
	v.wg.Add(1)
	defer v.wg.Done()
	return v.s.GetMetadataRows(ctx, qt, limit, metricName), nil
}

func (v *vmStore) getMaxMetrics(searchQueryLimit int) int {
	if searchQueryLimit <= 0 {
		return v.maxUniqueTimeseriesCalculated
	}
	if v.maxUniqueTimeseries != 0 && searchQueryLimit > v.maxUniqueTimeseries {
		return v.maxUniqueTimeseries
	}
	return searchQueryLimit
}

func (v *vmStore) maxMetricsOrDefault(searchQueryLimit int) int {
	if searchQueryLimit <= 0 {
		return v.maxUniqueTimeseriesCalculated
	}
	return searchQueryLimit
}

func capLimit(requested, limit int) int {
	if requested <= 0 || requested > limit {
		return limit
	}
	return requested
}

func (v *vmStore) setupTfss(ctx context.Context, qt *querytracer.Tracer, sq *storage.SearchQuery, tr storage.TimeRange, maxMetrics int) ([]*storage.TagFilters, error) {
	tfss := make([]*storage.TagFilters, 0, len(sq.TagFilterss))
	for _, tagFilters := range sq.TagFilterss {
		tfs := storage.NewTagFilters()
		for i := range tagFilters {
			tf := &tagFilters[i]
			if string(tf.Key) == graphiteTagKey {
				if err := v.addGraphiteQuery(ctx, qt, tfs, tf, tr, maxMetrics); err != nil {
					return nil, err
				}
				continue
			}
			if err := tfs.Add(tf.Key, tf.Value, tf.IsNegative, tf.IsRegexp); err != nil {
				return nil, fmt.Errorf("cannot parse tag filter %s: %w", tf, err)
			}
		}
		tfss = append(tfss, tfs)
	}
	return tfss, nil
}

func (v *vmStore) addGraphiteQuery(ctx context.Context, qt *querytracer.Tracer, tfs *storage.TagFilters, tf *storage.TagFilter, tr storage.TimeRange, maxMetrics int) error {
	query := tf.Value
	qtChild := qt.NewChild("searching for series matching __graphite__=%q", query)
	paths, err := v.s.SearchGraphitePaths(ctx, qtChild, tr, query, maxMetrics)
	qtChild.Donef("found %d series", len(paths))
	if err != nil {
		return fmt.Errorf("error when searching for Graphite paths for query %q: %w", query, err)
	}
	if len(paths) >= maxMetrics {
		return fmt.Errorf("more than %d time series match Graphite query %q; narrow down the query", maxMetrics, query)
	}
	tfs.AddGraphiteQuery(query, paths, tf.IsNegative)
	return nil
}

var searchPool sync.Pool

func getSearch() *storage.Search {
	v := searchPool.Get()
	if v == nil {
		return &storage.Search{}
	}
	return v.(*storage.Search)
}

func putSearch(sr *storage.Search) {
	sr.MustClose()
	searchPool.Put(sr)
}

type blockIterator struct {
	sr     storage.Search
	mb     storage.MetricBlock
	wgDone func()
}

var _ vmselectapi.BlockIterator = (*blockIterator)(nil)

var blockIteratorsPool sync.Pool

func getBlockIterator() *blockIterator {
	v := blockIteratorsPool.Get()
	if v == nil {
		return &blockIterator{}
	}
	return v.(*blockIterator)
}

func (bi *blockIterator) MustClose() {
	bi.sr.MustClose()
	bi.mb.MetricName = nil
	bi.mb.Block.Reset()
	bi.wgDone()
	bi.wgDone = nil
	blockIteratorsPool.Put(bi)
}

func (bi *blockIterator) NextBlock(ctx context.Context, dst []byte) ([]byte, bool) {
	if !bi.sr.NextMetricBlock(ctx) {
		return dst, false
	}
	mb := &bi.mb
	mb.MetricName = bi.sr.MetricBlockRef.MetricName
	bi.sr.MetricBlockRef.BlockRef.MustReadBlock(&mb.Block)
	return mb.Marshal(dst[:0]), true
}

func (bi *blockIterator) Error() error {
	return bi.sr.Error()
}
