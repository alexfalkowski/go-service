package proto

import (
	"github.com/alexfalkowski/go-service/v3/encoding/errors"
	"github.com/alexfalkowski/go-service/v3/io"
	"github.com/alexfalkowski/go-service/v3/reflect"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

// Message is an alias for proto.Message.
type Message = proto.Message

// FullName is an alias of [protoreflect.FullName] for qualified protobuf names such as "greet.v1.Greeter".
type FullName = protoreflect.FullName

// Name is an alias of [protoreflect.Name] for a single protobuf identifier such as "SayHello".
type Name = protoreflect.Name

// Equal reports whether x and y have equal protobuf contents using [proto.Equal].
func Equal(x, y Message) bool {
	return proto.Equal(x, y)
}

// Clone returns a deep copy of m using [proto.Clone].
func Clone(m Message) Message {
	return proto.Clone(m)
}

// CloneOf returns a deep copy of m with the same concrete type using [proto.CloneOf].
func CloneOf[M Message](m M) M {
	return proto.CloneOf(m)
}

// Merge merges src into dst using [proto.Merge]. Both messages must have the same descriptor.
func Merge(dst, src Message) {
	proto.Merge(dst, src)
}

// Reset clears every field of m in place using [proto.Reset].
func Reset(m Message) {
	proto.Reset(m)
}

// Size returns the size in bytes of the protobuf wire encoding of m using [proto.Size].
func Size(m Message) int {
	return proto.Size(m)
}

func message(v any) (Message, error) {
	msg, ok := v.(Message)
	if !ok || reflect.IsNil(msg) {
		return nil, errors.ErrInvalidType
	}

	return msg, nil
}

func readMessage(r io.Reader, v any) (Message, []byte, error) {
	msg, err := message(v)
	if err != nil {
		return nil, nil, err
	}

	bytes, _, err := io.ReadAll(r)
	if err != nil {
		return nil, nil, err
	}

	return msg, bytes, nil
}

func marshalMessage(w io.Writer, v any, marshal func(Message) ([]byte, error)) error {
	msg, err := message(v)
	if err != nil {
		return err
	}

	bytes, err := marshal(msg)
	if err != nil {
		return err
	}

	_, err = w.Write(bytes)
	return err
}

func unmarshalMessage(r io.Reader, v any, unmarshal func([]byte, Message) error) error {
	msg, bytes, err := readMessage(r, v)
	if err != nil {
		return err
	}

	return unmarshal(bytes, msg)
}
