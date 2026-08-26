package sncli

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jonhadfield/gosn-v2/cache"
	"github.com/jonhadfield/gosn-v2/common"
	"github.com/jonhadfield/gosn-v2/crypto"
	"github.com/jonhadfield/gosn-v2/session"
)

const sessionFileName = "session.json"

// ErrUnusableSession is returned when a stored session cannot talk to the API.
var ErrUnusableSession = errors.New("session is missing real access and refresh tokens")

// SessionFilePath returns ~/.config/sn-cli/session.json (or $XDG_CONFIG_HOME/sn-cli/session.json).
func SessionFilePath() (string, error) {
	if xdg := os.Getenv("XDG_CONFIG_HOME"); xdg != "" {
		return filepath.Join(xdg, "sn-cli", sessionFileName), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "sn-cli", sessionFileName), nil
}

// SessionUsable reports whether s has the fields required to sync, search, and edit.
// Placeholder / MFA-fallback tokens from earlier workarounds are rejected.
func SessionUsable(s *session.Session) bool {
	if s == nil || !s.Valid() {
		return false
	}
	return !tokenLooksFake(s.AccessToken) && !tokenLooksFake(s.RefreshToken)
}

func tokenLooksFake(token string) bool {
	t := strings.ToLower(strings.TrimSpace(token))
	if t == "" {
		return true
	}
	for _, needle := range []string{
		"placeholder-full-jwt",
		"placeholder-refresh",
		"mfa-fallback-",
		"sflkxwrjsmekkf2qt4fwpmej", // jwt.io demo signature
	} {
		if strings.Contains(t, needle) {
			return true
		}
	}
	return false
}

func expandPath(path string) (string, error) {
	if path == "" {
		return SessionFilePath()
	}
	if strings.HasPrefix(path, "~"+string(os.PathSeparator)) || path == "~" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		if path == "~" {
			return home, nil
		}
		return home + path[1:], nil
	}
	return path, nil
}

// SaveSessionToFile writes a usable session to path. If sessKey is set, the file is encrypted.
func SaveSessionToFile(s *session.Session, sessKey, path string) error {
	if !SessionUsable(s) {
		return fmt.Errorf("%w; refusing to write %s", ErrUnusableSession, path)
	}

	path, err := expandPath(path)
	if err != nil {
		return err
	}
	if err = os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}

	ms := session.MinimalSession{
		Server:             s.Server,
		Token:              s.Token,
		MasterKey:          s.MasterKey,
		KeyParams:          s.KeyParams,
		AccessToken:        s.AccessToken,
		RefreshToken:       s.RefreshToken,
		AccessExpiration:   s.AccessExpiration,
		RefreshExpiration:  s.RefreshExpiration,
		SchemaValidation:   s.SchemaValidation,
		AccessTokenCookie:  s.AccessTokenCookie,
		RefreshTokenCookie: s.RefreshTokenCookie,
	}
	if ms.Server == "" {
		ms.Server = SNServerURL
	}

	data, err := json.MarshalIndent(ms, "", "  ")
	if err != nil {
		return err
	}
	payload := string(data)
	if sessKey != "" {
		payload = crypto.Encrypt([]byte(sessKey), payload)
	}

	return os.WriteFile(path, []byte(payload), 0o600)
}

// LoadSessionFromFile reads a session written by SaveSessionToFile.
func LoadSessionFromFile(path, sessKey string) (*session.Session, error) {
	path, err := expandPath(path)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	raw := strings.TrimSpace(string(data))
	if raw == "" {
		return nil, fmt.Errorf("session file %s is empty", path)
	}
	if !strings.HasPrefix(raw, "{") {
		if sessKey == "" {
			return nil, fmt.Errorf("session file %s is encrypted; set SN_SESSION_KEY or --session-key", path)
		}
		raw, err = crypto.Decrypt([]byte(sessKey), raw)
		if err != nil {
			return nil, fmt.Errorf("failed to decrypt session file %s: %w", path, err)
		}
	}

	s, err := session.ParseSessionString(raw)
	if err != nil {
		return nil, fmt.Errorf("failed to parse session file %s: %w", path, err)
	}
	var ms session.MinimalSession
	if err = json.Unmarshal([]byte(raw), &ms); err == nil {
		s.Token = ms.Token
	}
	if s.Server == "" {
		s.Server = SNServerURL
	}
	return &s, nil
}

// RemoveSessionFile deletes the fallback session file. Missing file is not an error.
func RemoveSessionFile(path string) error {
	path, err := expandPath(path)
	if err != nil {
		return err
	}
	err = os.Remove(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// GetCacheSessionInput is the CLI-facing session loader.
type GetCacheSessionInput struct {
	UseSession bool
	SessionKey string
	Server     string
	CacheDBDir string
	Debug      bool
}

func (in GetCacheSessionInput) filePath() (string, error) {
	return SessionFilePath()
}

func wrapCacheSession(s *session.Session, debug bool) cache.Session {
	if s.HTTPClient == nil {
		s.HTTPClient = common.NewHTTPClient()
	}
	s.Debug = debug
	if s.Server == "" {
		s.Server = SNServerURL
	}
	return cache.Session{Session: s}
}

func withCachePath(cs cache.Session, cacheDBDir string) (cache.Session, error) {
	path, err := cache.GenCacheDBPath(cs, cacheDBDir, SNAppName)
	if err != nil {
		return cache.Session{}, fmt.Errorf("cannot derive cache path: %w", err)
	}
	cs.CacheDBPath = path
	return cs, nil
}

func maybeRefresh(s *session.Session, sessKey, path string) error {
	if s.AccessExpiration == 0 {
		return nil
	}
	expiry := time.Unix(s.AccessExpiration/1000, 0).UTC()
	now := time.Now().UTC()
	if expiry.After(now.Add(10 * time.Minute)) {
		return nil
	}
	if s.HTTPClient == nil {
		s.HTTPClient = common.NewHTTPClient()
	}
	if err := s.Refresh(); err != nil {
		if expiry.Before(now) {
			return fmt.Errorf("session expired and refresh failed: %w (run sn session --add)", err)
		}
		return nil
	}
	_ = SaveSessionToFile(s, sessKey, path)
	return nil
}

func sessionFromFile(path, sessKey string, debug bool) (*session.Session, error) {
	s, err := LoadSessionFromFile(path, sessKey)
	if err != nil {
		return nil, err
	}
	if !SessionUsable(s) {
		return nil, fmt.Errorf("%w in %s; run: sn session --add", ErrUnusableSession, path)
	}
	s.Debug = debug
	if s.HTTPClient == nil {
		s.HTTPClient = common.NewHTTPClient()
	}
	if err = maybeRefresh(s, sessKey, path); err != nil {
		return nil, err
	}
	return s, nil
}

func sessionFromKeyring(in GetCacheSessionInput) (cache.Session, error) {
	cs, _, err := cache.GetSession(common.NewHTTPClient(), true, in.SessionKey, in.Server, in.Debug)
	if err != nil {
		return cache.Session{}, err
	}
	if cs.Session == nil || !SessionUsable(cs.Session) {
		return cache.Session{}, ErrUnusableSession
	}
	return cs, nil
}

// GetCacheSession returns a cache session that can sync. When UseSession is true it
// prefers ~/.config/sn-cli/session.json and falls back to the system keyring.
func GetCacheSession(in GetCacheSessionInput) (cache.Session, error) {
	path, err := in.filePath()
	if err != nil {
		return cache.Session{}, err
	}

	if !in.UseSession {
		cs, _, err := cache.GetSession(common.NewHTTPClient(), false, in.SessionKey, in.Server, in.Debug)
		if err != nil {
			return cache.Session{}, err
		}
		if cs.Session == nil || !SessionUsable(cs.Session) {
			return cache.Session{}, fmt.Errorf("%w from login; check credentials and MFA, then retry", ErrUnusableSession)
		}
		_ = SaveSessionToFile(cs.Session, in.SessionKey, path)
		return withCachePath(cs, in.CacheDBDir)
	}

	var fileErr error
	if _, statErr := os.Stat(path); statErr == nil {
		s, loadErr := sessionFromFile(path, in.SessionKey, in.Debug)
		if loadErr == nil {
			return withCachePath(wrapCacheSession(s, in.Debug), in.CacheDBDir)
		}
		fileErr = loadErr
		// Unusable placeholder files should not block a good keyring session.
		if !errors.Is(loadErr, ErrUnusableSession) {
			return cache.Session{}, loadErr
		}
	}

	cs, krErr := sessionFromKeyring(in)
	if krErr == nil {
		_ = SaveSessionToFile(cs.Session, in.SessionKey, path)
		return withCachePath(cs, in.CacheDBDir)
	}

	if fileErr != nil {
		return cache.Session{}, fmt.Errorf("no usable session (file: %v; keyring: %v). Run: sn session --add", fileErr, krErr)
	}
	return cache.Session{}, fmt.Errorf("no usable session at %s (keyring: %v). Run: sn session --add", path, krErr)
}
