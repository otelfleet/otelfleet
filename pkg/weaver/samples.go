package weaver

import (
	"encoding/base64"
	"encoding/json"
	"math"
	"slices"
	"strconv"
	"strings"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
	commonpb "go.opentelemetry.io/proto/otlp/common/v1"
	metricspb "go.opentelemetry.io/proto/otlp/metrics/v1"
)

const maxDataPointsPerMetric = 32

type sample struct {
	Metric sampleMetric `json:"metric"`
}

type sampleMetric struct {
	Name       string            `json:"name"`
	Instrument string            `json:"instrument"`
	Unit       string            `json:"unit"`
	DataPoints []sampleDataPoint `json:"data_points"`
}

// weaver rejects number data points without value and histogram data points without count.
type sampleDataPoint struct {
	Value      *int              `json:"value,omitempty"`
	Count      *int              `json:"count,omitempty"`
	Attributes []sampleAttribute `json:"attributes"`
}

type sampleAttribute struct {
	Name  string `json:"name"`
	Value any    `json:"value"`
}

// weaver types 3 as int and 3.0 as double.
type jsonDouble float64

func (d jsonDouble) MarshalJSON() ([]byte, error) {
	f := float64(d)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return []byte("null"), nil
	}
	s := strconv.FormatFloat(f, 'g', -1, 64)
	if !strings.ContainsAny(s, ".e") {
		s += ".0"
	}
	return []byte(s), nil
}

type attributed interface {
	GetAttributes() []*commonpb.KeyValue
}

// resources[i] is the resource of samples[i].
func toSamples(req *colmetricspb.ExportMetricsServiceRequest) ([]sample, []map[string]string) {
	samples := []sample{}
	var resources []map[string]string
	for _, rm := range req.GetResourceMetrics() {
		resource := resourceAttributes(rm.GetResource().GetAttributes())
		for _, sm := range rm.GetScopeMetrics() {
			for _, m := range sm.GetMetrics() {
				s, ok := toSample(m)
				if !ok {
					continue
				}
				samples = append(samples, s)
				resources = append(resources, resource)
			}
		}
	}
	return samples, resources
}

func toSample(m *metricspb.Metric) (sample, bool) {
	zero := 0
	var instrument string
	var points []sampleDataPoint
	switch d := m.GetData().(type) {
	case *metricspb.Metric_Sum:
		instrument = "updowncounter"
		if d.Sum.GetIsMonotonic() {
			instrument = "counter"
		}
		points = dataPoints(d.Sum.GetDataPoints(), sampleDataPoint{Value: &zero})
	case *metricspb.Metric_Gauge:
		instrument = "gauge"
		points = dataPoints(d.Gauge.GetDataPoints(), sampleDataPoint{Value: &zero})
	case *metricspb.Metric_Histogram:
		instrument = "histogram"
		points = dataPoints(d.Histogram.GetDataPoints(), sampleDataPoint{Count: &zero})
	case *metricspb.Metric_ExponentialHistogram:
		instrument = "histogram"
		points = dataPoints(d.ExponentialHistogram.GetDataPoints(), sampleDataPoint{Count: &zero})
	default:
		return sample{}, false
	}
	return sample{Metric: sampleMetric{
		Name:       m.GetName(),
		Instrument: instrument,
		Unit:       m.GetUnit(),
		DataPoints: points,
	}}, true
}

func dataPoints[T attributed](dps []T, template sampleDataPoint) []sampleDataPoint {
	seen := map[string]struct{}{}
	points := []sampleDataPoint{}
	for _, dp := range dps {
		if len(points) == maxDataPointsPerMetric {
			break
		}
		attrs := sampleAttributes(dp.GetAttributes())
		key, _ := json.Marshal(attrs)
		if _, ok := seen[string(key)]; ok {
			continue
		}
		seen[string(key)] = struct{}{}
		p := template
		p.Attributes = attrs
		points = append(points, p)
	}
	return points
}

func sampleAttributes(kvs []*commonpb.KeyValue) []sampleAttribute {
	attrs := make([]sampleAttribute, 0, len(kvs))
	for _, kv := range kvs {
		attrs = append(attrs, sampleAttribute{Name: kv.GetKey(), Value: attributeValue(kv.GetValue())})
	}
	slices.SortFunc(attrs, func(a, b sampleAttribute) int { return strings.Compare(a.Name, b.Name) })
	return attrs
}

func attributeValue(v *commonpb.AnyValue) any {
	switch v := v.GetValue().(type) {
	case *commonpb.AnyValue_StringValue:
		return v.StringValue
	case *commonpb.AnyValue_BoolValue:
		return v.BoolValue
	case *commonpb.AnyValue_IntValue:
		return v.IntValue
	case *commonpb.AnyValue_DoubleValue:
		return jsonDouble(v.DoubleValue)
	case *commonpb.AnyValue_BytesValue:
		return base64.StdEncoding.EncodeToString(v.BytesValue)
	case *commonpb.AnyValue_ArrayValue:
		values := make([]any, 0, len(v.ArrayValue.GetValues()))
		for _, e := range v.ArrayValue.GetValues() {
			values = append(values, attributeValue(e))
		}
		return values
	case *commonpb.AnyValue_KvlistValue:
		values := make(map[string]any, len(v.KvlistValue.GetValues()))
		for _, kv := range v.KvlistValue.GetValues() {
			values[kv.GetKey()] = attributeValue(kv.GetValue())
		}
		return values
	default:
		return nil
	}
}

func resourceAttributes(kvs []*commonpb.KeyValue) map[string]string {
	attrs := make(map[string]string, len(kvs))
	for _, kv := range kvs {
		v := attributeValue(kv.GetValue())
		if s, ok := v.(string); ok {
			attrs[kv.GetKey()] = s
			continue
		}
		b, _ := json.Marshal(v)
		attrs[kv.GetKey()] = string(b)
	}
	return attrs
}
