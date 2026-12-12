package plugin

import (
	"encoding/json"
	"net/http"
	"net/http/httputil"
	"strings"

	"github.com/otelfleet/otelfleet/pkg/plugin"
)

// requestFilter rewrites a request before it is proxied. An error rejects it with 400.
type requestFilter func(*http.Request) error

type spec struct {
	healthyPath string
	ingestPath  string
	stripPrefix string
	proxied     []string
	filtered    map[string]requestFilter
	local       map[string]http.HandlerFunc
}

var specs = map[plugin.Kind]spec{
	plugin.KindMetrics: {
		healthyPath: "/prometheus/-/healthy",
		ingestPath:  "/opentelemetry/v1/metrics",
		proxied: []string{
			"/prometheus/api/v1/query",
			"/prometheus/api/v1/query_range",
			"/prometheus/api/v1/series",
			"/prometheus/api/v1/labels",
			"/prometheus/api/v1/label/{name}/values",
			"/prometheus/api/v1/metadata",
			"/prometheus/api/v1/status/tsdb",
			"/prometheus/api/v1/export",
		},
		local: map[string]http.HandlerFunc{
			"/prometheus/api/v1/status/buildinfo": buildInfoHandler,
		},
	},
	plugin.KindLogs: {
		healthyPath: "/victorialogs/-/healthy",
		ingestPath:  "/insert/opentelemetry/v1/logs",
		stripPrefix: "/victorialogs",
		proxied: []string{
			"/victorialogs/select/logsql/stats_query_range",
			"/victorialogs/select/logsql/field_names",
			"/victorialogs/select/logsql/field_values",
		},
		filtered: map[string]requestFilter{
			"/victorialogs/select/logsql/query": boundQueryLimit,
		},
	},
	plugin.KindTraces: {
		healthyPath: "/victoriatraces/-/healthy",
		ingestPath:  "/insert/opentelemetry/v1/traces",
		stripPrefix: "/victoriatraces",
		proxied: []string{
			"/victoriatraces/select/tempo/api/search",
			"/victoriatraces/select/tempo/api/v2/traces/{traceID}",
			"/victoriatraces/select/tempo/api/v2/search/tags",
			"/victoriatraces/select/tempo/api/v2/search/tag/{tag}/values",
		},
	},
}

// rewrite strips after SetURL, which derives the out path from the inbound request.
func (sp spec) rewrite(pr *httputil.ProxyRequest) {
	pr.SetURL(pluginURL)
	pr.Out.URL.Path = strings.TrimPrefix(pr.Out.URL.Path, sp.stripPrefix)
	pr.Out.URL.RawPath = strings.TrimPrefix(pr.Out.URL.RawPath, sp.stripPrefix)
	// FIXME: we don't handle ProjectID or AccountID yet.
	pr.Out.Header.Del("AccountID")
	pr.Out.Header.Del("ProjectID")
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
