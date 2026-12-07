package foundation

import (
	"html/template"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/stats"

	"github.com/goravel/framework/contracts/console"
	"github.com/goravel/framework/contracts/database/schema"
	"github.com/goravel/framework/contracts/database/seeder"
	"github.com/goravel/framework/contracts/event"
	"github.com/goravel/framework/contracts/foundation"
	contractsconfiguration "github.com/goravel/framework/contracts/foundation/configuration"
	"github.com/goravel/framework/contracts/module"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/contracts/validation"
)

func Setup() foundation.ApplicationBuilder {
	return NewApplicationBuilder(App)
}

type ApplicationBuilder struct {
	app                        foundation.Application
	callback                   func()
	commandHooks               func() map[string][]console.CommandHook
	commands                   func() []console.Command
	config                     func()
	configuredServiceProviders func() []foundation.ServiceProvider
	commandsFilter             func() []string
	eventListeners             func() []event.Registration
	eventToListeners           func() map[event.Event][]event.Listener
	filters                    func() []validation.Filter
	grpcClientCredentials      func() map[string]credentials.TransportCredentials
	grpcClientInterceptors     func() map[string][]grpc.UnaryClientInterceptor
	grpcClientStatsHandlers    func() map[string][]stats.Handler
	grpcServerCredentials      func() credentials.TransportCredentials
	grpcServerInterceptors     func() []grpc.UnaryServerInterceptor
	grpcServerStatsHandlers    func() []stats.Handler
	jobs                       func() []queue.Job
	middleware                 func(middleware contractsconfiguration.Middleware)
	migrations                 func() []schema.Migration
	modules                    func() []module.Module
	paths                      func(paths contractsconfiguration.Paths)
	routes                     func()
	rules                      func() []validation.Rule
	runners                    func() []foundation.Runner
	schedule                   func() []schedule.Event
	seeders                    func() []seeder.Seeder
	viewFuncs                  func() template.FuncMap
}

func NewApplicationBuilder(app foundation.Application) *ApplicationBuilder {
	return &ApplicationBuilder{
		app: app,
	}
}

func (r *ApplicationBuilder) Create() foundation.Application {
	return r.app.SetBuilder(r).Build()
}

func (r *ApplicationBuilder) WithCallback(callback func()) foundation.ApplicationBuilder {
	r.callback = callback

	return r
}

// WithCommandHooks registers a callback that returns the hooks to run around
// Artisan commands, keyed by command signature or '*' pattern, matched like
// WithCommandsFilter. The callback runs once at Build() time and the map
// reaches the Artisan application when the console provider constructs it.
// For a command, the hooks of every matching key run, broadest key outermost:
// "*" first, then the other '*' patterns from fewest to most literal
// characters, then the exact signature; hooks in slice order within a key.
// Before hooks run first to last and After hooks last to first.
func (r *ApplicationBuilder) WithCommandHooks(fn func() map[string][]console.CommandHook) foundation.ApplicationBuilder {
	r.commandHooks = fn

	return r
}

func (r *ApplicationBuilder) WithCommands(fn func() []console.Command) foundation.ApplicationBuilder {
	r.commands = fn

	return r
}

// WithCommandsFilter registers a callback that returns the positive list of
// command signatures to keep when the framework registers Artisan commands.
// The callback runs once at Build() time.
//
// Matching is signature-only (category never consulted):
//   - Entries without '*' are exact-matched against command.Signature().
//   - Entries containing '*' use glob matching via path.Match against
//     command.Signature() (only '*' triggers the glob path; '?' is matched
//     literally as an exact match).
//
// Semantics:
//   - Method not called           → keep every command (default).
//   - Callback returns nil        → keep every command (no filter).
//   - Callback returns []string{} → drop every command.
//   - Callback returns entries    → keep only commands matching an entry.
func (r *ApplicationBuilder) WithCommandsFilter(fn func() []string) foundation.ApplicationBuilder {
	r.commandsFilter = fn

	return r
}

func (r *ApplicationBuilder) WithConfig(fn func()) foundation.ApplicationBuilder {
	r.config = fn

	return r
}

// WithEventListeners registers listeners with the event module's Listen flow,
// one registration per event.On, event.OnFunc or event.Handle call, with the
// event selected by event.Name or event.Of. The callback runs once at Build()
// time, after every service provider has booted, so it may use facades. Module
// ProvidesEventListeners contributions register first, then the callback's
// registrations in slice order, after the deprecated WithEvents.
func (r *ApplicationBuilder) WithEventListeners(fn func() []event.Registration) foundation.ApplicationBuilder {
	r.eventListeners = fn

	return r
}

// WithEvents sets event listeners for the application.
//
// Deprecated: Use WithEventListeners instead, WithEvents will be removed in a future version.
func (r *ApplicationBuilder) WithEvents(fn func() map[event.Event][]event.Listener) foundation.ApplicationBuilder {
	r.eventToListeners = fn

	return r
}

func (r *ApplicationBuilder) WithFilters(fn func() []validation.Filter) foundation.ApplicationBuilder {
	r.filters = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcClientCredentials(fn func() map[string]credentials.TransportCredentials) foundation.ApplicationBuilder {
	r.grpcClientCredentials = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcClientInterceptors(fn func() map[string][]grpc.UnaryClientInterceptor) foundation.ApplicationBuilder {
	r.grpcClientInterceptors = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcClientStatsHandlers(fn func() map[string][]stats.Handler) foundation.ApplicationBuilder {
	r.grpcClientStatsHandlers = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcServerCredentials(fn func() credentials.TransportCredentials) foundation.ApplicationBuilder {
	r.grpcServerCredentials = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcServerInterceptors(fn func() []grpc.UnaryServerInterceptor) foundation.ApplicationBuilder {
	r.grpcServerInterceptors = fn

	return r
}

func (r *ApplicationBuilder) WithGrpcServerStatsHandlers(fn func() []stats.Handler) foundation.ApplicationBuilder {
	r.grpcServerStatsHandlers = fn

	return r
}

func (r *ApplicationBuilder) WithJobs(fn func() []queue.Job) foundation.ApplicationBuilder {
	r.jobs = fn

	return r
}

func (r *ApplicationBuilder) WithMiddleware(fn func(handler contractsconfiguration.Middleware)) foundation.ApplicationBuilder {
	r.middleware = fn

	return r
}

func (r *ApplicationBuilder) WithMigrations(fn func() []schema.Migration) foundation.ApplicationBuilder {
	r.migrations = fn

	return r
}

func (r *ApplicationBuilder) WithModules(fn func() []module.Module) foundation.ApplicationBuilder {
	r.modules = fn

	return r
}

func (r *ApplicationBuilder) WithPaths(fn func(paths contractsconfiguration.Paths)) foundation.ApplicationBuilder {
	r.paths = fn

	return r
}

func (r *ApplicationBuilder) WithProviders(fn func() []foundation.ServiceProvider) foundation.ApplicationBuilder {
	r.configuredServiceProviders = fn

	return r
}

func (r *ApplicationBuilder) WithRouting(fn func()) foundation.ApplicationBuilder {
	r.routes = fn

	return r
}

func (r *ApplicationBuilder) WithRules(fn func() []validation.Rule) foundation.ApplicationBuilder {
	r.rules = fn

	return r
}

func (r *ApplicationBuilder) WithRunners(fn func() []foundation.Runner) foundation.ApplicationBuilder {
	r.runners = fn

	return r
}

func (r *ApplicationBuilder) WithSchedule(fn func() []schedule.Event) foundation.ApplicationBuilder {
	r.schedule = fn

	return r
}

func (r *ApplicationBuilder) WithSeeders(fn func() []seeder.Seeder) foundation.ApplicationBuilder {
	r.seeders = fn

	return r
}

func (r *ApplicationBuilder) WithViewFuncs(fn func() template.FuncMap) foundation.ApplicationBuilder {
	r.viewFuncs = fn

	return r
}
