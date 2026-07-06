package cmd

import (
	"fmt"
	"os"
	"time"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/config"
	"github.com/will-hellinger/shtl/internal/runner"
	"golang.org/x/crypto/ssh"
)

var verbose bool

var rootCmd = &cobra.Command{
	Use:   "shtl",
	Short: "Shuttle - remote build and serve tool",
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVarP(&verbose, "verbose", "v", false, "show detailed output")
	rootCmd.AddCommand(syncCmd, buildCmd, serveCmd, checkCmd, configCmd)
}

func loadConfig() *config.Config {
	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return cfg
}

func dial(cfg *config.Config) *ssh.Client {
	client, err := runner.Connect(cfg)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}
	return client
}

func doSync(cfg *config.Config, client *ssh.Client, cwd string, force bool) error {
	fmt.Printf("syncing to %s:%s\n", cfg.Host, cfg.Remote.Path)
	t := time.Now()
	stats, err := runner.Push(client, cwd, cfg.Remote.Path, cfg.RemoteKey(), cfg.Sync.Exclude, verbose, force)
	if err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	fmt.Printf("sync done: %d uploaded, %d up to date, %d deleted (%s)\n",
		stats.Uploaded, stats.Skipped, stats.Deleted, time.Since(t).Round(time.Millisecond))
	return nil
}

func verifyTools(cfg *config.Config, client *ssh.Client) error {
	if len(cfg.Tools.Required) == 0 && len(cfg.Tools.Optional) == 0 {
		return nil
	}
	_, err := runner.VerifyTools(client, cfg.Tools.Required, cfg.Tools.Optional)
	return err
}
