package command

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/kitechsoftware/ldappy/internal/cli/verify"
	"github.com/kitechsoftware/ldappy/internal/common/core"
	"github.com/kitechsoftware/ldappy/internal/common/ui/log"

	"github.com/spf13/cobra"
)

func VerifyCmd(ctx context.Context) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "verify",
		Short: "Run post-installation or configuration verification checks",
		Long: `Performs multiple health and consistency checks on OpenLDAP after installation or configuration changes.
These include service state, configuration validity, schema correctness, and network accessibility.`,
		RunE: func(c *cobra.Command, args []string) error {
			jsonOutput, _ := c.Root().PersistentFlags().GetBool("json")
			cfgPath, _ := c.Root().PersistentFlags().GetString("config")
			log.SetJSONOutput(jsonOutput)

			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			log.Section("Verification Checks")

			log.InfoCtx(ctx, "Loading configuration from %s", cfgPath)
			cfg, err := core.Load(ctx, cfgPath)
			if err != nil {
				log.ErrorCtx(ctx, "Failed to load configuration: %v", err)
				return fmt.Errorf("failed to load config: %w", err)
			}

			log.InfoCtx(ctx, "Running OpenLDAP verification suite...")
			report := verify.RunAll(ctx, cfg)

			verify.PrintSummary(report, jsonOutput)

			if !report.AllSuccessful {
				log.ErrorCtx(ctx, "One or more verification checks failed.")
				log.SectionEnd()
				return fmt.Errorf("verification failed: one or more checks failed")
			}

			if !jsonOutput {
				log.SuccessCtx(ctx, "✅ All verification checks passed successfully.")
			}

			log.SectionEnd()
			return nil
		},
	}
	cmd.AddCommand(
		verifyTLSCmd(ctx),
		verifySchemaCmd(ctx),
	)

	return cmd
}

func verifySchemaCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "schema",
		Short: "Verify configured bootstrap schema LDIF files",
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
				return fmt.Errorf("failed to load config: %w", err)
			}
			if err := verify.SchemaFiles(ctx, cfg.Bootstrap.SchemaDir); err != nil {
				if jsonOutput {
					_ = json.NewEncoder(os.Stdout).Encode(map[string]any{
						"valid": false,
						"error": err.Error(),
					})
				}
				return err
			}
			if jsonOutput {
				return json.NewEncoder(os.Stdout).Encode(map[string]any{
					"valid":      true,
					"schema_dir": cfg.Bootstrap.SchemaDir,
				})
			}
			if cfg.Bootstrap.SchemaDir == "" {
				log.SuccessCtx(ctx, "No bootstrap schema directory configured")
			} else {
				log.SuccessCtx(ctx, "Schema LDIF files verified in %s", cfg.Bootstrap.SchemaDir)
			}
			return nil
		},
	}
}

func verifyTLSCmd(ctx context.Context) *cobra.Command {
	return &cobra.Command{
		Use:   "tls",
		Short: "Verify LDAPS TLS connectivity",
		RunE: func(c *cobra.Command, args []string) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}
			if err := verify.TlsEnabled(ctx); err != nil {
				return err
			}
			log.SuccessCtx(ctx, "TLS verified on port 636")
			return nil
		},
	}
}
