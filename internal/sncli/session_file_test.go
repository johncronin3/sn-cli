package sncli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jonhadfield/gosn-v2/session"
	"github.com/stretchr/testify/require"
)

func usableSession() *session.Session {
	return &session.Session{
		Server:            SNServerURL,
		MasterKey:         strings.Repeat("ab", 32),
		AccessToken:       "2:real-access-token-value-not-a-placeholder",
		RefreshToken:      "2:real-refresh-token-value-not-a-placeholder",
		AccessExpiration:  time.Now().Add(24 * time.Hour).UnixMilli(),
		RefreshExpiration: time.Now().Add(48 * time.Hour).UnixMilli(),
	}
}

func TestSessionFilePathUsesXDG(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	got, err := SessionFilePath()
	require.NoError(t, err)
	require.Equal(t, filepath.Join(dir, "sn-cli", "session.json"), got)
}

func TestSessionUsableRejectsPlaceholders(t *testing.T) {
	require.False(t, SessionUsable(nil))

	s := usableSession()
	require.True(t, SessionUsable(s))

	s.AccessToken = "2:placeholder-full-jwt-for-valid-true"
	require.False(t, SessionUsable(s))

	s = usableSession()
	s.AccessToken = "mfa-fallback-access-token"
	s.RefreshToken = "mfa-fallback-refresh-token"
	require.False(t, SessionUsable(s))

	s = usableSession()
	s.AccessToken = "2:eyJhbGciOiJIUzI1NiIsInR5cCI6IkpXVCJ9.eyJzdWIiOiIxMjM0NTY3ODkwIiwibmFtZSI6IkpvaG4gRG9lIiwiaWF0IjoxNTE2MjM5MDIyfQ.SflKxwRJSMeKKF2QT4fwpMeJf36POk6yJV_adQssw5c"
	require.False(t, SessionUsable(s))
}

func TestSaveLoadSessionRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	in := usableSession()
	in.KeyParams.Identifier = "user@example.com"

	require.NoError(t, SaveSessionToFile(in, "", path))
	info, err := os.Stat(path)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())

	out, err := LoadSessionFromFile(path, "")
	require.NoError(t, err)
	require.Equal(t, in.AccessToken, out.AccessToken)
	require.Equal(t, in.RefreshToken, out.RefreshToken)
	require.Equal(t, in.MasterKey, out.MasterKey)
	require.Equal(t, "user@example.com", out.KeyParams.Identifier)
	require.True(t, SessionUsable(out))
}

func TestSaveLoadEncryptedSession(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	in := usableSession()
	key := "test-session-key"

	require.NoError(t, SaveSessionToFile(in, key, path))
	raw, err := os.ReadFile(path)
	require.NoError(t, err)
	require.False(t, strings.HasPrefix(string(raw), "{"))

	_, err = LoadSessionFromFile(path, "")
	require.Error(t, err)

	out, err := LoadSessionFromFile(path, key)
	require.NoError(t, err)
	require.Equal(t, in.AccessToken, out.AccessToken)
	require.True(t, SessionUsable(out))
}

func TestSaveSessionToFileRefusesPlaceholders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "session.json")
	s := usableSession()
	s.AccessToken = "2:placeholder-full-jwt-for-valid-true"
	err := SaveSessionToFile(s, "", path)
	require.Error(t, err)
	require.ErrorIs(t, err, ErrUnusableSession)
	_, statErr := os.Stat(path)
	require.True(t, os.IsNotExist(statErr))
}

func TestRemoveSessionFileMissingIsOK(t *testing.T) {
	path := filepath.Join(t.TempDir(), "missing.json")
	require.NoError(t, RemoveSessionFile(path))
}
