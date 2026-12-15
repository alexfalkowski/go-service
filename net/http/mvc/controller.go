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
	// A nil handler uses the default status-only response.
	OnFailure FailureHandler[Model]
}

// Controller handles a request and returns its view, model, and error. It can return a view and
// model with an error so the failure handler can reuse them. Construct views during startup or
// route registration with [Server.NewFullView], [Server.NewPartialView], or [Server.NewViewPair].
type Controller[Model any] func(ctx context.Context) (*View, *Model, error)

// Failure describes the request failure passed to a [FailureHandler].
type Failure[M any] struct {
	// View is the view returned by the controller. It may be nil.
	View *View

	// Model is the page model returned by the controller. It may be nil.
	Model *M

	// Err is the non-nil error selected at render entry.
	Err error
}

// FailureHandler selects a view and client-safe response for a controller error or request deadline.
// A nil returned view or *Error selects the default status-only response. The handler may set response
// headers through net/http/meta before MVC writes the status and body.
type FailureHandler[Model any] func(ctx context.Context, failure Failure[Model]) (*View, *Error[Model])

// NotFoundController returns the view and model used to render an MVC not-found response.
//
// It is used by Handler for unmatched routes.
type NotFoundController[Model any] func(ctx context.Context) (*View, *Model)

// IsPut reports whether ctx carries a PUT request. It returns false when ctx carries no request.
func IsPut(ctx context.Context) bool {
	req := meta.Request(ctx)
	return req != nil && req.Method == http.MethodPut
}
