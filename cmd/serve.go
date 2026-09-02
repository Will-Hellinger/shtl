package cmd

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/runner"
)

var serveCmd = &cobra.Command{
	Use:   "serve [args...]",
	Short: "Sync and serve on the remote with local port forwarding, passing args through to serve.command",
	RunE: func(cmd *cobra.Command, args []string) error {
		setArgEnv(args)

		cfg := loadConfig()

		if cfg.Serve.Command == "" {
			return fmt.Errorf("serve.command is not set in shtl.toml")
		}

		client := dial(cfg)
		defer client.Close()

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

		var forwards []*runner.PortForward
		for _, port := range cfg.Serve.Ports {
			pf, err := runner.StartPortForward(client, port)
			if err != nil {
				stopForwards(forwards)
				return fmt.Errorf("port forward %d: %w", port, err)
			}
			forwards = append(forwards, pf)
			fmt.Printf("forwarding localhost:%d → remote:%d\n", port, port)
		}

		sig := make(chan os.Signal, 1)
		signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
		go func() {
			<-sig
			fmt.Println("\nstopping...")
			stopForwards(forwards)
			client.Close()
		}()

		fmt.Printf("serving: %s\n", cfg.Serve.Command)
		env := runner.BuildEnv(cfg)
		runner.RunCommand(client, cfg.Remote.Path, cfg.Serve.Command, os.Stdout, os.Stderr, env) //nolint:errcheck

		stopForwards(forwards)
		return nil
	},
}

func stopForwards(forwards []*runner.PortForward) {
	for _, pf := range forwards {
		pf.Stop()
	}
}
