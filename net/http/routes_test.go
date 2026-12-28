package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/stretchr/testify/require"
)

func TestRouterRegistersHandlerAndPolicy(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)

	router.HandleRoute("POST /events/{tenant}", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
		res.WriteHeader(http.StatusAccepted)
	}), http.WithRouteAuth(auth.None))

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
		auth              auth.Kind
		hasTokenRoutes    bool
		requestStreaming  bool
		responseStreaming bool
	}{
		{name: "operation", options: []http.RouteOption{http.WithRouteOperation()}, operation: true},
		{name: "unauthenticated", options: []http.RouteOption{http.WithRouteAuth(auth.None)}, auth: auth.None},
		{name: "opaque token", options: []http.RouteOption{http.WithRouteAuth(auth.Opaque)}, auth: auth.Opaque, hasTokenRoutes: true},
		{name: "unknown kind", options: []http.RouteOption{http.WithRouteAuth(255)}, auth: 255, hasTokenRoutes: true},
		{name: "session replaces bearer", options: []http.RouteOption{http.WithRouteAuth(auth.JWT), http.WithRouteAuth(auth.Session)}, auth: auth.Session, hasTokenRoutes: true},
		{name: "bearer replaces session", options: []http.RouteOption{http.WithRouteAuth(auth.Session), http.WithRouteAuth(auth.JWT)}, auth: auth.JWT, hasTokenRoutes: true},
		{name: "last kind", options: []http.RouteOption{http.WithRouteAuth(auth.JWT), http.WithRouteAuth(auth.Paseto)}, auth: auth.Paseto, hasTokenRoutes: true},
		{name: "clear kind", options: []http.RouteOption{http.WithRouteAuth(auth.Opaque), http.WithRouteAuth(auth.None)}, auth: auth.None},
		{name: "clear exemption", options: []http.RouteOption{http.WithRouteAuth(auth.None), http.WithRouteAuth(auth.JWT)}, auth: auth.JWT, hasTokenRoutes: true},
		{name: "zero direction", options: []http.RouteOption{http.WithRouteStream(0)}},
		{name: "request streaming", options: []http.RouteOption{requestStream}, requestStreaming: true},
		{name: "response streaming", options: []http.RouteOption{responseStream}, responseStreaming: true},
		{name: "streaming", options: []http.RouteOption{http.WithRouteStream(http.StreamBoth)}, requestStreaming: true, responseStreaming: true},
		{name: "combined streaming", options: []http.RouteOption{requestStream, responseStream}, requestStreaming: true, responseStreaming: true},
		{name: "response first", options: []http.RouteOption{responseStream, requestStream}, requestStreaming: true, responseStreaming: true},
		{name: "repeated direction", options: []http.RouteOption{requestStream, requestStream}, requestStreaming: true},
		{
			name:              "combined policy and streaming",
			options:           []http.RouteOption{http.WithRouteOperation(), http.WithRouteAuth(auth.None), responseStream},
			operation:         true,
			auth:              auth.None,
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
			require.Equal(t, tt.auth == auth.None, policy.IsUnauthenticated(req))
			require.Equal(t, tt.hasTokenRoutes, policy.HasTokenRoutes())
			require.Equal(t, tt.requestStreaming, policy.IsRequestStreaming(req))
			require.Equal(t, tt.responseStreaming, policy.IsResponseStreaming(req))
			require.Equal(t, http.StatusOK, res.Code)
		})
	}
}

func TestRouterPrefersAuthenticationOverOperation(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	required := http.WithRouteAuth(auth.Opaque)
	operation := http.WithRouteOperation()
	for _, tt := range []struct {
		name          string
		get           []http.RouteOption
		post          []http.RouteOption
		postFirst     bool
		postOperation bool
	}{
		{name: "operation option first", get: []http.RouteOption{operation, required}},
		{name: "operation option last", get: []http.RouteOption{required, operation}},
		{name: "operation registered first", get: []http.RouteOption{required}, post: []http.RouteOption{operation}, postFirst: true, postOperation: true},
		{name: "operation registered last", get: []http.RouteOption{required}, post: []http.RouteOption{operation}, postOperation: true},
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
			require.Equal(t, auth.Opaque, policy.AuthKind(get))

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

func TestRoutePolicyMethodAndPathOptions(t *testing.T) {
	mux := http.NewServeMux()
	policy := http.NewRoutePolicy()
	router := http.NewRouter(mux, policy)
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	router.HandleRoute("/events/feed", handler, http.WithRouteAuth(auth.JWT), http.WithRouteStream(http.StreamRequest))
	router.HandleRoute("POST /events/feed", handler, http.WithRouteRPC(), http.WithRouteStream(http.StreamResponse))

	for _, tt := range []struct {
		method            string
		path              string
		auth              auth.Kind
		rpc               bool
		requestStreaming  bool
		responseStreaming bool
	}{
		{method: http.MethodPost, path: "/events/feed", auth: auth.None, rpc: true, responseStreaming: true},
		{method: http.MethodPut, path: "/events/feed", auth: auth.JWT, requestStreaming: true},
		// The decoded path matches both registrations, but the mux sees one segment.
		{method: http.MethodPost, path: "/events%2Ffeed", auth: auth.None},
		{method: http.MethodPut, path: "/events%2Ffeed", auth: auth.None},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
			mux.ServeHTTP(httptest.NewRecorder(), req)

			require.Equal(t, tt.auth, policy.AuthKind(req))
			require.Equal(t, tt.rpc, policy.IsRPC(req))
			require.Equal(t, tt.requestStreaming, policy.IsRequestStreaming(req))
			require.Equal(t, tt.responseStreaming, policy.IsResponseStreaming(req))
		})
	}
}
