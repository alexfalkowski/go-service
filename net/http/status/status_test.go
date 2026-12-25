package status_test

import (
	"fmt"
	"net/http/httptest"
	"testing"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/net/grpc/codes"
	grpcstatus "github.com/alexfalkowski/go-service/v4/net/grpc/status"
	"github.com/alexfalkowski/go-service/v4/net/http"
	httpstatus "github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/stretchr/testify/require"
)

func TestIsErrorRecognizesWrappedCoder(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &test.CoderError{StatusCode: http.StatusConflict})
	require.True(t, httpstatus.IsError(err))
}

func TestCodeRecognizesWrappedCoder(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &test.CoderError{StatusCode: http.StatusConflict})
	require.Equal(t, http.StatusConflict, httpstatus.Code(err))
}

func TestFromErrorKeepsWrappedCoder(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &test.CoderError{StatusCode: http.StatusConflict})
	require.Same(t, err, httpstatus.FromError(http.StatusBadRequest, err))
}

func TestFromErrorWrapsCause(t *testing.T) {
	err := httpstatus.BadRequestError(test.ErrInvalid)

	require.ErrorIs(t, err, test.ErrInvalid)
	require.True(t, httpstatus.IsError(err))
	require.Equal(t, http.StatusBadRequest, httpstatus.Code(err))
	require.Equal(t, test.ErrInvalid.Error(), err.Error())
}

func TestFromErrorAllowsNil(t *testing.T) {
	err := httpstatus.FromError(http.StatusBadRequest, nil)

	require.Equal(t, "http: bad request", err.Error())
	require.Equal(t, http.StatusBadRequest, httpstatus.Code(err))
}

func TestWriteErrorUsesSafeMessageForFromError(t *testing.T) {
	res := httptest.NewRecorder()

	err := httpstatus.WriteError(t.Context(), res, httpstatus.BadRequestError(test.ErrInvalid))

	require.NoError(t, err)
	require.Equal(t, http.StatusBadRequest, res.Code)
	test.RequireTrimmedResponseBody(t, res, "http: bad request")
}

func TestWriteErrorUsesSafeMessage(t *testing.T) {
	res := httptest.NewRecorder()

	err := httpstatus.WriteError(t.Context(), res, httpstatus.SafeError(http.StatusUnauthorized, test.ErrInvalid))

	require.NoError(t, err)
	require.Equal(t, http.StatusUnauthorized, res.Code)
	test.RequireTrimmedResponseBody(t, res, "http: unauthorized")
}

func TestHandleMuxErrorWritesNotFoundStatus(t *testing.T) {
	handler := http.NewMuxErrorHandler(http.NewServeMux(), test.Pool, httpstatus.HandleMuxError)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/missing", http.NoBody)
	res := httptest.NewRecorder()

	handler.ServeHTTP(res, req)
	require.Equal(t, http.StatusNotFound, res.Code)
	require.Equal(t, "text/error; charset=utf-8", res.Header().Get(http.ContentTypeKey))
	test.RequireTrimmedResponseBody(t, res, "http: not found")
}

func TestStatusErrorUsesDefaultMessage(t *testing.T) {
	require.Equal(t, "http: bad request", httpstatus.DefaultMessage(http.StatusBadRequest))
	require.Equal(t, "http: client closed request", httpstatus.DefaultMessage(http.StatusClientClosedRequest))
	require.Equal(t, "http: internal server error", httpstatus.DefaultMessage(999))
}

func TestSafeErrorAllowsNilCause(t *testing.T) {
	err := httpstatus.SafeError(http.StatusUnauthorized, nil)

	require.Equal(t, "http: unauthorized", err.Error())
	require.Equal(t, http.StatusUnauthorized, httpstatus.Code(err))
}

func TestSafeErrorKeepsWrappedCoder(t *testing.T) {
	err := fmt.Errorf("wrapped: %w", &test.CoderError{StatusCode: http.StatusConflict})

	require.Same(t, err, httpstatus.SafeError(http.StatusBadRequest, err))
}

func TestSafeErrorfFormatsSafeHTTPMessage(t *testing.T) {
	err := httpstatus.SafeErrorf(http.StatusUnauthorized, test.ErrInvalid, "load tenant %s", "tenant-1")

	require.ErrorIs(t, err, test.ErrInvalid)
	require.Equal(t, http.StatusUnauthorized, httpstatus.Code(err))
	require.Contains(t, err.Error(), "load tenant tenant-1")

	res := httptest.NewRecorder()
	require.NoError(t, httpstatus.WriteError(t.Context(), res, err))
	test.RequireTrimmedResponseBody(t, res, "http: unauthorized")
}

func TestSafeErrorfWithoutCause(t *testing.T) {
	err := httpstatus.SafeErrorf(http.StatusUnauthorized, nil, "load tenant %s", "tenant-1")

	require.Equal(t, http.StatusUnauthorized, httpstatus.Code(err))
	require.Contains(t, err.Error(), "load tenant tenant-1")

	res := httptest.NewRecorder()
	require.NoError(t, httpstatus.WriteError(t.Context(), res, err))
	test.RequireTrimmedResponseBody(t, res, "http: unauthorized")
}

func TestSafeErrorfWithoutFormat(t *testing.T) {
	err := httpstatus.SafeErrorf(http.StatusUnauthorized, test.ErrInvalid, "")

	require.ErrorIs(t, err, test.ErrInvalid)
	require.Equal(t, http.StatusUnauthorized, httpstatus.Code(err))

	res := httptest.NewRecorder()
	require.NoError(t, httpstatus.WriteError(t.Context(), res, err))
	test.RequireTrimmedResponseBody(t, res, "http: unauthorized")
}

func TestLocalErrorCreatesLocalHTTPError(t *testing.T) {
	err := httpstatus.LocalError(httpstatus.SafeError(http.StatusTooManyRequests, test.ErrInvalid))

	require.True(t, httpstatus.IsLocalError(err))
	require.True(t, httpstatus.IsError(err))
	require.ErrorIs(t, err, test.ErrInvalid)
	require.Equal(t, http.StatusTooManyRequests, httpstatus.Code(err))
	require.Equal(t, test.ErrInvalid.Error(), err.Error())
}

func TestLocalErrorAllowsNil(t *testing.T) {
	require.NoError(t, httpstatus.LocalError(nil))
}

func TestSafeErrorUsesRequestEntityTooLargeForMaxBytesError(t *testing.T) {
	err := httpstatus.SafeError(http.StatusBadRequest, &http.MaxBytesError{Limit: 1})

	require.True(t, httpstatus.IsError(err))
	require.Equal(t, http.StatusRequestEntityTooLarge, httpstatus.Code(err))
}

func TestWriteErrorUsesDefaultSafeMessageForUnknownStatusCode(t *testing.T) {
	res := httptest.NewRecorder()

	err := httpstatus.WriteError(t.Context(), res, &test.CoderError{StatusCode: 999})

	require.NoError(t, err)
	require.Equal(t, 999, res.Code)
	test.RequireTrimmedResponseBody(t, res, "http: internal server error")
}

func TestWriteErrorUsesClientClosedRequestMessageForCanceledGRPCStatus(t *testing.T) {
	res := httptest.NewRecorder()
	status, ok := grpcstatus.FromError(grpcstatus.Error(codes.Canceled, "client canceled"))
	require.True(t, ok)

	err := httpstatus.WriteError(t.Context(), res, status.Err())

	require.NoError(t, err)
	require.Equal(t, http.StatusClientClosedRequest, res.Code)
	test.RequireTrimmedResponseBody(t, res, "http: client closed request")
}

func TestCodeRecognizesMaxBytesError(t *testing.T) {
	err := &http.MaxBytesError{Limit: 1}

	require.Equal(t, http.StatusRequestEntityTooLarge, httpstatus.Code(err))
}

func TestBadRequestErrorUsesRequestEntityTooLargeForMaxBytesError(t *testing.T) {
	err := httpstatus.BadRequestError(&http.MaxBytesError{Limit: 1})

	require.True(t, httpstatus.IsError(err))
	require.Equal(t, http.StatusRequestEntityTooLarge, httpstatus.Code(err))
}

func TestBadRequestErrorWrapsMaxBytesError(t *testing.T) {
	maxBytesErr := &http.MaxBytesError{Limit: 1}
	err := httpstatus.BadRequestError(maxBytesErr)

	require.ErrorIs(t, err, maxBytesErr)
}

func TestCodeMapsGRPCStatusCodes(t *testing.T) {
	for _, tc := range []struct {
		name string
		code codes.Code
		want int
	}{
		{name: "ok", code: codes.OK, want: http.StatusOK},
		{name: "canceled", code: codes.Canceled, want: http.StatusClientClosedRequest},
		{name: "unknown", code: codes.Unknown, want: http.StatusInternalServerError},
		{name: "invalid argument", code: codes.InvalidArgument, want: http.StatusBadRequest},
		{name: "deadline exceeded", code: codes.DeadlineExceeded, want: http.StatusGatewayTimeout},
		{name: "not found", code: codes.NotFound, want: http.StatusNotFound},
		{name: "already exists", code: codes.AlreadyExists, want: http.StatusConflict},
		{name: "permission denied", code: codes.PermissionDenied, want: http.StatusForbidden},
		{name: "unauthenticated", code: codes.Unauthenticated, want: http.StatusUnauthorized},
		{name: "resource exhausted", code: codes.ResourceExhausted, want: http.StatusTooManyRequests},
		{name: "failed precondition", code: codes.FailedPrecondition, want: http.StatusBadRequest},
		{name: "aborted", code: codes.Aborted, want: http.StatusConflict},
		{name: "out of range", code: codes.OutOfRange, want: http.StatusBadRequest},
		{name: "unimplemented", code: codes.Unimplemented, want: http.StatusNotImplemented},
		{name: "internal", code: codes.Internal, want: http.StatusInternalServerError},
		{name: "unavailable", code: codes.Unavailable, want: http.StatusServiceUnavailable},
		{name: "data loss", code: codes.DataLoss, want: http.StatusInternalServerError},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := grpcstatus.Error(tc.code, tc.name)

			require.Equal(t, tc.want, httpstatus.Code(err))
		})
	}
}

func TestCodeMapsUnknownGRPCStatusCodeToInternalServerError(t *testing.T) {
	err := grpcstatus.Error(codes.Code(999), "unknown")

	require.Equal(t, http.StatusInternalServerError, httpstatus.Code(err))
}

func TestCodeMapsContextErrors(t *testing.T) {
	for _, tc := range []struct {
		err  error
		name string
		want int
	}{
		{name: "canceled", err: context.Canceled, want: http.StatusClientClosedRequest},
		{name: "wrapped canceled", err: fmt.Errorf("wrapped: %w", context.Canceled), want: http.StatusClientClosedRequest},
		{name: "deadline exceeded", err: context.DeadlineExceeded, want: http.StatusGatewayTimeout},
		{name: "wrapped deadline exceeded", err: fmt.Errorf("wrapped: %w", context.DeadlineExceeded), want: http.StatusGatewayTimeout},
	} {
		t.Run(tc.name, func(t *testing.T) {
			require.Equal(t, tc.want, httpstatus.Code(tc.err))
		})
	}
}

func TestWriteErrorReturnsWriteFailure(t *testing.T) {
	res := &test.ErrResponseWriter{}

	err := httpstatus.WriteError(t.Context(), res, httpstatus.BadRequestError(test.ErrInvalid))

	require.ErrorIs(t, err, test.ErrFailed)
	require.Equal(t, http.StatusBadRequest, res.Code)

	t.Run("custom response already committed", func(t *testing.T) {
		ctx := httpstatus.WithRequestError(t.Context())
		ctx = httpstatus.WithErrorHandler(ctx, func(ctx context.Context, res http.ResponseWriter, code int) (bool, error) {
			require.ErrorIs(t, httpstatus.RequestError(ctx), test.ErrInvalid)
			res.WriteHeader(code)
			return true, test.ErrFailed
		})
		recorder := httptest.NewRecorder()
		err := httpstatus.WriteError(ctx, recorder, httpstatus.BadRequestError(test.ErrInvalid))

		require.ErrorIs(t, err, test.ErrFailed)
		require.Equal(t, http.StatusBadRequest, recorder.Code)
		test.RequireEmptyResponseBody(t, recorder)
	})
}

func TestWriteTextReturnsWriteFailure(t *testing.T) {
	res := &test.ErrResponseWriter{}

	err := httpstatus.WriteText(res, "hello")

	require.ErrorIs(t, err, test.ErrFailed)
	require.Equal(t, http.StatusOK, res.Code)
}
