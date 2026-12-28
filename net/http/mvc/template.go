package mvc

import (
	"github.com/alexfalkowski/go-service/v4/i18n"
	"github.com/alexfalkowski/go-service/v4/meta"
)

// Template is the composite model rendered by View templates.
type Template struct {
	// Meta contains request-scoped attributes available to the view.
	Meta meta.Map

	// Error contains client-safe details for [Action.OnFailure] and [Server.Error] views.
	// It is nil for other views.
	Error *TemplateError

	// Model holds the data for the selected view. When [Action.OnFailure] returns an [Error]
	// without a page model, Model holds that response itself.
	Model any

	// Localizer renders localized text when the server has a catalog; otherwise it is nil.
	Localizer *i18n.Localizer

	// CSRFToken holds the verified session proof when Cache-Control includes no-store.
	// It is empty for all other responses.
	CSRFToken string
}

// TemplateError contains the status and client-safe message selected for a failure view.
type TemplateError struct {
	// Message is the failure handler's text or localization key, or the safe default for [Server.Error].
	Message string

	// Code is the selected HTTP status.
	Code int
}
