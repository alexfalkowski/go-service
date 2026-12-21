package base64

import (
	"encoding/base64"

	"github.com/alexfalkowski/go-service/v3/bytes"
	"github.com/alexfalkowski/go-service/v3/errors"
	"github.com/alexfalkowski/go-service/v3/strings"
)

// ErrInvalidDecodedSize indicates that the input has the wrong length for the destination buffer.
var ErrInvalidDecodedSize = errors.New("base64: invalid decoded size")

// Encode encodes src using standard base64 encoding (RFC 4648) and returns the encoded string.
//
// This helper uses [base64.StdEncoding] and allocates a new buffer sized to the encoded output.
func Encode(src []byte) string {
	buf := make([]byte, base64.StdEncoding.EncodedLen(len(src)))
	base64.StdEncoding.Encode(buf, src)

	return bytes.String(buf)
}

// EncodedLen returns the length in bytes of the standard base64 encoding of size.
func EncodedLen(size bytes.Size) int64 {
	n := size.Bytes()
	return int64(base64.StdEncoding.EncodedLen(int(n)))
}

// Decode decodes a standard base64-encoded string s into a byte slice.
//
// This helper uses [base64.StdEncoding]. It allocates a destination buffer sized to the maximum decoded
// length, then returns the subslice actually written.
//
// It returns a non-nil error if s contains invalid base64 data.
func Decode(s string) ([]byte, error) {
	buf := make([]byte, base64.StdEncoding.DecodedLen(len(s)))
	n, err := base64.StdEncoding.Decode(buf, strings.Bytes(s))

	return buf[:n], err
}

// EncodeRawURL encodes src as unpadded base64url text.
func EncodeRawURL(src []byte) string {
	return base64.RawURLEncoding.EncodeToString(src)
}

// DecodeRawURL decodes canonical, unpadded base64url text into dst.
// It returns [ErrInvalidDecodedSize] if the decoded bytes do not fill dst exactly.
func DecodeRawURL(dst []byte, s string) error {
	if len(s) != base64.RawURLEncoding.EncodedLen(len(dst)) {
		return ErrInvalidDecodedSize
	}

	n, err := base64.RawURLEncoding.Strict().Decode(dst, strings.Bytes(s))
	if err != nil {
		return err
	}
	if n != len(dst) {
		return ErrInvalidDecodedSize
	}
	return nil
}
