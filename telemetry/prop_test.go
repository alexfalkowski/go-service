package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/alexfalkowski/go-service/v3/telemetry/tracer"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
)

func TestRegisterPropagationUsesDefaults(t *testing.T) {
	propagator, err := telemetry.NewPropagator(nil)
	require.NoError(t, err)
	telemetry.RegisterPropagation(propagator)

	installed := otel.GetTextMapPropagator()
	carrier := telemetry.HeaderCarrier{}
	installed.Inject(remoteContext(t), carrier)

	require.NotEmpty(t, carrier.Get("traceparent"))
	require.Empty(t, carrier.Values("b3"))
	require.ElementsMatch(t, []string{"baggage", "traceparent", "tracestate"}, installed.Fields())
}

func TestRegisterPropagationUsesConfiguredB3Formats(t *testing.T) {
	propagator, err := telemetry.NewPropagator(&telemetry.PropagationConfig{
		Formats: []string{"tracecontext", "baggage", "b3"},
	})
	require.NoError(t, err)
	telemetry.RegisterPropagation(propagator)

	installed := telemetry.GetPropagator()
	ctx := installed.Extract(t.Context(), telemetry.HeaderCarrier{
		"B3": {"00000000000000000000000000000001-0000000000000002-1"},
	})
	sc := tracer.SpanContextFromContext(ctx)
	require.True(t, sc.IsValid())
	require.True(t, sc.IsRemote())
	require.True(t, sc.IsSampled())

	carrier := telemetry.HeaderCarrier{}
	installed.Inject(remoteContext(t), carrier)
	require.NotEmpty(t, carrier.Get("traceparent"))
	require.NotEmpty(t, carrier.Get("b3"))
	require.Empty(t, carrier.Values("x-b3-traceid"))
}

func TestRegisterPropagationUsesB3Multi(t *testing.T) {
	propagator, err := telemetry.NewPropagator(&telemetry.PropagationConfig{
		Formats: []string{"b3multi"},
	})
	require.NoError(t, err)
	telemetry.RegisterPropagation(propagator)

	carrier := telemetry.HeaderCarrier{}
	telemetry.GetPropagator().Inject(remoteContext(t), carrier)

	require.NotEmpty(t, carrier.Get("x-b3-traceid"))
	require.Empty(t, carrier.Values("b3"))
	require.Empty(t, carrier.Values("traceparent"))
}

func TestRegisterPropagationSupportsNone(t *testing.T) {
	propagator, err := telemetry.NewPropagator(&telemetry.PropagationConfig{
		Formats: []string{"none"},
	})
	require.NoError(t, err)
	telemetry.RegisterPropagation(propagator)

	installed := telemetry.GetPropagator()
	ctx := installed.Extract(t.Context(), telemetry.HeaderCarrier{
		"Traceparent": {"00-00000000000000000000000000000001-0000000000000002-01"},
	})
	require.False(t, tracer.SpanContextFromContext(ctx).IsValid())

	carrier := telemetry.HeaderCarrier{}
	installed.Inject(remoteContext(t), carrier)
	require.Empty(t, carrier)
	require.Empty(t, installed.Fields())
}

func TestRegisterPropagationRejectsInvalidConfig(t *testing.T) {
	tests := map[string]*telemetry.PropagationConfig{
		"unknown":    {Formats: []string{"unknown"}},
		"mixed none": {Formats: []string{"none", "tracecontext"}},
	}

	for name, config := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := telemetry.NewPropagator(config)

			require.ErrorIs(t, err, telemetry.ErrInvalidPropagator)
		})
	}
}

func remoteContext(t *testing.T) context.Context {
	t.Helper()

	return tracer.ContextWithRemoteSpanContext(t.Context(), tracer.NewSpanContext(tracer.SpanContextConfig{
		TraceID:    tracer.TraceID{15: 1},
		SpanID:     tracer.SpanID{7: 2},
		TraceFlags: tracer.FlagsSampled,
		Remote:     true,
	}))
}
