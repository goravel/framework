package testing

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/require"

	"github.com/goravel/framework/contracts/binding"
	contractsconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/foundation"
	contractsroute "github.com/goravel/framework/contracts/route"
	contractssession "github.com/goravel/framework/contracts/session"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksorm "github.com/goravel/framework/mocks/database/orm"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mocksroute "github.com/goravel/framework/mocks/route"
	mockssession "github.com/goravel/framework/mocks/session"
)

func TestServiceProvider_Register(t *testing.T) {
	tests := []struct {
		name string
	}{
		{name: "remembers the application and resolves the Orm on use"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useRegisteredApp(t, nil)

			var factory func(foundation.Application) (any, error)
			mockApp := mocksfoundation.NewApplication(t)
			mockApp.EXPECT().Singleton(binding.Testing, mock.MatchedBy(func(callback func(foundation.Application) (any, error)) bool { return callback != nil })).
				Run(func(_ any, callback func(foundation.Application) (any, error)) { factory = callback }).Once()

			(&ServiceProvider{}).Register(mockApp)

			assert.Same(t, mockApp, registeredApp)

			resolvedOrm := mocksorm.NewOrm(t)
			mockApp.EXPECT().MakeConfig().Return(mocksconfig.NewConfig(t)).Once()
			mockApp.EXPECT().MakeArtisan().Return(nil).Once()
			mockApp.EXPECT().MakeCache().Return(nil).Once()
			mockApp.EXPECT().MakeOrm().Return(nil).Once()
			mockApp.EXPECT().MakeProcess().Return(nil).Once()

			instance, err := factory(mockApp)
			require.NoError(t, err)

			mockApp.EXPECT().MakeOrm().Return(resolvedOrm).Once()

			assert.Same(t, resolvedOrm, instance.(*Application).resolveOrm())
		})
	}
}

func TestServiceProvider_Boot(t *testing.T) {
	tests := []struct {
		name    string
		artisan contractsconsole.Artisan
		route   contractsroute.Route
		session contractssession.Manager
	}{
		{
			name:    "resolves every facade",
			artisan: mocksconsole.NewArtisan(t),
			route:   mocksroute.NewRoute(t),
			session: mockssession.NewManager(t),
		},
		{
			name: "reports every missing facade",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			originJson := json
			t.Cleanup(func() {
				json = originJson
			})

			mockApp := mocksfoundation.NewApplication(t)
			mockApp.EXPECT().MakeArtisan().Return(tt.artisan).Once()
			mockApp.EXPECT().MakeRoute().Return(tt.route).Once()
			mockApp.EXPECT().MakeSession().Return(tt.session).Once()
			mockApp.EXPECT().GetJson().Return(nil).Once()

			(&ServiceProvider{}).Boot(mockApp)

			assert.Nil(t, json)
		})
	}
}

func TestMakeArtisan(t *testing.T) {
	first := mocksconsole.NewArtisan(t)
	second := mocksconsole.NewArtisan(t)
	mockApp := mocksfoundation.NewApplication(t)
	mockApp.EXPECT().MakeArtisan().Return(first).Once()
	mockApp.EXPECT().MakeArtisan().Return(second).Once()

	tests := []struct {
		name string
		app  foundation.Application
		want []contractsconsole.Artisan
	}{
		{name: "returns nil when the provider never registered", want: []contractsconsole.Artisan{nil, nil}},
		{name: "resolves the new instance after the binding is dropped", app: mockApp, want: []contractsconsole.Artisan{first, second}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useRegisteredApp(t, tt.app)

			got := []contractsconsole.Artisan{makeArtisan(), makeArtisan()}

			for i := range tt.want {
				assert.True(t, tt.want[i] == got[i], "call %d returned the wrong instance", i+1)
			}
		})
	}
}

func TestMakeRoute(t *testing.T) {
	first := mocksroute.NewRoute(t)
	second := mocksroute.NewRoute(t)
	mockApp := mocksfoundation.NewApplication(t)
	mockApp.EXPECT().MakeRoute().Return(first).Once()
	mockApp.EXPECT().MakeRoute().Return(second).Once()

	tests := []struct {
		name string
		app  foundation.Application
		want []contractsroute.Route
	}{
		{name: "returns nil when the provider never registered", want: []contractsroute.Route{nil, nil}},
		{name: "resolves the new instance after the binding is dropped", app: mockApp, want: []contractsroute.Route{first, second}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useRegisteredApp(t, tt.app)

			got := []contractsroute.Route{makeRoute(), makeRoute()}

			for i := range tt.want {
				assert.True(t, tt.want[i] == got[i], "call %d returned the wrong instance", i+1)
			}
		})
	}
}

func TestMakeSession(t *testing.T) {
	first := mockssession.NewManager(t)
	second := mockssession.NewManager(t)
	mockApp := mocksfoundation.NewApplication(t)
	mockApp.EXPECT().MakeSession().Return(first).Once()
	mockApp.EXPECT().MakeSession().Return(second).Once()

	tests := []struct {
		name string
		app  foundation.Application
		want []contractssession.Manager
	}{
		{name: "returns nil when the provider never registered", want: []contractssession.Manager{nil, nil}},
		{name: "resolves the new instance after the binding is dropped", app: mockApp, want: []contractssession.Manager{first, second}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			useRegisteredApp(t, tt.app)

			got := []contractssession.Manager{makeSession(), makeSession()}

			for i := range tt.want {
				assert.True(t, tt.want[i] == got[i], "call %d returned the wrong instance", i+1)
			}
		})
	}
}

func useRegisteredApp(t *testing.T, app foundation.Application) {
	t.Helper()

	previous := registeredApp
	registeredApp = app
	t.Cleanup(func() {
		registeredApp = previous
	})
}
