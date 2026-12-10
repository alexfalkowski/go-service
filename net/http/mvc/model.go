package mvc

// Error is the client-safe response selected by a [FailureHandler].
type Error[M any] struct {
	// Model optionally supplies the page model for the selected view.
	// If nil, the view receives the *Error as its model.
	Model *M

	// Message is the client-visible text or localization key available through [Template.Error].
	Message string

	// Code is the HTTP status to write with the selected view.
	Code int
}
