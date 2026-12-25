package resource

import (
	"context"

	"github.com/grafana/dskit/services"

	"github.com/otelfleet/otelfleet/pkg/api/resources/v1alpha1/v1alpha1connect"
	routev1alpha1 "github.com/otelfleet/otelfleet/pkg/api/route/v1alpha1"
	otelfleet_svc "github.com/otelfleet/otelfleet/pkg/services"
	"github.com/otelfleet/otelfleet/pkg/storage/object"
	"github.com/otelfleet/otelfleet/pkg/util/protoutil"
)

type Server struct {
	services.Service
	genericStorage object.TypeURLStore
	supportedTypes []string
}

var _ otelfleet_svc.HTTPService = (*Server)(nil)

func NewServer(
	genericStorage object.TypeURLStore,
) *Server {
	s := &Server{
		genericStorage: genericStorage,
	}

	s.Service = services.NewBasicService(s.start, s.running, s.stop)
	s.supportedTypes = s.SupportedResources()
	return s
}

func (s *Server) start(_ context.Context) error {
	return nil
}

func (s *Server) running(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (s *Server) stop(error) error {
	return nil
}

func (s *Server) ConfigureHTTP(reg otelfleet_svc.HTTPRegistrar) {
	reg = reg.WithAuth(otelfleet_svc.AuthPolicy{})
	v1alpha1connect.RegisterResourceServiceHandler(reg.Router(), s, reg.ConnectOptions()...)
}

// Returns the typeURLs of supported resources
func (s *Server) SupportedResources() []string {
	return []string{
		protoutil.GetTypeURL(&routev1alpha1.Router{}),
	}
}
