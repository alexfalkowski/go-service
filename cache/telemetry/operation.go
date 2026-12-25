package telemetry

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/internal/telemetry/operation"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/redis/go-redis/v9"
)

type operationHook struct{}

// DialHook leaves pool activity outside request command totals.
func (operationHook) DialHook(next redis.DialHook) redis.DialHook {
	return next
}

// ProcessHook records cache commands without retaining keys or arguments.
func (operationHook) ProcessHook(next redis.ProcessHook) redis.ProcessHook {
	return func(ctx context.Context, cmd redis.Cmder) error {
		event := operation.FromContext(ctx)
		if event == nil {
			return next(ctx, cmd)
		}

		// A new connection runs its handshake through the same hook as the first command.
		switch cmd.Name() {
		case "hello", "auth":
			return next(ctx, cmd)
		}

		start := time.Now()
		err := next(ctx, cmd)
		elapsed := time.Since(start)

		failed := err != nil && !errors.Is(err, redis.Nil)
		event.Observe("redis.count", elapsed, failed)

		return err
	}
}

// ProcessPipelineHook passes through internal client setup pipelines.
func (operationHook) ProcessPipelineHook(next redis.ProcessPipelineHook) redis.ProcessPipelineHook {
	return next
}
