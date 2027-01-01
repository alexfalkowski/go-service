package user_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/stretchr/testify/require"
)

func TestUsersLoadHtpasswdFromEnvironment(t *testing.T) {
	hash := test.PasswordHash(t, "password")
	t.Setenv("SESSION_USERS", " alice :"+hash+"\n#bob:"+hash)
	cfg := user.Config{Kind: "htpasswd", Source: "env:SESSION_USERS"}

	users, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	require.Equal(t, hash, users.Get(" alice "))
	require.Equal(t, hash, users.Get("#bob"))
	require.Empty(t, users.Get("alice"))
}

func TestVerifierChecksCredentials(t *testing.T) {
	password := strings.Repeat("é", 36) // 72 bytes, the bcrypt limit.
	t.Setenv("SESSION_USERS", "alice:"+test.PasswordHash(t, password)+"\nbob:"+test.PasswordHash(t, ""))
	cfg := user.Config{Kind: "htpasswd", Source: "env:SESSION_USERS"}
	users, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	signer := bcrypt.NewSigner()
	_, err = signer.Sign(strings.Bytes(password + "x"))
	require.Error(t, err)

	verifier := user.NewVerifier(users, signer)
	for _, tt := range []struct {
		name, username, password, subject string
	}{
		{"72 bytes", "alice", password, "user:alice"},
		{"73 bytes with matching prefix", "alice", password + "x", ""},
		{"empty password with matching hash", "bob", "", ""},
		{"wrong password", "alice", "wrong", ""},
		{"unknown account", "unknown", password, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			checkLogin(t, verifier, tt.username, tt.password, tt.subject)
		})
	}
}

func TestUsersApplyAccountChangesOnRestart(t *testing.T) {
	path := test.FS.Join(t.TempDir(), "users.htpasswd")
	cfg := user.Config{Kind: "htpasswd", Source: "file:" + path}
	oldHash := test.PasswordHash(t, "old")
	newHash := test.PasswordHash(t, "new")

	require.NoError(t, test.FS.WriteFile(path, strings.Bytes("alice:"+oldHash+"\nbob:"+newHash), 0o600))
	users, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	before := user.NewVerifier(users, bcrypt.NewSigner())

	// Rotate Alice's password and remove Bob.
	require.NoError(t, test.FS.WriteFile(path, strings.Bytes("alice:"+newHash), 0o600))
	updated, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	require.Equal(t, newHash, updated.Get("alice"))
	after := user.NewVerifier(updated, bcrypt.NewSigner())

	checkLogin(t, before, "alice", "old", "user:alice")
	checkLogin(t, before, "bob", "new", "user:bob")
	checkLogin(t, after, "alice", "new", "user:alice")
	checkLogin(t, after, "alice", "old", "")
	checkLogin(t, after, "bob", "new", "")

	require.NoError(t, test.FS.WriteFile(path, nil, 0o600))
	empty, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	checkLogin(t, user.NewVerifier(empty, bcrypt.NewSigner()), "alice", "new", "")
}

func TestUsersUseLastRecordForEachName(t *testing.T) {
	hash := test.PasswordHash(t, "password")
	t.Setenv("SESSION_USERS", "alice:old\nbob:"+hash+"\nalice:"+hash+"\nbob:invalid:hash\nalice")
	cfg := user.Config{Kind: "htpasswd", Source: "env:SESSION_USERS"}
	users, err := user.NewProvider(test.FS, &cfg)
	require.NoError(t, err)
	require.Equal(t, "invalid:hash", users.Get("bob"))

	verifier := user.NewVerifier(users, bcrypt.NewSigner())
	checkLogin(t, verifier, "alice", "password", "user:alice")
	checkLogin(t, verifier, "bob", "password", "")
}

func TestUsersRejectUnreadableSources(t *testing.T) {
	for _, tt := range []struct{ name, source string }{
		{"missing file", "file:" + test.FS.Join(t.TempDir(), "absent")},
		{"missing variable name", "env:"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := user.Config{Kind: "htpasswd", Source: tt.source}
			users, err := user.NewProvider(test.FS, &cfg)
			require.ErrorContains(t, err, "session.users")
			require.NotContains(t, err.Error(), tt.source)
			require.Nil(t, users)
		})
	}
}

func checkLogin(t *testing.T, verifier *user.Verifier, name, password, want string) {
	t.Helper()
	subject, err := verifier.Verify(name, password)
	if strings.IsEmpty(want) {
		require.ErrorIs(t, err, user.ErrInvalidCredentials)
		require.EqualError(t, err, user.ErrInvalidCredentials.Error())
	} else {
		require.NoError(t, err)
	}
	require.Equal(t, want, subject)
}
