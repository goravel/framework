package foundation

import (
	"context"
	"crypto/tls"
	"html/template"
	"strings"
	"testing"

	"github.com/stretchr/testify/suite"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/stats"

	contractsconsole "github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	contractsevent "github.com/goravel/framework/contracts/event"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractsconfiguration "github.com/goravel/framework/contracts/foundation/configuration"
	"github.com/goravel/framework/contracts/module"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/contracts/validation"
	mocksconsole "github.com/goravel/framework/mocks/console"
	mocksschema "github.com/goravel/framework/mocks/database/schema"
	mocksseeder "github.com/goravel/framework/mocks/database/seeder"
	mocksfoundation "github.com/goravel/framework/mocks/foundation"
	mocksmodule "github.com/goravel/framework/mocks/module"
	mocksqueue "github.com/goravel/framework/mocks/queue"
	mocksschedule "github.com/goravel/framework/mocks/schedule"
	mocksvalidation "github.com/goravel/framework/mocks/validation"
	"github.com/goravel/framework/support"
)

type ApplicationBuilderTestSuite struct {
	suite.Suite
	builder       *ApplicationBuilder
	mockApp       *mocksfoundation.Application
	originalPaths support.Paths
}

func TestApplicationBuilderTestSuite(t *testing.T) {
	suite.Run(t, new(ApplicationBuilderTestSuite))
}

func (s *ApplicationBuilderTestSuite) SetupTest() {
	s.originalPaths = support.Config.Paths
	s.mockApp = mocksfoundation.NewApplication(s.T())
	s.builder = NewApplicationBuilder(s.mockApp)
}

func (s *ApplicationBuilderTestSuite) TearDownTest() {
	support.Config.Paths = s.originalPaths
}

func (s *ApplicationBuilderTestSuite) TestWithConfig() {
	fn := func() {}

	builder := s.builder.WithConfig(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.config)
}

func (s *ApplicationBuilderTestSuite) TestSetup() {
	originalApp := App
	t := s.T()
	t.Cleanup(func() {
		App = originalApp
	})

	App = s.mockApp

	builder := Setup()
	applicationBuilder, ok := builder.(*ApplicationBuilder)
	s.True(ok)
	s.Equal(s.mockApp, applicationBuilder.app)
}

func (s *ApplicationBuilderTestSuite) TestCreate() {
	app := mocksfoundation.NewApplication(s.T())
	builder := NewApplicationBuilder(app)
	app.EXPECT().SetBuilder(builder).Return(app).Once()
	app.EXPECT().Build().Return(app).Once()

	created := builder.Create()

	s.Equal(app, created)
}

func (s *ApplicationBuilderTestSuite) TestWithCommands() {
	command := mocksconsole.NewCommand(s.T())
	builder := s.builder.WithCommands(func() []contractsconsole.Command {
		return []contractsconsole.Command{command}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.commands)
	commands := s.builder.commands()
	s.Len(commands, 1)
	s.Same(command, commands[0])
}

func (s *ApplicationBuilderTestSuite) TestWithEventListeners() {
	registrations := []contractsevent.Registration{
		contractsevent.On(contractsevent.Name("order.shipped"), &orderShippedListener{}),
	}

	builder := s.builder.WithEventListeners(func() []contractsevent.Registration {
		return registrations
	})

	s.NotNil(builder)
	s.Require().NotNil(s.builder.eventListeners)
	got := s.builder.eventListeners()
	s.Len(got, 1)
	s.Equal("order.shipped", got[0].Target.Name())
}

type orderShippedListener struct{}

func (r *orderShippedListener) Signature() string                      { return "order_shipped" }
func (r *orderShippedListener) Queue(args ...any) contractsevent.Queue { return contractsevent.Queue{} }
func (r *orderShippedListener) Handle(string, ...any) error            { return nil }

func (s *ApplicationBuilderTestSuite) TestWithEvents() {
	//nolint:staticcheck // The deprecated method is still supported.
	builder := s.builder.WithEvents(func() map[contractsevent.Event][]contractsevent.Listener {
		return nil
	})

	s.NotNil(builder)
	s.NotNil(s.builder.eventToListeners)
}

func (s *ApplicationBuilderTestSuite) TestWithMiddleware() {
	fn := func(middleware contractsconfiguration.Middleware) {}

	builder := s.builder.WithMiddleware(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.middleware)
}

func (s *ApplicationBuilderTestSuite) TestWithPaths() {
	fn := func(paths contractsconfiguration.Paths) {}

	builder := s.builder.WithPaths(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.paths)
}

func (s *ApplicationBuilderTestSuite) TestWithModules() {
	mockModule := mocksmodule.NewModule(s.T())

	builder := s.builder.WithModules(func() []module.Module {
		return []module.Module{mockModule}
	})

	s.NotNil(builder)
	s.Require().NotNil(s.builder.modules)
	s.Equal([]module.Module{mockModule}, s.builder.modules())
}

func (s *ApplicationBuilderTestSuite) TestWithMigrations() {
	mockMigration := mocksschema.NewMigration(s.T())

	builder := s.builder.WithMigrations(func() []schema.Migration {
		return []schema.Migration{mockMigration}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.migrations)
}

func (s *ApplicationBuilderTestSuite) TestWithRouting() {
	fn := func() {}

	builder := s.builder.WithRouting(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.routes)
}

func (s *ApplicationBuilderTestSuite) TestWithProviders() {
	provider := mocksfoundation.NewServiceProvider(s.T())
	builder := s.builder.WithProviders(func() []contractsfoundation.ServiceProvider { return []contractsfoundation.ServiceProvider{provider} })

	s.NotNil(builder)
	s.NotNil(s.builder.configuredServiceProviders)
}

func (s *ApplicationBuilderTestSuite) TestWithSchedule() {
	mockEvent := mocksschedule.NewEvent(s.T())

	builder := s.builder.WithSchedule(func() []schedule.Event {
		return []schedule.Event{mockEvent}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.schedule)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcClientInterceptors() {
	interceptor := func(ctx context.Context, method string, req, reply interface{}, cc *grpc.ClientConn, invoker grpc.UnaryInvoker, opts ...grpc.CallOption) error {
		return nil
	}
	builder := s.builder.WithGrpcClientInterceptors(func() map[string][]grpc.UnaryClientInterceptor {
		return map[string][]grpc.UnaryClientInterceptor{
			"test": {interceptor},
		}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.grpcClientInterceptors)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcClientCreds() {
	creds := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	builder := s.builder.WithGrpcClientCredentials(func() map[string]credentials.TransportCredentials {
		return map[string]credentials.TransportCredentials{
			"mtls": creds,
		}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.grpcClientCredentials)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcClientStatsHandlers() {
	handler := &mockStatsHandler{}
	builder := s.builder.WithGrpcClientStatsHandlers(func() map[string][]stats.Handler {
		return map[string][]stats.Handler{
			"service-a": {handler},
		}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.grpcClientStatsHandlers)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcServerInterceptors() {
	interceptor := func(ctx context.Context, req interface{}, info *grpc.UnaryServerInfo, handler grpc.UnaryHandler) (interface{}, error) {
		return nil, nil
	}
	builder := s.builder.WithGrpcServerInterceptors(func() []grpc.UnaryServerInterceptor { return []grpc.UnaryServerInterceptor{interceptor} })

	s.NotNil(builder)
	s.NotNil(s.builder.grpcServerInterceptors)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcServerCreds() {
	creds := credentials.NewTLS(&tls.Config{MinVersion: tls.VersionTLS12})
	builder := s.builder.WithGrpcServerCredentials(func() credentials.TransportCredentials { return creds })

	s.NotNil(builder)
	s.NotNil(s.builder.grpcServerCredentials)
}

func (s *ApplicationBuilderTestSuite) TestWithGrpcServerStatsHandlers() {
	handler := &mockStatsHandler{}
	builder := s.builder.WithGrpcServerStatsHandlers(func() []stats.Handler { return []stats.Handler{handler} })

	s.NotNil(builder)
	s.NotNil(s.builder.grpcServerStatsHandlers)
}

func (s *ApplicationBuilderTestSuite) TestWithJobs() {
	mockJob := mocksqueue.NewJob(s.T())

	builder := s.builder.WithJobs(func() []queue.Job { return []queue.Job{mockJob} })

	s.NotNil(builder)
	s.NotNil(s.builder.jobs)
}

func (s *ApplicationBuilderTestSuite) TestWithSeeders() {
	mockSeeder := mocksseeder.NewSeeder(s.T())

	builder := s.builder.WithSeeders(func() []seeder.Seeder { return []seeder.Seeder{mockSeeder} })

	s.NotNil(builder)
	s.NotNil(s.builder.seeders)
}

func (s *ApplicationBuilderTestSuite) TestWithFilters() {
	mockFilter := mocksvalidation.NewFilter(s.T())

	builder := s.builder.WithFilters(func() []validation.Filter { return []validation.Filter{mockFilter} })

	s.NotNil(builder)
	s.NotNil(s.builder.filters)
}

func (s *ApplicationBuilderTestSuite) TestWithRules() {
	mockRule := mocksvalidation.NewRule(s.T())

	builder := s.builder.WithRules(func() []validation.Rule { return []validation.Rule{mockRule} })

	s.NotNil(builder)
	s.NotNil(s.builder.rules)
}

func (s *ApplicationBuilderTestSuite) TestWithRunners() {
	runner := mocksfoundation.NewRunner(s.T())
	builder := s.builder.WithRunners(func() []contractsfoundation.Runner { return []contractsfoundation.Runner{runner} })

	s.NotNil(builder)
	s.NotNil(s.builder.runners)
}

func (s *ApplicationBuilderTestSuite) TestWithCallback() {
	called := false
	fn := func() {
		called = true
	}

	builder := s.builder.WithCallback(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.callback)

	// Verify callback can be executed
	s.builder.callback()
	s.True(called)
}

func (s *ApplicationBuilderTestSuite) TestWithCommandsFilter() {
	called := false
	fn := func() []string {
		called = true
		return []string{"up", "down"}
	}

	builder := s.builder.WithCommandsFilter(fn)

	s.NotNil(builder)
	s.NotNil(s.builder.commandsFilter)

	// Verify the stored callback is the same one and can be invoked
	got := s.builder.commandsFilter()
	s.Equal([]string{"up", "down"}, got)
	s.True(called)
}

func (s *ApplicationBuilderTestSuite) TestWithCommandsFilterNil() {
	builder := s.builder.WithCommandsFilter(nil)

	s.NotNil(builder)
	s.Nil(s.builder.commandsFilter)
}

func (s *ApplicationBuilderTestSuite) TestWithCommandHooks() {
	hooks := map[string][]contractsconsole.CommandHook{"migrate": {mocksconsole.NewCommandHook(s.T())}}
	builder := s.builder.WithCommandHooks(func() map[string][]contractsconsole.CommandHook {
		return hooks
	})

	s.NotNil(builder)
	s.NotNil(s.builder.commandHooks)
	s.Equal(hooks, s.builder.commandHooks())
}

type mockStatsHandler struct{ stats.Handler }

func (s *ApplicationBuilderTestSuite) TestWithViewFuncs() {
	builder := s.builder.WithViewFuncs(func() template.FuncMap {
		return template.FuncMap{"upper": strings.ToUpper}
	})

	s.NotNil(builder)
	s.NotNil(s.builder.viewFuncs)
	funcs := s.builder.viewFuncs()
	s.Len(funcs, 1)
	s.Contains(funcs, "upper")
}
