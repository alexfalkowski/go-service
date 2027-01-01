package session

import (
	"github.com/alexfalkowski/go-service/v4/context"
	"github.com/alexfalkowski/go-service/v4/crypto/rand"
	"github.com/alexfalkowski/go-service/v4/errors"
	"github.com/alexfalkowski/go-service/v4/net/http"
	"github.com/alexfalkowski/go-service/v4/net/http/status"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/time"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/driver"
	drivererrors "github.com/alexfalkowski/go-service/v4/transport/http/session/driver/errors"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/internal/cookie"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/internal/csrf"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/internal/state"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/alexfalkowski/go-signal/v2"
)

const keyPrefix = "session:"

// ManagerParams defines the dependencies for a [Manager].
type ManagerParams struct {
	signal.In

	// Config supplies session deadlines.
	Config *Config

	// Driver stores and renews browser sessions.
	Driver driver.Driver

	// Generator creates session identifiers and CSRF tokens.
	Generator *rand.Generator

	// Users supplies the same account hashes used by the verifier for session revocation.
	Users user.Provider

	// Verifier checks local account credentials.
	Verifier *user.Verifier
}

// NewManager returns a shared session manager or nil when the store is disabled.
func NewManager(params ManagerParams) *Manager {
	if params.Driver == nil {
		return nil
	}

	return &Manager{
		driver:    params.Driver,
		config:    params.Config,
		generator: params.Generator,
		users:     params.Users,
		verifier:  params.Verifier,
	}
}

// Manager shares a session store across HTTP handlers. A nil manager denies access.
// Methods return HTTP status errors suitable for [status.WriteError].
type Manager struct {
	driver    driver.Driver
	config    *Config
	generator *rand.Generator
	users     user.Provider
	verifier  *user.Verifier
}

// CSRF returns the current proof without extending the session. Call it from a GET
// action before rendering a form. A missing or stale cookie starts a pre-session
// that holds the login form’s CSRF token and grants no access to protected routes.
// If signed-in sessions fill the in-memory store, starting a new session returns 503.
func (m *Manager) CSRF(res http.ResponseWriter, req *http.Request) (string, error) {
	if m == nil {
		return strings.Empty, status.UnauthorizedError(nil)
	}

	s, err := m.load(req)
	if err == nil {
		return s.CSRF, nil
	}
	if status.Code(err) != http.StatusUnauthorized {
		return strings.Empty, err
	}

	return m.issue(req.Context(), res, strings.Empty)
}

// Login checks the current X-CSRF-Token and local credentials, replaces the
// cookie and returns the new proof. Send the new proof on subsequent unsafe requests.
func (m *Manager) Login(res http.ResponseWriter, req *http.Request, name, password string) (string, error) {
	s, err := m.loadAndVerifyCSRF(req)
	if err != nil {
		return strings.Empty, err
	}

	subject, err := m.verifier.Verify(name, password)
	if err != nil {
		return strings.Empty, status.UnauthorizedError(err)
	}
	// Only one login can rotate the session, even across pods.
	if err := m.driver.Consume(req.Context(), s.Key); err != nil {
		return strings.Empty, mapStoreError(err)
	}
	if !time.Now().Before(s.ExpiresAt) {
		return strings.Empty, status.UnauthorizedError(nil)
	}

	return m.issue(req.Context(), res, subject)
}

// Logout checks the current X-CSRF-Token and clears the cookie only after
// the store confirms deletion. A store failure returns HTTP 503.
func (m *Manager) Logout(res http.ResponseWriter, req *http.Request) error {
	s, err := m.loadAndVerifyCSRF(req)
	if err != nil {
		return err
	}
	if err := m.driver.Delete(req.Context(), s.Key); err != nil {
		return status.ServiceUnavailableError(nil)
	}

	cookie.Clear(res)
	return nil
}

// Verify renews the idle timeout and returns the authenticated subject and CSRF
// proof from the same session. Both values are empty if verification or renewal fails.
// Unsafe methods must supply the session's proof in X-CSRF-Token.
// A missing or invalid session returns 401, a bad proof 403 and a store failure 503.
func (m *Manager) Verify(req *http.Request) (string, string, error) {
	s, err := m.load(req)
	if err != nil {
		return strings.Empty, strings.Empty, err
	}
	if strings.IsEmpty(s.Subject) {
		return strings.Empty, strings.Empty, status.UnauthorizedError(nil)
	}

	if csrf.Required(req.Method) {
		if err := csrf.Verify(req.Header, s.CSRF); err != nil {
			return strings.Empty, strings.Empty, err
		}
	}

	if err := m.refresh(req.Context(), s); err != nil {
		return strings.Empty, strings.Empty, err
	}

	return s.Subject, s.CSRF, nil
}

func (m *Manager) issue(ctx context.Context, res http.ResponseWriter, subject string) (string, error) {
	id, err := m.generator.Text()
	if err != nil {
		return strings.Empty, status.InternalServerError(err)
	}

	proof, err := m.generator.Text()
	if err != nil {
		return strings.Empty, status.InternalServerError(err)
	}

	s := state.NewSession(subject, proof, m.config.Lifetime, m.users)

	data, err := s.Encode()
	if err != nil {
		return strings.Empty, status.InternalServerError(err)
	}

	key, ttl := keyPrefix+id, m.config.GetInitialTTL()
	if strings.IsEmpty(subject) {
		err = m.driver.SavePreSession(ctx, key, data, ttl)
	} else {
		err = m.driver.Save(ctx, key, data, ttl)
	}
	if err != nil {
		return strings.Empty, status.ServiceUnavailableError(nil)
	}

	cookie.Set(res, id)
	return proof, nil
}

func (m *Manager) refresh(ctx context.Context, s *state.Session) error {
	deadline := s.Deadline(m.config.IdleTimeout)
	if err := m.driver.Refresh(ctx, s.Key, deadline); err != nil {
		return mapStoreError(err)
	}
	if ctx.Err() != nil {
		return status.ServiceUnavailableError(nil)
	}
	if !time.Now().Before(deadline) {
		return status.UnauthorizedError(nil)
	}
	return nil
}

func (m *Manager) loadAndVerifyCSRF(req *http.Request) (*state.Session, error) {
	s, err := m.load(req)
	if err != nil {
		return nil, err
	}

	if err := csrf.Verify(req.Header, s.CSRF); err != nil {
		return nil, err
	}

	return s, nil
}

func (m *Manager) load(req *http.Request) (*state.Session, error) {
	id := cookie.ID(req)
	if m == nil || strings.IsEmpty(id) {
		return nil, status.UnauthorizedError(nil)
	}

	key := keyPrefix + id
	data, err := m.driver.Get(req.Context(), key)
	if err != nil {
		return nil, mapStoreError(err)
	}

	s := state.Decode(key, data, m.users)
	if s == nil {
		return nil, status.UnauthorizedError(nil)
	}
	return s, nil
}

func mapStoreError(err error) error {
	if errors.Is(err, drivererrors.ErrMissing) {
		return status.UnauthorizedError(nil)
	}
	return status.ServiceUnavailableError(nil)
}
