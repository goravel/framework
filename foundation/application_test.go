package foundation

import (
	"context"
	"errors"
	"html/template"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/stats"

	frameworkconfig "github.com/goravel/framework/config"
	"github.com/goravel/framework/contracts/binding"
	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/contracts/foundation"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/contracts/validation"
	consolepkg "github.com/goravel/framework/foundation/console"
	foundationjson "github.com/goravel/framework/foundation/json"
	mocksconfig "github.com/goravel/framework/mocks/config"
	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksevent "github.com/goravel/framework/mocks/event"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mocksroute "github.com/goravel/framework/mocks/route"
	mocksview "github.com/goravel/framework/mocks/view"
	"github.com/goravel/framework/support"
	"github.com/goravel/framework/support/color"
)

type ApplicationTestSuite struct {
	suite.Suite
	app    *Application
	cancel context.CancelFunc
}

func TestApplicationTestSuite(t *testing.T) {
	suite.Run(t, new(ApplicationTestSuite))
}

func (s *ApplicationTestSuite) SetupTest() {
	ctx, cancel := context.WithCancel(context.Background())

	s.app = &Application{
		Container:     NewContainer(),
		ctx:           ctx,
		cancel:        cancel,
		publishes:     make(map[string]map[string]string),
		publishGroups: make(map[string]map[string]string),
	}
	s.cancel = cancel

	App = s.app
}

func (s *ApplicationTestSuite) TestAddPublishGroup() {
	s.app.addPublishGroup("public", map[string]string{
		"config.go": "config.go",
	})
	s.Equal(1, len(s.app.publishGroups["public"]))

	s.app.addPublishGroup("public", map[string]string{
		"config.go":  "config1.go",
		"config1.go": "config1.go",
	})
	s.Equal(2, len(s.app.publishGroups["public"]))
	s.Equal("config1.go", s.app.publishGroups["public"]["config.go"])
}

func (s *ApplicationTestSuite) TestBasePath() {
	s.Contains(s.app.BasePath("goravel.go"), filepath.Join("framework", "goravel.go"))
}

func (s *ApplicationTestSuite) TestConfigPath() {
	s.Contains(s.app.ConfigPath("goravel.go"), filepath.Join("framework", "config", "goravel.go"))
}

func (s *ApplicationTestSuite) TestConfigureCallback() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "with callback",
			setup: func() {
				called := false
				builder := NewApplicationBuilder(s.app)
				builder.callback = func() {
					called = true
				}
				s.app.builder = builder
				s.app.configureCallback()
				s.True(called)
			},
		},
		{
			name: "without callback",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.callback = nil
				s.app.builder = builder
				s.app.configureCallback() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureCommands() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without commands function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.commands = nil
				s.app.builder = builder
				s.app.configureCommands() // Should not panic
			},
		},
		{
			name: "with empty commands",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.commands = func() []console.Command {
					return []console.Command{}
				}
				s.app.builder = builder
				s.app.configureCommands() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestBuild() {
	hooks := map[string][]console.CommandHook{"migrate": {mocksconsole.NewCommandHook(s.T())}}

	mockConfig := mocksconfig.NewConfig(s.T())
	mockConfig.EXPECT().GetString("app.timezone", "UTC").Return("UTC").Once()
	mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{}).Once()
	s.app.Instance(binding.Config, mockConfig)

	mockArtisan := mocksconsole.NewArtisan(s.T())
	mockArtisan.EXPECT().Register(mock.Anything).Return().Once()
	mockArtisan.EXPECT().Run(os.Args, true).Return(nil).Once()
	s.app.Instance(binding.Artisan, mockArtisan)

	mockRepo := mocksfoundation.NewProviderRepository(s.T())
	mockRepo.EXPECT().Register(s.app).Run(func(_ foundation.Application) {
		// The console provider reads the hooks while registering, so Build
		// must have run the WithCommandHooks callback by now.
		s.Equal(hooks, s.app.CommandHooks())
	}).Return(nil).Once()
	mockRepo.EXPECT().Boot(s.app).Return().Once()
	mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
	s.app.providerRepository = mockRepo

	builder := NewApplicationBuilder(s.app)
	builder.commandHooks = func() map[string][]console.CommandHook { return hooks }
	s.app.builder = builder
	s.app.SetJson(foundationjson.New())

	built := s.app.Build()
	defer s.app.cancel()

	s.Same(s.app, built)
	s.Equal(hooks, s.app.CommandHooks())
}

func (s *ApplicationTestSuite) TestDefaultCommandsRegistersMaintenanceCommandsWithRouteFacade() {
	s.app.SetJson(foundationjson.New())
	s.app.Instance(binding.Route, mocksroute.NewRoute(s.T()))

	commands := s.app.defaultCommands()

	s.Contains(commandSignatures(commands), "up")
	s.Contains(commandSignatures(commands), "down")
}

func (s *ApplicationTestSuite) TestDefaultCommandsDoesNotRegisterMaintenanceCommandsWithoutRouteFacade() {
	s.app.SetJson(foundationjson.New())

	commands := s.app.defaultCommands()

	s.NotContains(commandSignatures(commands), "up")
	s.NotContains(commandSignatures(commands), "down")
}

func (s *ApplicationTestSuite) TestCommandsAppliesAllowlistFilter() {
	tests := []struct {
		name     string
		allow    []string
		expected []string
		notHave  []string
	}{
		{
			name:     "nil allowlist keeps all",
			allow:    nil,
			expected: []string{"about", "env:encrypt", "env:decrypt", "make:test", "make:package", "make:provider", "package:install", "package:uninstall", "vendor:publish"},
			notHave:  nil,
		},
		{
			name:     "empty allowlist drops all",
			allow:    []string{},
			expected: []string{},
			notHave:  []string{"about", "env:encrypt", "make:test"},
		},
		{
			name:     "exact signature",
			allow:    []string{"env:encrypt"},
			expected: []string{"env:encrypt"},
			notHave:  []string{"env:decrypt", "about", "make:test"},
		},
		{
			name:     "glob prefix",
			allow:    []string{"env:*"},
			expected: []string{"env:encrypt", "env:decrypt"},
			notHave:  []string{"about", "make:test", "vendor:publish"},
		},
		{
			name:     "glob prefix including bare",
			allow:    []string{"make:*"},
			expected: []string{"make:test", "make:package", "make:provider"},
			notHave:  []string{"env:encrypt", "about"},
		},
		{
			name:     "mixed exact and glob",
			allow:    []string{"vendor:publish", "env:*"},
			expected: []string{"env:encrypt", "env:decrypt", "vendor:publish"},
			notHave:  []string{"about", "make:test"},
		},
		{
			name:     "question mark is literal",
			allow:    []string{"env:?ncrypt"},
			expected: []string{},
			notHave:  []string{"env:encrypt", "env:decrypt"},
		},
		{
			name:     "whitespace only entries are ignored",
			allow:    []string{"  ", ""},
			expected: []string{},
			notHave:  []string{"about", "env:encrypt"},
		},
		{
			name:     "category is not matched",
			allow:    []string{"make"},
			expected: []string{},
			notHave:  []string{"make:test", "make:package", "make:provider"},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			s.app.SetJson(foundationjson.New())
			s.app.commandsFilter = tt.allow

			mockArtisan := mocksconsole.NewArtisan(s.T())
			mockArtisan.EXPECT().Register(mock.MatchedBy(func(cmds []console.Command) bool {
				got := commandSignatures(cmds)
				for _, expected := range tt.expected {
					if !slices.Contains(got, expected) {
						return false
					}
				}
				for _, notExpected := range tt.notHave {
					if slices.Contains(got, notExpected) {
						return false
					}
				}
				return true
			})).Once()
			s.app.Instance(binding.Artisan, mockArtisan)

			s.app.Commands(s.app.defaultCommands())
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureCommandsAppliesFilter() {
	mockConfig := mocksconfig.NewConfig(s.T())
	s.app.Instance(binding.Config, mockConfig)

	userCmdA := &fakeCommand{signature: "user:a"}
	userCmdB := &fakeCommand{signature: "user:b"}
	userCmdC := &fakeCommand{signature: "user:c"}

	mockArtisan := mocksconsole.NewArtisan(s.T())
	// Only userCmdA and userCmdC survive the filter; the assertion verifies
	// that userCmdB is dropped.
	mockArtisan.EXPECT().Register(mock.MatchedBy(func(cmds []console.Command) bool {
		sigs := make([]string, 0, len(cmds))
		for _, c := range cmds {
			sigs = append(sigs, c.Signature())
		}
		return slices.Contains(sigs, "user:a") &&
			slices.Contains(sigs, "user:c") &&
			!slices.Contains(sigs, "user:b")
	})).Once()
	s.app.Instance(binding.Artisan, mockArtisan)

	builder := NewApplicationBuilder(s.app)
	builder.commands = func() []console.Command {
		return []console.Command{userCmdA, userCmdB, userCmdC}
	}
	builder.commandsFilter = func() []string {
		return []string{"user:a", "user:c"}
	}
	s.app.builder = builder
	s.app.commandsFilter = builder.commandsFilter()

	s.app.configureCommands()
}

type fakeCommand struct {
	console.Command
	signature string
}

func (f *fakeCommand) Signature() string { return f.signature }

func commandSignatures(commands []console.Command) []string {
	signatures := make([]string, 0, len(commands))
	for _, command := range commands {
		signatures = append(signatures, command.Signature())
	}

	return signatures
}

func (s *ApplicationTestSuite) TestConfigureCustomConfig() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "with config",
			setup: func() {
				called := false
				builder := NewApplicationBuilder(s.app)
				builder.config = func() {
					called = true
				}
				s.app.builder = builder
				s.app.configureCustomConfig()
				s.True(called)
			},
		},
		{
			name: "without config",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.config = nil
				s.app.builder = builder
				s.app.configureCustomConfig() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureEventListeners() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without event function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.eventToListeners = nil
				s.app.builder = builder
				s.app.configureEventListeners() // Should not panic
			},
		},
		{
			name: "with empty events",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.eventToListeners = func() map[event.Event][]event.Listener {
					return map[event.Event][]event.Listener{}
				}
				s.app.builder = builder
				s.app.configureEventListeners() // Should not panic
			},
		},
		{
			name: "with empty registrations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.eventListeners = func() []event.Registration { return nil }
				s.app.builder = builder
				s.app.configureEventListeners() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureEventListeners_WithEventListeners() {
	s.Run("registrations reach Listen in order", func() {
		s.SetupTest()

		listener := mocksevent.NewListener(s.T())
		deprecatedEvent := mocksevent.NewEvent(s.T())
		eventToListeners := map[event.Event][]event.Listener{deprecatedEvent: {listener}}

		eventFacade := mocksevent.NewInstance(s.T())
		register := eventFacade.EXPECT().Register(eventToListeners).Return().Once()
		first := eventFacade.EXPECT().Listen(mock.MatchedBy(func(registration event.Registration) bool {
			return registration.Target.Name() == "order.shipped" && len(registration.Listeners) == 1
		})).Return(nil).Once().NotBefore(register)
		eventFacade.EXPECT().Listen(mock.MatchedBy(func(registration event.Registration) bool {
			return registration.Target.Name() == "user.*" && len(registration.Listeners) == 1
		})).Return(nil).Once().NotBefore(first)
		s.app.Instance(binding.Event, eventFacade)

		builder := NewApplicationBuilder(s.app)
		builder.eventToListeners = func() map[event.Event][]event.Listener {
			return eventToListeners
		}
		builder.eventListeners = func() []event.Registration {
			return []event.Registration{
				event.On(event.Name("order.shipped"), listener),
				event.On(event.Name("user.*"), listener),
			}
		}
		s.app.builder = builder

		s.app.configureEventListeners()
	})

	s.Run("a registration error is reported and Build keeps going", func() {
		s.SetupTest()

		listener := mocksevent.NewListener(s.T())
		eventFacade := mocksevent.NewInstance(s.T())
		eventFacade.EXPECT().Listen(mock.MatchedBy(func(registration event.Registration) bool {
			return registration.Target.Name() == "order.shipped"
		})).Return(errors.New("boom")).Once()
		eventFacade.EXPECT().Listen(mock.MatchedBy(func(registration event.Registration) bool {
			return registration.Target.Name() == "user.*"
		})).Return(nil).Once()
		s.app.Instance(binding.Event, eventFacade)

		builder := NewApplicationBuilder(s.app)
		builder.eventListeners = func() []event.Registration {
			return []event.Registration{
				event.OnFunc(event.Name("order.shipped"), nil),
				event.On(event.Name("user.*"), listener),
			}
		}
		s.app.builder = builder

		output := color.CaptureOutput(func(io.Writer) {
			s.app.configureEventListeners()
		})

		s.Contains(output, "failed to register event listeners: boom")
	})

	s.Run("the closure form reaches Listen", func() {
		s.SetupTest()

		eventFacade := mocksevent.NewInstance(s.T())
		// testify cannot compare func values, so match the form instead.
		eventFacade.EXPECT().Listen(mock.MatchedBy(func(registration event.Registration) bool {
			return registration.Target.Event() != nil && len(registration.Handlers) == 1
		})).Return(nil).Once()
		s.app.Instance(binding.Event, eventFacade)

		builder := NewApplicationBuilder(s.app)
		builder.eventListeners = func() []event.Registration {
			return []event.Registration{event.Handle(func(evt *orderShippedEvent) error { return nil })}
		}
		s.app.builder = builder

		s.app.configureEventListeners()
	})

	s.Run("no event facade is reported once", func() {
		s.SetupTest()

		listener := mocksevent.NewListener(s.T())
		builder := NewApplicationBuilder(s.app)
		builder.eventListeners = func() []event.Registration {
			return []event.Registration{event.On(event.Name("order.shipped"), listener)}
		}
		s.app.builder = builder

		output := color.CaptureOutput(func(io.Writer) {
			s.app.configureEventListeners()
		})

		s.Contains(output, "Event facade not found")
	})
}

func (s *ApplicationTestSuite) TestConfigureGrpc() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without grpc configurations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.grpcClientCredentials = nil
				builder.grpcClientInterceptors = nil
				builder.grpcServerCredentials = nil
				builder.grpcServerInterceptors = nil
				builder.grpcClientStatsHandlers = nil
				builder.grpcServerStatsHandlers = nil
				s.app.builder = builder
				s.app.configureGrpc() // Should not panic
			},
		},
		{
			name: "with empty grpc configurations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.grpcClientCredentials = func() map[string]credentials.TransportCredentials {
					return map[string]credentials.TransportCredentials{}
				}
				builder.grpcClientInterceptors = func() map[string][]grpc.UnaryClientInterceptor {
					return map[string][]grpc.UnaryClientInterceptor{}
				}
				builder.grpcServerCredentials = func() credentials.TransportCredentials { return nil }
				builder.grpcServerInterceptors = func() []grpc.UnaryServerInterceptor {
					return []grpc.UnaryServerInterceptor{}
				}
				builder.grpcClientStatsHandlers = func() map[string][]stats.Handler {
					return map[string][]stats.Handler{}
				}
				builder.grpcServerStatsHandlers = func() []stats.Handler {
					return []stats.Handler{}
				}
				s.app.builder = builder
				s.app.configureGrpc() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureJobs() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without jobs function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.jobs = nil
				s.app.builder = builder
				s.app.configureJobs() // Should not panic
			},
		},
		{
			name: "with empty jobs",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.jobs = func() []queue.Job {
					return []queue.Job{}
				}
				s.app.builder = builder
				s.app.configureJobs() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureMiddleware() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without middleware function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.middleware = nil
				s.app.builder = builder
				s.app.configureMiddleware() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureMigrations() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without migrations function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.migrations = nil
				s.app.builder = builder
				s.app.configureMigrations() // Should not panic
			},
		},
		{
			name: "with empty migrations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.migrations = func() []schema.Migration {
					return []schema.Migration{}
				}
				s.app.builder = builder
				s.app.configureMigrations() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigurePaths() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without paths function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.paths = nil
				s.app.builder = builder
				s.app.configurePaths() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureRoutes() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "with routes",
			setup: func() {
				called := false
				builder := NewApplicationBuilder(s.app)
				builder.routes = func() {
					called = true
				}
				s.app.builder = builder
				s.app.configureRoutes()
				s.True(called)
			},
		},
		{
			name: "without routes",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.routes = nil
				s.app.builder = builder
				s.app.configureRoutes() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureRunners() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without runners",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.runners = nil
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners() // Should not panic
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
		{
			name: "with runners from builder",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(1, len(s.app.runnersToRun))
				s.Equal("test-runner", s.app.runnersToRun[0].signature)
			},
		},
		{
			name: "with runners that should not run",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(false).Once()

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
		{
			name: "with runners from service provider",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("provider-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()

				serviceProvider := mocksfoundation.NewServiceProviderWithRunners(s.T())
				serviceProvider.EXPECT().Runners(s.app).Return([]foundation.Runner{runner}).Once()

				builder := NewApplicationBuilder(s.app)
				builder.runners = nil
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{serviceProvider}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(1, len(s.app.runnersToRun))
				s.Equal("provider-runner", s.app.runnersToRun[0].signature)
			},
		},
		{
			name: "skip already booted runners",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner}
				}
				s.app.builder = builder
				s.app.bootedRunners = []string{"test-runner"}
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
		{
			name: "skip runner listed in app.disabled_runners (builder)",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()

				mockConfig := mocksconfig.NewConfig(s.T())
				mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{"test-runner"}).Once()
				s.app.Instance(binding.Config, mockConfig)

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
		{
			name: "skip runner listed in app.disabled_runners (service provider)",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("provider-runner").Once()

				mockConfig := mocksconfig.NewConfig(s.T())
				mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{"provider-runner"}).Once()
				s.app.Instance(binding.Config, mockConfig)

				serviceProvider := mocksfoundation.NewServiceProviderWithRunners(s.T())
				serviceProvider.EXPECT().Runners(s.app).Return([]foundation.Runner{runner}).Once()

				builder := NewApplicationBuilder(s.app)
				builder.runners = nil
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{serviceProvider}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
		{
			name: "empty app.disabled_runners runs all eligible runners",
			setup: func() {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()

				mockConfig := mocksconfig.NewConfig(s.T())
				mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{}).Once()
				s.app.Instance(binding.Config, mockConfig)

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(1, len(s.app.runnersToRun))
				s.Equal("test-runner", s.app.runnersToRun[0].signature)
			},
		},
		{
			name: "wildcard pattern in app.disabled_runners skips matching runners",
			setup: func() {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("goravel:http").Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("goravel:schedule").Once()

				runner3 := mocksfoundation.NewRunner(s.T())
				runner3.EXPECT().Signature().Return("acme:webhook").Once()
				runner3.EXPECT().ShouldRun().Return(true).Once()

				mockConfig := mocksconfig.NewConfig(s.T())
				mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{"goravel:*"}).Once()
				s.app.Instance(binding.Config, mockConfig)

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner1, runner2, runner3}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(1, len(s.app.runnersToRun))
				s.Equal("acme:webhook", s.app.runnersToRun[0].signature)
			},
		},
		{
			name: "star pattern in app.disabled_runners skips all runners",
			setup: func() {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("goravel:http").Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("acme:webhook").Once()

				mockConfig := mocksconfig.NewConfig(s.T())
				mockConfig.EXPECT().GetStringSlice("app.disabled_runners", []string{}).Return([]string{"*"}).Once()
				s.app.Instance(binding.Config, mockConfig)

				builder := NewApplicationBuilder(s.app)
				builder.runners = func() []foundation.Runner {
					return []foundation.Runner{runner1, runner2}
				}
				s.app.builder = builder
				s.app.bootedRunners = nil
				s.app.runnersToRun = nil

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureRunners()
				s.Equal(0, len(s.app.runnersToRun))
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureSchedule() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without schedule function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.schedule = nil
				s.app.builder = builder
				s.app.configureSchedule() // Should not panic
			},
		},
		{
			name: "with empty schedule",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.schedule = func() []schedule.Event {
					return []schedule.Event{}
				}
				s.app.builder = builder
				s.app.configureSchedule() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureSeeders() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without seeders function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.seeders = nil
				s.app.builder = builder
				s.app.configureSeeders() // Should not panic
			},
		},
		{
			name: "with empty seeders",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.seeders = func() []seeder.Seeder {
					return []seeder.Seeder{}
				}
				s.app.builder = builder
				s.app.configureSeeders() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureServiceProviders() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without service providers function",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.configuredServiceProviders = nil
				s.app.builder = builder

				s.app.configureServiceProviders() // Should not panic
			},
		},
		{
			name: "with empty service providers",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.configuredServiceProviders = func() []foundation.ServiceProvider {
					return []foundation.ServiceProvider{}
				}
				s.app.builder = builder

				s.app.configureServiceProviders() // Should not panic
			},
		},
		{
			name: "with service providers",
			setup: func() {
				serviceProvider := mocksfoundation.NewServiceProvider(s.T())

				builder := NewApplicationBuilder(s.app)
				builder.configuredServiceProviders = func() []foundation.ServiceProvider {
					return []foundation.ServiceProvider{serviceProvider}
				}
				s.app.builder = builder

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().Add([]foundation.ServiceProvider{serviceProvider}).Once()
				s.app.providerRepository = mockRepo

				s.app.configureServiceProviders()
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestConfigureValidation() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without validation configurations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.rules = nil
				builder.filters = nil
				s.app.builder = builder
				s.app.configureValidation() // Should not panic
			},
		},
		{
			name: "with empty validation configurations",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.rules = func() []validation.Rule {
					return []validation.Rule{}
				}
				builder.filters = func() []validation.Filter {
					return []validation.Filter{}
				}
				s.app.builder = builder
				s.app.configureValidation() // Should not panic
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

func (s *ApplicationTestSuite) TestDatabasePath() {
	s.Contains(s.app.DatabasePath("goravel.go"), filepath.Join("framework", "database", "goravel.go"))
}

func (s *ApplicationTestSuite) TestExecutablePath() {
	executable := s.app.ExecutablePath()
	s.NotEmpty(executable)
	executable2 := s.app.ExecutablePath("test")
	s.Contains(executable2, filepath.Join("framework", "test"))
	executable3 := s.app.ExecutablePath("test", "test2/test3")
	s.Contains(executable3, filepath.Join("framework", "test", "test2", "test3"))
}

func (s *ApplicationTestSuite) TestLangPath() {
	// Create a fresh container for this subtest
	app := &Application{
		Container:     NewContainer(),
		ctx:           s.app.ctx,
		publishes:     make(map[string]map[string]string),
		publishGroups: make(map[string]map[string]string),
	}

	s.Contains(app.LangPath("goravel.go"), filepath.Join("framework", "lang", "goravel.go"))
}

func (s *ApplicationTestSuite) TestModelPath() {
	s.Contains(s.app.ModelPath("goravel.go"), filepath.Join("framework", "app", "models", "goravel.go"))
}

func (s *ApplicationTestSuite) TestPath() {
	s.Contains(s.app.Path("goravel.go"), filepath.Join("framework", "app", "goravel.go"))
}

func (s *ApplicationTestSuite) TestPublicPath() {
	s.Contains(s.app.PublicPath("goravel.go"), filepath.Join("framework", "public", "goravel.go"))
}

func (s *ApplicationTestSuite) TestPublishes() {
	s.app.Publishes("github.com/goravel/sms", map[string]string{
		"config.go": "config.go",
	})
	s.Equal(1, len(s.app.publishes["github.com/goravel/sms"]))
	s.Equal(0, len(s.app.publishGroups))

	s.app.Publishes("github.com/goravel/sms", map[string]string{
		"config.go":  "config1.go",
		"config1.go": "config1.go",
	}, "public", "private")
	s.Equal(2, len(s.app.publishes["github.com/goravel/sms"]))
	s.Equal("config1.go", s.app.publishes["github.com/goravel/sms"]["config.go"])
	s.Equal(2, len(s.app.publishGroups["public"]))
	s.Equal("config1.go", s.app.publishGroups["public"]["config.go"])
	s.Equal(2, len(s.app.publishGroups["private"]))
}

func (s *ApplicationTestSuite) TestResourcePath() {
	s.Contains(s.app.ResourcePath("goravel.go"), filepath.Join("framework", "resources", "goravel.go"))
}

func (s *ApplicationTestSuite) TestStart() {
	tests := []struct {
		name        string
		setup       func() []foundation.Runner
		expectPanic bool
	}{
		{
			name: "happy path",
			setup: func() []foundation.Runner {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()
				runner.EXPECT().Run().Return(nil).Once()
				runner.EXPECT().Shutdown().Return(nil).Once()

				return []foundation.Runner{runner}
			},
			expectPanic: false,
		},
		{
			name: "failed to run",
			setup: func() []foundation.Runner {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()
				runner.EXPECT().Run().Return(assert.AnError).Once()

				return []foundation.Runner{runner}
			},
			expectPanic: true,
		},
		{
			name: "should not be run",
			setup: func() []foundation.Runner {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(false).Once()

				return []foundation.Runner{runner}
			},
			expectPanic: false,
		},
		{
			name: "multiple runners all successful",
			setup: func() []foundation.Runner {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("test-runner-1").Once()
				runner1.EXPECT().ShouldRun().Return(true).Once()
				runner1.EXPECT().Run().Return(nil).Once()
				runner1.EXPECT().Shutdown().Return(nil).Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("test-runner-2").Once()
				runner2.EXPECT().ShouldRun().Return(true).Once()
				runner2.EXPECT().Run().Return(nil).Once()
				runner2.EXPECT().Shutdown().Return(nil).Once()

				runner3 := mocksfoundation.NewRunner(s.T())
				runner3.EXPECT().Signature().Return("test-runner-3").Once()
				runner3.EXPECT().ShouldRun().Return(true).Once()
				runner3.EXPECT().Run().Return(nil).Once()
				runner3.EXPECT().Shutdown().Return(nil).Once()

				return []foundation.Runner{runner1, runner2, runner3}
			},
			expectPanic: false,
		},
		{
			name: "multiple runners with one failure",
			setup: func() []foundation.Runner {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("test-runner-1").Once()
				runner1.EXPECT().ShouldRun().Return(true).Once()
				runner1.EXPECT().Run().Return(nil).Once()
				runner1.EXPECT().Shutdown().Return(nil).Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("test-runner-2").Once()
				runner2.EXPECT().ShouldRun().Return(true).Once()
				runner2.EXPECT().Run().RunAndReturn(func() error {
					time.Sleep(1 * time.Second)
					return assert.AnError
				}).Once()

				return []foundation.Runner{runner1, runner2}
			},
			expectPanic: true,
		},
		{
			name: "multiple runners with mixed should run",
			setup: func() []foundation.Runner {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("test-runner-1").Once()
				runner1.EXPECT().ShouldRun().Return(true).Once()
				runner1.EXPECT().Run().Return(nil).Once()
				runner1.EXPECT().Shutdown().Return(nil).Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("test-runner-2").Once()
				runner2.EXPECT().ShouldRun().Return(false).Once()

				runner3 := mocksfoundation.NewRunner(s.T())
				runner3.EXPECT().Signature().Return("test-runner-3").Once()
				runner3.EXPECT().ShouldRun().Return(true).Once()
				runner3.EXPECT().Run().Return(nil).Once()
				runner3.EXPECT().Shutdown().Return(nil).Once()

				return []foundation.Runner{runner1, runner2, runner3}
			},
			expectPanic: false,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			runners := tt.setup()
			serviceProvider := mocksfoundation.NewServiceProviderWithRunners(s.T())
			serviceProvider.EXPECT().Runners(s.app).Return(runners).Once()

			mockRepo := mocksfoundation.NewProviderRepository(s.T())
			mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{
				serviceProvider,
			}).Once()

			s.app.builder = NewApplicationBuilder(s.app)
			s.app.providerRepository = mockRepo
			s.app.bootedRunners = nil
			s.app.runnersToRun = nil
			s.app.configureRunners()

			if tt.expectPanic {
				// s.Panics does not work well with goroutines, so we capture the panic manually
				panicChan := make(chan interface{}, 1)
				go func() {
					defer func() {
						if r := recover(); r != nil {
							panicChan <- r
						}
					}()
					s.app.Start()
				}()

				select {
				case <-panicChan:
					// Panic occurred as expected
				case <-time.After(5 * time.Second):
					s.Fail("expected panic but none occurred")
				}
			} else {
				// Only trigger cancel for non-panic cases
				// For panic cases, the error handling will call cancel automatically
				cancel := s.cancel
				go func() {
					time.Sleep(2 * time.Second) // Wait for goroutines to start
					cancel()
				}()

				s.NotPanics(func() {
					s.app.Start()
				})
			}
		})
	}
}

func (s *ApplicationTestSuite) TestStart_ShutdownPriorityOrdering() {
	shutdowns := make(chan string, 3)

	s.app.runnersToRun = []*RunnerWithInfo{
		{signature: "late", runner: &orderedRunner{signature: "late", priority: 100, shutdowns: shutdowns}},
		{signature: "workload-a", runner: &orderedRunner{signature: "workload-a", shutdowns: shutdowns}},
		{signature: "workload-b", runner: &orderedRunner{signature: "workload-b", shutdowns: shutdowns}},
	}

	go func() {
		time.Sleep(100 * time.Millisecond)
		s.app.cancel()
	}()

	s.app.Start()

	close(shutdowns)
	var order []string
	for signature := range shutdowns {
		order = append(order, signature)
	}

	s.Len(order, 3)
	s.Equal("late", order[2])
	s.ElementsMatch([]string{"workload-a", "workload-b"}, order[:2])
}

func (s *ApplicationTestSuite) TestStoragePath() {
	s.Contains(s.app.StoragePath("goravel.go"), filepath.Join("framework", "storage", "goravel.go"))
}

func (s *ApplicationTestSuite) TestShutdown() {
	tests := []struct {
		name        string
		setup       func() []foundation.Runner
		expectError bool
	}{
		{
			name: "shutdown with no runners",
			setup: func() []foundation.Runner {
				return []foundation.Runner{}
			},
			expectError: false,
		},
		{
			name: "shutdown with running runners",
			setup: func() []foundation.Runner {
				runner := mocksfoundation.NewRunner(s.T())
				runner.EXPECT().Signature().Return("test-runner").Once()
				runner.EXPECT().ShouldRun().Return(true).Once()
				runner.EXPECT().Run().Return(nil).Once()
				runner.EXPECT().Shutdown().Return(nil).Once()

				return []foundation.Runner{runner}
			},
			expectError: false,
		},
		{
			name: "shutdown with multiple runners",
			setup: func() []foundation.Runner {
				runner1 := mocksfoundation.NewRunner(s.T())
				runner1.EXPECT().Signature().Return("test-runner-1").Once()
				runner1.EXPECT().ShouldRun().Return(true).Once()
				runner1.EXPECT().Run().Return(nil).Once()
				runner1.EXPECT().Shutdown().Return(nil).Once()

				runner2 := mocksfoundation.NewRunner(s.T())
				runner2.EXPECT().Signature().Return("test-runner-2").Once()
				runner2.EXPECT().ShouldRun().Return(true).Once()
				runner2.EXPECT().Run().Return(nil).Once()
				runner2.EXPECT().Shutdown().Return(nil).Once()

				return []foundation.Runner{runner1, runner2}
			},
			expectError: false,
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			runners := tt.setup()

			var err error

			if len(runners) > 0 {
				serviceProvider := mocksfoundation.NewServiceProviderWithRunners(s.T())
				serviceProvider.EXPECT().Runners(s.app).Return(runners).Once()

				mockRepo := mocksfoundation.NewProviderRepository(s.T())
				mockRepo.EXPECT().GetBooted().Return([]foundation.ServiceProvider{
					serviceProvider,
				}).Once()

				s.app.builder = NewApplicationBuilder(s.app)
				s.app.providerRepository = mockRepo
				s.app.bootedRunners = nil
				s.app.configureRunners()

				// Start runners in the background
				startDone := make(chan struct{})
				go func() {
					defer close(startDone)
					s.app.Start()
				}()

				// Wait a moment for runners to start
				time.Sleep(50 * time.Millisecond)

				// Shutdown the application
				err = s.app.Shutdown()

				// Wait for Start() to complete before mock cleanup
				<-startDone
			} else {
				// Shutdown the application
				err = s.app.Shutdown()
			}

			if tt.expectError {
				s.Error(err)
			} else {
				s.NoError(err)

				// Verify all runners have stopped
				for _, runner := range s.app.runnersToRun {
					s.False(runner.running.Load())
				}
			}
		})
	}
}

// TestRunnerWithInfoRaceFreedom tests that RunnerWithInfo operations are race-free
func TestRunnerWithInfoRaceFreedom(t *testing.T) {
	runner := &RunnerWithInfo{
		signature: "test-runner",
	}

	var wg sync.WaitGroup

	// Simulate multiple goroutines accessing running field
	for i := 0; i < 10; i++ {
		wg.Go(func() {
			for j := 0; j < 100; j++ {
				runner.running.Store(true)
				time.Sleep(1 * time.Millisecond)
				_ = runner.running.Load()
				runner.running.Store(false)
			}
		})
	}

	// Simulate multiple goroutines calling doneOnce
	for i := 0; i < 10; i++ {
		wg.Go(func() {
			runner.doneOnce.Do(func() {
				// This should only be called once
			})
		})
	}

	wg.Wait()

	// Verify final state
	assert.False(t, runner.running.Load())
}

// TestDoneOnceGuarantee verifies that runnerWg.Done() is called exactly once
func TestDoneOnceGuarantee(t *testing.T) {
	runner := &RunnerWithInfo{
		signature: "test-runner",
	}

	var wg sync.WaitGroup
	counter := 0
	var mu sync.Mutex

	// Simulate multiple goroutines trying to call Done
	for i := 0; i < 100; i++ {
		wg.Go(func() {
			runner.doneOnce.Do(func() {
				mu.Lock()
				counter++
				mu.Unlock()
			})
		})
	}

	wg.Wait()

	// Verify counter was incremented exactly once
	assert.Equal(t, 1, counter, "doneOnce should ensure the function is called exactly once")
}

func backupSetEnvGlobalState(t *testing.T) {
	originalArgs := append([]string(nil), os.Args...)
	originalRuntimeMode := support.RuntimeMode
	originalDontVerifyAppKey := support.DontVerifyAppKey
	originalEnvFilePath := support.EnvFilePath
	originalRelativePath := support.RelativePath

	t.Cleanup(func() {
		os.Args = originalArgs
		support.RuntimeMode = originalRuntimeMode
		support.DontVerifyAppKey = originalDontVerifyAppKey
		support.EnvFilePath = originalEnvFilePath
		support.RelativePath = originalRelativePath
	})
}

func TestGetEnvFilePath_NoPanicOnMissingValue(t *testing.T) {
	backupSetEnvGlobalState(t)

	tests := []struct {
		name string
		args []string
	}{
		{
			name: "missing value for --env at end",
			args: []string{"goravel", "--env"},
		},
		{
			name: "missing value for -env at end",
			args: []string{"goravel", "-env"},
		},
		{
			name: "missing value for -e at end",
			args: []string{"goravel", "-e"},
		},
		{
			name: "missing value for --env followed by another flag",
			args: []string{"goravel", "--env", "--ansi"},
		},
		{
			name: "missing value for -env followed by another flag",
			args: []string{"goravel", "-env", "-v"},
		},
		{
			name: "missing value for -e followed by another flag",
			args: []string{"goravel", "-e", "-v"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Args = tt.args

			assert.NotPanics(t, func() {
				assert.Equal(t, ".env", getEnvFilePath())
			})
		})
	}
}

func TestGetEnvFilePath_ParseValue(t *testing.T) {
	backupSetEnvGlobalState(t)

	tests := []struct {
		name     string
		args     []string
		expected string
	}{
		{
			name:     "parse value from --env=",
			args:     []string{"goravel", "--env=.env.testing"},
			expected: ".env.testing",
		},
		{
			name:     "parse value from -env=",
			args:     []string{"goravel", "-env=.env.dev"},
			expected: ".env.dev",
		},
		{
			name:     "parse value from -e=",
			args:     []string{"goravel", "-e=.env.staging"},
			expected: ".env.staging",
		},
		{
			name:     "parse split value from --env",
			args:     []string{"goravel", "--env", ".env.prod"},
			expected: ".env.prod",
		},
		{
			name:     "parse split value from -env",
			args:     []string{"goravel", "-env", ".env.qa"},
			expected: ".env.qa",
		},
		{
			name:     "parse split value from -e",
			args:     []string{"goravel", "-e", ".env.local"},
			expected: ".env.local",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			os.Args = tt.args
			assert.Equal(t, tt.expected, getEnvFilePath())
		})
	}
}

func TestSetEnv_DebugBinaryWithoutTestArgs(t *testing.T) {
	backupSetEnvGlobalState(t)

	support.RuntimeMode = ""
	support.DontVerifyAppKey = false
	support.EnvFilePath = ".env"
	support.RelativePath = ""
	os.Args = []string{"/tmp/__debug_bin"}

	setEnv()

	assert.Equal(t, "", support.RuntimeMode)
	assert.False(t, support.DontVerifyAppKey)
	assert.Equal(t, ".env", support.EnvFilePath)
}

func TestSetEnv_DebugBinaryWithTestArgs(t *testing.T) {
	backupSetEnvGlobalState(t)

	support.RuntimeMode = ""
	support.DontVerifyAppKey = false
	support.EnvFilePath = ".env"
	support.RelativePath = ""
	os.Args = []string{"/tmp/__debug_bin", "-test.v=true"}

	setEnv()

	assert.Equal(t, support.RuntimeTest, support.RuntimeMode)
	assert.True(t, support.DontVerifyAppKey)
}

type orderedRunner struct {
	signature string
	priority  int
	shutdowns chan<- string
}

func (r *orderedRunner) Signature() string     { return r.signature }
func (r *orderedRunner) ShouldRun() bool       { return true }
func (r *orderedRunner) Run() error            { return nil }
func (r *orderedRunner) Shutdown() error       { r.shutdowns <- r.signature; return nil }
func (r *orderedRunner) ShutdownPriority() int { return r.priority }

// compilerRoute is a route driver that implements view.Compiler.
type compilerRoute struct {
	*mocksroute.Route
	err    error
	called int
}

func (r *compilerRoute) CompileViews() error {
	r.called++

	return r.err
}

func (s *ApplicationTestSuite) TestConfigureViews() {
	tests := []struct {
		name  string
		setup func()
	}{
		{
			name: "without view funcs and without route facade",
			setup: func() {
				s.app.builder = NewApplicationBuilder(s.app)
				s.app.configureViews() // Should not panic
			},
		},
		{
			name: "empty view funcs are ignored",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.viewFuncs = func() template.FuncMap { return nil }
				s.app.builder = builder
				s.app.configureViews() // Should not touch the view facade, which is not bound
			},
		},
		{
			name: "view funcs are added to the view facade",
			setup: func() {
				mockView := mocksview.NewView(s.T())
				mockView.EXPECT().AddFuncs(mock.MatchedBy(func(funcs template.FuncMap) bool {
					_, ok := funcs["upper"]
					return ok && len(funcs) == 1
				})).Return().Once()
				s.app.Instance(binding.View, mockView)

				builder := NewApplicationBuilder(s.app)
				builder.viewFuncs = func() template.FuncMap {
					return template.FuncMap{"upper": func(v string) string { return v }}
				}
				s.app.builder = builder
				s.app.configureViews()
			},
		},
		{
			name: "view funcs without view facade do not panic",
			setup: func() {
				builder := NewApplicationBuilder(s.app)
				builder.viewFuncs = func() template.FuncMap {
					return template.FuncMap{"upper": func(v string) string { return v }}
				}
				s.app.builder = builder
				s.app.configureViews() // Should not panic
			},
		},
		{
			name: "route driver implementing view.Compiler is asked to compile",
			setup: func() {
				route := &compilerRoute{Route: mocksroute.NewRoute(s.T())}
				s.app.Instance(binding.Route, route)
				s.app.builder = NewApplicationBuilder(s.app)
				s.app.configureViews()
				s.Equal(1, route.called)
			},
		},
		{
			name: "compile error is reported without panicking",
			setup: func() {
				route := &compilerRoute{Route: mocksroute.NewRoute(s.T()), err: errors.New("parse failed")}
				s.app.Instance(binding.Route, route)
				s.app.builder = NewApplicationBuilder(s.app)
				s.app.configureViews() // Should not panic
				s.Equal(1, route.called)
			},
		},
		{
			name: "route driver without view.Compiler is left alone",
			setup: func() {
				s.app.Instance(binding.Route, mocksroute.NewRoute(s.T()))
				s.app.builder = NewApplicationBuilder(s.app)
				s.app.configureViews() // The mock asserts that nothing was called
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			tt.setup()
		})
	}
}

const refreshProbeBinding = "refresh.probe"

func (s *ApplicationTestSuite) TestFlushProviderState() {
	tests := []struct {
		name  string
		setup func(first, second *mocksfoundation.ServiceProviderWithFlushState, plain *mocksfoundation.ServiceProvider) []foundation.ServiceProvider
	}{
		{
			name: "flushes the booted providers in reverse boot order",
			setup: func(first, second *mocksfoundation.ServiceProviderWithFlushState, plain *mocksfoundation.ServiceProvider) []foundation.ServiceProvider {
				mock.InOrder(
					second.EXPECT().FlushState(s.app).Return().Once(),
					first.EXPECT().FlushState(s.app).Return().Once(),
				)

				return []foundation.ServiceProvider{first, plain, second}
			},
		},
		{
			name: "does nothing when no provider is booted",
			setup: func(*mocksfoundation.ServiceProviderWithFlushState, *mocksfoundation.ServiceProviderWithFlushState, *mocksfoundation.ServiceProvider) []foundation.ServiceProvider {
				return nil
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			first := mocksfoundation.NewServiceProviderWithFlushState(s.T())
			second := mocksfoundation.NewServiceProviderWithFlushState(s.T())
			plain := mocksfoundation.NewServiceProvider(s.T())

			repository := mocksfoundation.NewProviderRepository(s.T())
			repository.EXPECT().GetBooted().Return(tt.setup(first, second, plain)).Once()
			s.app.providerRepository = repository

			s.app.flushProviderState()
		})
	}
}

// newRefreshApp builds the application with a real provider repository and the real base providers.
func (s *ApplicationTestSuite) newRefreshApp(providers ...foundation.ServiceProvider) {
	previousApp := App
	previousArgs := os.Args
	s.T().Cleanup(func() {
		App = previousApp
		os.Args = previousArgs
	})
	os.Args = []string{"test"}
	s.T().Setenv("APP_KEY", strings.Repeat("a", 32))

	// Fresh keeps the config instance only when it is already cached.
	s.app.Instance(binding.Config, frameworkconfig.NewApplication(filepath.Join(s.T().TempDir(), ".env")))
	s.NotNil(s.app.MakeConfig())

	s.app.providerRepository = NewProviderRepository()
	s.app.SetJson(foundationjson.New())
	s.app.RegisterBaseServiceProviders()

	builder := NewApplicationBuilder(s.app)
	builder.WithProviders(func() []foundation.ServiceProvider { return providers })
	s.app.builder = builder

	s.app.Singleton(refreshProbeBinding, func(foundation.Application) (any, error) {
		return new(int), nil
	})
	_, err := s.app.Make(refreshProbeBinding)
	s.NoError(err)

	s.app.Build()
}

func (s *ApplicationTestSuite) TestRefresh() {
	tests := []struct {
		name    string
		expect  func(flusher *mocksfoundation.ServiceProviderWithFlushState, plain *mocksfoundation.ServiceProvider)
		refresh func(booted int)
	}{
		{
			name: "flushes the booted providers after dropping the instances and before any provider registers again",
			expect: func(flusher *mocksfoundation.ServiceProviderWithFlushState, plain *mocksfoundation.ServiceProvider) {
				flush := flusher.EXPECT().FlushState(s.app).Run(func(foundation.Application) {
					_, cached := s.app.instances.Load(refreshProbeBinding)
					s.False(cached)
				}).Once()
				mock.InOrder(
					flush,
					flusher.EXPECT().Register(s.app).Return().Once(),
					flusher.EXPECT().Boot(s.app).Return().Once(),
				)
				mock.InOrder(
					flush,
					plain.EXPECT().Register(s.app).Return().Once(),
					plain.EXPECT().Boot(s.app).Return().Once(),
				)
			},
			refresh: func(int) { s.app.Refresh() },
		},
		{
			name: "aborts the refresh when a hook panics",
			expect: func(flusher *mocksfoundation.ServiceProviderWithFlushState, _ *mocksfoundation.ServiceProvider) {
				flusher.EXPECT().FlushState(s.app).Run(func(foundation.Application) { panic("flush failed") }).Once()
			},
			refresh: func(booted int) {
				s.PanicsWithValue("flush failed", s.app.Refresh)
				s.Len(s.app.providerRepository.GetBooted(), booted)
			},
		},
	}

	for _, tt := range tests {
		s.Run(tt.name, func() {
			s.SetupTest()
			flusher := mocksfoundation.NewServiceProviderWithFlushState(s.T())
			plain := mocksfoundation.NewServiceProvider(s.T())

			// The first build registers and boots both providers, in no fixed order.
			flusher.EXPECT().Register(s.app).Return().Once()
			flusher.EXPECT().Boot(s.app).Return().Once()
			plain.EXPECT().Register(s.app).Return().Once()
			plain.EXPECT().Boot(s.app).Return().Once()
			tt.expect(flusher, plain)

			s.newRefreshApp(flusher, plain)
			tt.refresh(len(s.app.providerRepository.GetBooted()))
		})
	}
}

func (s *ApplicationTestSuite) TestRefresh_FlushesAboutState() {
	consolepkg.FlushAboutState()
	s.T().Cleanup(consolepkg.FlushAboutState)

	provider := mocksfoundation.NewServiceProvider(s.T())
	provider.EXPECT().Register(s.app).Return().Times(2)
	provider.EXPECT().Boot(s.app).Run(func(app foundation.Application) {
		app.About("Refresh Test", []foundation.AboutItem{{Key: "Refresh Entry", Value: "present"}})
	}).Times(2)

	s.newRefreshApp(provider)
	s.app.Refresh()

	artisan := s.app.MakeArtisan()
	s.NotNil(artisan)

	output := color.CaptureOutput(func(io.Writer) {
		s.NoError(artisan.Call("about"))
	})

	s.Equal(1, strings.Count(output, "Refresh Entry"), output)
}

func (s *ApplicationTestSuite) TestFresh_DoesNotFlushState() {
	provider := mocksfoundation.NewServiceProviderWithFlushState(s.T())
	provider.EXPECT().Register(s.app).Return().Once()
	provider.EXPECT().Boot(s.app).Return().Once()

	s.newRefreshApp(provider)
	s.app.Fresh()
	s.app.Fresh(refreshProbeBinding)
}

func (s *ApplicationTestSuite) TestRestart_FlushesStateThroughRefresh() {
	provider := mocksfoundation.NewServiceProviderWithFlushState(s.T())
	mock.InOrder(
		provider.EXPECT().Register(s.app).Return().Once(),
		provider.EXPECT().Boot(s.app).Return().Once(),
		provider.EXPECT().FlushState(s.app).Return().Once(),
		provider.EXPECT().Register(s.app).Return().Once(),
		provider.EXPECT().Boot(s.app).Return().Once(),
	)

	s.newRefreshApp(provider)

	s.NoError(s.app.Restart())
}

// orderShippedEvent lets the Handle registration resolve an event type in the
// ConfigureEventListeners tests.
type orderShippedEvent struct{}

func (r *orderShippedEvent) Handle(args []event.Arg) ([]event.Arg, error) {
	return args, nil
}
