package handler

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"path"
	"time"

	"github.com/open-telemetry/opamp-go/protobufs"
	"github.com/open-telemetry/opamp-go/server/types"
	"github.com/otelfleet/otelfleet/pkg/api/deployment/v1alpha1"
	eventv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/event/v1alpha1"
	resourcesv1alpha1 "github.com/otelfleet/otelfleet/pkg/api/resources/v1alpha1"
	"github.com/otelfleet/otelfleet/pkg/auth/authenticator"
	"github.com/otelfleet/otelfleet/pkg/auth/creds"
	"github.com/otelfleet/otelfleet/pkg/config"
	"github.com/otelfleet/otelfleet/pkg/deployment"
	"github.com/otelfleet/otelfleet/pkg/event"
	"github.com/otelfleet/otelfleet/pkg/logutil"
	"github.com/otelfleet/otelfleet/pkg/router"
	services_int "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/services/opamp/sync"
	"github.com/otelfleet/otelfleet/pkg/services/otelconfig"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util"
	"github.com/otelfleet/otelfleet/pkg/util/grpcutil"
	"github.com/otelfleet/otelfleet/pkg/util/opamputil"
	"github.com/otelfleet/otelfleet/pkg/util/protoutil"
	"go.opentelemetry.io/otel/trace"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"
)

var _ services_int.OpAmpServerHandler = (*CollectorHandler)(nil)

type CollectorHandler struct {
	ctx    context.Context
	logger *slog.Logger
	tracer trace.Tracer

	// serverAssignedConnID is a temporary ID
	// assigned by the server to identify the agent
	// before we know how to track its instance_uid
	serverAssignedConnID string

	inst deployment.Instance

	// TODO : we should really segregate the bootstrap lifecycle from the agent handler
	mgr deployment.Manager

	// Config store for OpAMP-specific config logic
	// TODO : I don't think I want to do it this way.
	configFilterSync *sync.ConfigFilterSync
	collectorConfigs object.KeyValue[*resourcesv1alpha1.CollectorConfig]

	// unset until we understand who is who
	collectorID *string
	instanceUID *string

	otlpServerAddr string
	otlpConfig     *config.OTLPConfig

	reporter event.EventSink

	nameGen util.NameGenerator

	// small optimization to prevent duplicate puts to the KV store.
	previousCapabilies uint64

	agentCA     []byte
	principal   authenticator.Connection
	credentials creds.Store
}

func NewCollectorHandler(
	ctx context.Context,
	serverConnID string,
	configFilterSync *sync.ConfigFilterSync,
	logger *slog.Logger,
	// FIXME: simple example to pass connection settings
	otlpServerAddr string,
	otlpConfig *config.OTLPConfig,
	mgr deployment.Manager,
	collectorConfigs object.KeyValue[*resourcesv1alpha1.CollectorConfig],
	reporter event.EventSink,
	nameGen util.NameGenerator,
	principal authenticator.Connection,
	credentials creds.Store,
	agentCa []byte,
	tracer trace.Tracer,
) *CollectorHandler {
	return &CollectorHandler{
		ctx:                  ctx,
		serverAssignedConnID: serverConnID,
		logger:               logger.With("server-conn-id", serverConnID),
		instanceUID:          nil,
		configFilterSync:     configFilterSync,
		otlpServerAddr:       otlpServerAddr,
		otlpConfig:           otlpConfig,
		mgr:                  mgr,
		collectorConfigs:     collectorConfigs,
		reporter:             reporter,
		nameGen:              nameGen,
		principal:            principal,
		agentCA:              agentCa,
		credentials:          credentials,
		tracer:               tracer,
	}
}

// The following callbacks will never be called concurrently for the same
// connection. They may be called concurrently for different connections.

// OnConnected is called when an incoming OpAMP connection is successfully
// established after OnConnecting() returns.
func (s *CollectorHandler) OnConnected(ctx context.Context, conn types.Connection) {
	ctx, span := s.tracer.Start(ctx, "OpAmp.OnConnected")
	defer span.End()
	s.logger.With("addr", conn.Connection().RemoteAddr().String()).Info("agent connected")
}

// OnMessage is called when a message is received from the connection. Can happen
// only after OnConnected().
// When the returned ServerToAgent message is nil, WebSocket will not send a
// message to the Agent, and the HTTP request will respond to an empty message.
// If the return is not nil it will be sent as a response to the Agent.
// For plain HTTP requests once OnMessage returns and the response is sent
// to the Agent the OnConnectionClose message will be called immediately.
func (s *CollectorHandler) OnMessage(ctx context.Context, conn types.Connection, message *protobufs.AgentToServer) *protobufs.ServerToAgent {
	ctx, span := s.tracer.Start(ctx, "OpAmp.OnMessage")
	defer span.End()
	instanceUID := fmt.Sprintf("%x", message.InstanceUid)
	logger := s.logger.With("instance-uid", instanceUID)
	logger.With("sequenceNum", message.SequenceNum).Debug("received message from agent")
	ctx = logutil.WithContext(ctx, logger)

	// bootstrap
	if s.instanceUID == nil {
		span.AddEvent("bootstrap")
		if msg := s.bootstrap(ctx, logger, instanceUID, message); msg != nil {
			return msg
		}
		s.reportInfo(ctx, "connected")
	}
	resp := &protobufs.ServerToAgent{
		InstanceUid: message.InstanceUid,
	}
	// Update connection state and check for sequence gaps
	needsFullState := s.updateConnectionState(ctx, message)
	span.AddEvent("updated connection state")

	if err := s.persistAgentInformation(ctx, message); err != nil {
		return opamputil.ErrorResponse(message.InstanceUid, opamputil.NewUnavailableError(err.Error()))
	}

	// TODO : set these conditionally
	connSettings, err := s.buildTelemetryOptions(ctx, conn, message)
	if err != nil {
		return opamputil.ErrorResponse(message.InstanceUid, opamputil.NewUnavailableError(err.Error()))
	}
	resp.ConnectionSettings = connSettings

	if remoteConfig := s.checkForConfigUpdate(ctx, *s.collectorID, message); remoteConfig != nil {
		resp.RemoteConfig = remoteConfig
	}

	if needsFullState {
		resp.Flags = uint64(protobufs.ServerToAgentFlags_ServerToAgentFlags_ReportFullState)
		logger.Info("requesting full state report due to sequence gap")
	}
	return resp
}

func (s *CollectorHandler) persistAgentInformation(ctx context.Context, msg *protobufs.AgentToServer) error {
	logger := logutil.FromContext(ctx)
	errs := []error{}
	if msg.RemoteConfigStatus != nil {
		if err := s.handleRemoteConfigStatus(ctx, msg.RemoteConfigStatus); err != nil {
			logger.With("err", err).Error("failed to handle remote config status message")
			errs = append(errs, err)
		}
	}
	if s.previousCapabilies != msg.Capabilities {
		if err := s.inst.SetCapabilities(ctx, msg.Capabilities); err != nil {
			logger.With("err", err).Error("failed to handle remote capabilies update")
			errs = append(errs, err)
		} else {
			s.previousCapabilies = msg.Capabilities
		}
	}

	if msg.AgentDescription != nil {
		logger.Info("persisting agent description")
		if err := s.inst.SetDescription(ctx, msg.AgentDescription); err != nil {
			logger.With("err", err).Error("failed to persist opamp agent-description")
			errs = append(errs, err)
		}
	}
	if msg.Health != nil {
		logger.Info("persisting agent health")
		if err := s.inst.SetHealth(ctx, msg.Health); err != nil {
			logger.With("err", err).Error("failed to persist health")
			errs = append(errs, err)
		}
	}

	if msg.EffectiveConfig != nil {
		logger.Info("persisting effective config")
		if err := s.inst.SetEffectiveConfig(ctx, msg.EffectiveConfig); err != nil {
			logger.With("err", err).Error("failed to persist effective config")
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}

// FIXME: official cmd/opamp-supervisor doesn't support certificates / proxy settings for offerent Telemetry options
func (s *CollectorHandler) buildTelemetryOptions(ctx context.Context, _ types.Connection, message *protobufs.AgentToServer) (*protobufs.ConnectionSettingsOffers, error) {
	logger := logutil.FromContext(ctx)
	resp := &protobufs.ConnectionSettingsOffers{}
	scheme := "http"
	var tlsCertificate *protobufs.TLSCertificate
	var connSettings *protobufs.TLSConnectionSettings
	if s.credentials != nil || s.otlpConfig.AdvertiseTLS {
		scheme = "https"
	}
	if s.credentials != nil {
		credential, err := s.credentials.Get(ctx, *s.instanceUID)
		if grpcutil.IsErrorNotFound(err) {
			credential, err = s.credentials.Issue(ctx, *s.instanceUID)
		}
		if err != nil {
			return nil, err
		}
		tlsCertificate = credential.TLSCertificate(s.agentCA)
		connSettings = &protobufs.TLSConnectionSettings{
			CaPemContents:            string(s.credentials.ServerCA()),
			IncludeSystemCaCertsPool: false,
			MinVersion:               "1.2",
		}
	}

	if message.Capabilities&uint64(protobufs.AgentCapabilities_AgentCapabilities_ReportsOwnLogs) != 0 {
		logsAddr := &url.URL{
			Scheme: scheme,
			Host:   s.otlpConfig.AdvertiseAddr,
			Path:   path.Join(s.otlpConfig.BasePath, s.otlpConfig.LogsAPIPath),
		}
		logger.With("supplied-addr", logsAddr.String()).Debug("agent supports reporting own logs")
		resp.OwnLogs = &protobufs.TelemetryConnectionSettings{
			DestinationEndpoint: logsAddr.String(),
			Certificate:         tlsCertificate,
			Tls:                 connSettings,
		}
	}
	if message.Capabilities&uint64(protobufs.AgentCapabilities_AgentCapabilities_ReportsOwnMetrics) != 0 {
		metricsAddr := &url.URL{
			Scheme: scheme,
			Host:   s.otlpConfig.AdvertiseAddr,
			Path:   path.Join(s.otlpConfig.BasePath, s.otlpConfig.MetricsAPIPath),
		}
		logger.With("supplied-addr", metricsAddr.String()).Debug("agent supports reporting own metrics")
		resp.OwnMetrics = &protobufs.TelemetryConnectionSettings{
			DestinationEndpoint: metricsAddr.String(),
			Certificate:         tlsCertificate,
			Tls:                 connSettings,
		}
	}
	if message.Capabilities&uint64(protobufs.AgentCapabilities_AgentCapabilities_ReportsOwnTraces) != 0 {
		traceAddr := &url.URL{
			Scheme: scheme,
			Host:   s.otlpConfig.AdvertiseAddr,
			Path:   path.Join(s.otlpConfig.BasePath, s.otlpConfig.TraceAPIPath),
		}
		logger.With("supplied-addr", traceAddr.String()).Debug("agent supports reporting own tracess")
		resp.OwnTraces = &protobufs.TelemetryConnectionSettings{
			DestinationEndpoint: traceAddr.String(),
			Certificate:         tlsCertificate,
			Tls:                 connSettings,
		}
	}

	hash, err := util.ProtoHash(resp)
	if err != nil {
		return nil, err
	}
	resp.Hash = hash
	return resp, nil
}

func (s *CollectorHandler) bootstrap(
	ctx context.Context,
	logger *slog.Logger,
	instanceUID string,
	message *protobufs.AgentToServer,
) *protobufs.ServerToAgent {
	flags := message.GetFlags()
	if flags&uint64(protobufs.AgentToServerFlags_AgentToServerFlags_RequestInstanceUid) == 1 {
		// server assigns new instance UID
		instanceUID = util.NewUUID()
		// TODO : without custom methods - can we uniquely assign an ID to a remote agent?
		logger.With("temp-id", fmt.Sprintf("%x", message.InstanceUid), "assigned-id", instanceUID).Info(
			"agent requested an instanceUID from server",
		)
		// TODO : do we need to keep track of the temporary ID? idk
	}
	ok, err := s.mgr.Exists(ctx, instanceUID)
	if err != nil {
		logger.With("err", err).Error("failed to verify agent is registered")
		return opamputil.ErrorResponse(message.InstanceUid, opamputil.NewUnavailableError("failed to verify agent is registered"))
	}
	if !ok {
		logger.Info("registering agent")
		collectorID := instanceUID // TODO : same as above
		collectorName := s.getCollectorName(ctx)
		if err := s.mgr.Register(ctx, collectorID, collectorName); err != nil {
			// handle potential error codes here
			return opamputil.ErrorResponse(message.InstanceUid, opamputil.NewUnavailableError("failed to register agent"))
		}
		now := time.Now()
		s.collectorID = &collectorID
		s.instanceUID = &instanceUID
		s.inst = s.mgr.Instance(collectorID)
		if err := s.inst.SetConnectionState(ctx, &v1alpha1.ConnectionStatus{
			State:          v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED,
			LastSeen:       timestamppb.New(now),
			ConnectedAt:    timestamppb.New(now),
			DisconnectedAt: nil,
			// TODO
		}); err != nil {
			logger.With("err", err).Error("failed to update connection state")
		}
	}
	// TODO : inconsistent UID handling with above. need to iron that out
	s.collectorID = &instanceUID
	s.instanceUID = &instanceUID
	s.inst = s.mgr.Instance(instanceUID)
	return nil
}

func (s *CollectorHandler) getCollectorName(ctx context.Context) string {
	// TODO : inherit name from bootstrap token
	// TODO : inherit name from request headers
	return s.nameGen.Generate(3, "-")
}

// OnConnectionClose is called when the OpAMP connection is closed.
func (s *CollectorHandler) OnConnectionClose(conn types.Connection) {
	ctx := context.TODO()
	ctx, span := s.tracer.Start(ctx, "OpAmp.OnConnectionClose")
	defer span.End()
	remoteAddr := conn.Connection().RemoteAddr().String()
	logger := s.logger.With("remote_addr", remoteAddr)
	logger.Info("collector disconnected")
	s.reportError(context.TODO(), fmt.Sprintf("disconnected : %s", remoteAddr))

	if s.collectorID == nil {
		return
	}

	// Persist disconnected state
	existingState, err := s.inst.GetConnectionState(ctx)
	if err != nil {
		if grpcutil.IsErrorNotFound(err) {
			// Agent never had state stored - this shouldn't happen but is not critical
			logger.Warn("no connection state found for disconnected agent")
		} else {
			// Actual storage error - log at error level
			logger.With("err", err).Error("failed to get connection state for disconnected agent")
		}
		return
	}
	now := time.Now()
	existingState.State = v1alpha1.CollectorState_COLLECTOR_STATE_DISCONNECTED
	existingState.DisconnectedAt = timestamppb.New(now)
	if err := s.inst.SetConnectionState(ctx, existingState); err != nil {
		logger.With("err", err).Error("failed to persist disconnected state")
	}
}

// OnReadMessageError is called when an error occurs while reading or deserializing a message.
func (s *CollectorHandler) OnReadMessageError(conn types.Connection, mt int, msgByte []byte, err error) {
	_, span := s.tracer.Start(context.TODO(), "OpAmp.OnReadMessageError")
	defer span.End()
	s.logger.
		With("remote-addr", conn.Connection().RemoteAddr().String()).
		With("msg", string(msgByte)).
		With("err", err).
		Error("failed to read / deserialize agent message")
}

// OnMessageResponseError is called when an error occurs while sending the response message from the OnMessage loop.
func (s *CollectorHandler) OnMessageResponseError(conn types.Connection, message *protobufs.ServerToAgent, err error) {
	_, span := s.tracer.Start(context.TODO(), "OpAmp.OnMessageResponseError")
	defer span.End()
	s.logger.
		With("remote-addr", conn.Connection().RemoteAddr().String()).
		With("msg", string(message.String())).
		With("err", err).
		Error("failed to send server message to agent")
}

// updateConnectionState updates the persisted connection state for an agent.
// Returns true if a full state report is needed (sequence gap or instance change detected).
func (s *CollectorHandler) updateConnectionState(ctx context.Context, msg *protobufs.AgentToServer) bool {
	// Try to get existing state from repository
	existingState, err := s.inst.GetConnectionState(ctx)
	needsFullState := false

	now := time.Now()

	if err != nil && status.Code(err) == codes.NotFound {
		s.inst.SetConnectionState(
			ctx,
			&v1alpha1.ConnectionStatus{
				State:       v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED,
				LastSeen:    timestamppb.New(now),
				ConnectedAt: timestamppb.New(now),
				Sequence:    msg.SequenceNum,
			},
		)
		return true
	} else if err != nil {
		// Actual storage error - log and request full state to be safe
		s.logger.With("err", err).Error("failed to get connection state")
		return true
	}

	// Check for sequence gap (status compression support)
	if msg.SequenceNum > 0 && existingState.Sequence+1 != msg.SequenceNum {
		needsFullState = true
	}

	// Always update LastSeen on every message
	existingState.LastSeen = timestamppb.New(now)
	existingState.State = v1alpha1.CollectorState_COLLECTOR_STATE_CONNECTED
	existingState.Sequence = msg.SequenceNum

	if err := s.inst.SetConnectionState(ctx, existingState); err != nil {
		s.logger.With("err", err, "agent_id", *s.collectorID).Error("failed to persist connection state")
	}

	return needsFullState
}

func (s *CollectorHandler) handleRemoteConfigStatus(
	ctx context.Context,
	remoteConfigStatus *protobufs.RemoteConfigStatus,
) error {
	if err := s.inst.SetRemoteStatus(ctx, remoteConfigStatus); err != nil {
		return fmt.Errorf("failed to persist remote config status: %w", err)
	}
	return nil
}

// checkForConfigUpdate returns the config to push when the agent is not already
// running the config the server currently resolves for it.
func (s *CollectorHandler) checkForConfigUpdate(ctx context.Context, agentID string, msg *protobufs.AgentToServer) *protobufs.AgentRemoteConfig {
	logger := logutil.FromContext(ctx)
	if !deployment.Capabilities(msg.GetCapabilities()).HasAcceptsRemoteConfig() {
		return nil
	}

	resolved, err := s.constructConfig(ctx)
	if err != nil {
		logger.With("err", err).Error("failed to construct config")
		s.reportError(ctx, "config sync: failed to get assigned config", &eventv1alpha1.EventRef{
			TypeUrl: protoutil.GetTypeURL(&resourcesv1alpha1.CollectorConfig{}),
			Key:     resolved.configRef,
		})
		return nil
	}
	expectedHash := s.calculateHash(resolved.configMap)
	// s.recordAssignment(ctx, agentID, resolved, expectedHash)

	if bytes.Equal(expectedHash, s.appliedConfigHash(ctx, msg)) {
		logger.Debug("remote collector config up-to-date")
		return nil
	}
	if resolved.fallback {
		s.reportWarn(ctx, "config sync: no configurations")

	} else {
		s.reportInfo(ctx, "config sync: assigned config", &eventv1alpha1.EventRef{
			TypeUrl: protoutil.GetTypeURL(&resourcesv1alpha1.CollectorConfig{}),
			Key:     resolved.configRef,
		})
	}

	logger.Info("pushing remote config to collector", "expected_hash", fmt.Sprintf("%x", expectedHash))
	return &protobufs.AgentRemoteConfig{
		Config:     resolved.configMap,
		ConfigHash: expectedHash,
	}
}

func (s *CollectorHandler) appliedConfigHash(ctx context.Context, msg *protobufs.AgentToServer) []byte {
	if msg.GetRemoteConfigStatus() != nil {
		return msg.GetRemoteConfigStatus().GetLastRemoteConfigHash()
	}

	lastKnownStatus, err := s.inst.GetRemoteStatus(ctx)
	if err != nil {
		logutil.FromContext(ctx).With("err", err).Error("failed to load last reported remote config status")
		return nil
	}
	if lastKnownStatus.LastRemoteConfigHash == nil {
		return nil
	}
	return lastKnownStatus.LastRemoteConfigHash
}

func (s *CollectorHandler) calculateHash(agentToConfigMap *protobufs.AgentConfigMap) []byte {
	return util.HashAgentConfigMap(agentToConfigMap)
}

func (s *CollectorHandler) agentLabels(ctx context.Context) (router.CollectorLabels, error) {
	agentDescription, err := s.inst.GetDescription(ctx)
	if err != nil {
		return router.CollectorLabels{}, err
	}
	return util.CollectorDescriptionToLabels(agentDescription), nil
}

type resolvedConfig struct {
	configMap *protobufs.AgentConfigMap
	configRef string
	fallback  bool
}

func (s *CollectorHandler) filteredConfig(ctx context.Context) (string, error) {
	logger := logutil.FromContext(ctx)
	labels, err := s.agentLabels(ctx)
	if err != nil {
		logger.With("err", err).Error("failed to load agent labels for config filtering")
		return "", err
	}

	configRef, err := s.configFilterSync.Match(ctx, labels)
	if err != nil {
		return "", err
	}
	return configRef, nil
}

func (s *CollectorHandler) constructConfig(ctx context.Context) (*resolvedConfig, error) {
	logger := logutil.FromContext(ctx)
	configRef, err := s.filteredConfig(ctx)
	if grpcutil.IsError(codes.NotFound, err) {
		logger.Info("agent has no assigned config from control plane")
		return &resolvedConfig{
			fallback: true,
			configMap: &protobufs.AgentConfigMap{
				ConfigMap: map[string]*protobufs.AgentConfigFile{
					"config.yaml": {
						ContentType: "text/yaml",
						Body:        []byte(otelconfig.DefaultOtelConfig),
					},
				},
			},
			configRef: configRef,
		}, nil
	} else if err != nil {
		panic("bug : unhandled")
	}

	config, err := s.collectorConfigs.Get(ctx, configRef)
	if grpcutil.IsError(codes.NotFound, err) {
		logger.Warn("agent has no assigned config from control plane")
		return &resolvedConfig{
			configMap: &protobufs.AgentConfigMap{
				ConfigMap: map[string]*protobufs.AgentConfigFile{
					"config.yaml": {
						ContentType: "text/yaml",
						Body:        []byte(otelconfig.DefaultOtelConfig),
					},
				},
			},
			configRef: configRef,
		}, nil
	} else if err != nil {
		logger.With("err", err).Error("failed to construct a config from filters and agent labels")
		return nil, err
	}
	if config.GetRaw() == nil {
		panic("bug/todo : config is built using references")
	}
	logger.With("config", configRef).Info("agent has an assigned config from control plane")
	return &resolvedConfig{
		configMap: util.ProtoConfigToAgentConfigMap(config.GetRaw()),
	}, nil
}

// recordAssignment persists what the server resolved for the agent so config
// sync status can be computed against it.
func (s *CollectorHandler) recordAssignment(ctx context.Context, agentID string, resolved *resolvedConfig, hash []byte) {
	// TODO : this would be used for approving config updates
	panic("implement me")
	// logger := logutil.FromContext(ctx)
	// existing, err := s.configAssignmentStore.Get(ctx, agentID)
	// if err != nil && !grpcutil.IsErrorNotFound(err) {
	// 	logger.With("err", err).Error("failed to read config assignment")
	// 	return
	// }
	// if existing != nil && bytes.Equal(existing.GetConfigHash(), hash) {
	// 	return
	// }

	// assignment := &configv1alpha1.ConfigAssignment{
	// 	AgentId:    agentID,
	// 	ConfigId:   resolved.configRef,
	// 	Source:     resolved.source,
	// 	AssignedAt: timestamppb.Now(),
	// 	ConfigHash: hash,
	// }
	// if err := s.configAssignmentStore.Put(ctx, agentID, assignment); err != nil {
	// 	logger.With("err", err).Error("failed to persist config assignment")
	// }
}
