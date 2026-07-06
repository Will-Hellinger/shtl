package runner

import (
	"bytes"
	"fmt"
	"strings"

	"golang.org/x/crypto/ssh"
)

type ToolStatus struct {
	Name     string
	Version  string
	Found    bool
	Required bool
}

func VerifyTools(client *ssh.Client, required, optional []string) ([]ToolStatus, error) {
	all := make([]ToolStatus, 0, len(required)+len(optional))

	for _, name := range required {
		status := checkTool(client, name)
		status.Required = true
		all = append(all, status)
	}
	for _, name := range optional {
		status := checkTool(client, name)
		all = append(all, status)
	}

	var missing []string
	for _, s := range all {
		if s.Required && !s.Found {
			missing = append(missing, s.Name)
		}
	}
	if len(missing) > 0 {
		return all, fmt.Errorf("required tools not found on remote: %s", strings.Join(missing, ", "))
	}
	return all, nil
}

func checkTool(client *ssh.Client, name string) ToolStatus {
	status := ToolStatus{Name: name}

	sess, err := client.NewSession()
	if err != nil {
		return status
	}
	defer sess.Close()

	if err := sess.Run("command -v " + name); err != nil {
		return status
	}
	status.Found = true
	status.Version = probeVersion(client, name)
	return status
}

func probeVersion(client *ssh.Client, name string) string {
	sess, err := client.NewSession()
	if err != nil {
		return ""
	}
	defer sess.Close()

	var out bytes.Buffer
	sess.Stdout = &out
	sess.Stderr = &out

	sess.Run(name + " --version 2>&1 | head -1") //nolint:errcheck
	return strings.TrimSpace(out.String())
}
