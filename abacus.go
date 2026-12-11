/*
Copyright (C) 2026 Berlian Bima Seto

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as published by
the Free Software Foundation, either version 3 of the License, or
(at your option) any later version.
*/

package abacus

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/bim-z/mathrock/eastcape"
	"github.com/spf13/cobra"
	"golang.org/x/term"
)

type tint struct {
	head  lipgloss.Style
	dim   lipgloss.Style
	good  lipgloss.Style
	warn  lipgloss.Style
	name  lipgloss.Style
	slug  lipgloss.Style
	host  lipgloss.Style
	group lipgloss.Style
}

func theme() tint {
	scheme := eastcape.Resolve()(lipgloss.LightDark(dark()))
	return tint{
		head:  lipgloss.NewStyle().Bold(true).Foreground(scheme.Title),
		dim:   lipgloss.NewStyle().Foreground(scheme.DimmedArgument),
		good:  lipgloss.NewStyle().Foreground(scheme.Flag),
		warn:  lipgloss.NewStyle().Foreground(scheme.ErrorDetails),
		name:  lipgloss.NewStyle().Bold(true).Foreground(scheme.Title),
		slug:  lipgloss.NewStyle().Foreground(scheme.DimmedArgument),
		host:  lipgloss.NewStyle().Foreground(scheme.DimmedArgument),
		group: lipgloss.NewStyle().Bold(true).Foreground(scheme.Title),
	}
}

func dark() bool {
	return lipgloss.HasDarkBackground(os.Stdin, os.Stdout)
}

func Abacus() (root *cobra.Command) {
	root = &cobra.Command{
		Use:          "abacus",
		Short:        "Download avatars from many sites with just a username",
		SilenceUsage: true,
	}

	root.AddCommand(get(), catalog())

	return
}

func clean(name string) (string, error) {
	name = strings.TrimPrefix(strings.TrimSpace(name), "@")
	if name == "" || strings.ContainsAny(name, "/\\ \t") || strings.Contains(name, "..") {
		return "", errors.New("invalid username")
	}

	return name, nil
}

func safe(name string) string {
	return strings.Map(func(r rune) rune {
		if strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}

		return r
	}, name)
}

func human(size int) string {
	switch {
	case size >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(size)/(1<<20))
	case size >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(size)/(1<<10))
	}

	return fmt.Sprintf("%d B", size)
}

func choose(names []string) ([]site, error) {
	if len(names) == 0 {
		return sites, nil
	}

	var list []site

	for _, name := range names {
		found := false

		for _, item := range sites {
			if strings.EqualFold(item.slug, strings.TrimSpace(name)) {
				list = append(list, item)
				found = true
			}
		}

		if !found {
			return nil, fmt.Errorf("unknown site %q, run: avatar sites", name)
		}
	}

	return list, nil
}

func get() *cobra.Command {
	var out string
	var only []string
	var workers int
	var every bool

	command := &cobra.Command{
		Use:   "get <username>",
		Short: "Download the avatar of a username from every supported site",
		Long:  "Download the avatar of a username from every supported site.\n\nInstagram, X, TikTok, Twitch, Threads, Snapchat, Spotify and Dribbble go through unavatar.io,\nwhich allows 50 requests per day per IP. Set UNAVATAR_KEY to use an API key.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			user, err := clean(args[0])
			if err != nil {
				return err
			}

			list, err := choose(only)
			if err != nil {
				return err
			}

			dir := filepath.Join(out, safe(user))
			total := len(list)
			live := term.IsTerminal(int(os.Stderr.Fd()))
			start := time.Now()

			colors := theme()

			tick := func(done int) {
				if live {
					fmt.Fprint(os.Stderr, "\r"+colors.dim.Render(fmt.Sprintf("Checking %d/%d", done, total)))
				}
			}

			results := sweep(cmd.Context(), list, user, dir, workers, tick)

			if live {
				fmt.Fprint(os.Stderr, "\r\x1b[2K")
			}

			saved, absent, failed := 0, 0, 0

			fmt.Println(colors.name.Render(user), colors.dim.Render(strconv.Itoa(total)+" sites"))
			fmt.Println()

			for _, item := range results {
				switch {
				case item.err == nil:
					saved++
					fmt.Println(" ", colors.good.Render(colors.slug.Width(14).Render(item.site.slug)), item.path, colors.dim.Render(human(item.size)))
				case errors.Is(item.err, missing):
					absent++

					if every {
						fmt.Println(" ", colors.dim.Render(colors.slug.Width(14).Render(item.site.slug)), colors.dim.Render("missing"))
					}
				default:
					failed++

					if every {
						fmt.Println(" ", colors.warn.Render(colors.slug.Width(14).Render(item.site.slug)), colors.dim.Render(item.err.Error()))
					}
				}
			}

			if saved == 0 {
				_ = os.Remove(dir)
				return fmt.Errorf("no avatar found for %s", user)
			}

			fmt.Println()
			fmt.Println(colors.name.Render(strconv.Itoa(saved)), "avatars saved to", dir)
			fmt.Println(colors.dim.Render(fmt.Sprintf("%d missing, %d failed, %s", absent, failed, time.Since(start).Round(100*time.Millisecond))))

			if failed > 0 && !every {
				fmt.Println(colors.dim.Render("Use --all to see why a site failed"))
			}

			return nil
		},
	}

	command.Flags().StringVarP(&out, "output", "o", "avatars", "Folder to save avatars in")
	command.Flags().StringSliceVarP(&only, "site", "s", nil, "Only these sites, comma separated")
	command.Flags().IntVarP(&workers, "workers", "w", 8, "Sites to check at the same time")
	command.Flags().BoolVarP(&every, "all", "a", false, "Show every site, including missing and failed")

	return command
}

func catalog() *cobra.Command {
	return &cobra.Command{
		Use:   "sites",
		Short: "List the supported sites",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			colors := theme()

			groups := map[string][]site{}
			var order []string

			for _, item := range sites {
				if _, found := groups[item.kind]; !found {
					order = append(order, item.kind)
				}

				groups[item.kind] = append(groups[item.kind], item)
			}

			const wrap = 80

			for _, kind := range order {
				fmt.Println(colors.group.Render(strings.ToUpper(kind)))
				fmt.Println()

				items := groups[kind]
				entries := make([]string, len(items))
				widths := make([]int, len(items))

				for i, item := range items {
					host := ""
					if parsed, err := url.Parse(item.link); err == nil {
						host = parsed.Host
					}

					entries[i] = colors.name.Render(item.name) + "  " + colors.slug.Render(item.slug) + "  " + colors.host.Render(host)
					widths[i] = lipgloss.Width(item.name) + 2 + lipgloss.Width(item.slug) + 2 + lipgloss.Width(host)
				}

				line := ""
				lineWidth := 0

				for i, entry := range entries {
					if lineWidth > 0 && lineWidth+2+widths[i] > wrap {
						fmt.Println(line)
						line = entry
						lineWidth = widths[i]
					} else {
						if lineWidth > 0 {
							line += "  "
							lineWidth += 2
						}
						line += entry
						lineWidth += widths[i]
					}
				}

				if line != "" {
					fmt.Println(line)
				}

				fmt.Println()
			}

			fmt.Println(colors.dim.Render(strconv.Itoa(len(sites)) + " sites"))

			return nil
		},
	}
}
