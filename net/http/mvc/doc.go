// Package mvc provides a small MVC-style HTML rendering layer for go-service HTTP servers.
//
// This package provides helpers to register [Action] values that render HTML templates.
// [Server] (constructed via [NewServer], typically via dependency injection) holds the HTTP router,
// template function map, filesystem, and layout used by those helpers.
//
// Definition requirements:
//
// Route/Get/Post/etc. return false when MVC is not defined on the Server (for example when no
// filesystem or layout is configured); see [Server.IsDefined].
//
// Context requirements:
//
// Controllers and views use net/http/meta to retrieve the request and response writer from context.
// The routing helpers set these values before invoking the controller.
//
// View lifecycle:
//
// Construct views during startup or route registration so template read and parse failures fail fast before
// the server starts handling requests.
//
// Localization:
//
// Provide an application-owned *[github.com/alexfalkowski/go-service/v3/i18n.Catalog]
// alongside the filesystem and layout to enable [Template.Localizer]. Each render
// selects a language from [WithLanguage], then Accept-Language, then the catalog
// default. Set WithLanguage in middleware before the MVC handler runs; a
// controller cannot replace its caller's context by deriving a new one.
// Full, partial, error, and not-found views share this behavior. Localized
// responses add Vary: Accept-Language and Content-Language for the selected
// catalog language. User-specific language preferences also require an
// application-appropriate cache policy, such as Cache-Control: private.
//
// Localizer methods return plain text, which html/template escapes. Missing
// translations fall back to the default language; missing messages or variable
// errors fail rendering before the response body is written. Without a catalog,
// Localizer is nil and localization does not change response headers.
//
// # Error views
//
// [Server.Error] registers an application view controller for an HTTP status.
// The HTTP transport uses it for HTML and HTMX requests when middleware or a
// handler calls [github.com/alexfalkowski/go-service/v3/net/http/status.WriteError].
// A registered controller selects a full or partial view and a model. The view
// receives the status and its safe default message in [Template.Error].
// The same registration covers mux-generated 404 and 405 responses. A 405
// controller can read the mux's Allow header through net/http/meta.Response.
//
// [Action.OnFailure] can select a view for a controller error or request deadline.
// It receives a [Failure] with the controller's view and model. It returns an
// [Error] with the HTTP status, a client-safe message, and an optional page model.
// The selected view reads the status and message through [Template.Error].
// [Template.Model] holds the chosen page model, or the error response itself
// when the page model is nil. Standard error views can read .Model.Code and
// .Model.Message in that case. If the handler is absent or declines, MVC tries
// [Server.Error] before falling back to an empty response.
//
// # Static assets
//
// Provide [Assets] through [ServerParams.Assets]. [NewServer] mounts the assets at startup when MVC is
// defined. The assetURL template function resolves the name of a declared asset to its versioned URL.
// Use <style>{{inlineCSS "error.css"}}</style> to embed a trusted .css file or manifest by asset name.
// Both helpers use the same startup snapshot. Unknown names fail rendering, as do attempts to inline
// non-CSS assets, JavaScript entry points, or content containing a case-insensitive "</style" sequence.
// Set [Asset.EntryPoint] to bundle JavaScript and its relative imports from the application filesystem.
// Pass [StaticOption] values to [NewAssets] to configure authentication and caching for the asset routes.
// When a request supplies a version, it must match the asset's fingerprint. A mismatch returns a
// 404 with Cache-Control: no-store.
package mvc
