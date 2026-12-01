package telemetry_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/telemetry"
	"github.com/stretchr/testify/require"
)

func TestRequestFilterExcludesRequestsMatchingAnyRule(t *testing.T) {
	filter := telemetry.NewRequestFilter()
	filter.Exclude(func(req telemetry.Request) bool {
		return req.FullMethod == "/payments.v1.Payments/Authorize"
	})
	filter.Exclude(func(req telemetry.Request) bool {
		return req.FullMethod == "/orders.v1.Orders/Create"
	})

	require.True(t, filter.Excludes(telemetry.Request{FullMethod: "/payments.v1.Payments/Authorize"}))
	require.True(t, filter.Excludes(telemetry.Request{FullMethod: "/orders.v1.Orders/Create"}))
	require.False(t, filter.Excludes(telemetry.Request{FullMethod: "/orders.v1.Orders/Get"}))
}
