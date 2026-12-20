package weaver

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
)

type reportSample struct {
	Metric *reportMetric `json:"metric"`
}

type reportMetric struct {
	Result     liveCheckResult `json:"live_check_result"`
	DataPoints []struct {
		Result     liveCheckResult `json:"live_check_result"`
		Attributes []struct {
			Result liveCheckResult `json:"live_check_result"`
		} `json:"attributes"`
	} `json:"data_points"`
}

type liveCheckResult struct {
	AllAdvice []advice `json:"all_advice"`
}

type advice struct {
	ID         string                     `json:"id"`
	Level      Level                      `json:"level"`
	Message    string                     `json:"message"`
	Context    map[string]json.RawMessage `json:"context"`
	SignalType string                     `json:"signal_type"`
	SignalName string                     `json:"signal_name"`
}

// resources[i] is the resource of the i-th report line.
func parseReport(r io.Reader, resources []map[string]string) ([]Finding, error) {
	set := findingSet{index: map[string]int{}}
	br := bufio.NewReader(r)
	n := 0
	for {
		line, err := br.ReadBytes('\n')
		if trimmed := bytes.TrimSpace(line); len(trimmed) > 0 && trimmed[0] == '{' {
			if n >= len(resources) {
				return nil, fmt.Errorf("weaver reported more than %d samples", len(resources))
			}
			var s reportSample
			if err := json.Unmarshal(trimmed, &s); err != nil {
				return nil, fmt.Errorf("decoding report line %d: %w", n+1, err)
			}
			set.addSample(resources[n], s)
			n++
		}
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
	}
	if n != len(resources) {
		return nil, fmt.Errorf("weaver reported %d of %d samples", n, len(resources))
	}
	return set.findings, nil
}

type findingSet struct {
	findings []Finding
	index    map[string]int
}

func (s *findingSet) addSample(resource map[string]string, rs reportSample) {
	if rs.Metric == nil {
		return
	}
	s.addAll(resource, SampleTypeMetric, rs.Metric.Result)
	for _, dp := range rs.Metric.DataPoints {
		s.addAll(resource, SampleTypeDataPoint, dp.Result)
		for _, attr := range dp.Attributes {
			s.addAll(resource, SampleTypeAttribute, attr.Result)
		}
	}
}

func (s *findingSet) addAll(resource map[string]string, sampleType string, r liveCheckResult) {
	for _, a := range r.AllAdvice {
		s.add(Finding{
			Resource:   resource,
			SampleType: sampleType,
			SignalType: a.SignalType,
			SignalName: a.SignalName,
			ID:         a.ID,
			Level:      a.Level,
			Message:    a.Message,
			Context:    contextStrings(a.Context),
			Count:      1,
		})
	}
}

func (s *findingSet) add(f Finding) {
	key, _ := json.Marshal([]any{f.Resource, f.SampleType, f.SignalName, f.ID, f.Context})
	if i, ok := s.index[string(key)]; ok {
		s.findings[i].Count++
		return
	}
	s.index[string(key)] = len(s.findings)
	s.findings = append(s.findings, f)
}

func contextStrings(raw map[string]json.RawMessage) map[string]string {
	ctx := make(map[string]string, len(raw))
	for k, v := range raw {
		var s string
		if len(v) > 0 && v[0] == '"' && json.Unmarshal(v, &s) == nil {
			ctx[k] = s
			continue
		}
		ctx[k] = string(v)
	}
	return ctx
}
