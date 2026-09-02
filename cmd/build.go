package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/pkg/sftp"
	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/runner"
)

var buildForce bool

var buildCmd = &cobra.Command{
	Use:   "build [args...]",
	Short: "Sync, build on the remote, and pull artifacts, passing args through to build.command",
	RunE: func(cmd *cobra.Command, args []string) error {
		setArgEnv(args)

		cfg := loadConfig()

		if cfg.Build.Command == "" {
			return fmt.Errorf("build.command is not set in shtl.toml")
		}

		client := dial(cfg)
		defer client.Close()
		handleInterrupt(client, nil)

		cwd, err := os.Getwd()
		if err != nil {
			return err
		}

		if err := doSync(cfg, client, cwd, buildForce); err != nil {
			return err
		}
		if err := verifyTools(cfg, client); err != nil {
			return err
		}

		type pullClientResult struct {
			sc  *sftp.Client
			err error
		}
		pullClientCh := make(chan pullClientResult, 1)
		if len(cfg.Build.Artifacts) > 0 {
			go func() {
				sc, err := runner.NewSFTPClient(client)
				pullClientCh <- pullClientResult{sc, err}
			}()
		}

		fmt.Printf("building: %s\n", cfg.Build.Command)
		t := time.Now()
		env := runner.BuildEnv(cfg)
		buildErr := runner.RunCommand(client, cfg.Remote.Path, cfg.Build.Command, os.Stdout, os.Stderr, env)
		fmt.Printf("build done (%s)\n", time.Since(t).Round(time.Millisecond))

		if buildErr != nil {
			return buildErr
		} else if len(cfg.Build.Artifacts) == 0 {
			return nil
		}

		pr := <-pullClientCh
		if pr.sc != nil {
			defer pr.sc.Close()
		}
		if pr.err != nil {
			return fmt.Errorf("pull sftp: %w", pr.err)
		}
		fmt.Println("pulling artifacts")
		t2 := time.Now()
		if err := runner.Pull(pr.sc, cfg.Remote.Path, cfg.Build.Artifacts, cwd, verbose); err != nil {
			return fmt.Errorf("pull: %w", err)
		}
		fmt.Printf("pull done (%s)\n", time.Since(t2).Round(time.Millisecond))

		return nil
	},
}

func init() {
	buildCmd.Flags().BoolVarP(&buildForce, "force", "f", false, "ignore cached state and re-upload everything")
}
