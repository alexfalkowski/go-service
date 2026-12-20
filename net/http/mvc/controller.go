package mvc

import (
	"github.com/alexfalkowski/go-service/v3/context"
	"github.com/alexfalkowski/go-service/v3/net/http"
	"github.com/alexfalkowski/go-service/v3/net/http/meta"
)

// Action binds a controller and its failure handler to an MVC route.
type Action[Model any] struct {
	// Handle is the required controller that prepares a view and model for the request.
	Handle Controller[Model]

	// OnFailure optionally selects a response for the failure observed at render entry.
	// A nil handler falls back to [Server.Error] or a status-only response.
	OnFailure FailureHandler[Model]
}

// Controller handles a request and returns its view, model, and error. It can return a view and
// model with an error so the failure handler can reuse them. Construct views during startup or
// route registration with [Server.NewFullView], [Server.NewPartialView], or [Server.NewViewPair].
type Controller[Model any] func(ctx context.Context) (*View, *Model, error)

// FailureHandler selects a view and client-safe response for a controller error or request deadline.
// A nil view or *Error falls back to [Server.Error] or a status-only response.
// The handler may set response headers through net/http/meta before MVC writes the status and body.
type FailureHandler[Model any] func(ctx context.Context, failure Failure[Model]) (*View, *Error[Model])

// Failure describes the request failure passed to a [FailureHandler].
type Failure[M any] struct {
	// View is the view returned by the controller. It may be nil.
	View *View

	// Model is the page model returned by the controller. It may be nil.
	Model *M

	// Err is the non-nil error selected at render entry.
	Err error
}

// ErrorController selects a prebuilt view and application model for an HTTP error.
// Use net/http/meta to inspect the request and set response headers before rendering.
// For middleware errors without a request in net/http/meta, MVC exposes an empty body.
// The controller must leave writing the response to MVC.
type ErrorController[Model any] func(ctx context.Context) (*View, *Model)

// errorController lets the registry store controllers with different model types.
type errorController func(ctx context.Context) (*View, any)

// IsPut reports whether ctx carries a PUT request. It returns false when ctx carries no request.
func IsPut(ctx context.Context) bool {
	req := meta.Request(ctx)
	return req != nil && req.Method == http.MethodPut
}
