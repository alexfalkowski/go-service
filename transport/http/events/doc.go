// Package events provides CloudEvents HTTP sender/receiver wiring for go-service.
//
// This package integrates go-service CloudEvents HTTP helpers with transport wiring.
// It provides helpers to:
//   - register HTTP routes that verify webhook signatures and dispatch CloudEvents to a ReceiverFunc, and
//   - create CloudEvents HTTP clients that send events using an existing HTTP client and configured encoding.
//
// Receiver panics are recovered at the CloudEvents callback boundary. The CloudEvents SDK otherwise recovers
// callback panics internally, before go-service's transport recovery middleware can write its safe response or
// emit its request log. A recovered panic becomes a safe HTTP 500/NACK response, and its diagnostic error is
// recorded for the standard HTTP logger without being exposed to the sender.
//
// Start with [NewReceiver] / [Receiver.Register] for receiving and [NewSender] for sending.
package events
