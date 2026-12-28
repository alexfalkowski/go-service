package static

import (
	"path"
	"strconv"

	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/io"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/media"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
)

// File returns a handler for one file in fsys.
func File(fsys io.FS, name string) http.HandlerFunc {
	return func(res http.ResponseWriter, req *http.Request) {
		serveFile(req.Context(), res, fsys, name)
	}
}

// PathValue returns a handler that serves a file beneath prefix.
// An invalid value for the named request path value produces HTTP 400.
func PathValue(fsys io.FS, value, prefix string) http.HandlerFunc {
	return func(res http.ResponseWriter, req *http.Request) {
		name := req.PathValue(value)
		cleaned := path.Clean(name)
		if cleaned == "." || cleaned != name || !io.ValidPath(cleaned) || strings.Contains(cleaned, `\`) {
			err := status.BadRequestError(io.ErrInvalid)
			status.RecordError(req.Context(), err)
			writeError(res, statusCode(err))
			return
		}

		serveFile(req.Context(), res, fsys, path.Join(prefix, cleaned))
	}
}

// Write sends a static asset with HTTP 200 and uses the file extension for the content type.
// Write sets Content-Length for a nonnegative size.
func Write(res http.ResponseWriter, name string, reader io.Reader, size int64) {
	header := res.Header()
	if size >= 0 {
		header.Set(http.ContentLengthKey, strconv.FormatInt(size, 10))
	}
	mediaType := media.TypeByExtension(path.Ext(name))
	if !strings.IsEmpty(mediaType) {
		header.Set(http.ContentTypeKey, media.MustParse(mediaType).WithUTF8())
	}

	res.WriteHeader(http.StatusOK)
	_, _ = io.Copy(res, reader)
}

func serveFile(ctx context.Context, res http.ResponseWriter, fsys io.FS, name string) {
	f, err := fsys.Open(name)
	if err != nil {
		status.RecordError(ctx, err)
		writeError(res, statusCode(err))
		return
	}
	defer f.Close()

	info, err := f.Stat()
	if err != nil {
		status.RecordError(ctx, err)
		writeError(res, statusCode(err))
		return
	}
	if info.IsDir() {
		writeError(res, http.StatusNotFound)
		return
	}

	Write(res, name, f, info.Size())
}

func writeError(res http.ResponseWriter, code int) {
	res.Header().Set(http.CacheControlKey, http.CacheControlNoStore)
	res.WriteHeader(code)
}

func statusCode(err error) int {
	if errors.Is(err, io.ErrNotExist) {
		return http.StatusNotFound
	}
	if errors.Is(err, io.ErrPermission) {
		return http.StatusForbidden
	}
	return status.Code(err)
}
