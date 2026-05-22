package command

import (
	"context"
	"fmt"

	"github.com/kitechsoftware/ldappy/internal/cli/status"
	"github.com/kitechsoftware/ldappy/internal/cli/verify"
	"github.com/kitechsoftware/ldappy/internal/common/core"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/spf13/cobra"
)

func DoctorCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "doctor",
		Short: "Run configuration, status, and verification checks",
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			cfgPath, _ := c.Root().PersistentFlags().GetString("config")
			log.SetJSONOutput(jsonOutput)

			cfg, err := core.Load(ctx, cfgPath)
			if err != nil {
				return err
			}
			statusReport, statusErr := status.Collect(ctx)
			verifyReport := verify.RunAll(ctx, cfg)

			if jsonOutput {
				log.JSON(map[string]any{
					"status":       statusReport,
					"status_error": errorString(statusErr),
					"verify":       verifyReport,
				})
				return statusErr
			}

			if statusErr != nil {
				log.WarnCtx(ctx, "Status collection failed: %v", statusErr)
			}
			verify.PrintSummary(verifyReport, false)
			if statusErr != nil {
				return statusErr
			}
			if !verifyReport.AllSuccessful {
				return fmt.Errorf("doctor found failing verification checks")
			}
			log.SuccessCtx(ctx, "Doctor checks passed")
			return nil
		},
	}
}

func errorString(err error) string {
	if err == nil {
		return ""
	}
	return err.Error()
}

