package command

import (
	"context"
	"fmt"

	"github.com/kitechsoftware/ldappy/internal/common/config"
	"github.com/kitechsoftware/ldappy/internal/common/core"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"
	"github.com/spf13/cobra"
)

func ReplicationCmd(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "replication",
		Short: "Plan, apply, verify, and inspect LDAP replication",
	}
	cmd.AddCommand(
		replicationPlanCmd(ctx),
		replicationApplyCmd(ctx),
		replicationVerifyCmd(ctx),
		replicationStatusCmd(ctx),
	)
	return cmd
}

func replicationPlanCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "plan",
		Short: "Render the replication plan from config",
		RunE: func(c *cobra.Command, args []string) error {
			cfg, jsonOutput, err := loadDesiredConfig(ctx, c)
			if err != nil {
				return err
			}
			plan, err := renderReplicationPlan(cfg)
			if err != nil {
				return err
			}
			if jsonOutput {
				log.JSON(plan)
				return nil
			}
			log.InfoCtx(ctx, "Replication mode: %s", plan["mode"])
			log.InfoCtx(ctx, "Server ID: %v", plan["server_id"])
			log.InfoCtx(ctx, "Search base: %s", plan["search_base"])
			return nil
		},
	}
}

func replicationApplyCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "apply",
		Short: "Apply provider/consumer replication configuration",
		RunE: func(c *cobra.Command, args []string) error {
			if jsonOutput, _ := c.Root().PersistentFlags().GetBool("json"); jsonOutput {
				log.SetJSONOutput(true)
			}

			yes, _ := c.Root().PersistentFlags().GetBool("yes")
			dryRun, _ := c.Root().PersistentFlags().GetBool("dry-run")
			cfgPath, _ := c.Root().PersistentFlags().GetString("config")

			cfg, err := core.Load(ctx, cfgPath)
			if err != nil {
				return err
			}
			if _, err := renderReplicationPlan(cfg); err != nil {
				return err
			}
			if dryRun {
				log.InfoCtx(ctx, "Dry run complete; replication config is valid.")
				return nil
			}
			if !yes {
				return fmt.Errorf("replication apply changes cn=config; rerun with --yes after reviewing `ldappy replication plan`")
			}
			return fmt.Errorf("replication apply is not yet implemented; plan rendering and validation are available")
		},
	}
}

func replicationVerifyCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "verify",
		Short: "Validate replication configuration",
		RunE: func(c *cobra.Command, args []string) error {
			if jsonOutput, _ := c.Root().PersistentFlags().GetBool("json"); jsonOutput {
				log.SetJSONOutput(true)
			}

			cfg, _, err := loadDesiredConfig(ctx, c)
			if err != nil {
				return err
			}
			if _, err := renderReplicationPlan(cfg); err != nil {
				return err
			}
			log.SuccessCtx(ctx, "Replication configuration is valid")
			return nil
		},
	}
}

func replicationStatusCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "status",
		Short: "Show configured replication status",
		RunE: func(c *cobra.Command, args []string) error {
			if jsonOutput, _ := c.Root().PersistentFlags().GetBool("json"); jsonOutput {
				log.SetJSONOutput(true)
			}

			cfg, jsonOutput, err := loadDesiredConfig(ctx, c)
			if err != nil {
				return err
			}
			status := map[string]any{
				"enabled": cfg.Replication.Enabled,
				"mode":    cfg.Replication.Mode,
			}
			if jsonOutput {
				log.JSON(status)
			} else if cfg.Replication.Enabled {
				log.InfoCtx(ctx, "Replication enabled (%s)", cfg.Replication.Mode)
			} else {
				log.WarnCtx(ctx, "Replication disabled")
			}
			return nil
		},
	}
}

func renderReplicationPlan(cfg *config.Config) (map[string]any, error) {
	if !cfg.Replication.Enabled {
		return map[string]any{"enabled": false, "mode": cfg.Replication.Mode}, nil
	}
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	return map[string]any{
		"enabled":            true,
		"mode":               cfg.Replication.Mode,
		"server_id":          cfg.Replication.ServerID,
		"provider_uri":       cfg.Replication.ProviderURI,
		"bind_dn":            cfg.Replication.BindDN,
		"bind_password_file": cfg.Replication.BindPasswordFile,
		"search_base":        cfg.Replication.SearchBase,
		"hosts":              cfg.Replication.Hosts,
	}, nil
}

