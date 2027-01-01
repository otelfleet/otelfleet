package opamp

import (
	"time"

	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
)

func connected(lastSeen time.Time) *v1alpha1.ConnectionStatus {
	return &v1alpha1.ConnectionStatus{
		State:    v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED,
		LastSeen: timestamppb.New(lastSeen),
	}
}
