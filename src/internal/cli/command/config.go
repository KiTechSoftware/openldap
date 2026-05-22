package command

import (
	"context"
	"fmt"

	"github.com/kitechsoftware/ldappy/internal/common/config"
	"github.com/kitechsoftware/ldappy/internal/common/core"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/spf13/cobra"
)

func ConfigCmd(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "Inspect and validate ldappy configuration",
	}

	cmd.AddCommand(configValidateCmd(ctx))
	return cmd
}

func configValidateCmd(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "validate",
		Short: "Validate the effective ldappy configuration",
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			cfgPath, _ := c.Root().PersistentFlags().GetString("config")
			log.SetJSONOutput(jsonOutput)

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			cfg, err := core.Load(ctx, cfgPath)
			if err != nil {
				return err
			}
			if err := cfg.Validate(); err != nil {
				return err
			}

			if jsonOutput {
				log.JSON(map[string]any{
					"valid":   true,
					"version": cfg.Version,
				})
				return nil
			}
			log.SuccessCtx(ctx, "Configuration is valid (schema %s)", cfg.Version)
			return nil
		},
	}
	return cmd
}

func loadDesiredConfig(ctx context.Context, c *cobra.Command) (*config.Config, bool, error) {
	jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
	cfgPath, _ := c.Root().PersistentFlags().GetString("config")
	log.SetJSONOutput(jsonOutput)

	cfg, err := core.Load(ctx, cfgPath)
	if err != nil {
		return nil, jsonOutput, fmt.Errorf("failed to load config: %w", err)
	}
	return cfg, jsonOutput, nil
}
