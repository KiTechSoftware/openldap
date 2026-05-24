package command

import (
	"context"
	"fmt"

	"github.com/kitechsoftware/ldappy/internal/cli/configure"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/spf13/cobra"
)

func BackupCmd(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "backup",
		Short: "Create OpenLDAP backups",
	}
	cmd.AddCommand(
		backupModeCmd(ctx, "data", "Backup LDAP data as LDIF"),
		backupModeCmd(ctx, "full", "Backup LDAP data as LDIF"),
		backupModeCmd(ctx, "config", "Backup LDAP config as LDIF"),
	)
	return cmd
}

func backupModeCmd(ctx context.Context, mode, short string) *cobra.Command {
	return &cobra.Command{
		Use:   mode,
		Short: short,
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			dryRun, _ := c.Root().PersistentFlags().GetBool("dry-run")
			log.SetJSONOutput(jsonOutput)
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			if dryRun {
				if jsonOutput {
					log.JSON(map[string]any{
						"action":  "backup_" + mode,
						"dry_run": true,
						"mode":    mode,
					})
				} else {
					log.InfoCtx(ctx, "Backup dry run: would create %s backup", mode)
				}
				return nil
			}

			report := configure.BackupMode(ctx, mode, jsonOutput)
			if !report.Success {
				return fmt.Errorf("backup %s failed: %s", mode, report.ErrorMsg)
			}
			return nil
		},
	}
}
