// Package weaver checks OTLP telemetry against a semantic convention registry.
package weaver

import (
	"context"

	colmetricspb "go.opentelemetry.io/proto/otlp/collector/metrics/v1"
)

// CheckMetrics reports every finding for a request before it returns.
type Checker interface {
	CheckMetrics(ctx context.Context, req *colmetricspb.ExportMetricsServiceRequest) error
	Close(ctx context.Context) error
}

type Level string

const (
	LevelViolation   Level = "violation"
	LevelImprovement Level = "improvement"
	LevelInformation Level = "information"
)

const (
	SampleTypeMetric    = "metric"
	SampleTypeDataPoint = "data_point"
	SampleTypeAttribute = "attribute"
)

// Context values that are not JSON strings hold their JSON encoding.
type Finding struct {
	Resource   map[string]string
	SampleType string
	SignalType string
	SignalName string
	ID         string
	Level      Level
	Message    string
	Context    map[string]string
	Count      int
}
