package mvc

import "github.com/alexfalkowski/go-service/v3/context"

// Action binds a controller and its error handler to an MVC route.
type Action[Model any] struct {
	// Handle is the required controller that selects a view and model for a successful request.
	Handle Controller[Model]

	// OnError optionally selects a response for the failure observed at render entry.
	// A nil handler uses the default status-only response.
	OnError ErrorHandler
}

// Controller handles a request and returns the view and model for success.
// MVC uses the error alone when the controller fails. Construct views during
// startup or route registration with [Server.NewFullView], [Server.NewPartialView], or [Server.NewViewPair].
type Controller[Model any] func(ctx context.Context) (*View, *Model, error)

// ErrorHandler selects a view and client-safe model for a controller error or request deadline.
// Return a view and a model with an HTTP status code to handle the failure. A nil view
// or model selects the default status-only response. The handler may set response
// headers through net/http/meta before MVC writes the status and body.
type ErrorHandler func(ctx context.Context, err error) (*View, *Error)

// NotFoundController returns the view and model used to render an MVC not-found response.
//
// It is used by Handler for unmatched routes.
type NotFoundController[Model any] func(ctx context.Context) (*View, *Model)
