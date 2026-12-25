package deployment

import (
	"context"
	"fmt"

	"connectrpc.com/connect"
	"github.com/grafana/dskit/services"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	otelfleetsvc "github.com/otelfleet/otelfleet/pkg/services"
)

type Server struct {
	mgr deployment.Manager

	services.Service
}

var (
	_ v1alpha1connect.CollectorServiceHandler = (*Server)(nil)
	_ otelfleetsvc.HTTPService                = (*Server)(nil)
)

func NewDeploymentServer(mgr deployment.Manager) *Server {
	a := &Server{
		mgr: mgr,
	}
	a.Service = services.NewBasicService(nil, a.running, nil)
	return a
}

func (a *Server) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (a *Server) ConfigureHTTP(reg otelfleetsvc.HTTPRegistrar) {
	reg = reg.WithAuth(otelfleetsvc.AuthPolicy{})
	v1alpha1connect.RegisterCollectorServiceHandler(reg.Router(), a, reg.ConnectOptions()...)
}

func (a *Server) ListCollectors(
	ctx context.Context, req *connect.Request[v1alpha1.ListCollectorsRequest],
) (*connect.Response[v1alpha1.ListCollectorsResponse], error) {
	collectors, err := a.mgr.List(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to list collectors: %w", err))
	}

	logutil.FromContext(ctx).With("numCollectors", len(collectors)).Debug("found collectors")

	descAndStatus := make([]*v1alpha1.CollectorView, 0, len(collectors))
	for _, collector := range collectors {
		desc, err := collector.GetDescription(ctx)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector description: %w", err))
		}
		entry := &v1alpha1.CollectorView{Desc: desc}
		if req.Msg.GetWithStatus() {
			st, err := collector.Status(ctx)
			if err != nil {
				return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector status: %w", err))
			}
			entry.Status = st
		}
		descAndStatus = append(descAndStatus, entry)
	}

	return connect.NewResponse(&v1alpha1.ListCollectorsResponse{
		Collectors: descAndStatus,
	}), nil
}

func (a *Server) GetCollector(ctx context.Context, req *connect.Request[v1alpha1.GetCollectorRequest]) (*connect.Response[v1alpha1.GetCollectorResponse], error) {
	collectorID := req.Msg.GetCollectorId()

	domainCollector, err := a.mgr.Get(ctx, collectorID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("collector not found: %s", collectorID))
		}
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector: %w", err))
	}

	desc, err := domainCollector.GetDescription(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector description: %w", err))
	}

	return connect.NewResponse(&v1alpha1.GetCollectorResponse{
		Collector: desc,
	}), nil
}

func (a *Server) Status(ctx context.Context, req *connect.Request[v1alpha1.GetCollectorStatusRequest]) (*connect.Response[v1alpha1.GetCollectorStatusResponse], error) {
	collectorID := req.Msg.GetCollectorId()

	domainCollector, err := a.mgr.Get(ctx, collectorID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("collector not found: %s", collectorID))
		}
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector: %w", err))
	}

	collectorStatus, err := domainCollector.Status(ctx)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector status: %w", err))
	}

	return connect.NewResponse(&v1alpha1.GetCollectorStatusResponse{
		Status: collectorStatus,
	}), nil
}

func (a *Server) DeleteCollector(ctx context.Context, req *connect.Request[v1alpha1.DeleteCollectorRequest]) (*connect.Response[emptypb.Empty], error) {
	collectorID := req.Msg.GetCollectorId()
	if collectorID == "" {
		return nil, connect.NewError(connect.CodeInvalidArgument, fmt.Errorf("collector_id must not be empty"))
	}

	logger := logutil.FromContext(ctx).With("collector_id", collectorID)
	logger.Info("deleting collector")

	if err := a.mgr.Delete(ctx, collectorID); err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("collector not found: %s", collectorID))
		}
		logger.With("err", err).Error("failed to delete collector")
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to delete collector: %w", err))
	}

	logger.Info("collector deleted successfully")
	return connect.NewResponse(&emptypb.Empty{}), nil
}

func (a *Server) CollectorHistory(ctx context.Context, req *connect.Request[v1alpha1.GetCollectorHistoryRequest]) (*connect.Response[v1alpha1.GetCollectorHistoryResponse], error) {
	collectorID := req.Msg.GetCollectorId()
	offset, limit := req.Msg.GetOffset(), req.Msg.GetLimit()

	logutil.FromContext(ctx).With("collector_id", collectorID).Debug("requesting collector history")
	inst, err := a.mgr.Get(ctx, collectorID)
	if err != nil {
		if status.Code(err) == codes.NotFound {
			return nil, connect.NewError(connect.CodeNotFound, fmt.Errorf("collector not found: %s", collectorID))
		}
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector: %w", err))
	}

	configs, err := inst.History(ctx, offset, limit)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, fmt.Errorf("failed to get collector history: %w", err))
	}
	return connect.NewResponse(&v1alpha1.GetCollectorHistoryResponse{
		EffectiveConfig: configs,
	}), nil
}
