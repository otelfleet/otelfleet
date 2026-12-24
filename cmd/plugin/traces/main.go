// Command plugin_traces runs VictoriaTraces single-node storage as an otelfleet plugin.
package main

import (
	"net/http"

	"github.com/VictoriaMetrics/VictoriaMetrics/lib/buildinfo"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"
	"github.com/VictoriaMetrics/VictoriaTraces/app/vtinsert"
	"github.com/VictoriaMetrics/VictoriaTraces/app/vtinsert/insertutil"
	"github.com/VictoriaMetrics/VictoriaTraces/app/vtselect"
	"github.com/VictoriaMetrics/VictoriaTraces/app/vtstorage"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/plugin/serve"
)

// flagTable is the only input surface; every other flag keeps its upstream default.
var flagTable = []serve.Flag{
	{Name: "storageDataPath", Value: serve.DataPath},
	{Name: "retentionPeriod", Value: serve.Retention},
	{Name: "loggerFormat", Value: serve.Constant("json")},
	{Name: "loggerOutput", Value: serve.Constant("stderr")},
	{Name: "memory.allowedPercent", Value: serve.Constant("20")},
}

type vtPlugin struct{}

func (vtPlugin) Start(req *pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	if err := serve.ApplyFlags(req, flagTable); err != nil {
		return nil, "", err
	}
	logger.Init()
	vtstorage.Init()
	vtselect.Init()
	insertutil.SetLogRowsStorage(&vtstorage.Storage{})
	vtinsert.Init()
	return http.HandlerFunc(requestHandler), buildinfo.Version, nil
}

// Stop drains the trace ID index worker in vtinsert before closing storage.
func (vtPlugin) Stop() error {
	vtinsert.Stop()
	vtselect.Stop()
	vtstorage.Stop()
	return nil
}

func requestHandler(w http.ResponseWriter, r *http.Request) {
	for _, handle := range []func(http.ResponseWriter, *http.Request) bool{
		vtinsert.RequestHandler,
		vtselect.RequestHandler,
		vtstorage.RequestHandler,
	} {
		if handle(w, r) {
			return
		}
	}
	http.NotFound(w, r)
}

func main() {
	serve.Serve(vtPlugin{})
}
