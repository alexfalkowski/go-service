package mvc

import (
	"github.com/alexfalkowski/go-service/v3/i18n"
	"github.com/alexfalkowski/go-service/v3/meta"
)

// Template is the composite model rendered by View templates.
type Template struct {
	// Meta contains request-scoped attributes available to the view.
	Meta meta.Map

	// Error contains client-safe error details when rendering a response selected by [Action.OnFailure].
	// It is nil for other views.
	Error *TemplateError

	// Model holds the data for the selected view. A failure response with no page model supplies the
	// [Error] response itself.
	Model any

	// Localizer renders localized text when the server has a catalog; otherwise it is nil.
	Localizer *i18n.Localizer
}

// TemplateError contains the status and client-safe message selected for a failure view.
type TemplateError struct {
	// Message is the client-visible text or localization key supplied by the failure handler.
	Message string

	// Code is the selected HTTP status.
	Code int
}
