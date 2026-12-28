package user_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/stretchr/testify/require"
)

func TestUsersResolvePasswordHashFromEnvironment(t *testing.T) {
	const variable = "ALICE_PASSWORD_HASH"
	hash := test.PasswordHash(t, "password")
	t.Setenv(variable, hash)
	users := user.Users{{Name: "alice", PasswordHash: strings.Concat("env:", variable)}}

	require.NoError(t, users.Secrets(test.FS))
	require.Equal(t, hash, users.Get("alice"))
	require.Empty(t, users.Get("unknown"))
}

func TestVerifierChecksCredentials(t *testing.T) {
	password := strings.Repeat("é", 36) // 72 bytes, the bcrypt limit.
	users := user.Users{
		{Name: "alice", PasswordHash: test.PasswordHash(t, password)},
		{Name: "bob", PasswordHash: test.PasswordHash(t, "")},
	}
	signer := bcrypt.NewSigner()
	_, err := signer.Sign(strings.Bytes(password + "x"))
	require.Error(t, err)

	for _, tt := range []struct {
		name                        string
		users                       user.Users
		username, password, subject string
	}{
		{"72 bytes", users, "alice", password, "user:alice"},
		{"73 bytes with matching prefix", users, "alice", password + "x", ""},
		{"empty password with matching hash", users, "bob", "", ""},
		{"wrong password", users, "alice", "wrong", ""},
		{"unknown account", users, "unknown", password, ""},
		{"no accounts", user.Users{}, "alice", password, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkLogin(t, user.NewVerifier(tt.users, signer), tt.username, tt.password, tt.subject)
		})
	}
}

func TestUsersApplyAccountChangesOnRestart(t *testing.T) {
	path := test.FS.Join(t.TempDir(), "alice")
	alice := user.Config{Name: "alice", PasswordHash: "file:" + path}
	oldHash := test.PasswordHash(t, "old")
	newHash := test.PasswordHash(t, "new")

	require.NoError(t, test.FS.WriteFile(path, strings.Bytes(oldHash), 0o600))
	users := user.Users{new(alice), {Name: "bob", PasswordHash: newHash}}
	require.NoError(t, users.Secrets(test.FS))
	before := user.NewVerifier(users, bcrypt.NewSigner())

	// Rotate Alice's password and remove Bob.
	require.NoError(t, test.FS.WriteFile(path, strings.Bytes(newHash), 0o600))
	updated := user.Users{new(alice)}
	require.NoError(t, updated.Secrets(test.FS))
	require.Equal(t, newHash, updated.Get("alice"))
	after := user.NewVerifier(updated, bcrypt.NewSigner())

	checkLogin(t, before, "alice", "old", "user:alice")
	checkLogin(t, before, "bob", "new", "user:bob")
	checkLogin(t, after, "alice", "new", "user:alice")
	checkLogin(t, after, "alice", "old", "")
	checkLogin(t, after, "bob", "new", "")
}

func TestUsersRejectInvalidHashesWithoutDisclosingSources(t *testing.T) {
	hash := test.PasswordHash(t, "password")
	for _, tt := range []struct{ name, source string }{
		{"missing hash", ""},
		{"missing file", "file:" + test.FS.Join(t.TempDir(), "absent")},
		{"weak hash", strings.ReplaceAll(hash, "$10$", "$09$")},
		{"malformed hash", "invalid-private-hash"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			users := user.Users{{Name: "alice", PasswordHash: hash}, {Name: "bob", PasswordHash: tt.source}}
			err := users.Secrets(test.FS)
			require.ErrorContains(t, err, "session.users[1].password_hash")
			if tt.source != "" {
				require.NotContains(t, err.Error(), tt.source)
			}
		})
	}
}

func checkLogin(t *testing.T, verifier *user.Verifier, name, password, want string) {
	t.Helper()
	subject, err := verifier.Verify(name, password)
	if want == "" {
		require.ErrorIs(t, err, user.ErrInvalidCredentials)
		require.EqualError(t, err, user.ErrInvalidCredentials.Error())
	} else {
		require.NoError(t, err)
	}
	require.Equal(t, want, subject)
}
