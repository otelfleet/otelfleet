// Command plugin_metrics runs VictoriaMetrics single-node storage
// as an otelfleet plugin. It is a quick start, not for production.
package main

import (
	"net/http"
	"time"

	"github.com/VictoriaMetrics/VictoriaMetrics/app/vminsert"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmselect/promql"
	"github.com/VictoriaMetrics/VictoriaMetrics/app/vmstorage"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/buildinfo"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/cgroup"
	"github.com/VictoriaMetrics/VictoriaMetrics/lib/logger"

	pluginv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/plugin/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/plugin/serve"
)

const maxQueueDuration = 10 * time.Second

// flagTable is the only input surface; every other flag keeps its upstream default.
var flagTable = []serve.Flag{
	{Name: "storageDataPath", Value: serve.DataPath},
	{Name: "retentionPeriod", Value: serve.Retention},
	{Name: "loggerFormat", Value: serve.Constant("json")},
	{Name: "loggerOutput", Value: serve.Constant("stderr")},
	{Name: "memory.allowedPercent", Value: serve.Constant("20")},
	{Name: "dedup.minScrapeInterval", Value: serve.Constant("1ms")},
	{Name: "search.latencyOffset", Value: serve.Constant("0s")},
}

// maxConcurrentRequests matches upstream app/victoria-metrics.
func maxConcurrentRequests() int {
	return min(cgroup.AvailableCPUs()*2, 16)
}

type vmPlugin struct{}

func (vmPlugin) Start(req *pluginv1alpha1.StartRequest) (http.Handler, string, error) {
	if err := serve.ApplyFlags(req, flagTable); err != nil {
		return nil, "", err
	}
	logger.Init()
	vmstorage.Init(maxConcurrentRequests(), maxQueueDuration, promql.ResetRollupResultCacheIfNeeded)
	vmselect.Init(maxConcurrentRequests(), maxQueueDuration)
	vminsert.Init()
	return http.HandlerFunc(requestHandler), buildinfo.Version, nil
}

func (vmPlugin) Stop() error {
	vminsert.Stop()
	vmstorage.Stop()
	vmselect.Stop()
	return nil
}

func requestHandler(w http.ResponseWriter, r *http.Request) {
	for _, handle := range []func(http.ResponseWriter, *http.Request) bool{
		vminsert.RequestHandler,
		vmselect.RequestHandler,
		vmstorage.RequestHandler,
	} {
		if handle(w, r) {
			return
		}
	}
	http.NotFound(w, r)
}

func main() {
	serve.Serve(vmPlugin{})
}
