package http_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/id/uuid"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/mvc"
	"github.com/alexfalkowski/go-service/v4/telemetry"
	"github.com/alexfalkowski/go-service/v4/telemetry/tracer"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/alexfalkowski/go-service/v4/transport/token"
	"github.com/stretchr/testify/require"
)

func TestHTTPServerSkipsSpansAndMetrics(t *testing.T) {
	filter := telemetry.NewRequestFilter()
	filter.Exclude(func(req telemetry.Request) bool { return req.Pattern == "GET /quiet/{id}" })
	world := test.NewWorld(t, test.WithWorldHTTP(), test.WithWorldHello(), test.WithWorldRequestFilter(filter))
	view := world.MVCServer.NewFullView("views/error.tmpl")
	require.True(t, world.MVCServer.Error(http.StatusNotFound, func(context.Context) (*mvc.View, *mvc.Error[any]) {
		return view, &mvc.Error[any]{Message: "Missing page"}
	}))
	exporter := test.EnableSpanExporter(t)

	propagator, err := telemetry.NewPropagator(nil)
	require.NoError(t, err)
	echo := http.HandlerFunc(func(res http.ResponseWriter, req *http.Request) {
		if telemetry.IsRequestExcluded(req.Context()) {
			propagator.Inject(req.Context(), telemetry.HeaderCarrier(res.Header()))
		}
	})
	world.HandleRoute("GET /ops/{id}", echo, http.WithRouteOperation())
	world.HandleRoute("GET /quiet/{id}", echo)
	world.Start()

	const traceID = "00000000000000000000000000000001"
	ctx := propagator.Extract(t.Context(), telemetry.HeaderCarrier{
		"Traceparent": {"00-" + traceID + "-0000000000000002-01"},
		"Baggage":     {"region=west"},
	})
	for _, path := range []string{"ops/123", "quiet/123"} {
		res, err := world.GetNoBody(ctx, world.PathServerURL("http", path), http.Header{})
		require.NoError(t, err)
		require.Contains(t, res.Header.Get("Traceparent"), "-"+traceID+"-", path)
		require.Equal(t, "region=west", res.Header.Get("Baggage"), path)
	}

	res, _, err := world.GetBody(t.Context(), world.PathServerURL("http", "hello"), http.Header{})
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, res.StatusCode)

	require.Eventually(t, func() bool {
		var names []string
		for _, span := range exporter.Spans() {
			if span.SpanKind() == tracer.SpanKindServer {
				names = append(names, span.Name())
			}
		}
		return len(names) == 1 && names[0] == "GET /hello"
	}, time.Second.Duration(), time.Millisecond.Duration(), "only /hello produces a server span")

	_, body, err := world.GetBody(t.Context(), world.NamedServerURL("http", "metrics"), http.Header{})
	require.NoError(t, err)
	require.Contains(t, body, `http_route="/hello"`)
	require.NotContains(t, body, `http_route="/ops/{id}"`)
	require.NotContains(t, body, `http_route="/quiet/{id}"`)
}

func TestPrometheusEndpointExportsMetrics(t *testing.T) {
	jwt := token.NewToken(test.NewToken(), auth.JWT, test.FS, uuid.NewGenerator(), test.Name)
	for name, auth := range map[string]test.WorldOption{
		"without authentication": test.WithWorldToken(auth.JWT, nil, nil),
		"with JWT":               test.WithWorldToken(auth.JWT, jwt, jwt),
	} {
		t.Run(name, func(t *testing.T) {
			world := test.NewStartedWorld(t, auth, test.WithWorldHTTP(), test.WithWorldPGConfig(nil),
				test.WithWorldTelemetry("prometheus"),
				test.WithWorldServerLimiter(test.NewLimiterConfig("user-agent", "1s", 0)),
			)
			ctx, cancel := test.Timeout(t.Context())
			defer cancel()

			res, body, err := world.GetBody(ctx, world.NamedServerURL("http", "metrics"), http.Header{})
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, res.StatusCode)
			for _, metric := range []string{
				"go_info", "system", "process", "runtime",
				`db_system="redis"`, `db_system_name="postgresql"`,
				`db_client_connection_pool_name="writer.0"`, `db_client_connection_pool_name="reader.0"`,
			} {
				require.Contains(t, body, metric)
			}
		})
	}
}
