// Command plugin_logs runs VictoriaLogs single-node storage as an otelfleet plugin.
package main

import (
	"net/http"

	"github.com/VictoriaMetrics/VictoriaLogs/app/vlinsert"
	"github.com/VictoriaMetrics/VictoriaLogs/app/vlinsert/insertutil"
	"github.com/VictoriaMetrics/VictoriaLogs/app/vlselect"
	"github.com/VictoriaMetrics/VictoriaLogs/app/vlstorage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/buildinfo"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"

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

type vlPlugin struct{}

func (vlPlugin) Start(req *pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	if err := serve.ApplyFlags(req, flagTable); err != nil {
		return nil, "", err
	}
	logger.Init()
	vlstorage.Init()
	vlselect.Init()
	insertutil.SetLogRowsStorage(&vlstorage.Storage{})
	vlinsert.Init()
	return http.HandlerFunc(requestHandler), buildinfo.Version, nil
}

func (vlPlugin) Stop() error {
	vlinsert.Stop()
	vlselect.Stop()
	vlstorage.Stop()
	return nil
}

func requestHandler(w http.ResponseWriter, r *http.Request) {
	for _, handle := range []func(http.ResponseWriter, *http.Request) bool{
		vlinsert.RequestHandler,
		vlselect.RequestHandler,
		vlstorage.RequestHandler,
	} {
		if handle(w, r) {
			return
		}
	}
	http.NotFound(w, r)
}

func main() {
	serve.Serve(vlPlugin{})
}
