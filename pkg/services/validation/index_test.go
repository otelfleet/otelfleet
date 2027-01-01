package validation

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/otelfleet/otelfleet/pkg/weaver"
)

var (
	t0  = time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	foo = Source{ServiceName: "foo"}
	bar = Source{ServiceName: "bar"}
)

func TestIndex(t *testing.T) {
	t.Parallel()
	t.Run("dedup ignores attribute values", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		x.upsert(foo, undefinedEnumVariant("foo", "a", "7"), OriginWeaver, t0)
		x.upsert(foo, undefinedEnumVariant("foo", "a", "8"), OriginWeaver, t0.Add(time.Second))

		got := x.list(filter{})
		require.Len(t, got, 1)
		assert.Equal(t, uint64(2), got[0].Count)
		assert.Equal(t, "8", got[0].Finding.Context["attribute_value"])
		assert.Contains(t, got[0].Finding.Message, "'8'")
		assert.Equal(t, t0, got[0].FirstSeen)
		assert.Equal(t, t0.Add(time.Second), got[0].LastSeen)
	})

	t.Run("count accumulates finding counts", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		f := unitMismatch("foo", "a")
		f.Count = 3
		x.upsert(foo, f, OriginWeaver, t0)
		x.upsert(foo, f, OriginWeaver, t0)
		assert.Equal(t, uint64(6), x.list(filter{})[0].Count)
	})

	t.Run("sources are kept apart", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0)
		x.upsert(bar, unitMismatch("bar", "a"), OriginWeaver, t0)
		assert.Len(t, x.list(filter{}), 2)
	})

	t.Run("resolve after and resolved ttl", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0)

		x.sweep(t0.Add(3*sampleInterval - time.Nanosecond))
		assert.Len(t, x.list(filter{}), 1)

		x.sweep(t0.Add(3 * sampleInterval))
		assert.Empty(t, x.list(filter{}))
		got := x.list(filter{includeResolved: true})
		require.Len(t, got, 1)
		assert.True(t, got[0].Resolved)

		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0.Add(time.Hour))
		assert.Len(t, x.list(filter{}), 1)

		x.sweep(t0.Add(time.Hour + resolvedTTL - time.Nanosecond))
		assert.Len(t, x.list(filter{includeResolved: true}), 1)
		x.sweep(t0.Add(time.Hour + resolvedTTL))
		assert.Empty(t, x.list(filter{includeResolved: true}))
	})

	t.Run("eviction drops oldest last seen at cap", func(t *testing.T) {
		x := newIndex(2, 3*sampleInterval, resolvedTTL)
		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0)
		x.upsert(foo, unitMismatch("foo", "b"), OriginWeaver, t0.Add(time.Second))
		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0.Add(2*time.Second))
		x.upsert(foo, unitMismatch("foo", "c"), OriginWeaver, t0.Add(3*time.Second))

		var metrics []string
		for _, e := range x.list(filter{}) {
			metrics = append(metrics, e.Finding.SignalName)
		}
		assert.ElementsMatch(t, []string{"a", "c"}, metrics)
	})

	t.Run("list sorts by level then last seen desc", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		x.upsert(foo, undefinedEnumVariant("foo", "a", "7"), OriginWeaver, t0.Add(3*time.Second))
		x.upsert(foo, unitMismatch("foo", "a"), OriginWeaver, t0)
		x.upsert(foo, unitMismatch("foo", "b"), OriginWeaver, t0.Add(time.Second))

		var got []string
		for _, e := range x.list(filter{}) {
			got = append(got, e.Finding.SignalName+"/"+string(e.Finding.Level))
		}
		assert.Equal(t, []string{
			"b/" + string(weaver.LevelViolation),
			"a/" + string(weaver.LevelViolation),
			"a/" + string(weaver.LevelInformation),
		}, got)
	})

	t.Run("filter", func(t *testing.T) {
		x := newIndex(10, 3*sampleInterval, resolvedTTL)
		inst := Source{ServiceName: "foo", ServiceInstanceID: "1"}
		x.upsert(inst, unitMismatch("foo", "a"), OriginWeaver, t0)
		x.upsert(bar, undefinedEnumVariant("bar", "b", "7"), OriginWeaver, t0)

		for _, tc := range []struct {
			name   string
			filter filter
			want   []string
		}{
			{name: "all", filter: filter{}, want: []string{"a", "b"}},
			{name: "level", filter: filter{levels: []string{"information"}}, want: []string{"b"}},
			{name: "instance", filter: filter{serviceInstanceID: "1"}, want: []string{"a"}},
			{name: "signal", filter: filter{signalName: "b"}, want: []string{"b"}},
		} {
			var got []string
			for _, e := range x.list(tc.filter) {
				got = append(got, e.Finding.SignalName)
			}
			assert.ElementsMatch(t, tc.want, got, tc.name)
		}
	})
}

func TestTrackerEviction(t *testing.T) {
	t.Parallel()
	tr := newTracker(sampleInterval, absentAfter, 2)
	tr.observe(foo, []string{"a"}, t0)
	tr.observe(bar, []string{"a"}, t0.Add(time.Second))
	tr.observe(foo, []string{"b"}, t0.Add(2*time.Second))

	assert.Equal(t, 2, tr.metrics)
	assert.Nil(t, tr.metricLocked(sourceMetric{Source: foo, Metric: "a"}))
	assert.NotNil(t, tr.metricLocked(sourceMetric{Source: bar, Metric: "a"}))
	assert.NotNil(t, tr.metricLocked(sourceMetric{Source: foo, Metric: "b"}))
}
