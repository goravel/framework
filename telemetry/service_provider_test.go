package telemetry

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"

	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/telemetry"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mockstelemetry "github.com/goravel/framework/mocks/telemetry"
)

func TestMakeTelemetry(t *testing.T) {
	exported := mockstelemetry.NewTelemetry(t)
	resolved := mockstelemetry.NewTelemetry(t)
	resolvingApp := mocksfoundation.NewApplication(t)
	resolvingApp.EXPECT().MakeTelemetry().Return(resolved).Once()

	tests := []struct {
		name   string
		facade telemetry.Telemetry
		app    foundation.Application
		want   telemetry.Telemetry
	}{
		{
			name:   "returns the exported variable first",
			facade: exported,
			app:    mocksfoundation.NewApplication(t),
			want:   exported,
		},
		{
			name: "returns nil when the provider never registered",
		},
		{
			name: "resolves from the application",
			app:  resolvingApp,
			want: resolved,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originApp := registeredApp
			originFacade := Facade
			t.Cleanup(func() {
				registeredApp = originApp
				Facade = originFacade
			})
			registeredApp = tt.app
			Facade = tt.facade

			assert.Equal(t, tt.want, MakeTelemetry())
		})
	}
}

func TestServiceProvider_Register(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "remembers the application and binds the facade"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originApp := registeredApp
			t.Cleanup(func() {
				registeredApp = originApp
			})

			mockApp := mocksfoundation.NewApplication(t)
			mockApp.EXPECT().Singleton(binding.Telemetry, mock.MatchedBy(func(callback func(foundation.Application) (any, error)) bool { return callback != nil })).Once()

			(&ServiceProvider{}).Register(mockApp)

			assert.Same(t, mockApp, registeredApp)
		})
	}
}

func TestServiceProvider_FlushState(t *testing.T) {
	tests := []struct {
		name   string
		facade telemetry.Telemetry
	}{
		{
			name:   "clears the variable",
			facade: mockstelemetry.NewTelemetry(t),
		},
		{
			name: "leaves a nil variable nil",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originFacade := Facade
			t.Cleanup(func() {
				Facade = originFacade
			})
			Facade = tt.facade

			(&ServiceProvider{}).FlushState(mocksfoundation.NewApplication(t))

			assert.Nil(t, Facade)
		})
	}
}
