package proto_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/encoding/codec"
	"github.com/alexfalkowski/go-service/v3/encoding/errors"
	"github.com/alexfalkowski/go-service/v3/encoding/proto"
	"github.com/alexfalkowski/go-service/v3/internal/test"
	v1 "github.com/alexfalkowski/go-service/v3/internal/test/greet/v1"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/net/grpc/health"
	"github.com/alexfalkowski/go-service/v3/strings"
	"github.com/stretchr/testify/require"
)

func TestEqualComparesMessageContents(t *testing.T) {
	msg := &health.Response{Status: health.Serving}

	require.True(t, proto.Equal(msg, &health.Response{Status: health.Serving}), "separate messages with the same contents should compare equal")
	require.False(t, proto.Equal(msg, &health.Response{Status: health.NotServing}), "different field values should compare unequal")
	require.False(t, proto.Equal((*health.Response)(nil), &health.Response{}), "a typed nil and an empty message should compare unequal")
}

func TestCloneReturnsIndependentMessage(t *testing.T) {
	msg := &health.ListResponse{Statuses: map[string]*health.Response{"api": {Status: health.Serving}}}

	cloned, ok := proto.Clone(msg).(*health.ListResponse)
	require.True(t, ok, "clone should retain the message type")
	require.Equal(t, health.Serving, cloned.GetStatuses()["api"].GetStatus())

	cloned.Statuses["api"].Status = health.NotServing
	require.Equal(t, health.Serving, msg.GetStatuses()["api"].GetStatus(), "editing the clone should leave the original nested message intact")
}

func TestCloneOfReturnsIndependentTypedMessage(t *testing.T) {
	msg := &health.Response{Status: health.Serving}

	cloned := proto.CloneOf(msg)
	require.Equal(t, health.Serving, cloned.GetStatus())

	cloned.Status = health.NotServing
	require.Equal(t, health.Serving, msg.GetStatus(), "editing the typed clone should leave the original intact")
}

func TestMergeUpdatesDestinationFields(t *testing.T) {
	dst := &health.ListResponse{Statuses: map[string]*health.Response{
		"api":   {Status: health.Serving},
		"cache": {Status: health.Serving},
	}}
	src := &health.ListResponse{Statuses: map[string]*health.Response{
		"api":      {Status: health.NotServing},
		"database": {Status: health.Serving},
	}}

	proto.Merge(dst, src)

	require.Equal(t, health.NotServing, dst.GetStatuses()["api"].GetStatus(), "merge should replace overlapping entries")
	require.Equal(t, health.Serving, dst.GetStatuses()["cache"].GetStatus(), "merge should preserve destination-only entries")
	require.Equal(t, health.Serving, dst.GetStatuses()["database"].GetStatus(), "merge should copy source-only entries")
}

func TestResetClearsMessageFields(t *testing.T) {
	msg := &health.Response{Status: health.Serving}
	msg.ProtoReflect().SetUnknown([]byte{0x10, 0x01})

	proto.Reset(msg)

	require.Equal(t, health.Unknown, msg.GetStatus())
	require.Empty(t, msg.ProtoReflect().GetUnknown())
}

func TestSizeReportsBinaryWireSize(t *testing.T) {
	require.Equal(t, 2, proto.Size(&health.Response{Status: health.Serving}), "one-byte tag and one-byte status")
	require.Zero(t, proto.Size(&health.Response{}), "default-valued fields take no space on the wire")
}

func TestEncoderRoundTripsValue(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.NoError(t, tt.encoder.Encode(buffer, &health.Response{Status: health.Serving}))

			var decode health.Response
			require.NoError(t, tt.encoder.Decode(buffer, &decode))
			require.Equal(t, health.Serving, decode.GetStatus())
		})
	}
}

func TestEncodeRejectsInvalidType(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			var msg string
			require.ErrorIs(t, tt.encoder.Encode(buffer, &msg), errors.ErrInvalidType)
		})
	}
}

func TestDecodeRejectsInvalidType(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.NoError(t, tt.encoder.Encode(buffer, &health.Response{Status: health.Serving}))

			var msg string
			require.ErrorIs(t, tt.encoder.Decode(buffer, &msg), errors.ErrInvalidType)
		})
	}
}

func TestDecodeRejectsInvalidTypeWithoutReading(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			reader := &test.TrackingReader{Err: io.EOF}

			var msg string
			err := tt.encoder.Decode(reader, &msg)
			require.ErrorIs(t, err, errors.ErrInvalidType)
			require.Zero(t, reader.Reads)
		})
	}
}

func TestEncodersUseExpectedWireFormats(t *testing.T) {
	t.Run("binary", func(t *testing.T) {
		encoder := proto.NewBinary()
		buffer := test.Pool.Get()
		defer test.Pool.Put(buffer)

		require.NoError(t, encoder.Encode(buffer, &health.Response{Status: health.Serving}))
		require.Equal(t, []byte{0x08, 0x01}, test.Pool.Copy(buffer))

		var decode health.Response
		require.NoError(t, encoder.Decode(bytes.NewBuffer([]byte{0x08, 0x01}), &decode))
		require.Equal(t, health.Serving, decode.GetStatus())
	})

	t.Run("text", func(t *testing.T) {
		encoder := proto.NewText()
		buffer := test.Pool.Get()
		defer test.Pool.Put(buffer)

		require.NoError(t, encoder.Encode(buffer, &health.Response{Status: health.Serving}))
		require.Equal(t, "status:SERVING", strings.TrimSpace(buffer.String()))

		var decode health.Response
		require.NoError(t, encoder.Decode(bytes.NewBufferString("status:SERVING"), &decode))
		require.Equal(t, health.Serving, decode.GetStatus())
	})

	t.Run("json", func(t *testing.T) {
		encoder := proto.NewJSON()
		buffer := test.Pool.Get()
		defer test.Pool.Put(buffer)

		require.NoError(t, encoder.Encode(buffer, &health.Response{Status: health.Serving}))
		require.JSONEq(t, `{"status":"SERVING"}`, buffer.String())

		var decode health.Response
		require.NoError(t, encoder.Decode(bytes.NewBufferString(`{"status":"SERVING"}`), &decode))
		require.Equal(t, health.Serving, decode.GetStatus())
	})
}

func TestDecodeRejectsUnknownFields(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		encoder := proto.NewJSON()

		var decode health.Response
		require.Error(t, encoder.Decode(bytes.NewBufferString(`{"status":"SERVING","futureField":"ignored"}`), &decode))
	})

	t.Run("text", func(t *testing.T) {
		encoder := proto.NewText()

		var decode health.Response
		require.Error(t, encoder.Decode(bytes.NewBufferString("status: SERVING\nfuture_field: \"ignored\""), &decode))
	})
}

func TestDecodeDiscardsUnknownFields(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		encoder := proto.NewJSON()

		var decode health.Response
		require.NoError(t, encoder.Decode(bytes.NewBufferString(`{"status":"SERVING","futureField":"ignored"}`), &decode, codec.WithDiscardUnknown()))
		require.Equal(t, health.Serving, decode.GetStatus())
	})

	t.Run("text", func(t *testing.T) {
		encoder := proto.NewText()

		var decode health.Response
		require.NoError(t, encoder.Decode(bytes.NewBufferString("status: SERVING\nfuture_field: \"ignored\""), &decode, codec.WithDiscardUnknown()))
		require.Equal(t, health.Serving, decode.GetStatus())
	})
}

func TestEncodeRejectsMissingRequiredFields(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.Error(t, tt.encoder.Encode(buffer, &v1.PartialMessage{}))
		})
	}
}

func TestEncodeAllowsPartialWithOption(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.NoError(t, tt.encoder.Encode(buffer, &v1.PartialMessage{}, codec.WithAllowPartial()))
		})
	}
}

func TestDecodeRejectsMissingRequiredFields(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.NoError(t, tt.encoder.Encode(buffer, &v1.PartialMessage{}, codec.WithAllowPartial()))

			var decode v1.PartialMessage
			require.Error(t, tt.encoder.Decode(buffer, &decode))
		})
	}
}

func TestDecodeAllowsPartialWithOption(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			buffer := test.Pool.Get()
			defer test.Pool.Put(buffer)

			require.NoError(t, tt.encoder.Encode(buffer, &v1.PartialMessage{}, codec.WithAllowPartial()))

			var decode v1.PartialMessage
			require.NoError(t, tt.encoder.Decode(buffer, &decode, codec.WithAllowPartial()))
		})
	}
}

func TestEncodeReturnsWriteError(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			require.ErrorIs(t, tt.encoder.Encode(test.ErrWriter{}, &health.Response{Status: health.Serving}), test.ErrFailed)
		})
	}
}

func TestDecodeReturnsReadError(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			var msg health.Response
			require.ErrorIs(t, tt.encoder.Decode(&test.ErrReaderCloser{}, &msg), test.ErrFailed)
		})
	}
}

func TestEncodeRejectsTypedNilValue(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			var msg *health.Response

			err := tt.encoder.Encode(io.Discard, msg)
			require.ErrorIs(t, err, errors.ErrInvalidType)
		})
	}
}

func TestInvalidTypedNilDecodeDoesNotRead(t *testing.T) {
	for _, tt := range protoEncoders() {
		t.Run(tt.name, func(t *testing.T) {
			reader := &test.TrackingReader{Err: io.EOF}
			var msg *health.Response

			err := tt.encoder.Decode(reader, msg)
			require.ErrorIs(t, err, errors.ErrInvalidType)
			require.Zero(t, reader.Reads)
		})
	}
}

func protoEncoders() []struct {
	encoder codec.Encoder
	name    string
} {
	return []struct {
		encoder codec.Encoder
		name    string
	}{
		{encoder: proto.NewBinary(), name: "binary"},
		{encoder: proto.NewJSON(), name: "json"},
		{encoder: proto.NewText(), name: "text"},
	}
}
