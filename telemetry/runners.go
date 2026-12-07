package telemetry

import (
	"context"
	"sync"
	"time"

	"github.com/goravel/framework/contracts/config"
	contractsfoundation "github.com/goravel/framework/contracts/foundation"
	contractstelemetry "github.com/goravel/framework/contracts/telemetry"
)

const (
	runnerShutdownPriority   = 100
	defaultShutdownTimeout   = 15 * time.Second
	configKeyShutdownTimeout = "telemetry.shutdown_timeout"
)

var (
	_ contractsfoundation.RunnerWithShutdownPriority = (*TelemetryRunner)(nil)
	_ contractsfoundation.RunnerWithShutdownTimeout  = (*TelemetryRunner)(nil)
)

type TelemetryRunner struct {
	config    config.Config
	telemetry contractstelemetry.Telemetry
	done      chan struct{}
	closeOnce sync.Once
}

func NewTelemetryRunner(config config.Config, telemetry contractstelemetry.Telemetry) *TelemetryRunner {
	return &TelemetryRunner{
		config:    config,
		telemetry: telemetry,
		done:      make(chan struct{}),
	}
}

func (r *TelemetryRunner) Run() error {
	<-r.done
	return nil
}

func (r *TelemetryRunner) ShouldRun() bool {
	return r.telemetry != nil && r.config != nil
}

func (r *TelemetryRunner) Shutdown() error {
	defer r.closeOnce.Do(func() { close(r.done) })

	ctx, cancel := context.WithTimeout(context.Background(), r.shutdownTimeout())
	defer cancel()

	return r.telemetry.Shutdown(ctx)
}

// ShutdownTimeout reports how long Shutdown may block, so the application waits
// for the telemetry flush before it reports a timeout of its own.
func (r *TelemetryRunner) ShutdownTimeout() time.Duration {
	return r.shutdownTimeout()
}

func (r *TelemetryRunner) shutdownTimeout() time.Duration {
	if r.config == nil {
		return defaultShutdownTimeout
	}

	return r.config.GetDuration(configKeyShutdownTimeout, defaultShutdownTimeout)
}

func (r *TelemetryRunner) ShutdownPriority() int {
	return runnerShutdownPriority
}

func (r *TelemetryRunner) Signature() string {
	return "goravel:telemetry"
}
