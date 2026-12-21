package opamp

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
)

// TODO: assumes a single instance is handling opamp connections
type reconnectGrace struct {
	mgr    deployment.Manager
	logger *slog.Logger
	period time.Duration
}

func (r *reconnectGrace) Run(ctx context.Context, startedAt time.Time) {
	timer := time.NewTimer(r.period)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return
	case <-timer.C:
	}

	instances, err := r.mgr.List(ctx)
	if err != nil {
		r.logger.With("err", err).Error("failed to list collectors to check for ones that did not reconnect after restart")
		return
	}

	marked := 0
	for _, inst := range instances {
		ok, err := r.sweepOne(ctx, inst, startedAt)
		if err != nil {
			desc, descErr := inst.GetDescription(ctx)
			if descErr != nil {
				err = errors.Join(err, fmt.Errorf("getting collector description: %w", descErr))
			}
			r.logger.With("err", err, "collector", desc.GetId()).Error("failed to mark collector disconnected after restart")
			continue
		}
		if ok {
			marked++
		}
	}
	r.logger.With("count", marked).Info("marked collectors that did not reconnect after restart as disconnected")
}

func (r *reconnectGrace) sweepOne(ctx context.Context, inst deployment.Instance, startedAt time.Time) (bool, error) {
	state, err := inst.GetConnectionState(ctx)
	if grpcutil.IsErrorNotFound(err) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("getting connection state: %w", err)
	}
	if !staleConnected(state, startedAt) {
		return false, nil
	}
	state.State = v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED
	state.DisconnectedAt = state.GetLastSeen()
	if err := inst.SetConnectionState(ctx, state); err != nil {
		return false, fmt.Errorf("marking collector disconnected: %w", err)
	}
	return true, nil
}

func staleConnected(state *v1alpha1.ConnectionStatus, startedAt time.Time) bool {
	return state.GetState() == v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED &&
		state.GetLastSeen().AsTime().Before(startedAt)
}
