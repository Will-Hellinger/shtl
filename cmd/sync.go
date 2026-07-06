package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var syncForce bool

var syncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Push local project to the remote",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := loadConfig()
		client := dial(cfg)
		defer client.Close()

		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		return doSync(cfg, client, cwd, syncForce)
	},
}

func init() {
	syncCmd.Flags().BoolVarP(&syncForce, "force", "f", false, "ignore cached state and re-upload everything")
}
