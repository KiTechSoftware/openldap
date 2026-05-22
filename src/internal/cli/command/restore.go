package command

import (
	"context"
	"fmt"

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
			yes, _ := c.Root().PersistentFlags().GetBool("yes")
			log.SetJSONOutput(jsonOutput)

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			if !yes {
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

