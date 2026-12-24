package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/stretchr/testify/require"
)

func TestRouterRegistersHandlerAndPolicy(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)

	router.HandleRoute("POST /events/{tenant}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusAccepted)
	}), http.WithRouteAuth(http.AuthNone))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/events/acme", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, "POST /events/{tenant}", req.Pattern)
	require.True(t, policy.IsUnauthenticated(req))
	require.Equal(t, http.StatusAccepted, res.Code)
}

func TestRouterAppliesRouteOptions(t *testing.T) {
	requestStream := http.WithRouteStream(http.StreamRequest)
	responseStream := http.WithRouteStream(http.StreamResponse)
	tests := []struct {
		name              string
		options           []http.RouteOption
		operation         bool
		auth              http.AuthKind
		hasTokenRoutes    bool
		requestStreaming  bool
		responseStreaming bool
	}{
		{name: "operation", options: []http.RouteOption{http.WithRouteOperation()}, operation: true},
		{name: "unauthenticated", options: []http.RouteOption{http.WithRouteAuth(http.AuthNone)}, auth: http.AuthNone},
		{name: "opaque token", options: []http.RouteOption{http.WithRouteAuth(http.AuthOpaque)}, auth: http.AuthOpaque, hasTokenRoutes: true},
		{name: "unknown kind", options: []http.RouteOption{http.WithRouteAuth(255)}, auth: 255, hasTokenRoutes: true},
		{name: "last kind", options: []http.RouteOption{http.WithRouteAuth(http.AuthJWT), http.WithRouteAuth(http.AuthPaseto)}, auth: http.AuthPaseto, hasTokenRoutes: true},
		{name: "clear kind", options: []http.RouteOption{http.WithRouteAuth(http.AuthOpaque), http.WithRouteAuth(http.AuthNone)}, auth: http.AuthNone},
		{name: "clear exemption", options: []http.RouteOption{http.WithRouteAuth(http.AuthNone), http.WithRouteAuth(http.AuthJWT)}, auth: http.AuthJWT, hasTokenRoutes: true},
		{name: "restore default", options: []http.RouteOption{http.WithRouteAuth(http.AuthJWT), http.WithRouteAuth(http.AuthDefault)}, auth: http.AuthDefault},
		{name: "zero direction", options: []http.RouteOption{http.WithRouteStream(0)}},
		{name: "request streaming", options: []http.RouteOption{requestStream}, requestStreaming: true},
		{name: "response streaming", options: []http.RouteOption{responseStream}, responseStreaming: true},
		{name: "streaming", options: []http.RouteOption{http.WithRouteStream(http.StreamBoth)}, requestStreaming: true, responseStreaming: true},
		{name: "combined streaming", options: []http.RouteOption{requestStream, responseStream}, requestStreaming: true, responseStreaming: true},
		{name: "response first", options: []http.RouteOption{responseStream, requestStream}, requestStreaming: true, responseStreaming: true},
		{name: "repeated direction", options: []http.RouteOption{requestStream, requestStream}, requestStreaming: true},
		{
			name:              "combined policy and streaming",
			options:           []http.RouteOption{http.WithRouteOperation(), http.WithRouteAuth(http.AuthNone), responseStream},
			operation:         true,
			auth:              http.AuthNone,
			responseStreaming: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			policy := http.NewRoutePolicy()
			router := http.NewRouter(mux, policy)
			pattern := "POST /stream/{id}"
			path := "/stream/acme"
			if tt.operation {
				pattern = "POST /stream"
				path = "/stream"
			}

			router.HandleRoute(pattern, http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
				res.WriteHeader(http.StatusOK)
			}), tt.options...)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, http.NoBody)
			res := httptest.NewRecorder()
			mux.ServeHTTP(res, req)

			require.Equal(t, pattern, req.Pattern)
			require.Equal(t, tt.operation, policy.IsOperation(req))
			require.Equal(t, tt.auth, policy.AuthKind(req))
			require.Equal(t, tt.auth == http.AuthNone, policy.IsUnauthenticated(req))
			require.Equal(t, tt.hasTokenRoutes, policy.HasTokenRoutes())
			require.Equal(t, tt.requestStreaming, policy.IsRequestStreaming(req))
			require.Equal(t, tt.responseStreaming, policy.IsResponseStreaming(req))
			require.Equal(t, http.StatusOK, res.Code)
		})
	}
}

func TestRouterPrefersAuthenticationOverOperation(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	auth := http.WithRouteAuth(http.AuthOpaque)
	operation := http.WithRouteOperation()
	for _, tt := range []struct {
		name          string
		get           []http.RouteOption
		post          []http.RouteOption
		postFirst     bool
		postOperation bool
	}{
		{name: "operation option first", get: []http.RouteOption{operation, auth}},
		{name: "operation option last", get: []http.RouteOption{auth, operation}},
		{name: "operation registered first", get: []http.RouteOption{auth}, post: []http.RouteOption{operation}, postFirst: true, postOperation: true},
		{name: "operation registered last", get: []http.RouteOption{auth}, post: []http.RouteOption{operation}, postOperation: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			mux := http.NewServeMux()
			policy := http.NewRoutePolicy()
			router := http.NewRouter(mux, policy)
			if tt.postFirst {
				router.HandleRoute("POST /reports", handler, tt.post...)
			}
			router.HandleRoute("GET /reports", handler, tt.get...)
			if !tt.postFirst {
				router.HandleRoute("POST /reports", handler, tt.post...)
			}

			get := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports", http.NoBody)
			mux.ServeHTTP(httptest.NewRecorder(), get)
			require.False(t, policy.IsOperation(get))
			require.Equal(t, http.AuthOpaque, policy.AuthKind(get))

			post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/reports", http.NoBody)
			mux.ServeHTTP(httptest.NewRecorder(), post)
			require.Equal(t, tt.postOperation, policy.IsOperation(post))
		})
	}
}

func TestRouterMatchesParameterizedOperationPath(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)
	router.HandleRoute("GET /operations/{id}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	}), http.WithRouteOperation())

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/operations/team%2Fblue", http.NoBody)
	res := httptest.NewRecorder()

	mux.ServeHTTP(res, req)

	require.Equal(t, http.StatusNoContent, res.Code)
	require.True(t, policy.IsOperation(req))
}

func TestRouterRetainsLiteralOperationFallbackAfterNonOperationMatch(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)
	router.HandleRoute("GET /colors/blue", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), http.WithRouteOperation())
	router.HandleRoute("POST /{id...}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusNoContent)
	}))

	for _, tc := range []struct {
		path      string
		operation bool
	}{
		{"/colors/blue", true},
		{"/colors%2Fblue", false},
		{"/colors%2fblue", false},
	} {
		req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, tc.path, http.NoBody)
		res := httptest.NewRecorder()
		mux.ServeHTTP(res, req)

		require.Equal(t, "POST /{id...}", req.Pattern)
		require.Equal(t, http.StatusNoContent, res.Code)
		require.Equal(t, tc.operation, policy.IsOperation(req), tc.path)
	}
}

func TestRoutePolicyFallsBackForEachRouteProperty(t *testing.T) {
	tests := []struct {
		name     string
		options  []http.RouteOption
		check    func(*http.RoutePolicy, *http.Request) bool
		fallback http.RouteOption
	}{
		{
			name:     "unauthenticated",
			options:  []http.RouteOption{http.WithRouteStream(http.StreamResponse)},
			check:    (*http.RoutePolicy).IsUnauthenticated,
			fallback: http.WithRouteAuth(http.AuthNone),
		},
		{
			name:     "request streaming",
			options:  []http.RouteOption{http.WithRouteStream(http.StreamResponse)},
			check:    (*http.RoutePolicy).IsRequestStreaming,
			fallback: http.WithRouteStream(http.StreamRequest),
		},
		{
			name:     "response streaming",
			options:  []http.RouteOption{http.WithRouteStream(http.StreamRequest)},
			check:    (*http.RoutePolicy).IsResponseStreaming,
			fallback: http.WithRouteStream(http.StreamResponse),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			policy := http.NewRoutePolicy()
			router := http.NewRouter(http.NewServeMux(), policy)
			router.HandleRoute("POST /events", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), tt.options...)
			router.HandleRoute("/events", http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}), tt.fallback)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/events", http.NoBody)
			require.True(t, tt.check(policy, req))
		})
	}
}
