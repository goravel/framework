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
	"github.com/goravel/framework/contracts/foundation/configuration"
	"github.com/goravel/framework/contracts/module"
	"github.com/goravel/framework/contracts/queue"
	"github.com/goravel/framework/contracts/schedule"
	"github.com/goravel/framework/contracts/validation"
)

type ApplicationBuilder interface {
	// Create a new application instance after configuring.
	Create() Application
	// WithCallback sets a callback function to be called during application creation.
	WithCallback(func()) ApplicationBuilder
	// WithCommandHooks registers a callback that returns the hooks to run
	// around Artisan commands, keyed by command signature or '*' pattern,
	// matched like WithCommandsFilter. The broadest matching key wraps the
	// others: "*", then other '*' patterns, then the exact signature. See
	// console.CommandHook.
	WithCommandHooks(func() map[string][]console.CommandHook) ApplicationBuilder
	// WithCommands sets the application's commands.
	WithCommands(func() []console.Command) ApplicationBuilder
	// WithCommandsFilter registers a callback that returns the positive list of
	// command signatures to keep when the framework registers Artisan commands.
	// The callback runs once at Build() time.
	//
	// Matching is signature-only (category never consulted):
	//   - Entries without '*' are exact-matched against command.Signature().
	//   - Entries containing '*' use glob matching via path.Match against
	//     command.Signature() (only '*' triggers the glob path; '?' is
	//     matched literally as an exact match).
	//
	// Semantics:
	//   - Method not called           → keep every command (default).
	//   - Callback returns nil        → keep every command (no filter).
	//   - Callback returns []string{} → drop every command.
	//   - Callback returns entries    → keep only commands matching an entry.
	WithCommandsFilter(func() []string) ApplicationBuilder
	// WithConfig sets a callback function to configure the application.
	WithConfig(func()) ApplicationBuilder
	// WithEventListeners registers listeners with the event module's Listen
	// flow. Build each registration with event.On, event.OnFunc or
	// event.Handle, and its target with event.Name for a name or wildcard
	// pattern such as "user.*", or event.Of for an event value. The callback
	// runs once at Build() time, after every service provider has booted, so it
	// may use facades. Module ProvidesEventListeners contributions register
	// first, then the callback's registrations in slice order, after the
	// deprecated WithEvents.
	WithEventListeners(func() []event.Registration) ApplicationBuilder
	// WithEvents sets event listeners for the application.
	//
	// Deprecated: Use WithEventListeners instead, WithEvents will be removed in a future version.
	WithEvents(func() map[event.Event][]event.Listener) ApplicationBuilder
	// WithFilters sets the application's validation filters.
	WithFilters(func() []validation.Filter) ApplicationBuilder
	// WithGrpcClientCredentials registers groups of gRPC client transport credentials
	// (e.g. mTLS). Keys are referenced via `grpc.clients.<name>.creds` to
	// override the default insecure credentials on matching connections.
	WithGrpcClientCredentials(func() map[string]credentials.TransportCredentials) ApplicationBuilder
	// WithGrpcClientInterceptors sets the grouped gRPC client interceptors.
	WithGrpcClientInterceptors(func() map[string][]grpc.UnaryClientInterceptor) ApplicationBuilder
	// WithGrpcClientStatsHandlers sets the grouped gRPC client stats handlers.
	WithGrpcClientStatsHandlers(func() map[string][]stats.Handler) ApplicationBuilder
	// WithGrpcServerCredentials sets the gRPC server transport credentials (e.g. TLS/mTLS).
	WithGrpcServerCredentials(func() credentials.TransportCredentials) ApplicationBuilder
	// WithGrpcServerInterceptors sets the list of gRPC server interceptors.
	WithGrpcServerInterceptors(func() []grpc.UnaryServerInterceptor) ApplicationBuilder
	// WithGrpcServerStatsHandlers sets the list of gRPC server stats handlers.
	WithGrpcServerStatsHandlers(func() []stats.Handler) ApplicationBuilder
	// WithJobs registers the application's jobs.
	WithJobs(func() []queue.Job) ApplicationBuilder
	// WithMiddleware registers the http's middleware.
	WithMiddleware(func(handler configuration.Middleware)) ApplicationBuilder
	// WithMigrations registers the database migrations.
	WithMigrations(func() []schema.Migration) ApplicationBuilder
	// WithModules registers the modules (bootstrap/modules.go). Their contributions
	// are merged into each Build() step after the application's own.
	WithModules(func() []module.Module) ApplicationBuilder
	// WithPaths sets custom paths for the application.
	WithPaths(func(paths configuration.Paths)) ApplicationBuilder
	// WithProviders registers and boots custom service providers.
	WithProviders(func() []ServiceProvider) ApplicationBuilder
	// WithRouting registers the application's routes.
	WithRouting(func()) ApplicationBuilder
	// WithRules registers the custom validation rules.
	WithRules(func() []validation.Rule) ApplicationBuilder
	// WithRunners registers the application's runners.
	WithRunners(func() []Runner) ApplicationBuilder
	// WithSchedule sets scheduled events for the application.
	WithSchedule(func() []schedule.Event) ApplicationBuilder
	// WithSeeders registers the database seeders.
	WithSeeders(func() []seeder.Seeder) ApplicationBuilder
	// WithViewFuncs registers template functions for the application's views. The
	// callback runs once at Build() time, after every service provider has booted,
	// so it may use facades. Its functions are added to the view registry last and
	// therefore override functions of the same name registered by packages.
	WithViewFuncs(func() template.FuncMap) ApplicationBuilder
}
