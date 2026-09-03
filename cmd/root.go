package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/config"
	"github.com/will-hellinger/shtl/internal/runner"
	"golang.org/x/crypto/ssh"
)

var verbose bool
var profileFlag string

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
	rootCmd.PersistentFlags().StringVarP(&profileFlag, "profile", "p", "", "profile from shtl.toml to apply (falls back to $SHTL_PROFILE)")
	rootCmd.AddCommand(syncCmd, buildCmd, runCmd, serveCmd, checkCmd, configCmd)
}

// setArgEnv exposes CLI positional args as shtlarg1, shtlarg2, ... and shtlargs
func setArgEnv(args []string) {
	quoted := make([]string, len(args))
	for i, a := range args {
		quoted[i] = runner.Shellescape(a)
		os.Setenv(fmt.Sprintf("shtlarg%d", i+1), quoted[i]) //nolint:errcheck
	}
	os.Setenv("shtlargs", strings.Join(quoted, " ")) //nolint:errcheck
}

// handleInterrupt closes client on SIGINT/SIGTERM so a blocked remote command
func handleInterrupt(client *ssh.Client, cleanup func()) {
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	go func() {
		<-sig
		fmt.Println("\nstopping...")
		if cleanup != nil {
			cleanup()
		}
		client.Close()
	}()
}

func loadConfig() *config.Config {
	profile := profileFlag
	if profile == "" {
		profile = os.Getenv("SHTL_PROFILE")
	}

	cfg, err := config.Load(profile)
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
