package storage

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	"connectrpc.com/connect"
	"github.com/cockroachdb/pebble/v2"
	"github.com/grafana/dskit/services"
	"github.com/otelfleet/otelfleet/pkg/api/keyvalue/v1alpha1/v1alpha1connect"
	"github.com/otelfleet/otelfleet/pkg/config"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	otelpebble "github.com/otelfleet/otelfleet/pkg/storage/kv/driver/pebble"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/storage/object/driver/basekv"
	otelgrpc "github.com/otelfleet/otelfleet/pkg/storage/object/driver/grpc"
	"github.com/otelfleet/otelfleet/pkg/storage/transport"
	"github.com/otelfleet/otelfleet/pkg/storage/tsdb"
	"go.opentelemetry.io/otel/trace"
)

type StorageService struct {
	protoStore object.TypeURLStore
	cfg        *config.StorageConfig

	services.Service

	// set if filesystem is set
	pebbleDB *pebble.DB
	v1alpha1connect.KeyValueServiceHandler

	tsdb tsdb.DB
}

var _ services.Service = (*StorageService)(nil)
var _ otelfleet_svc.HTTPService = (*StorageService)(nil)

// var _ types.KVBroker = (*StorageService)(nil)

func NewStorageService(
	logger *slog.Logger,
	cfg *config.StorageConfig,
	tracerProvider trace.TracerProvider,
	clientOpts ...connect.ClientOption,
) (*StorageService, error) {
	s := &StorageService{
		cfg: cfg,
	}
	var protoStore object.TypeURLStore
	if cfg.File != nil {
		// TODO : this setup logic is a little wonky...
		kvDb, err := otelpebble.Open(
			cfg.File.Path,
			nil,
		)
		if err != nil {
			logger.Error("failed to start filesystem KV store")
			return nil, err
		}
		s.pebbleDB = kvDb
		broker := otelpebble.NewKVBroker(kvDb)
		kv := broker.KeyValue("")
		protoSchema := basekv.NewTypeURLStore(kv, basekv.WithTracerProvider(tracerProvider))
		protoStore = protoSchema
		s.KeyValueServiceHandler = transport.NewKVServer(protoSchema)
	}
	if cfg.Client != nil {
		logger.With("client-addr", cfg.Client.HttpAddr).Info("starting storage in remote mode")
		options := append([]connect.ClientOption{connect.WithHTTPGet()}, clientOpts...)
		client := v1alpha1connect.NewKeyValueServiceClient(
			http.DefaultClient,
			// TODO : we need to validate the address is valid
			"http://"+cfg.Client.HttpAddr,
			options...,
		)
		protoStore = otelgrpc.NewRemoteKV(client)
		s.KeyValueServiceHandler = transport.NewErroringServer(connect.CodeUnimplemented, fmt.Errorf("unimplemented"))
	}
	if cfg.TSDBEnabled() {
		if err := s.openTSDB(); err != nil {
			return nil, fmt.Errorf("open tsdb: %w", err)
		}
	}
	s.protoStore = protoStore
	s.Service = services.NewBasicService(s.starting, s.running, s.stopping)
	return s, nil
}

func (s *StorageService) starting(_ context.Context) error {
	return nil
}

func (s *StorageService) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (s *StorageService) stopping(_ error) error {
	var errs []error
	if s.cfg.TSDBEnabled() {
		errs = append(errs, s.closeTSDB())
	}
	if s.cfg.File != nil && s.pebbleDB != nil {
		errs = append(errs, s.pebbleDB.Close())
	}
	return errors.Join(errs...)
}

func (s *StorageService) Schema() object.TypeURLStore {
	return s.protoStore
}

func (s *StorageService) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{})
	v1alpha1connect.RegisterKeyValueServiceHandler(reg.Router(), s, reg.ConnectOptions()...)
	if s.cfg.TSDBEnabled() {
		s.configurePrometheusHTTP(reg)
	}
}
