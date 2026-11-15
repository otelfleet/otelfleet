package plugin

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
)

const (
	defaultQueryLimit = 1000
	maxQueryLimit     = 10000
)

// boundQueryLimit guarantees /select/logsql/query never reaches the plugin
// without a limit in [1, maxQueryLimit]. Query args and form body are merged
// into a single form-encoded POST body, so the plugin sees exactly one limit.
func boundQueryLimit(r *http.Request) error {
	if err := r.ParseForm(); err != nil {
		return err
	}
	limit, err := boundedLimit(r.Form.Get("limit"))
	if err != nil {
		return err
	}
	r.Form.Set("limit", strconv.Itoa(limit))
	setFormBody(r, r.Form.Encode())
	return nil
}

func boundedLimit(v string) (int, error) {
	if v == "" {
		return defaultQueryLimit, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("invalid limit %q", v)
	}
	switch {
	case n == 0:
		return defaultQueryLimit, nil
	case n > maxQueryLimit:
		return maxQueryLimit, nil
	default:
		return n, nil
	}
}

func setFormBody(r *http.Request, body string) {
	r.Method = http.MethodPost
	r.URL.RawQuery = ""
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	r.Body = io.NopCloser(strings.NewReader(body))
	r.ContentLength = int64(len(body))
}
