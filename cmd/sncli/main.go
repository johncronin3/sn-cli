package main

import (
	"bytes"
	"fmt"
	"os"
	"sort"
	"syscall"
	"time"

	sncli "github.com/jonhadfield/sn-cli/internal/sncli"
	"github.com/spf13/viper"
	"github.com/urfave/cli/v2"
	"golang.org/x/term"
)

const (
	snAppName                          = "sn-cli"
	msgAddSuccess                      = "added"
	msgDeleted                         = "deleted"
	msgMultipleNotesFoundWithSameTitle = "multiple notes found with the same title"
	msgNoteAdded                       = "note added"
	msgNoteDeleted                     = "note deleted"
	msgNoteNotFound                    = "note not found"
	msgTagSuccess                      = "item tagged"
	msgTagAlreadyExists                = "tag already exists"
	msgTagAdded                        = "tag added"
	msgTagDeleted                      = "tag deleted"
	msgFailedToDeleteTag               = "failed to delete tag"
	msgTagNotFound                     = "tag not found"
	msgItemsDeleted                    = "items deleted"
	msgNoMatches                       = "no matches"
	msgRegisterSuccess                 = "registered"
)

var yamlAbbrevs = []string{"yml", "yaml"}

// overwritten at build time.
var version, versionOutput, tag, sha, buildDate string

func main() {
	if err := startCLI(os.Args); err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	os.Exit(0)
}

type configOptsOutput struct {
	useStdOut  bool
	useSession bool
	sessKey    string
	email      string
	password   string
	server     string
	cacheDBDir string
	debug      bool
}

func getOpts(c *cli.Context) (out configOptsOutput) {
	out.useStdOut = true

	if c.Bool("no-stdout") {
		out.useStdOut = false
	}

	if c.Bool("use-session") || viper.GetBool("use_session") || os.Getenv("SN_USE_SESSION") == "true" || os.Getenv("USE_SESSION") == "true" {
		out.useSession = true
	}

	out.sessKey = c.String("session-key")
	if out.sessKey == "" {
		out.sessKey = os.Getenv("SN_SESSION_KEY")
	}
	if out.sessKey == "" {
		out.sessKey = os.Getenv("SESSION_KEY")
	}

	out.email = c.String("email")
	if out.email == "" {
		out.email = os.Getenv("SN_EMAIL")
	}
	if out.email == "" {
		out.email = os.Getenv("EMAIL")
	}

	out.password = c.String("password")
	if out.password == "" {
		out.password = os.Getenv("SN_PASSWORD")
	}
	if out.password == "" {
		out.password = os.Getenv("PASSWORD")
	}

	out.server = c.String("server")

	if viper.GetString("server") != "" {
		out.server = viper.GetString("server")
	}

	out.cacheDBDir = viper.GetString("cachedb_dir")
	if out.cacheDBDir != "" {
		out.cacheDBDir = c.String("cachedb-dir")
	}

	if c.Bool("debug") {
		out.debug = true
	}

	return
}

func appSetup() (app *cli.App) {
	viper.SetEnvPrefix("sn")
	viper.AutomaticEnv()
	// Support SN_SESSION_KEY, SN_EMAIL, SN_PASSWORD for session management

	if tag != "" && buildDate != "" {
		versionOutput = fmt.Sprintf("[%s-%s] %s", tag, sha, buildDate)
	} else {
		versionOutput = version
	}

	app = cli.NewApp()
	app.EnableBashCompletion = true

	app.Name = "sn"
	app.Version = versionOutput
	app.Compiled = time.Now()
	app.Authors = []*cli.Author{
		{
			Name:  "Jon Hadfield",
			Email: "jon@lessknown.co.uk",
		},
	}
	app.HelpName = "-"
	app.Usage = "Standard Notes CLI"
	app.Description = ""
	app.BashComplete = func(c *cli.Context) {
		for _, cmd := range c.App.Commands {
			if !cmd.Hidden {
				fmt.Fprintln(c.App.Writer, cmd.Name)
			}
		}
	}
	app.Flags = []cli.Flag{
		&cli.BoolFlag{Name: "debug", Value: viper.GetBool("debug")},
		&cli.StringFlag{Name: "server", Value: viper.GetString("server")},
		&cli.BoolFlag{
			Name:    "use-session",
			Usage:   "use saved session (file at ~/.config/sn-cli/session.json, then keyring)",
			Value:   viper.GetBool("use_session"),
			EnvVars: []string{"SN_USE_SESSION", "USE_SESSION"},
		},
		&cli.StringFlag{
			Name:    "session-key",
			Usage:   "key to encrypt/decrypt session (or use SN_SESSION_KEY env var)",
			EnvVars: []string{"SN_SESSION_KEY", "SESSION_KEY"},
		},
		&cli.StringFlag{
			Name:    "email",
			Usage:   "email for session (or use SN_EMAIL env var)",
			EnvVars: []string{"SN_EMAIL", "EMAIL"},
		},
		&cli.StringFlag{
			Name:    "password",
			Usage:   "password for session (or use SN_PASSWORD env var)",
			EnvVars: []string{"SN_PASSWORD", "PASSWORD"},
		},
		&cli.BoolFlag{Name: "no-stdout", Hidden: true},
		&cli.StringFlag{Name: "cachedb-dir", Value: viper.GetString("cachedb_dir")},
	}
	app.Commands = []*cli.Command{
		cmdAdd(),
		cmdBackup(),
		cmdDebug(),
		cmdDelete(),
		cmdEdit(),
		cmdExport(),
		cmdGet(),
		cmdHealthcheck(),
		cmdMigrate(),
		cmdOrganize(),
		cmdRegister(),
		cmdResync(),
		cmdSearch(),
		cmdSession(),
		cmdStats(),
		cmdTask(),
		cmdTag(),
		cmdTemplate(),
		cmdWipe(),
	}

	app.CommandNotFound = func(c *cli.Context, command string) {
		_, _ = fmt.Fprintf(c.App.Writer, "\ninvalid command: \"%s\" \n\n", command)
		cli.ShowAppHelpAndExit(c, 1)
	}

	return app
}

func startCLI(args []string) (err error) {
	app := appSetup()

	sort.Sort(cli.FlagsByName(app.Flags))

	return app.Run(args)
}

func getPassword() (res string, err error) {
	for {
		fmt.Print("password: ")
		var bytePassword []byte
		if bytePassword, err = term.ReadPassword(int(syscall.Stdin)); err != nil {
			return
		}

		if len(bytePassword) < sncli.MinPasswordLength {
			err = fmt.Errorf("\rpassword must be at least %d characters", sncli.MinPasswordLength)

			return
		}

		var bytePassword2 []byte
		fmt.Printf("\rconfirm password: ")
		if bytePassword2, err = term.ReadPassword(int(syscall.Stdin)); err != nil {
			return
		}

		if !bytes.Equal(bytePassword, bytePassword2) {
			fmt.Printf("\rpasswords do not match")
			fmt.Println()

			return
		}

		fmt.Println()
		if err == nil {
			res = string(bytePassword)

			return
		}
	}
}

func numTrue(in ...bool) (total int) {
	for _, i := range in {
		if i {
			total++
		}
	}

	return
}
