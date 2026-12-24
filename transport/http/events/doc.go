// Package events sends and receives CloudEvents over HTTP.
//
// Request a *[Receiver] in your registration function and call [Receiver.Register] with the route and your event handler.
// Configure webhook secrets under hooks. Registration fails if signature verification is unavailable.
// Receive routes accept signed events in structured HTTP encoding. A handler panic returns a safe HTTP 500 response and records the error in the request log.
//
// Use [NewSender] with your downstream HTTP client to send events. Structured encoding is the default.
// For signed events, let the CloudEvents SDK retry deliveries so it signs each attempt with a fresh timestamp and the same Webhook-Id.
package events
