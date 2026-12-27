// Atomic Package Manager
// Copyright (C) 2025 Дмитрий Удалов dmitry@udalov.online
//
// This program is free software: you can redistribute it and/or modify
// it under the terms of the GNU General Public License as published by
// the Free Software Foundation, either version 3 of the License, or
// (at your option) any later version.
//
// This program is distributed in the hope that it will be useful,
// but WITHOUT ANY WARRANTY; without even the implied warranty of
// MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
// GNU General Public License for more details.
//
// You should have received a copy of the GNU General Public License
// along with this program.  If not, see <http://www.gnu.org/licenses/>.

package system

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"altlinux.space/alt-atomic/apm/internal/common/apmerr"
	"altlinux.space/alt-atomic/apm/internal/common/app"
	_package "altlinux.space/alt-atomic/apm/internal/common/apt/package"
	apmcli "altlinux.space/alt-atomic/apm/internal/common/cli"
	"altlinux.space/alt-atomic/apm/internal/common/helper"
	"altlinux.space/alt-atomic/apm/internal/common/reply"
	"altlinux.space/alt-atomic/apm/internal/domain/system/appstream"

	"github.com/urfave/cli/v3"
)

// newErrorResponseFromError создаёт ответ с ошибкой, извлекая тип из apmerr.APMError.
func newErrorResponseFromError(err error) reply.APIResponse {
	app.Log.Error(err.Error())
	return reply.ErrorResponseFromError(err)
}

func findPkgWithInstalled(appConfig *app.Config, reporter *reply.Reporter, installed bool) func(ctx context.Context, cmd *cli.Command) {
	return func(ctx context.Context, cmd *cli.Command) {
		currentToken := strings.TrimSpace(apmcli.CompletionPrefix())
		if currentToken == "" {
			// Пользователь ещё ничего не ввёл — не предлагаем варианты
			return
		}

		args := cmd.Args().Slice()
		exclude := make(map[string]struct{}, len(args))
		for _, arg := range args {
			exclude[strings.TrimRight(strings.TrimSpace(arg), "+-")] = struct{}{}
		}

		like := currentToken + "%"
		svc := NewActions(appConfig, reporter).serviceAptDatabase
		if svc == nil {
			return
		}

		pkgs, _ := svc.SearchPackagesMultiLimit(ctx, like, 200, installed)

		for _, p := range pkgs {
			if _, seen := exclude[p.Name]; seen {
				continue
			}
			fmt.Println(p.Name)
		}
	}
}

// findPkgInfoOnlyFirstArg выполняет поиск информации о пакете только для первого аргумента.
func findPkgInfoOnlyFirstArg(appConfig *app.Config, reporter *reply.Reporter) func(ctx context.Context, cmd *cli.Command) {
	return func(ctx context.Context, cmd *cli.Command) {
		if cmd.NArg() >= 1 {
			return
		}
		findPkgWithInstalled(appConfig, reporter, false)(ctx, cmd)
	}
}

// applyAptOptions adds command-scoped APT configuration to the context.
func applyAptOptions(ctx context.Context, cmd *cli.Command) context.Context {
	opts := cmd.StringSlice("option")
	if len(opts) == 0 {
		return ctx
	}
	overrides := make(map[string]string, len(opts))
	for _, opt := range opts {
		if k, v, ok := strings.Cut(opt, "="); ok {
			overrides[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	return _package.WithAptConfigOverrides(ctx, overrides)
}

// aptOptionFlag общий флаг для всех команд работы с пакетами
var aptOptionFlag = func() cli.Flag {
	return &cli.StringSliceFlag{
		Name:    "option",
		Aliases: []string{"o"},
		Usage:   app.T_("Override APT config option, e.g. Dir::Cache::Archives=/tmp"),
	}
}

func upgradeCommand(appConfig *app.Config, reporter *reply.Reporter) *cli.Command {
	withRootCheckWrapper := apmcli.WithOptions(appConfig, reporter, apmcli.RequireRoot, NewActions, newErrorResponseFromError)

	if appConfig.ConfigManager.GetConfig().IsAtomic {
		return &cli.Command{
			Name:  "upgrade",
			Usage: app.T_("Upgrade system image"),
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:  "no-cache",
					Usage: app.T_("Disable APT package cache for image build"),
					Value: false,
				},
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.ImageUpdate(ctx, !cmd.Bool("no-cache"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
		}
	}

	return &cli.Command{
		Name:  "upgrade",
		Usage: app.T_("General system upgrade"),
		Flags: []cli.Flag{
			&cli.BoolFlag{
				Name:    "simulate",
				Usage:   app.T_("Simulate upgrade"),
				Aliases: []string{"s"},
				Value:   false,
			},
			&cli.BoolFlag{
				Name:    "download-only",
				Usage:   app.T_("Download packages without installation"),
				Aliases: []string{"d"},
				Value:   false,
			},
			aptOptionFlag(),
		},
		Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
			ctx = applyAptOptions(ctx, cmd)
			if cmd.Bool("simulate") {
				resp, err := actions.CheckUpgrade(ctx)
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}
			resp, err := actions.Upgrade(ctx, cmd.Bool("download-only"))
			if err != nil {
				return reporter.CliResponse(ctx, newErrorResponseFromError(err))
			}
			return reporter.CliResponse(ctx, reply.OK(resp))
		}),
	}
}

func CommandList(appConfig *app.Config, reporter *reply.Reporter) *cli.Command {
	withGlobalWrapper := apmcli.WithOptions(appConfig, reporter, apmcli.NoRootCheck, NewActions, newErrorResponseFromError)
	withAppStreamWrapper := apmcli.WithOptions(appConfig, reporter, apmcli.NoRootCheck, appstream.NewActions, newErrorResponseFromError)
	withRootCheckWrapper := apmcli.WithOptions(appConfig, reporter, apmcli.RequireRoot, NewActions, newErrorResponseFromError)

	imageCmds := []*cli.Command{
		{
			Name:  "build",
			Usage: app.T_("Apply declarative configuration to the running host"),
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:    "config",
					Aliases: []string{"c"},
					Usage:   app.T_("Path to image configuration file"),
				},
				&cli.StringFlag{
					Name:    "workdir",
					Aliases: []string{"w"},
					Usage:   app.T_("Working directory for the build"),
				},
				&cli.BoolFlag{
					Name:  "pretty",
					Usage: app.T_("Show progress events instead of the raw build log"),
				},
			},
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.ImageBuild(ctx, cmd.String("config"), cmd.String("workdir"), cmd.Bool("pretty"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
		},
		{
			Name:   "lint",
			Usage:  app.T_("Check image for systemd declarative issues (tmpfiles.d, sysusers.d, /run, /tmp)"),
			Hidden: true,
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:  "root",
					Usage: app.T_("Root filesystem path to analyze"),
					Value: "/",
				},
				&cli.BoolFlag{
					Name:  "fix",
					Usage: app.T_("Write missing tmpfiles.d and sysusers.d config files"),
				},
			},
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.ImageLint(ctx, cmd.String("root"), cmd.Bool("fix"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}

				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
		},
	}

	if appConfig.ConfigManager.GetConfig().IsAtomic {
		imageCmds = append(
			imageCmds,
			[]*cli.Command{
				{
					Name:  "apply",
					Usage: app.T_("Rebuild and deploy a new system image"),
					Flags: []cli.Flag{
						&cli.BoolFlag{
							Name:  "pull",
							Usage: app.T_("Always pull the base image from the registry"),
							Value: false,
						},
						&cli.BoolFlag{
							Name:  "no-cache",
							Usage: app.T_("Disable APT package cache for image build"),
							Value: false,
						},
						&cli.StringFlag{
							Name:    "config",
							Aliases: []string{"c"},
							Usage:   app.T_("Path to image configuration file"),
						},
						&cli.StringFlag{
							Name:    "workdir",
							Aliases: []string{"w"},
							Usage:   app.T_("Working directory for the build"),
						},
						&cli.BoolFlag{
							Name:    "force",
							Aliases: []string{"f"},
							Usage:   app.T_("Rebuild without change checks and dialogs"),
							Value:   false,
						},
					},
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageApply(ctx, cmd.Bool("pull"), !cmd.Bool("no-cache"), cmd.Bool("force"), cmd.String("config"), cmd.String("workdir"))
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:      "switch",
					Usage:     app.T_("Switch the system to another base image"),
					ArgsUsage: "IMAGE",
					Flags: []cli.Flag{
						&cli.BoolFlag{
							Name:  "pull",
							Usage: app.T_("Always pull the base image from the registry"),
							Value: false,
						},
						&cli.BoolFlag{
							Name:  "no-cache",
							Usage: app.T_("Disable APT package cache for image build"),
							Value: false,
						},
					},
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageSwitch(ctx, cmd.Args().First(), cmd.Bool("pull"), !cmd.Bool("no-cache"))
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:  "status",
					Usage: app.T_("Image status"),
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageStatus(ctx)
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:  "update",
					Usage: app.T_("Upgrade system image"),
					Flags: []cli.Flag{
						&cli.BoolFlag{
							Name:  "no-cache",
							Usage: app.T_("Disable APT package cache for image build"),
							Value: false,
						},
					},
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageUpdate(ctx, !cmd.Bool("no-cache"))
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:  "history",
					Usage: app.T_("Image changes history"),
					Flags: []cli.Flag{
						&cli.StringFlag{
							Name:  "image",
							Usage: app.T_("Filter by image name"),
						},
						&cli.IntFlag{
							Name:  "limit",
							Usage: app.T_("Maximum number of records to return"),
							Value: 10,
						},
						&cli.IntFlag{
							Name:  "offset",
							Usage: app.T_("Starting position (offset) for the result set"),
							Value: 0,
						},
					},
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageHistory(ctx, cmd.String("image"), cmd.Int("limit"), cmd.Int("offset"))
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:   "fix-nss",
					Hidden: true,
					Usage:  app.T_("Fix /etc/passwd and /etc/group for nss-altfiles"),
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageFixNss(ctx)
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
				{
					Name:  "sync-groups",
					Usage: app.T_("Sync user groups from config"),
					Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
						resp, err := actions.ImageSyncGroups(ctx)
						if err != nil {
							return reporter.CliResponse(ctx, newErrorResponseFromError(err))
						}

						return reporter.CliResponse(ctx, reply.OK(resp))
					}),
				},
			}...,
		)
	}

	cmds := []*cli.Command{
		{
			Name:      "get-os-metainfo",
			Usage:     app.T_("Print the operating-system MetaInfo XML"),
			ArgsUsage: "[ID]",
			Hidden:    true,
			Flags: []cli.Flag{
				&cli.BoolFlag{Name: "compact", Usage: app.T_("Print XML on one line for an image label")},
			},
			Action: withAppStreamWrapper(func(ctx context.Context, cmd *cli.Command, actions *appstream.Actions) error {
				if cmd.NArg() > 1 {
					err := apmerr.New(apmerr.ErrorTypeValidation, errors.New(app.T_("Specify at most one operating-system component ID")))
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				data, err := actions.GetOSMetainfo(ctx, cmd.Args().First(), cmd.Bool("compact"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				if data == "" {
					err := apmerr.New(apmerr.ErrorTypeNotFound, errors.New(app.T_("Operating-system component not found")))
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(data))
			}),
		},
		{
			Name:      "reinstall",
			Usage:     app.T_("Reinstall packages"),
			ArgsUsage: "packages",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:    "yes",
					Usage:   app.T_("Reinstall without confirmation"),
					Aliases: []string{"y"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "simulate",
					Usage:   app.T_("Simulate reinstallation"),
					Aliases: []string{"s"},
					Value:   false,
				},
				aptOptionFlag(),
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				ctx = applyAptOptions(ctx, cmd)
				if cmd.Bool("simulate") {
					resp, err := actions.CheckReinstall(ctx, cmd.Args().Slice())
					if err != nil {
						return reporter.CliResponse(ctx, newErrorResponseFromError(err))
					}
					return reporter.CliResponse(ctx, reply.OK(resp))
				}
				resp, err := actions.Reinstall(ctx, cmd.Args().Slice(), cmd.Bool("yes"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
			ShellComplete: findPkgWithInstalled(appConfig, reporter, true),
		},
		{
			Name:      "install",
			Usage:     app.T_("Package list for installation. The format package- package+ is supported."),
			ArgsUsage: "packages",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:    "yes",
					Usage:   app.T_("Install without confirmation"),
					Aliases: []string{"y"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "simulate",
					Usage:   app.T_("Simulate installation"),
					Aliases: []string{"s"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "download-only",
					Usage:   app.T_("Download packages without installation"),
					Aliases: []string{"d"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "no-update",
					Usage:   app.T_("Skip updating the package list from the repository"),
					Aliases: []string{"nu"},
					Value:   false,
				},
				aptOptionFlag(),
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				ctx = applyAptOptions(ctx, cmd)
				if cmd.Bool("simulate") {
					resp, err := actions.CheckInstall(ctx, cmd.Args().Slice())
					if err != nil {
						return reporter.CliResponse(ctx, newErrorResponseFromError(err))
					}
					return reporter.CliResponse(ctx, reply.OK(resp))
				}
				resp, err := actions.Install(ctx, cmd.Args().Slice(), cmd.Bool("yes"), cmd.Bool("download-only"), cmd.Bool("no-update"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
			ShellComplete: findPkgWithInstalled(appConfig, reporter, false),
		},
		{
			Name:      "source",
			Usage:     app.T_("Download source packages (.src.rpm) and install them into the rpm build tree"),
			ArgsUsage: "packages",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:    "download-only",
					Usage:   app.T_("Download packages without installation"),
					Aliases: []string{"d"},
					Value:   false,
				},
				aptOptionFlag(),
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				ctx = applyAptOptions(ctx, cmd)
				resp, err := actions.Source(ctx, cmd.Args().Slice(), cmd.Bool("download-only"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
			ShellComplete: findPkgWithInstalled(appConfig, reporter, false),
		},
		{
			Name:      "remove",
			Aliases:   []string{"rm"},
			Usage:     app.T_("List of packages to remove"),
			ArgsUsage: "packages",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:    "yes",
					Usage:   app.T_("Remove without confirmation"),
					Aliases: []string{"y"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "depends",
					Usage:   app.T_("Attempt to remove depends"),
					Aliases: []string{"d"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:    "simulate",
					Usage:   app.T_("Simulate removal"),
					Aliases: []string{"s"},
					Value:   false,
				},
				aptOptionFlag(),
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				ctx = applyAptOptions(ctx, cmd)
				if cmd.Bool("simulate") {
					resp, err := actions.CheckRemove(ctx, cmd.Args().Slice(), false, cmd.Bool("depends"))
					if err != nil {
						return reporter.CliResponse(ctx, newErrorResponseFromError(err))
					}
					return reporter.CliResponse(ctx, reply.OK(resp))
				}
				resp, err := actions.Remove(ctx, cmd.Args().Slice(), false, cmd.Bool("depends"),
					cmd.Bool("yes"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
			ShellComplete: findPkgWithInstalled(appConfig, reporter, true),
		},
		{
			Name:  "update",
			Usage: app.T_("Updating package database"),
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:  "no-lock",
					Usage: app.T_("Skip file locking (use with caution)"),
					Value: false,
				},
				&cli.BoolFlag{
					Name:  "only-db",
					Usage: app.T_("Only update installed status in DB without refreshing repositories"),
				},
				aptOptionFlag(),
			},
			Action: withRootCheckWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				ctx = applyAptOptions(ctx, cmd)
				resp, err := actions.Update(ctx, cmd.Bool("no-lock"), cmd.Bool("only-db"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}

				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
		},
		upgradeCommand(appConfig, reporter),
		{
			Name:      "info",
			Usage:     app.T_("Package information"),
			ArgsUsage: "package",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:  "full",
					Usage: app.T_("Full output of information"),
					Value: false,
				},
			},
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.Info(ctx, cmd.Args().First())
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				full := cmd.Bool("full")
				return reporter.CliResponse(ctx, reply.OK(map[string]interface{}{
					"message":     reply.MessageWithHint(resp.Message, full),
					"packageInfo": actions.FormatPackageOutput(resp.PackageInfo, full),
				}))
			}),
			ShellComplete: findPkgInfoOnlyFirstArg(appConfig, reporter),
		},
		{
			Name:      "search",
			Usage:     app.T_("Quick package search by name"),
			ArgsUsage: "package",
			Flags: []cli.Flag{
				&cli.BoolFlag{
					Name:    "installed",
					Usage:   app.T_("Only installed"),
					Aliases: []string{"i"},
					Value:   false,
				},
				&cli.BoolFlag{
					Name:  "full",
					Usage: app.T_("Full information output"),
					Value: false,
				},
			},
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.Search(ctx, cmd.Args().First(), cmd.Bool("installed"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				full := cmd.Bool("full")
				return reporter.CliResponse(ctx, reply.OK(map[string]interface{}{
					"message":  reply.MessageWithHint(resp.Message, full),
					"packages": actions.FormatPackageOutput(resp.Packages, full),
				}))
			}),
		},
		{
			Name:  "sections",
			Usage: app.T_("Show all available package sections"),
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				resp, err := actions.Sections(ctx)
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				return reporter.CliResponse(ctx, reply.OK(resp))
			}),
		},
		{
			Name:  "list",
			Usage: app.T_("Building a query to get a list of packages"),
			Description: helper.FilterDescription(
				"--filter name=zip --filter name[eq]=zip --filter size[gt]=1000 --filter section[eq]=games|education\n"+
					"  --filter installed=true --or-filter name[like]=office --or-filter description[like]=office",
				app.T_("Application fields are available with the \"app.\" prefix: app.name, app.categories, app.type, etc."),
			),
			Flags: []cli.Flag{
				&cli.StringFlag{
					Name:  "sort",
					Usage: app.T_("Sort packages by field, example fields: name, section"),
				},
				&cli.StringFlag{
					Name:  "order",
					Usage: app.T_("Sorting order: ASC or DESC"),
					Value: "ASC",
				},
				&cli.IntFlag{
					Name:  "limit",
					Usage: app.T_("Maximum number of records to return"),
					Value: 10,
				},
				&cli.IntFlag{
					Name:  "offset",
					Usage: app.T_("Starting position (offset) for the result set"),
					Value: 0,
				},
				&cli.StringSliceFlag{
					Name:  "filter",
					Usage: app.T_("Filter in the format key[op]=value or key=value"),
				},
				&cli.StringSliceFlag{
					Name:  "or-filter",
					Usage: app.T_("Filter added to a single OR group, format is the same as --filter"),
				},
				&cli.BoolFlag{
					Name:  "force-update",
					Usage: app.T_("Force update all packages before query"),
					Value: false,
				},
				&cli.BoolFlag{
					Name:  "full",
					Usage: app.T_("Full information output"),
					Value: false,
				},
			},
			Action: withGlobalWrapper(func(ctx context.Context, cmd *cli.Command, actions *Actions) error {
				groups, err := _package.SystemFilterConfig.ParseGroups(cmd.StringSlice("filter"), cmd.StringSlice("or-filter"))
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}

				params := ListParams{
					Sort:        cmd.String("sort"),
					Order:       cmd.String("order"),
					Offset:      cmd.Int("offset"),
					Limit:       cmd.Int("limit"),
					Filters:     groups,
					ForceUpdate: cmd.Bool("force-update"),
				}

				resp, err := actions.List(ctx, params)
				if err != nil {
					return reporter.CliResponse(ctx, newErrorResponseFromError(err))
				}
				full := cmd.Bool("full")
				return reporter.CliResponse(ctx, reply.OK(map[string]interface{}{
					"message":    reply.MessageWithHint(resp.Message, full),
					"packages":   actions.FormatPackageOutput(resp.Packages, full),
					"totalCount": resp.TotalCount,
				}))
			}),
		},
		{
			Name:     "application",
			Usage:    app.T_("Module for application information"),
			Category: app.T_("Applications"),
			Commands: appstream.CommandList(appConfig, reporter),
		},
		{
			Name:     "image",
			Usage:    app.T_("Module for working with the image"),
			Aliases:  []string{"i"},
			Category: app.T_("Image"),
			Commands: imageCmds,
		},
	}

	return &cli.Command{
		Name:            "system",
		Aliases:         []string{"s"},
		Usage:           app.T_("System package management"),
		HideHelpCommand: true,
		Commands:        cmds,
	}
}
