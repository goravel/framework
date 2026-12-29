package grpc

import (
	"context"
	"fmt"
	"maps"
	"net"
	"strings"
	"sync"

	"google.golang.org/grpc"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/stats"

	"github.com/goravel/framework/contracts/config"
	"github.com/goravel/framework/errors"
	"github.com/goravel/framework/support/color"
)

type Application struct {
	config config.Config
	server *grpc.Server

	// Server Options
	unaryServerInterceptors []grpc.UnaryServerInterceptor
	serverCredentials       credentials.TransportCredentials
	serverStatsHandlers     []stats.Handler

	// Client Options
	unaryClientInterceptorGroups map[string][]grpc.UnaryClientInterceptor
	clientCredentialsGroups      map[string]credentials.TransportCredentials
	clientStatsHandlerGroups     map[string][]stats.Handler

	// Mutex protects the clients map
	mu sync.RWMutex
	// serverMu guards server and the server options (credentials, interceptors, stats handlers),
	// which Server() reads while Shutdown and the registration methods run on other goroutines.
	serverMu sync.Mutex
	clients  map[string]*grpc.ClientConn
}

func NewApplication(config config.Config) *Application {
	return &Application{
		config:                       config,
		clients:                      make(map[string]*grpc.ClientConn),
		unaryServerInterceptors:      make([]grpc.UnaryServerInterceptor, 0),
		serverStatsHandlers:          make([]stats.Handler, 0),
		unaryClientInterceptorGroups: make(map[string][]grpc.UnaryClientInterceptor),
		clientCredentialsGroups:      make(map[string]credentials.TransportCredentials),
		clientStatsHandlerGroups:     make(map[string][]stats.Handler),
	}
}

// DEPRECATED: Use Connect instead, will be removed in v1.18.
func (r *Application) Client(ctx context.Context, name string) (*grpc.ClientConn, error) {
	return r.Connect(name)
}

func (r *Application) Connect(client string) (*grpc.ClientConn, error) {
	r.mu.RLock()
	conn, ok := r.clients[client]
	r.mu.RUnlock()

	if ok {
		// If connection exists and is healthy, return it immediately
		if conn.GetState() != connectivity.Shutdown {
			return conn, nil
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	// Double-Check: Someone else might have created it while we waited for the lock
	if conn, ok = r.clients[client]; ok {
		if conn.GetState() != connectivity.Shutdown {
			return conn, nil
		}
		// Found a Shutdown connection. Close and remove it immediately.
		// This prevents stale connections from lingering if the subsequent creation fails.
		_ = conn.Close()
		delete(r.clients, client)
	}

	host := r.config.GetString(fmt.Sprintf("grpc.clients.%s.host", client))
	if host == "" {
		return nil, errors.GrpcEmptyClientHost
	}
	if !strings.Contains(host, ":") {
		port := r.config.GetString(fmt.Sprintf("grpc.clients.%s.port", client))
		if port == "" {
			return nil, errors.GrpcEmptyClientPort
		}

		host += ":" + port
	}

	interceptorKeys, ok := r.config.Get(fmt.Sprintf("grpc.clients.%s.interceptors", client)).([]string)
	if !ok {
		return nil, errors.GrpcInvalidInterceptorsType.Args(client)
	}

	var dialOpts []grpc.DialOption
	dialOpts = append(dialOpts, grpc.WithTransportCredentials(r.resolveClientCredentials(client)))

	if interceptors := r.getClientInterceptors(interceptorKeys); len(interceptors) > 0 {
		dialOpts = append(dialOpts, grpc.WithChainUnaryInterceptor(interceptors...))
	}

	statsHandlerKeys, ok := r.config.Get(fmt.Sprintf("grpc.clients.%s.stats_handlers", client)).([]string)
	if ok {
		if handlers := r.getClientStatsHandlers(statsHandlerKeys); len(handlers) > 0 {
			for _, h := range handlers {
				if h == nil {
					continue
				}
				dialOpts = append(dialOpts, grpc.WithStatsHandler(h))
			}
		}
	}

	newConn, err := grpc.NewClient(host, dialOpts...)
	if err != nil {
		return nil, err
	}

	r.clients[client] = newConn

	return newConn, nil
}

func (r *Application) Listen(l net.Listener) error {
	color.Green().Println("[GRPC] Listening on: " + l.Addr().String())
	return r.Server().Serve(l)
}

func (r *Application) Run(host ...string) error {
	if len(host) == 0 {
		defaultHost := r.config.GetString("grpc.host")
		if defaultHost == "" {
			return errors.GrpcEmptyServerHost
		}

		if !strings.Contains(defaultHost, ":") {
			defaultPort := r.config.GetString("grpc.port")
			if defaultPort == "" {
				return errors.GrpcEmptyServerPort
			}
			defaultHost += ":" + defaultPort
		}

		host = append(host, defaultHost)
	}

	listen, err := net.Listen("tcp", host[0])
	if err != nil {
		return err
	}

	color.Green().Println("[GRPC] Listening on: " + host[0])
	return r.Server().Serve(listen)
}

func (r *Application) Server() *grpc.Server {
	r.serverMu.Lock()
	defer r.serverMu.Unlock()

	if r.server != nil {
		return r.server
	}

	var opts []grpc.ServerOption

	if r.serverCredentials != nil {
		opts = append(opts, grpc.Creds(r.serverCredentials))
	}

	if len(r.unaryServerInterceptors) > 0 {
		opts = append(opts, grpc.ChainUnaryInterceptor(r.unaryServerInterceptors...))
	}

	for _, h := range r.serverStatsHandlers {
		if h == nil {
			continue
		}
		opts = append(opts, grpc.StatsHandler(h))
	}

	r.server = grpc.NewServer(opts...)
	return r.server
}

func (r *Application) Shutdown(force ...bool) error {
	r.serverMu.Lock()
	server := r.server
	r.serverMu.Unlock()

	if server != nil {
		if len(force) > 0 && force[0] {
			server.Stop()
		} else {
			server.GracefulStop()
		}
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	for _, conn := range r.clients {
		_ = conn.Close()
	}

	// Clear the map to allow Garbage Collection
	r.clients = make(map[string]*grpc.ClientConn)

	return nil
}

func (r *Application) UnaryServerInterceptors(unaryServerInterceptors []grpc.UnaryServerInterceptor) {
	r.serverMu.Lock()
	defer r.serverMu.Unlock()

	if r.server != nil {
		color.Warningln("[GRPC] Server already initialized; unary server interceptor registration ignored.")
		return
	}
	r.unaryServerInterceptors = append(r.unaryServerInterceptors, unaryServerInterceptors...)
}

func (r *Application) ServerCredentials(creds credentials.TransportCredentials) {
	r.serverMu.Lock()
	defer r.serverMu.Unlock()

	if r.server != nil {
		color.Warningln("[GRPC] Server already initialized; server credentials registration ignored.")
		return
	}
	r.serverCredentials = creds
}

func (r *Application) ServerStatsHandlers(handlers []stats.Handler) {
	r.serverMu.Lock()
	defer r.serverMu.Unlock()

	if r.server != nil {
		color.Warningln("[GRPC] Server already initialized; server stats handler registration ignored.")
		return
	}
	r.serverStatsHandlers = append(r.serverStatsHandlers, handlers...)
}

func (r *Application) UnaryClientInterceptorGroups(groups map[string][]grpc.UnaryClientInterceptor) {
	for key, interceptors := range groups {
		r.unaryClientInterceptorGroups[key] = append(r.unaryClientInterceptorGroups[key], interceptors...)
	}
}

func (r *Application) ClientCredentials(groups map[string]credentials.TransportCredentials) {
	maps.Copy(r.clientCredentialsGroups, groups)
}

func (r *Application) ClientStatsHandlerGroups(groups map[string][]stats.Handler) {
	for key, handlers := range groups {
		r.clientStatsHandlerGroups[key] = append(r.clientStatsHandlerGroups[key], handlers...)
	}
}

func (r *Application) getClientInterceptors(keys []string) []grpc.UnaryClientInterceptor {
	var result []grpc.UnaryClientInterceptor
	for _, key := range keys {
		if group, ok := r.unaryClientInterceptorGroups[key]; ok {
			result = append(result, group...)
		}
	}
	return result
}

// resolveClientCredentials returns the transport credentials for the given client.
// When a credentials group is registered and referenced via the
// `grpc.clients.<name>.creds` config key, those credentials are used;
// otherwise insecure credentials are returned to preserve existing behavior.
func (r *Application) resolveClientCredentials(client string) credentials.TransportCredentials {
	if len(r.clientCredentialsGroups) == 0 {
		return insecure.NewCredentials()
	}

	credsKey := r.config.GetString(fmt.Sprintf("grpc.clients.%s.credentials", client))
	if credsKey == "" {
		return insecure.NewCredentials()
	}

	creds, ok := r.clientCredentialsGroups[credsKey]
	if !ok {
		color.Warningln(fmt.Sprintf("[GRPC] client credentials group %q is not registered for client %q; falling back to insecure credentials.", credsKey, client))
		return insecure.NewCredentials()
	}

	return creds
}

func (r *Application) getClientStatsHandlers(keys []string) []stats.Handler {
	var result []stats.Handler
	for _, key := range keys {
		if group, ok := r.clientStatsHandlerGroups[key]; ok {
			result = append(result, group...)
		}
	}
	return result
}
