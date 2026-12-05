package ai

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"

	contractsai "github.com/goravel/framework/contracts/ai"
	"github.com/goravel/framework/contracts/binding"
	contractsconsole "github.com/goravel/framework/contracts/console"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	mocksai "github.com/goravel/framework/mocks/ai"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksfilesystem "github.com/goravel/framework/mocks/filesystem"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mockshttpclient "github.com/goravel/framework/mocks/http/client"
)

type ServiceProviderTestSuite struct {
	suite.Suite
}

func TestServiceProviderTestSuite(t *testing.T) {
	suite.Run(t, &ServiceProviderTestSuite{})
}

func (s *ServiceProviderTestSuite) TestRelationship() {
	provider := &ServiceProvider{}

	relationship := provider.Relationship()
	s.Equal(binding.Relationship{
		Bindings:     []string{binding.AI},
		Dependencies: binding.Bindings[binding.AI].Dependencies,
	}, relationship)
}

func (s *ServiceProviderTestSuite) TestRegister() {
	var (
		mockApp         *mocksfoundation.Application
		mockCallbackApp *mocksfoundation.Application
		mockConfig      *mocksconfig.Config
		callback        func(contractsfoundation.Application) (any, error)
	)

	beforeEach := func() {
		previousApp := registeredApp
		s.T().Cleanup(func() {
			registeredApp = previousApp
		})

		mockApp = mocksfoundation.NewApplication(s.T())
		mockCallbackApp = mocksfoundation.NewApplication(s.T())
		mockConfig = mocksconfig.NewConfig(s.T())

		provider := &ServiceProvider{}
		mockApp.EXPECT().Singleton(binding.AI, mock.MatchedBy(func(cb any) bool {
			typedCallback, ok := cb.(func(contractsfoundation.Application) (any, error))
			if !ok {
				return false
			}
			callback = typedCallback
			return true
		})).Once()
		provider.Register(mockApp)
		s.Require().NotNil(callback)
		s.True(registeredApp == mockApp, "Register must keep the application it receives")
	}

	tests := []struct {
		name        string
		setup       func()
		expectError error
	}{
		{
			name: "binds application",
			setup: func() {
				mockCallbackApp.EXPECT().MakeConfig().Return(mockConfig).Once()
				mockConfig.EXPECT().
					UnmarshalKey("ai", mock.MatchedBy(func(rawVal any) bool {
						_, ok := rawVal.(*contractsai.Config)
						return ok
					})).
					RunAndReturn(func(_ string, rawVal any) error {
						*rawVal.(*contractsai.Config) = contractsai.Config{Default: "default"}
						return nil
					}).
					Once()
			},
		},
		{
			name: "returns error when config cannot be unmarshaled",
			setup: func() {
				mockCallbackApp.EXPECT().MakeConfig().Return(mockConfig).Once()
				mockConfig.EXPECT().
					UnmarshalKey("ai", mock.MatchedBy(func(rawVal any) bool {
						_, ok := rawVal.(*contractsai.Config)
						return ok
					})).
					Return(assert.AnError).
					Once()
			},
			expectError: assert.AnError,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			beforeEach()
			tt.setup()

			instance, err := callback(mockCallbackApp)
			s.Equal(tt.expectError, err)
			if tt.expectError != nil {
				s.Nil(instance)
				return
			}
			s.IsType(&Application{}, instance)
			s.Equal(contractsai.Config{Default: "default"}, instance.(*Application).config)
		})
	}
}

func (s *ServiceProviderTestSuite) TestBoot() {
	provider := &ServiceProvider{}
	mockApp := mocksfoundation.NewApplication(s.T())
	mockApp.EXPECT().Commands(mock.MatchedBy(func(commands []contractsconsole.Command) bool {
		if len(commands) != 2 {
			return false
		}

		signatures := make(map[string]bool, len(commands))
		for _, command := range commands {
			if command == nil {
				return false
			}
			signatures[command.Signature()] = true
		}

		return signatures["make:agent"] && signatures["make:tool"]
	})).Once()

	provider.Boot(mockApp)
}

func TestMakeFacades(t *testing.T) {
	firstAI, secondAI := mocksai.NewAI(t), mocksai.NewAI(t)
	firstStorage, secondStorage := mocksfilesystem.NewStorage(t), mocksfilesystem.NewStorage(t)
	firstHTTP, secondHTTP := mockshttpclient.NewFactory(t), mockshttpclient.NewFactory(t)

	tests := []struct {
		name   string
		expect func(t *testing.T)
	}{
		{
			name: "returns nil when the provider never registered",
			expect: func(t *testing.T) {
				registeredApp = nil

				assert.Nil(t, makeAI())
				assert.Nil(t, makeStorage())
				assert.Nil(t, makeHttp())
			},
		},
		{
			name: "resolves on every use",
			expect: func(t *testing.T) {
				app := useApplication(t)
				app.EXPECT().MakeAI().Return(firstAI).Once()
				app.EXPECT().MakeAI().Return(secondAI).Once()
				app.EXPECT().MakeStorage().Return(firstStorage).Once()
				app.EXPECT().MakeStorage().Return(secondStorage).Once()
				app.EXPECT().MakeHttp().Return(firstHTTP).Once()
				app.EXPECT().MakeHttp().Return(secondHTTP).Once()

				assert.True(t, makeAI() == firstAI, "first makeAI call must return the first instance")
				assert.True(t, makeAI() == secondAI, "second makeAI call must return the second instance")
				assert.True(t, makeStorage() == firstStorage, "first makeStorage call must return the first instance")
				assert.True(t, makeStorage() == secondStorage, "second makeStorage call must return the second instance")
				assert.True(t, makeHttp() == firstHTTP, "first makeHttp call must return the first instance")
				assert.True(t, makeHttp() == secondHTTP, "second makeHttp call must return the second instance")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			previousApp := registeredApp
			t.Cleanup(func() {
				registeredApp = previousApp
			})

			tt.expect(t)
		})
	}
}

// useApplication registers a mock application for the test and restores the
// previous one when it ends.
func useApplication(t *testing.T) *mocksfoundation.Application {
	t.Helper()

	previousApp := registeredApp
	app := mocksfoundation.NewApplication(t)
	registeredApp = app
	t.Cleanup(func() {
		registeredApp = previousApp
	})

	return app
}
