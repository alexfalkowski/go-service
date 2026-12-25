package driver

import (
	"database/sql"
	"fmt"

	"github.com/alexfalkowski/go-service/v4/database/sql/telemetry"
	"github.com/alexfalkowski/go-service/v4/runtime"
	"github.com/alexfalkowski/go-service/v4/telemetry/logger"
	"github.com/alexfalkowski/go-service/v4/telemetry/metrics"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
)

// Register registers a [database/sql] driver under name.
//
// This function registers the driver with the global [database/sql] driver registry. It is therefore intended
// to be called during process initialization (for example from an init hook or DI registration).
//
// Telemetry:
//   - Register preserves the options of a driver returned by [telemetry.InstrumentDriver].
//     Passing additional options for that driver returns an error before registration.
//   - For other drivers, Register installs instrumentation when logging, tracing or metrics are enabled.
//     If opts is empty, it uses name as the DB system name.
//
// Errors:
//   - If the underlying [sql.Register] panics (for example, due to registering the same name more than once),
//     Register converts that panic into an error and returns it.
func Register(name string, driver Driver, opts ...telemetry.Option) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = runtime.ConvertRecover(r)
		}
	}()

	switch {
	case telemetry.IsDriverInstrumented(driver):
		if len(opts) > 0 {
			return fmt.Errorf("sql: driver %q is already instrumented, set telemetry options when calling InstrumentDriver", name)
		}
	case logger.IsEnabled() || metrics.IsEnabled() || tracer.IsEnabled():
		driver = telemetry.InstrumentDriver(driver, options(name, opts)...)
	}

	sql.Register(name, driver)

	return err
}
