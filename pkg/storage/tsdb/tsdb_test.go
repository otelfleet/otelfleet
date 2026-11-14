package tsdb_test

import (
	"context"
	"flag"
	"os"
	"testing"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/prompb"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	db  tsdb.DB
	now = time.Now()
)

func TestMain(m *testing.M) {
	flag.Parse()
	dir, err := os.MkdirTemp("", "tsdb-test")
	if err != nil {
		panic(err)
	}
	db, err = tsdb.Open(tsdb.Options{Path: dir, Retention: 24 * time.Hour})
	if err != nil {
		panic(err)
	}
	code := m.Run()
	_ = db.Close()
	_ = os.RemoveAll(dir)
	os.Exit(code)
}

func row(ts time.Time, value float64, labels ...prompb.Label) storage.MetricRow {
	return storage.MetricRow{
		MetricNameRaw: storage.MarshalMetricNameRaw(nil, labels),
		Timestamp:     ts.UnixMilli(),
		Value:         value,
	}
}

func lbl(name, value string) prompb.Label {
	return prompb.Label{Name: name, Value: value}
}

func filter(key, value string, regexp bool) storage.TagFilter {
	return storage.TagFilter{Key: []byte(key), Value: []byte(value), IsRegexp: regexp}
}

func searchQuery(filters ...storage.TagFilter) *storage.SearchQuery {
	return storage.NewSearchQuery(
		now.Add(-time.Hour).UnixMilli(),
		now.Add(time.Hour).UnixMilli(),
		[][]storage.TagFilter{filters},
		0,
	)
}

func writeFixtures(t *testing.T) {
	t.Helper()
	require.NoError(t, db.WriteRows([]storage.MetricRow{
		row(now, 1, lbl("__name__", "cpu_usage"), lbl("host", "a"), lbl("region", "us")),
		row(now, 2, lbl("__name__", "cpu_usage"), lbl("host", "b"), lbl("region", "eu")),
		row(now, 3, lbl("__name__", "mem_used"), lbl("host", "a")),
	}))
	db.DebugFlush()
}

func metricNames(t *testing.T, raw []string) []string {
	t.Helper()
	names := make([]string, 0, len(raw))
	for _, r := range raw {
		var mn storage.MetricName
		require.NoError(t, mn.UnmarshalString(r))
		names = append(names, mn.String())
	}
	return names
}

func TestQuerier(t *testing.T) {
	writeFixtures(t)
	ctx := context.Background()

	t.Run("search metric names", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sq   *storage.SearchQuery
			want []string
		}{
			{
				name: "by metric name",
				sq:   searchQuery(filter("", "cpu_usage", false)),
				want: []string{`cpu_usage{host="a",region="us"}`, `cpu_usage{host="b",region="eu"}`},
			},
			{
				name: "by label",
				sq:   searchQuery(filter("host", "a", false)),
				want: []string{`cpu_usage{host="a",region="us"}`, `mem_used{host="a"}`},
			},
			{
				name: "by regexp",
				sq:   searchQuery(filter("", "mem_.*", true)),
				want: []string{`mem_used{host="a"}`},
			},
			{
				name: "no match",
				sq:   searchQuery(filter("", "missing", false)),
				want: []string{},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				raw, err := db.SearchMetricNames(ctx, nil, tc.sq)
				require.NoError(t, err)
				assert.ElementsMatch(t, tc.want, metricNames(t, raw))
			})
		}
	})

	t.Run("label names", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			sq   *storage.SearchQuery
			want []string
		}{
			{
				name: "all",
				sq:   searchQuery(filter("", ".+", true)),
				want: []string{"__name__", "host", "region"},
			},
			{
				name: "mem_used",
				sq:   searchQuery(filter("", "mem_used", false)),
				want: []string{"__name__", "host"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				names, err := db.LabelNames(ctx, nil, tc.sq, 0)
				require.NoError(t, err)
				assert.ElementsMatch(t, tc.want, names)
			})
		}
	})

	t.Run("label values", func(t *testing.T) {
		for _, tc := range []struct {
			name  string
			sq    *storage.SearchQuery
			label string
			want  []string
		}{
			{
				name:  "host across metrics",
				sq:    searchQuery(filter("", ".+", true)),
				label: "host",
				want:  []string{"a", "b"},
			},
			{
				name:  "region for cpu_usage",
				sq:    searchQuery(filter("", "cpu_usage", false)),
				label: "region",
				want:  []string{"us", "eu"},
			},
			{
				name:  "metric names",
				sq:    searchQuery(filter("host", "a", false)),
				label: "__name__",
				want:  []string{"cpu_usage", "mem_used"},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				values, err := db.LabelValues(ctx, nil, tc.sq, tc.label, 0)
				require.NoError(t, err)
				assert.ElementsMatch(t, tc.want, values)
			})
		}
	})
}
