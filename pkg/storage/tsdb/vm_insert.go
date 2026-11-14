package tsdb

import (
	"errors"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/storage/metricsmetadata"
)

const precisionBits = uint8(64)

var errReadOnly = errors.New("the storage is in read-only mode")

func (v *vmStore) WriteRows(rows []storage.MetricRow) error {
	v.wg.Add(1)
	defer v.wg.Done()

	if v.s.IsReadOnly() {
		return errReadOnly
	}
	v.resetCacheIfNeeded(rows)
	v.s.AddRows(rows, precisionBits)
	return nil
}

func (v *vmStore) WriteMetadata(rows []metricsmetadata.Row) error {
	v.wg.Add(1)
	defer v.wg.Done()

	if v.s.IsReadOnly() {
		return errReadOnly
	}
	v.s.AddMetadataRows(rows)
	return nil
}

func (v *vmStore) IsReadOnly() bool {
	v.wg.Add(1)
	defer v.wg.Done()
	return v.s.IsReadOnly()
}
