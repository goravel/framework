package http

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/suite"
	metricnoop "go.opentelemetry.io/otel/metric/noop"
	"go.opentelemetry.io/otel/propagation"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	tracenoop "go.opentelemetry.io/otel/trace/noop"

	contractsconfig "github.com/goravel/framework/contracts/config"
	contractstelemetry "github.com/goravel/framework/contracts/telemetry"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mockstelemetry "github.com/goravel/framework/mocks/telemetry"
)

type TransportTestSuite struct {
	suite.Suite
}

func TestTransportTestSuite(t *testing.T) {
	suite.Run(t, new(TransportTestSuite))
}

func (s *TransportTestSuite) TestNewTransport() {
	baseTransport := &http.Transport{}

	tests := []struct {
		name          string
		setup         func(t *testing.T) (contractstelemetry.Telemetry, contractsconfig.Config)
		expectWrapped bool
	}{
		{
			name: "Fallback: Returns base when Config is nil",
			setup: func(t *testing.T) (contractstelemetry.Telemetry, contractsconfig.Config) {
				return mockstelemetry.NewTelemetry(t), nil
			},
			expectWrapped: false,
		},
		{
			name: "Fallback: Returns base when Telemetry is nil",
			setup: func(t *testing.T) (contractstelemetry.Telemetry, contractsconfig.Config) {
				return nil, mocksconfig.NewConfig(t)
			},
			expectWrapped: false,
		},
		{
			name: "Kill Switch: Returns base when http_client is disabled",
			setup: func(t *testing.T) (contractstelemetry.Telemetry, contractsconfig.Config) {
				mockConfig := mocksconfig.NewConfig(t)
				mockConfig.EXPECT().GetBool("telemetry.instrumentation.http_client.enabled", true).Return(false).Once()
				return mockstelemetry.NewTelemetry(t), mockConfig
			},
			expectWrapped: false,
		},
		{
			name: "Success: Returns wrapped transport when enabled",
			setup: func(t *testing.T) (contractstelemetry.Telemetry, contractsconfig.Config) {
				mockConfig := mocksconfig.NewConfig(t)
				mockConfig.EXPECT().GetBool("telemetry.instrumentation.http_client.enabled", true).Return(true).Once()

				mockTelemetry := mockstelemetry.NewTelemetry(t)
				mockTelemetry.EXPECT().TracerProvider().Return(tracenoop.NewTracerProvider()).Once()
				mockTelemetry.EXPECT().MeterProvider().Return(metricnoop.NewMeterProvider()).Once()
				mockTelemetry.EXPECT().Propagator().Return(propagation.NewCompositeTextMapPropagator()).Once()

				return mockTelemetry, mockConfig
			},
			expectWrapped: true,
		},
	}

	for _, test := range tests {
		s.Run(test.name, func() {
			telemetry, config := test.setup(s.T())
			result := NewTransport(config, telemetry, baseTransport)
			s.Equal(test.expectWrapped, baseTransport != result, "Transport wrapping mismatch")
		})
	}
}

func (s *TransportTestSuite) TestNewTransport_ClientSpanName() {
	exporter := tracetest.NewInMemoryExporter()
	tracerProvider := sdktrace.NewTracerProvider(sdktrace.WithSyncer(exporter))
	defer func() {
		s.Require().NoError(tracerProvider.Shutdown(context.Background()))
	}()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	mockConfig := mocksconfig.NewConfig(s.T())
	mockConfig.EXPECT().GetBool("telemetry.instrumentation.http_client.enabled", true).Return(true).Once()

	mockTelemetry := mockstelemetry.NewTelemetry(s.T())
	mockTelemetry.EXPECT().TracerProvider().Return(tracerProvider).Once()
	mockTelemetry.EXPECT().MeterProvider().Return(metricnoop.NewMeterProvider()).Once()
	mockTelemetry.EXPECT().Propagator().Return(propagation.NewCompositeTextMapPropagator()).Once()

	client := &http.Client{Transport: NewTransport(mockConfig, mockTelemetry, http.DefaultTransport)}

	request, err := http.NewRequest(http.MethodGet, server.URL, nil)
	s.Require().NoError(err)

	response, err := client.Do(request)
	s.Require().NoError(err)
	s.Require().NoError(response.Body.Close())

	spans := exporter.GetSpans()
	s.Require().Len(spans, 1)
	s.Equal("HTTP GET", spans[0].Name)
}
