package otlp

import (
	"bytes"
	"errors"
	"fmt"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/prompb"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/protoparser/opentelemetry/stream"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage/metricsmetadata"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

var errWrite = errors.New("write metrics")

type metricSink struct {
	appender tsdb.Appender
}

// ingest parses an OTLP metrics body, compressed per encoding, and writes it
// to the appender. Write failures wrap errWrite.
func (s *metricSink) ingest(body []byte, encoding string) error {
	return stream.ParseStream(bytes.NewReader(body), encoding, nil, s.writeTimeSeries)
}

func (s *metricSink) writeTimeSeries(tss []prompb.TimeSeries, mms []prompb.MetricMetadata) error {
	if err := s.appender.WriteRows(metricRows(tss)); err != nil {
		return fmt.Errorf("%w: %w", errWrite, err)
	}
	if len(mms) == 0 {
		return nil
	}
	if err := s.appender.WriteMetadata(metadataRows(mms)); err != nil {
		return fmt.Errorf("%w: %w", errWrite, err)
	}
	return nil
}

func metricRows(tss []prompb.TimeSeries) []storage.MetricRow {
	var rows []storage.MetricRow
	for i := range tss {
		name := storage.MarshalMetricNameRaw(nil, tss[i].Labels)
		for _, sample := range tss[i].Samples {
			rows = append(rows, storage.MetricRow{
				MetricNameRaw: name,
				Timestamp:     sample.Timestamp,
				Value:         sample.Value,
			})
		}
	}
	return rows
}

func metadataRows(mms []prompb.MetricMetadata) []metricsmetadata.Row {
	rows := make([]metricsmetadata.Row, 0, len(mms))
	for _, mm := range mms {
		rows = append(rows, metricsmetadata.Row{
			MetricFamilyName: []byte(mm.MetricFamilyName),
			Help:             []byte(mm.Help),
			Unit:             []byte(mm.Unit),
			Type:             mm.Type,
		})
	}
	return rows
}

func ingestStatus(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, errWrite):
		return status.Error(codes.Unavailable, err.Error())
	default:
		return status.Error(codes.InvalidArgument, err.Error())
	}
}
