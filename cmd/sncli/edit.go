package main

import (
	"fmt"

	"github.com/urfave/cli/v2"
)

func cmdEdit() *cli.Command {
	return &cli.Command{
		Name:  "edit",
		Usage: "edit items",
		BashComplete: func(c *cli.Context) {
			addTasks := []string{"tag", "note"}
			if c.NArg() > 0 {
				return
			}
			for _, t := range addTasks {
				fmt.Println(t)
			}
		},
		Subcommands: []*cli.Command{
			{
				Name:  "tag",
				Usage: "edit a tag",
				BashComplete: func(c *cli.Context) {
					addNoteOpts := []string{"--title", "--uuid"}
					if c.NArg() > 0 {
						return
					}
					for _, ano := range addNoteOpts {
						fmt.Println(ano)
					}
				},
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "title",
						Usage: "title of the tag",
					},
					&cli.StringFlag{
						Name:  "uuid",
						Usage: "uuid of the tag",
					},
				},
				Action: func(c *cli.Context) error {
					opts := getOpts(c)

					return processEditTag(c, opts)
				},
			},
			{
				Name:  "note",
				Usage: "edit a note",
				BashComplete: func(c *cli.Context) {
					addNoteOpts := []string{"--title", "--uuid", "--new-title", "--new-text", "--append-text", "--add-tag", "--remove-tag"}
					if c.NArg() > 0 {
						return
					}
					for _, ano := range addNoteOpts {
						fmt.Println(ano)
					}
				},
				Flags: []cli.Flag{
					&cli.StringFlag{
						Name:  "title",
						Usage: "title of the note",
					},
					&cli.StringFlag{
						Name:  "uuid",
						Usage: "uuid of the note",
					},
					&cli.StringFlag{
						Name:    "editor",
						Usage:   "path to editor (interactive mode - not currently supported)",
						EnvVars: []string{"EDITOR"},
					},
					&cli.StringFlag{
						Name:    "new-title",
						Aliases: []string{"T"},
						Usage:   "new title to set (non-interactive)",
					},
					&cli.StringFlag{
						Name:    "new-text",
						Aliases: []string{"t"},
						Usage:   "new text/content to set (replaces existing content)",
					},
					&cli.StringFlag{
						Name:    "append-text",
						Aliases: []string{"a"},
						Usage:   "text to append to the existing note body",
					},
					&cli.StringSliceFlag{
						Name:    "add-tag",
						Aliases: []string{"A"},
						Usage:   "tag(s) to add (can be used multiple times) - planned",
					},
					&cli.StringSliceFlag{
						Name:    "remove-tag",
						Aliases: []string{"R"},
						Usage:   "tag(s) to remove (can be used multiple times) - planned",
					},




				},
				Action: func(c *cli.Context) error {
					opts := getOpts(c)
					// useStdOut = opts.useStdOut
					return processEditNote(c, opts)
				},
			},
		},
	}
}
