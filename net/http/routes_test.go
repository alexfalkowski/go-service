package http_test

import (
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/transport/auth"
	"github.com/stretchr/testify/require"
)

func TestRouterRegistersHandlerAndPolicy(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()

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
	const permission = "events:stream"
	jwt := http.WithRouteAuth(auth.JWT, "events:read")
	session := http.WithRouteAuth(auth.Session, "events:read")
	requestStream := http.WithRouteStream(http.StreamRequest)
	responseStream := http.WithRouteStream(http.StreamResponse)
	tests := []struct {
		name              string
		options           []http.RouteOption
		operation         bool
		rpc               bool
		auth              auth.Kind
		hasTokenRoutes    bool
		requestStreaming  bool
		responseStreaming bool
	}{
		{name: "operation", options: []http.RouteOption{http.WithRouteOperation()}, operation: true},
		{name: "unauthenticated", options: []http.RouteOption{http.WithRouteAuth(auth.None)}, auth: auth.None},
		{name: "opaque token", options: []http.RouteOption{http.WithRouteAuth(auth.Opaque, permission, "ignored")}, auth: auth.Opaque, hasTokenRoutes: true},
		{name: "unknown kind", options: []http.RouteOption{http.WithRouteAuth(255, permission)}, auth: 255, hasTokenRoutes: true},
		{name: "session replaces JWT", options: []http.RouteOption{jwt, http.WithRouteAuth(auth.Session, permission)}, auth: auth.Session, hasTokenRoutes: true},
		{name: "bearer replaces session", options: []http.RouteOption{session, http.WithRouteAuth(auth.JWT, permission)}, auth: auth.JWT, hasTokenRoutes: true},
		{name: "last kind", options: []http.RouteOption{jwt, http.WithRouteAuth(auth.Paseto, permission)}, auth: auth.Paseto, hasTokenRoutes: true},
		{name: "clear kind", options: []http.RouteOption{http.WithRouteAuth(auth.Opaque, permission), http.WithRouteAuth(auth.None)}, auth: auth.None},
		{name: "clear exemption", options: []http.RouteOption{http.WithRouteAuth(auth.None), http.WithRouteAuth(auth.JWT, permission)}, auth: auth.JWT, hasTokenRoutes: true},
		{name: "zero direction", options: []http.RouteOption{http.WithRouteStream(0)}},
		{name: "unknown stream bits", options: []http.RouteOption{http.WithRouteStream(^http.StreamBoth)}},
		{name: "RPC", options: []http.RouteOption{http.WithRouteRPC()}, rpc: true},
		{name: "request streaming", options: []http.RouteOption{requestStream}, requestStreaming: true},
		{name: "response streaming", options: []http.RouteOption{responseStream}, responseStreaming: true},
		{name: "streaming", options: []http.RouteOption{http.WithRouteStream(http.StreamBoth)}, requestStreaming: true, responseStreaming: true},
		{name: "combined streaming", options: []http.RouteOption{requestStream, responseStream}, requestStreaming: true, responseStreaming: true},
		{name: "response first", options: []http.RouteOption{responseStream, requestStream}, requestStreaming: true, responseStreaming: true},
		{name: "repeated direction", options: []http.RouteOption{requestStream, requestStream}, requestStreaming: true},
		{
			name:              "combined flags",
			options:           []http.RouteOption{requestStream, http.WithRouteOperation(), http.WithRouteRPC(), responseStream, http.WithRouteRPC()},
			operation:         true,
			rpc:               true,
			requestStreaming:  true,
			responseStreaming: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			router, mux, policy := test.NewHTTPRouter()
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
			require.Equal(t, tt.rpc, policy.IsRPC(req))
			require.Equal(t, tt.auth, policy.AuthKind(req))
			if tt.auth == auth.None {
				require.Empty(t, policy.Permission(req))
			} else {
				require.Equal(t, permission, policy.Permission(req))
			}
			require.Equal(t, tt.auth == auth.None, policy.IsUnauthenticated(req))
			require.Equal(t, tt.hasTokenRoutes, policy.HasTokenRoutes())
			require.Equal(t, tt.requestStreaming, policy.IsRequestStreaming(req))
			require.Equal(t, tt.responseStreaming, policy.IsResponseStreaming(req))
			require.Equal(t, http.StatusOK, res.Code)
		})
	}
}

func TestRouterRegistersRoutesWithoutPermissions(t *testing.T) {
	for _, tt := range []struct {
		name    string
		options []http.RouteOption
		kind    auth.Kind
	}{
		{"missing permission", []http.RouteOption{http.WithRouteAuth(auth.JWT)}, auth.JWT},
		{"blank first permission", []http.RouteOption{http.WithRouteAuth(auth.Session, " ", "reports:read")}, auth.Session},
		{"public ignores permission", []http.RouteOption{http.WithRouteAuth(auth.None, "reports:read")}, auth.None},
		{"permission cleared", []http.RouteOption{http.WithRouteAuth(auth.JWT, "reports:read"), http.WithRouteAuth(auth.Session)}, auth.Session},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router, mux, policy := test.NewHTTPRouter()
			handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
			router.HandleRoute("GET /reports", handler, tt.options...)

			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports", http.NoBody)
			_, req.Pattern = mux.Handler(req)
			require.Equal(t, "GET /reports", req.Pattern)
			require.Equal(t, tt.kind, policy.AuthKind(req))
			require.Empty(t, policy.Permission(req))
		})
	}
}

func TestRouteCacheControl(t *testing.T) {
	private := http.WithRouteAuth(auth.Session, "reports:read")
	cache := http.WithRouteCacheControl("private, max-age=10")
	for _, tt := range []struct {
		name    string
		options []http.RouteOption
		want    http.CacheControl
	}{
		{"public default", nil, ""},
		{"public cache", []http.RouteOption{http.WithRouteCacheControl("public, max-age=30")}, "public, max-age=30"},
		{"last cache policy", []http.RouteOption{http.WithRouteCacheControl("no-store"), cache}, "private, max-age=10"},
		{"session default", []http.RouteOption{private}, "no-store"},
		{"session override", []http.RouteOption{cache, private}, "private, max-age=10"},
		{"restore default", []http.RouteOption{private, cache, http.WithRouteCacheControl("")}, "no-store"},
		{"clear session", []http.RouteOption{private, http.WithRouteAuth(auth.None)}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			router, mux, policy := test.NewHTTPRouter()
			router.HandleRoute("GET /reports", http.HandlerFunc(func(res http.ResponseWriter, _ *http.Request) {
				require.Equal(t, tt.want, http.GetCacheControl(res.Header()))
				res.WriteHeader(http.StatusNoContent)
			}), tt.options...)
			req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/reports", http.NoBody)
			res := httptest.NewRecorder()
			if !tt.want.IsEmpty() {
				res.Header().Set(http.CacheControlKey, "public, max-age=3600")
			}
			mux.ServeHTTP(res, req)
			require.Equal(t, tt.want, policy.CacheControl(req))
			require.Equal(t, tt.want, http.GetCacheControl(res.Result().Header))
		})
	}
}

func TestSessionRedirectRequiresPublicDestination(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	session := http.WithRouteAuth(auth.Session, "reports:read")
	redirect := http.WithRouteSessionRedirect("/enter")
	router.HandleRoute("GET /reports", handler, session, redirect)
	router.HandleRoute("POST /reports", handler, http.WithRouteAuth(auth.JWT, "reports:write"), redirect)
	router.HandleRoute("GET /invalid", handler, session, redirect, http.WithRouteSessionRedirect("//example.org"))
	router.HandleRoute("GET staff.example/enter", handler, session, redirect)
	router.HandleRoute("GET /private", handler, session, http.WithRouteSessionRedirect("/reports"))
	router.HandleRoute("GET /dashboard", handler, session, http.WithRouteSessionRedirect("/"))
	router.HandleRoute("GET /{$}", handler)

	match := func(method, target string) *http.Request {
		req := httptest.NewRequestWithContext(t.Context(), method, target, http.NoBody)
		_, req.Pattern = mux.Handler(req)
		require.NotEmpty(t, req.Pattern, target)
		return req
	}
	reports := match(http.MethodGet, "/reports")
	require.Empty(t, policy.SessionRedirect(reports, mux), "missing login")
	router.HandleRoute("POST /enter", handler)
	require.Empty(t, policy.SessionRedirect(reports, mux), "POST only")
	router.HandleRoute("GET /enter", handler)
	require.Equal(t, "/enter", policy.SessionRedirect(reports, mux))

	invalid := match(http.MethodGet, "/invalid")
	require.Equal(t, auth.Session, policy.AuthKind(invalid))
	require.Empty(t, policy.SessionRedirect(invalid, mux))
	require.Empty(t, policy.SessionRedirect(match(http.MethodPost, "/reports"), mux), "bearer route")
	require.Equal(t, "/", policy.SessionRedirect(match(http.MethodGet, "/dashboard"), mux))
	for _, target := range []string{"/private", "https://staff.example:8443/reports", "https://staff.example:8443/enter"} {
		require.Empty(t, policy.SessionRedirect(match(http.MethodGet, target), mux), target)
	}
}

func TestRouterPrefersAuthenticationOverOperation(t *testing.T) {
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	required := http.WithRouteAuth(auth.Opaque, "reports:read")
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
			router, mux, policy := test.NewHTTPRouter()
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
			require.Equal(t, "reports:read", policy.Permission(get))

			post := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/reports", http.NoBody)
			mux.ServeHTTP(httptest.NewRecorder(), post)
			require.Equal(t, tt.postOperation, policy.IsOperation(post))
		})
	}
}

func TestRouterMatchesParameterizedOperationPath(t *testing.T) {
	router, mux, policy := test.NewHTTPRouter()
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
	router, mux, policy := test.NewHTTPRouter()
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
	router, mux, policy := test.NewHTTPRouter()
	handler := http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})
	router.HandleRoute("/events/feed", handler, http.WithRouteAuth(auth.JWT, "events:read"), http.WithRouteStream(http.StreamRequest))
	router.HandleRoute("POST /events/feed", handler, http.WithRouteRPC(), http.WithRouteStream(http.StreamResponse))

	for _, tt := range []struct {
		method            string
		path              string
		auth              auth.Kind
		miss              bool
		rpc               bool
		requestStreaming  bool
		responseStreaming bool
	}{
		{method: http.MethodPost, path: "/events/feed", auth: auth.None, rpc: true, responseStreaming: true},
		{method: http.MethodPut, path: "/events/feed", auth: auth.JWT, requestStreaming: true},
		// The decoded path matches both registrations, but the mux sees one segment.
		{method: http.MethodPost, path: "/events%2Ffeed", auth: auth.None, miss: true},
		{method: http.MethodPut, path: "/events%2Ffeed", auth: auth.None, miss: true},
	} {
		t.Run(tt.method+" "+tt.path, func(t *testing.T) {
			req := httptest.NewRequestWithContext(t.Context(), tt.method, tt.path, http.NoBody)
			mux.ServeHTTP(httptest.NewRecorder(), req)

			require.Equal(t, tt.miss, policy.IsRouteMiss(req))
			require.Equal(t, tt.auth, policy.AuthKind(req))
			require.Equal(t, tt.rpc, policy.IsRPC(req))
			require.Equal(t, tt.requestStreaming, policy.IsRequestStreaming(req))
			require.Equal(t, tt.responseStreaming, policy.IsResponseStreaming(req))
		})
	}
}
