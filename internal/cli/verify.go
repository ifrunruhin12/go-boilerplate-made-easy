package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"go-boiletplate-made-easy/internal/verifier"
)

func verifyCommand() *cobra.Command {
	var project, format string
	var opts verifier.Options
	cmd := &cobra.Command{
		Use:     "verify",
		Short:   "Verify generated project integrity and architecture offline",
		Long:    "Verify a GBME project's manifest, generated files, and architecture. Use --go to run locally available Go tooling.",
		Example: "  gbme verify\n  gbme verify --project ./my-api --format json --strict\n  gbme verify --go --timeout 5m",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if format != "text" && format != "json" {
				return fmt.Errorf("unknown verification format %q; choose text or json", format)
			}
			if opts.Timeout <= 0 {
				return errors.New("--timeout must be a positive duration")
			}
			result := verifier.Verify(cmd.Context(), project, opts)
			write := verifier.WriteText
			if format == "json" {
				write = verifier.WriteJSON
			}
			if err := write(cmd.OutOrStdout(), result); err != nil {
				return err
			}
			if !result.Successful() {
				return errors.New("project verification failed")
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&project, "project", ".", "GBME project directory")
	cmd.Flags().StringVar(&format, "format", "text", "Output format: text, json")
	cmd.Flags().BoolVar(&opts.Strict, "strict", false, "Return a failing exit status when checks warn")
	cmd.Flags().BoolVar(&opts.Go, "go", false, "Run Go formatting, tests, vet, and build with local dependencies")
	cmd.Flags().DurationVar(&opts.Timeout, "timeout", verifier.DefaultTimeout, "Timeout per Go command (with --go)")
	return cmd
}
