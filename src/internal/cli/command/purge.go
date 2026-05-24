package command

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/fatih/color"

	"github.com/kitechsoftware/ldappy/internal/cli/lifecycle"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"

	"github.com/spf13/cobra"
)

func PurgeCmd(ctx context.Context) *cobra.Command {
	return removalCommand(ctx, removalOptions{
		use:              "purge",
		short:            "Remove OpenLDAP packages, configuration, and LDAP data",
		section:          "Purge OpenLDAP Installation",
		warning:          "This will remove OpenLDAP packages, configuration, LDAP data, and ldappy backups.",
		confirmationHint: "purge is destructive; rerun with --yes or --force after verifying backups",
		success:          "OpenLDAP packages, configuration, and LDAP data purged successfully.",
		run:              lifecycle.Purge,
	})
}

func UninstallCmd(ctx context.Context) *cobra.Command {
	return removalCommand(ctx, removalOptions{
		use:              "uninstall",
		short:            "Remove OpenLDAP packages while preserving data",
		section:          "Uninstall OpenLDAP Software",
		warning:          "This will remove OpenLDAP packages but preserve LDAP data and configuration.",
		confirmationHint: "uninstall removes software; rerun with --yes or --force to continue",
		success:          "OpenLDAP packages removed; LDAP data and configuration preserved.",
		run:              lifecycle.Uninstall,
	})
}

type removalOptions struct {
	use              string
	short            string
	section          string
	warning          string
	confirmationHint string
	success          string
	run              func(context.Context, bool) *lifecycle.LifecycleReport
}

func removalCommand(ctx context.Context, opts removalOptions) *cobra.Command {
	var force bool

	cmd := &cobra.Command{
		Use:   opts.use,
		Short: opts.short,
		Long:  opts.warning + "\nUse --yes or --force to skip confirmation. Use --json for structured output.",
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			yes, _ := c.Root().PersistentFlags().GetBool("yes")
			noInteractive, _ := c.Root().PersistentFlags().GetBool("no-interactive")
			log.SetJSONOutput(jsonOutput)
			c.SilenceUsage = true

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			log.Section(opts.section)

			if !force && os.Geteuid() != 0 {
				return fmt.Errorf("❌ insufficient privileges — please run as root or with sudo (use --force to override)")
			}

			confirmed := force || yes
			if !confirmed {
				if noInteractive || jsonOutput {
					return errors.New(opts.confirmationHint)
				}

				reader := bufio.NewReader(os.Stdin)
				color.Yellow("⚠️  %s", opts.warning)
				fmt.Print("Are you sure you want to continue? (y/N): ")
				resp, _ := reader.ReadString('\n')
				if strings.ToLower(strings.TrimSpace(resp)) != "y" {
					log.WarnCtx(ctx, "User aborted %s.", opts.use)
					return nil
				}
			}

			log.InfoCtx(ctx, "Starting %s operation...", opts.use)
			start := time.Now()

			report := opts.run(ctx, jsonOutput)
			report.Finish(jsonOutput)

			if !report.Success {
				return fmt.Errorf("%s failed: %s", opts.use, report.ErrorMsg)
			}

			if !jsonOutput {
				color.Green("🎉 %s", opts.success)
			}

			log.Timed(opts.use+" operation", start, report.Success, nil)
			log.SectionEnd()

			return nil
		},
	}

	cmd.Flags().BoolVarP(&force, "force", "f", false, "Skip confirmation prompt")

	return cmd
}
