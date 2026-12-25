package recovery

import (
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/runtime"
	snoop "github.com/felixge/httpsnoop"
)

// Handler recovers downstream panics before the final response is committed.
type Handler struct{}

// ServeHTTP writes a safe 500 response on panic. After a write or flush it
// re-panics so the HTTP server can abort the response.
func (*Handler) ServeHTTP(res http.ResponseWriter, req *http.Request, next http.HandlerFunc) {
	committed := false
	hooks := snoop.Hooks{
		WriteHeader: func(writeHeader snoop.WriteHeaderFunc) snoop.WriteHeaderFunc {
			return func(code int) {
				writeHeader(code)
				// Informational responses do not commit the final response, except 101 switches protocols.
				if code == http.StatusSwitchingProtocols || code >= http.StatusOK {
					committed = true
				}
			}
		},
		Write: func(write snoop.WriteFunc) snoop.WriteFunc {
			return func(bytes []byte) (int, error) {
				committed = true
				return write(bytes)
			}
		},
		ReadFrom: func(readFrom snoop.ReadFromFunc) snoop.ReadFromFunc {
			return func(reader io.Reader) (int64, error) {
				committed = true
				return readFrom(reader)
			}
		},
		WriteString: func(writeString snoop.WriteStringFunc) snoop.WriteStringFunc {
			return func(value string) (int, error) {
				committed = true
				return writeString(value)
			}
		},
		Flush: func(flush snoop.FlushFunc) snoop.FlushFunc {
			return func() {
				committed = true
				flush()
			}
		},
		FlushError: func(flushError snoop.FlushErrorFunc) snoop.FlushErrorFunc {
			return func() error {
				committed = true
				return flushError()
			}
		},
	}
	defer func() {
		if value := recover(); value != nil {
			if committed {
				// The response is already on the wire, so writing a safe 500 would mix
				// response states. Let net/http abort the broken in-flight response.
				panic(value)
			}

			err := runtime.ConvertRecover(value)
			_ = status.WriteError(req.Context(), res, status.SafeError(http.StatusInternalServerError, err))
		}
	}()

	next(snoop.Wrap(res, hooks), req)
}
