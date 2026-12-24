// Package events provides CloudEvents types and helpers for HTTP applications.
//
// Create an event with [NewEvent]. Use [ContextWithTarget] to select a destination and [IsACK] or [IsNACK] to check the delivery result.
// Use the injected [github.com/alexfalkowski/go-service/v3/transport/http/events.Receiver] to register handlers for signed events.
package events
