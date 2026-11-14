package storage

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect/netstorage"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect/prometheus"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect/promql"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmstorage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/protoparser/opentelemetry/stream"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/querytracer"
	"github.com/gorilla/mux"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
)

const prometheusBasePath = "/prometheus"

type promQueryFunc func(qt *querytracer.Tracer, startTime time.Time, w http.ResponseWriter, r *http.Request) error

func (s *StorageService) Appender() tsdb.Appender {
	return s.tsdb
}

// TODO: bridge VM logger to slog.
func (s *StorageService) openTSDB() error {
	logger.InitNoLogFlags()
	db, err := tsdb.Open(tsdb.Options{
		Path:      s.cfg.TSDB.Path,
		Retention: s.cfg.TSDB.Retention,
	})
	if err != nil {
		return err
	}
	s.tsdb = db
	bindQueryLayer(s.tsdb)
	netstorage.InitTmpBlocksDir(filepath.Join(s.cfg.TSDB.Path, "tmp"))
	promql.InitRollupResultCache("")
	stream.InitDecodeOptions()
	return nil
}

func (s *StorageService) closeTSDB() error {
	promql.StopRollupResultCache()
	return s.tsdb.Close()
}

// bindQueryLayer points VM's query layer at q through app/vmstorage package
// variables, so only one Querier may be bound per process.
//
// FIXME: single tenant, accountID/projectID always 0.
func bindQueryLayer(q tsdb.Querier) {
	vmstorage.VMSelectAPI = q
	vmstorage.GetSearch = q.GetSearch
	vmstorage.PutSearch = q.PutSearch
}

func (s *StorageService) configurePrometheusHTTP(reg otelfleet_svc.HTTPRegistrar) {
	for route, fn := range map[string]promQueryFunc{
		"/api/v1/query":               prometheus.QueryHandler,
		"/api/v1/query_range":         prometheus.QueryRangeHandler,
		"/api/v1/series":              prometheus.SeriesHandler,
		"/api/v1/labels":              prometheus.LabelsHandler,
		"/api/v1/label/{name}/values": labelValuesHandler,
		"/api/v1/metadata":            prometheus.MetadataHandler,
		"/api/v1/status/tsdb":         prometheus.TSDBStatusHandler,
		"/api/v1/export":              exportHandler,
	} {
		reg.Handle(prometheusBasePath+route, promHandler(fn))
	}
	reg.HandleFunc(prometheusBasePath+"/-/healthy", healthyHandler)
	reg.HandleFunc(prometheusBasePath+"/api/v1/status/buildinfo", buildInfoHandler)
}

func healthyHandler(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

type buildInfoBody struct {
	Status string            `json:"status"`
	Data   map[string]string `json:"data"`
}

// codemirror-promql enables features based on the reported Prometheus version.
func buildInfoHandler(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(buildInfoBody{
		Status: "success",
		Data:   map[string]string{"version": "2.53.0"},
	})
}

func labelValuesHandler(qt *querytracer.Tracer, startTime time.Time, w http.ResponseWriter, r *http.Request) error {
	return prometheus.LabelValuesHandler(qt, startTime, mux.Vars(r)["name"], w, r)
}

func exportHandler(_ *querytracer.Tracer, startTime time.Time, w http.ResponseWriter, r *http.Request) error {
	return prometheus.ExportHandler(startTime, w, r)
}

func promHandler(fn promQueryFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := fn(nil, time.Now(), w, r); err != nil {
			writePromError(w, err)
		}
	}
}

type promErrorBody struct {
	Status    string `json:"status"`
	ErrorType string `json:"errorType"`
	Error     string `json:"error"`
}

func writePromError(w http.ResponseWriter, err error) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusUnprocessableEntity)
	_ = json.NewEncoder(w).Encode(promErrorBody{
		Status:    "error",
		ErrorType: "422",
		Error:     err.Error(),
	})
}
