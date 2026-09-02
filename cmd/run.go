package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/runner"
)

var runCmd = &cobra.Command{
	Use:   "run [args...]",
	Short: "Sync and run a command on the remote, passing args through to run.command",
	RunE: func(cmd *cobra.Command, args []string) error {
		setArgEnv(args)

		cfg := loadConfig()

		if cfg.Run.Command == "" {
			return fmt.Errorf("run.command is not set in shtl.toml")
		}

		client := dial(cfg)
		defer client.Close()
		handleInterrupt(client, nil)

		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		if err := doSync(cfg, client, cwd, false); err != nil {
			return err
		}
		if err := verifyTools(cfg, client); err != nil {
			return err
		}

		fmt.Printf("running: %s\n", cfg.Run.Command)
		env := runner.BuildEnv(cfg)
		return runner.RunCommand(client, cfg.Remote.Path, cfg.Run.Command, os.Stdout, os.Stderr, env)
	},
}
