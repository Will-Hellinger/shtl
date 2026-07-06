package cmd

import (
	"errors"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/assets"
)

var tomlTemplate = assets.ExampleTOML

var (
	genStdout bool
	genForce  bool
)

var configGenCmd = &cobra.Command{
	Use:   "gen",
	Short: "Generate a starter shtl.toml in the current directory",
	RunE: func(cmd *cobra.Command, args []string) error {
		if genStdout {
			fmt.Print(tomlTemplate)
			return nil
		}

		const filename = "shtl.toml"
		if !genForce {
			if _, err := os.Stat(filename); err == nil {
				return errors.New("shtl.toml already exists (use --force to overwrite)")
			}
		}

		if err := os.WriteFile(filename, []byte(tomlTemplate), 0o644); err != nil {
			return fmt.Errorf("writing %s: %w", filename, err)
		}
		fmt.Printf("wrote %s\n", filename)
		return nil
	},
}

func init() {
	configGenCmd.Flags().BoolVar(&genStdout, "stdout", false, "print to stdout instead of writing a file")
	configGenCmd.Flags().BoolVar(&genForce, "force", false, "overwrite existing shtl.toml")
}

