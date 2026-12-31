package weaver

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// testdata/report.jsonl is weaver's live-check of testdata/report.input.json against testdata/registry.
func TestParseReportGolden(t *testing.T) {
	t.Parallel()
	f, err := os.Open("testdata/report.jsonl")
	require.NoError(t, err)
	defer f.Close()

	foo := map[string]string{"service.name": "foo"}
	bar := map[string]string{"service.name": "bar"}
	findings, err := parseReport(f, []map[string]string{foo, foo, bar})
	require.NoError(t, err)

	assert.ElementsMatch(t, []Finding{
		{
			Resource:   foo,
			SampleType: SampleTypeMetric,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "unexpected_instrument",
			Level:      LevelViolation,
			Message:    "Instrument should be 'counter', but found 'gauge'.",
			Context:    map[string]string{"expected": "counter", "instrument": "gauge"},
			Count:      1,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeMetric,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "unit_mismatch",
			Level:      LevelViolation,
			Message:    "Unit should be '{request}', but found 's'.",
			Context:    map[string]string{"expected": "{request}", "unit": "s"},
			Count:      1,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeDataPoint,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "required_attribute_not_present",
			Level:      LevelViolation,
			Message:    "Required attribute 'foo.kind' is not present.",
			Context:    map[string]string{"attribute_key": "foo.kind"},
			Count:      1,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeDataPoint,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "recommended_attribute_not_present",
			Level:      LevelImprovement,
			Message:    "Recommended attribute 'foo.size' is not present.",
			Context:    map[string]string{"attribute_key": "foo.size"},
			Count:      2,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeAttribute,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "missing_attribute",
			Level:      LevelViolation,
			Message:    "Attribute 'baz' does not exist in the registry.",
			Context:    map[string]string{"attribute_key": "baz"},
			Count:      2,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeAttribute,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "missing_namespace",
			Level:      LevelImprovement,
			Message:    "Attribute key 'baz' must include a namespace (e.g. '{namespace}.{attribute_key}')",
			Context:    map[string]string{"attribute_key": "baz"},
			Count:      2,
		},
		{
			Resource:   foo,
			SampleType: SampleTypeAttribute,
			SignalType: "metric",
			SignalName: "foo.requests",
			ID:         "undefined_enum_variant",
			Level:      LevelInformation,
			Message:    "Enum attribute 'foo.size' has value '7' which is not documented.",
			Context:    map[string]string{"attribute_key": "foo.size", "attribute_value": "7"},
			Count:      1,
		},
		{
			Resource:   bar,
			SampleType: SampleTypeMetric,
			SignalType: "metric",
			SignalName: "bar",
			ID:         "missing_metric",
			Level:      LevelViolation,
			Message:    "Metric does not exist in the registry.",
			Context:    map[string]string{},
			Count:      1,
		},
	}, findings)
}

func TestParseReportErrors(t *testing.T) {
	t.Parallel()
	line := `{"metric":{"live_check_result":{"all_advice":[]},"data_points":[]}}`
	for _, tc := range []struct {
		name      string
		input     string
		resources int
	}{
		{
			name:      "more lines than samples",
			input:     line + "\n" + line + "\nnull\n",
			resources: 1,
		},
		{
			name:      "fewer lines than samples",
			input:     line + "\nnull\n",
			resources: 2,
		},
		{
			name:      "truncated line",
			input:     `{"metric":{"live_check`,
			resources: 1,
		},
	} {
		_, err := parseReport(strings.NewReader(tc.input), make([]map[string]string, tc.resources))
		assert.Error(t, err, tc.name)
	}
}
