package command

import (
	"context"
	"fmt"
	"os"

	"github.com/kitechsoftware/ldappy/internal/cli/configure"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/spf13/cobra"
)

func RestoreCmd(ctx context.Context) *cobra.Command {
	var file string

	cmd := &cobra.Command{
		Use:   "restore",
		Short: "Restore OpenLDAP data from a backup",
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			dryRun, _ := c.Root().PersistentFlags().GetBool("dry-run")
			yes, _ := c.Root().PersistentFlags().GetBool("yes")
			noInteractive, _ := c.Root().PersistentFlags().GetBool("no-interactive")
			log.SetJSONOutput(jsonOutput)

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			info, err := os.Stat(file)
			if err != nil {
				return fmt.Errorf("restore preflight failed: %w", err)
			}
			if info.IsDir() {
				return fmt.Errorf("restore preflight failed: %s is a directory", file)
			}

			if dryRun {
				if jsonOutput {
					log.JSON(map[string]any{
						"action":  "restore",
						"dry_run": true,
						"file":    file,
						"size":    info.Size(),
					})
				} else {
					log.InfoCtx(ctx, "Restore dry run passed preflight for %s (%d bytes)", file, info.Size())
				}
				return nil
			}

			if !yes {
				if noInteractive {
					return fmt.Errorf("restore is destructive; rerun with --yes")
				}
				return fmt.Errorf("restore is destructive; rerun with --yes after verifying the backup")
			}

			report := configure.Rollback(ctx, file, jsonOutput)
			if !report.Success {
				return fmt.Errorf("restore failed: %s", report.ErrorMsg)
			}
			return nil
		},
	}
	cmd.Flags().StringVarP(&file, "file", "f", "", "Path to backup LDIF file")
	_ = cmd.MarkFlagRequired("file")
	return cmd
}
