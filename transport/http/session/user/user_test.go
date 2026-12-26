package user_test

import (
	"testing"

	"github.com/alexfalkowski/go-service/v4/crypto/bcrypt"
	"github.com/alexfalkowski/go-service/v4/internal/test"
	"github.com/alexfalkowski/go-service/v4/strings"
	"github.com/alexfalkowski/go-service/v4/transport/http/session/user"
	"github.com/stretchr/testify/require"
)

const aliceHashEnv = "ALICE_PASSWORD_HASH"

func TestVerifierVerifyCredentials(t *testing.T) {
	signer := bcrypt.NewSigner()
	password := strings.Repeat("é", 36)
	hash, err := signer.Sign(strings.Bytes(password))
	require.NoError(t, err)
	_, err = signer.Sign(strings.Bytes(password + "x"))
	require.Error(t, err)
	empty, err := signer.Sign(nil)
	require.NoError(t, err)

	t.Setenv(aliceHashEnv, string(hash))
	users := user.Users{
		{Name: "alice", PasswordHash: strings.Concat("env:", aliceHashEnv)},
		{Name: "bob", PasswordHash: string(empty)},
	}
	require.NoError(t, users.Secrets(test.FS))
	require.Equal(t, string(hash), users.Get("alice"))
	require.Empty(t, users.Get("unknown"))

	verifier := user.NewVerifier(users, signer)
	subject, err := verifier.Verify("alice", password)
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)

	tests := []struct {
		name     string
		username string
		password string
	}{
		{name: "unknown account with a valid password", username: "unknown", password: password},
		{name: "wrong password", username: "alice", password: "wrong"},
		{name: "empty password with matching hash", username: "bob"},
		{name: "73 bytes with a matching prefix", username: "alice", password: password + "x"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			subject, err := verifier.Verify(tt.username, tt.password)
			require.ErrorIs(t, err, user.ErrInvalidCredentials)
			require.EqualError(t, err, user.ErrInvalidCredentials.Error())
			require.Empty(t, subject)
		})
	}

	_, err = user.NewVerifier(user.Users{}, signer).Verify("alice", password)
	require.ErrorIs(t, err, user.ErrInvalidCredentials)
}

func TestUsersApplyAccountChangesOnRestart(t *testing.T) {
	signer := bcrypt.NewSigner()
	oldHash, err := signer.Sign(strings.Bytes("old"))
	require.NoError(t, err)
	newHash, err := signer.Sign(strings.Bytes("new"))
	require.NoError(t, err)

	path := test.FS.Join(t.TempDir(), "alice")
	require.NoError(t, test.FS.WriteFile(path, oldHash, 0o600))
	alice := user.Config{Name: "alice", PasswordHash: "file:" + path}
	before := user.Users{new(alice), {Name: "bob", PasswordHash: string(newHash)}}
	require.NoError(t, before.Secrets(test.FS))
	verifier := user.NewVerifier(before, signer)

	require.NoError(t, test.FS.WriteFile(path, newHash, 0o600))
	hash, err := alice.GetPasswordHash(test.FS)
	require.NoError(t, err)
	require.Equal(t, newHash, hash)

	subject, err := verifier.Verify("alice", "old")
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)
	subject, err = verifier.Verify("bob", "new")
	require.NoError(t, err)
	require.Equal(t, "user:bob", subject)

	after := user.Users{new(alice)}
	require.NoError(t, after.Secrets(test.FS))
	verifier = user.NewVerifier(after, signer)
	subject, err = verifier.Verify("alice", "new")
	require.NoError(t, err)
	require.Equal(t, "user:alice", subject)
	_, err = verifier.Verify("alice", "old")
	require.ErrorIs(t, err, user.ErrInvalidCredentials)
	_, err = verifier.Verify("bob", "new")
	require.ErrorIs(t, err, user.ErrInvalidCredentials)
}

func TestUsersRejectInvalidHashesWithoutDisclosingSources(t *testing.T) {
	hash, err := bcrypt.NewSigner().Sign(strings.Bytes("test"))
	require.NoError(t, err)
	t.Setenv(aliceHashEnv, string(hash))
	alice := user.Config{Name: "alice", PasswordHash: strings.Concat("env:", aliceHashEnv)}

	tests := []struct {
		name   string
		source string
	}{
		{name: "missing hash"},
		{name: "missing file", source: "file:" + test.FS.Join(t.TempDir(), "absent")},
		{name: "weak hash", source: strings.ReplaceAll(string(hash), "$10$", "$09$")},
		{name: "malformed hash", source: "invalid-private-hash"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			users := user.Users{new(alice), {Name: "bob", PasswordHash: tt.source}}
			err := users.Secrets(test.FS)
			require.ErrorContains(t, err, "session.users[1]")
			if !strings.IsEmpty(tt.source) {
				require.NotContains(t, err.Error(), tt.source)
			}
		})
	}
}
