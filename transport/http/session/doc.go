// Package session manages server-side browser sessions for local MVC accounts.
// Inject a *Manager into HTTP actions to obtain a CSRF token, log in and log out.
// The HTTP transport verifies the cookie on routes that require auth.Session.
package session
