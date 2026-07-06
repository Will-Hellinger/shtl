package cmd

import (
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage shtl configuration",
}

func init() {
	configCmd.AddCommand(configGenCmd)
}
