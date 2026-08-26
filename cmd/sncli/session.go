package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/jonhadfield/gosn-v2/cache"
	"github.com/jonhadfield/gosn-v2/common"
	"github.com/jonhadfield/gosn-v2/session"
	sncli "github.com/jonhadfield/sn-cli/internal/sncli"
	"github.com/spf13/viper"
	"github.com/urfave/cli/v2"
)

func cmdSession() *cli.Command {
	return &cli.Command{
		Name:  "session",
		Usage: "manage session credentials",
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:  "add",
				Usage: "sign in and save session (file, plus keyring if available)",
			},
			&cli.BoolFlag{
				Name:  "remove",
				Usage: "remove session from file and keyring",
			},
			&cli.BoolFlag{
				Name:  "status",
				Usage: "get session details",
			},
			&cli.StringFlag{
				Name:    "session-key",
				Usage:   "[optional] key to encrypt/decrypt session (or use SN_SESSION_KEY env var)",
				EnvVars: []string{"SN_SESSION_KEY", "SESSION_KEY"},
			},
		},
		BashComplete: func(c *cli.Context) {
			if c.NArg() > 0 {
				return
			}

			for _, t := range []string{"--add", "--remove", "--status", "--session-key"} {
				fmt.Println(t)
			}
		},
		Action: func(c *cli.Context) error {
			return processSession(c, getOpts(c))
		},
	}
}

func cacheSession(opts configOptsOutput) (cache.Session, error) {
	return sncli.GetCacheSession(sncli.GetCacheSessionInput{
		UseSession: opts.useSession,
		SessionKey: opts.sessKey,
		Server:     opts.server,
		CacheDBDir: opts.cacheDBDir,
		Debug:      opts.debug,
	})
}

func processSession(c *cli.Context, opts configOptsOutput) (err error) {
	sAdd := c.Bool("add")
	sRemove := c.Bool("remove")
	sStatus := c.Bool("status")
	sessKey := opts.sessKey

	nTrue := numTrue(sAdd, sRemove, sStatus)
	if nTrue == 0 || nTrue > 1 {
		_ = cli.ShowCommandHelp(c, "session")
		os.Exit(1)
	}

	sessionPath, err := sncli.SessionFilePath()
	if err != nil {
		return err
	}

	if sAdd {
		if opts.email != "" {
			viper.Set("email", opts.email)
		}
		if opts.password != "" {
			viper.Set("password", opts.password)
		}

		gs, _, signErr := session.GetSession(common.NewHTTPClient(), false, sessKey, opts.server, opts.debug)
		if signErr != nil {
			return fmt.Errorf("sign-in failed: %w", signErr)
		}
		if !sncli.SessionUsable(&gs) {
			return fmt.Errorf("%w from sign-in. Placeholder or MFA-fallback sessions cannot search or edit. Check credentials/MFA and retry", sncli.ErrUnusableSession)
		}

		if saveErr := sncli.SaveSessionToFile(&gs, sessKey, sessionPath); saveErr != nil {
			return saveErr
		}

		krErr := session.UpdateSession(&gs, nil, opts.debug)
		fmt.Fprintf(c.App.Writer, "session saved to %s\n", sessionPath)
		if krErr != nil {
			fmt.Fprintf(c.App.Writer, "keyring not updated (%v); file session will be used with --use-session / SN_USE_SESSION=true\n", krErr)
		} else {
			fmt.Fprintln(c.App.Writer, "session also stored in keyring")
		}
		return nil
	}

	if sRemove {
		var msgs []string
		if rmErr := sncli.RemoveSessionFile(sessionPath); rmErr != nil {
			msgs = append(msgs, fmt.Sprintf("file: %v", rmErr))
		} else {
			msgs = append(msgs, "removed "+sessionPath)
		}
		krMsg := session.RemoveSession(nil)
		if krMsg != "" {
			msgs = append(msgs, strings.TrimSpace(krMsg))
		}
		_, _ = fmt.Fprintln(c.App.Writer, strings.Join(msgs, "\n"))
		return nil
	}

	if sStatus {
		msg, statusErr := sessionStatus(sessKey, sessionPath)
		if statusErr != nil {
			return statusErr
		}
		_, _ = fmt.Fprintln(c.App.Writer, msg)
	}

	return err
}

func sessionStatus(sessKey, sessionPath string) (string, error) {
	if _, err := os.Stat(sessionPath); err == nil {
		loaded, loadErr := sncli.LoadSessionFromFile(sessionPath, sessKey)
		if loadErr != nil {
			return "", loadErr
		}
		return formatSessionStatus("file "+sessionPath, loaded), nil
	}

	msg, err := session.SessionStatus(sessKey, nil)
	if err != nil {
		if isSessionStoreError(err) {
			return "", fmt.Errorf("no session found at %s or in keyring. Run: sn session --add", sessionPath)
		}
		return "", err
	}
	return "keyring\n" + msg, nil
}

func formatSessionStatus(source string, s *session.Session) string {
	user := s.KeyParams.Identifier
	if user == "" {
		user = "(unknown)"
	}
	usable := "no — run sn session --add"
	if sncli.SessionUsable(s) {
		usable = "yes"
	}
	return fmt.Sprintf("source: %s\nuser: %s\nusable: %s\naccess token expires: %s\nrefresh token expires: %s",
		source,
		user,
		usable,
		time.Unix(s.AccessExpiration/1000, 0).UTC(),
		time.Unix(s.RefreshExpiration/1000, 0).UTC(),
	)
}

func isSessionStoreError(err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(err.Error())
	for _, needle := range []string{
		"keyring",
		"secret not found",
		"session not found",
		"session is empty",
		"invalid session",
		"session is nil",
	} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
}
