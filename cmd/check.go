package cmd

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/will-hellinger/shtl/internal/config"
	"github.com/will-hellinger/shtl/internal/runner"
)

var checkCmd = &cobra.Command{
	Use:   "check",
	Short: "Verify connectivity, tools, and sync preview",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg := loadConfig()

		start := time.Now()
		client, err := runner.Connect(cfg)
		latency := time.Since(start)
		if err != nil {
			fmt.Printf("  remote   %s:%d - FAILED: %v\n", cfg.Host, cfg.Remote.Port, err)
			return err
		}
		defer client.Close()
		fmt.Printf("  remote   %s:%d - ok (%dms)\n", cfg.Host, cfg.Remote.Port, latency.Milliseconds())

		keyPath := config.ExpandPath(cfg.Remote.SSHKey)
		if keyPath != "" {
			fmt.Printf("  auth     %s - ok\n", keyPath)
		} else {
			fmt.Printf("  auth     SSH agent - ok\n")
		}

		exists, err := runner.RemotePathExists(client, cfg.Remote.Path)
		if err != nil {
			fmt.Printf("  path     %s - error: %v\n", cfg.Remote.Path, err)
		} else if exists {
			fmt.Printf("  path     %s - exists\n", cfg.Remote.Path)
		} else {
			fmt.Printf("  path     %s - will be created\n", cfg.Remote.Path)
		}

		if len(cfg.Tools.Required) > 0 || len(cfg.Tools.Optional) > 0 {
			statuses, _ := runner.VerifyTools(client, cfg.Tools.Required, cfg.Tools.Optional)
			for _, s := range statuses {
				label := s.Name
				if s.Version != "" {
					label = fmt.Sprintf("%s %s", s.Name, firstLine(s.Version))
				}
				if s.Found {
					fmt.Printf("  tools    %s - ok\n", label)
				} else if s.Required {
					fmt.Printf("  tools    %s - NOT FOUND (required)\n", s.Name)
				} else {
					fmt.Printf("  tools    %s - not found (optional)\n", s.Name)
				}
			}
		}

		cwd, err := os.Getwd()
		if err == nil {
			count, size := syncPreview(cwd, cfg.Sync.Exclude)
			fmt.Printf("  sync     %d files, %s would transfer\n", count, formatBytes(size))
		}

		for _, port := range cfg.Serve.Ports {
			if isPortFree(port) {
				fmt.Printf("  ports    %d - free\n", port)
			} else {
				fmt.Printf("  ports    %d - IN USE\n", port)
			}
		}

		return nil
	},
}

func syncPreview(localDir string, exclude []string) (count int, size int64) {
	filepath.Walk(localDir, func(path string, info os.FileInfo, err error) error { //nolint:errcheck
		if err != nil {
			return nil
		}
		rel, _ := filepath.Rel(localDir, path)
		if rel == ".shtl" {
			return filepath.SkipDir
		}
		if runner.IsExcluded(rel, exclude) {
			if info.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if !info.IsDir() {
			count++
			size += info.Size()
		}
		return nil
	})
	return
}

func isPortFree(port int) bool {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return false
	}
	l.Close()
	return true
}

func formatBytes(b int64) string {
	const unit = 1024
	if b < unit {
		return fmt.Sprintf("%d B", b)
	}
	div, exp := int64(unit), 0
	for n := b / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(b)/float64(div), "KMGTPE"[exp])
}

func firstLine(s string) string {
	if idx := strings.Index(s, "\n"); idx != -1 {
		return s[:idx]
	}
	return s
}
