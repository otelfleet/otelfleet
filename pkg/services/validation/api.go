package validation

import (
	"context"

	"connectrpc.com/connect"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/validation/v1alpha1/v1alpha1connect"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/weaver/registry"
)

var _ v1alpha1connect.ValidationServiceHandler = (*Service)(nil)

func (s *Service) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	if !s.enabled() {
		return
	}
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{})
	v1alpha1connect.RegisterValidationServiceHandler(reg.Router(), s, reg.ConnectOptions()...)
}

func (s *Service) GetStatus(context.Context, *connect.Request[v1alpha1.GetStatusRequest]) (*connect.Response[v1alpha1.GetStatusResponse], error) {
	st := &v1alpha1.ValidationStatus{
		State:                v1alpha1.CheckerState_CHECKER_STATE_STARTING,
		Registry:             registry.Builtin,
		ObserveDropped:       s.observeDropped.Load(),
		CheckSkipped:         s.checkSkipped.Load(),
		CheckFailed:          s.checkFailed.Load(),
		FindingsUnattributed: s.findingsUnattributed.Load(),
	}
	s.statusMu.Lock()
	if s.checker != nil {
		st.State = v1alpha1.CheckerState_CHECKER_STATE_RUNNING
	}
	st.WeaverVersion = s.version
	st.LastError = s.lastError
	if !s.lastChecked.IsZero() {
		st.LastChecked = timestamppb.New(s.lastChecked)
	}
	s.statusMu.Unlock()
	return connect.NewResponse(&v1alpha1.GetStatusResponse{Status: st}), nil
}

func (s *Service) ListFindings(ctx context.Context, req *connect.Request[v1alpha1.ListFindingsRequest]) (*connect.Response[v1alpha1.ListFindingsResponse], error) {
	entries := s.index.list(filter{
		levels:            req.Msg.GetLevels(),
		serviceInstanceID: req.Msg.GetServiceInstanceId(),
		signalName:        req.Msg.GetSignalName(),
		includeResolved:   req.Msg.GetIncludeResolved(),
	})
	agents, err := s.knownAgents(ctx, entries)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err)
	}
	findings := make([]*v1alpha1.Finding, 0, len(entries))
	for _, e := range entries {
		var agentID string
		if agents[e.Source.ServiceInstanceID] {
			agentID = e.Source.ServiceInstanceID
		}
		findings = append(findings, &v1alpha1.Finding{
			ServiceName:       e.Source.ServiceName,
			ServiceInstanceId: e.Source.ServiceInstanceID,
			AgentId:           agentID,
			SignalType:        e.Finding.SignalType,
			SignalName:        e.Finding.SignalName,
			Id:                e.Finding.ID,
			SampleType:        e.Finding.SampleType,
			Level:             string(e.Finding.Level),
			Message:           e.Finding.Message,
			Context:           e.Finding.Context,
			Count:             e.Count,
			FirstSeen:         timestamppb.New(e.FirstSeen),
			LastSeen:          timestamppb.New(e.LastSeen),
			Resolved:          e.Resolved,
			Origin:            e.Origin,
		})
	}
	return connect.NewResponse(&v1alpha1.ListFindingsResponse{Findings: findings}), nil
}

// TODO: assumes service.instance.id equals the opamp instance UID
func (s *Service) knownAgents(ctx context.Context, entries []entry) (map[string]bool, error) {
	known := map[string]bool{}
	if s.Agents == nil {
		return known, nil
	}
	for _, e := range entries {
		id := e.Source.ServiceInstanceID
		if _, done := known[id]; done || id == "" {
			continue
		}
		ok, err := s.Agents.Exists(ctx, id)
		if err != nil {
			return nil, err
		}
		known[id] = ok
	}
	return known, nil
}
