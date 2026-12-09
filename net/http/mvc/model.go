package mvc

// Error is the client-safe response selected by an [ErrorHandler].
type Error[M any] struct {
	// Model optionally supplies the page model for the selected view.
	// If nil, the view receives the *Error as its model.
	Model *M

	// Message is the client-visible error text available to views when Model is nil.
	Message string

	// Code is the HTTP status to write with the selected view.
	Code int
}
