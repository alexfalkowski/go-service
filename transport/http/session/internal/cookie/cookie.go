package cookie

import (
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/strings"
)

const name = "__Host-session"

// ID returns the session ID or an empty string for missing or duplicate cookies.
func ID(req *http.Request) string {
	cookies := req.CookiesNamed(name)
	if len(cookies) != 1 {
		return strings.Empty
	}
	return cookies[0].Value
}

// Set writes a session cookie for the current host.
func Set(res http.ResponseWriter, id string) {
	write(res, id, 0)
}

// Clear expires the session cookie with the same attributes used by [Set].
func Clear(res http.ResponseWriter) {
	write(res, strings.Empty, -1)
}

func write(res http.ResponseWriter, id string, maxAge int) {
	http.SetCookie(res, &http.Cookie{
		Name: name, Value: id, Path: "/", MaxAge: maxAge,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	})
}
