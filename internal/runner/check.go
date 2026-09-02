package runner

import (
	"fmt"

	"golang.org/x/crypto/ssh"
)

func RemotePathExists(client *ssh.Client, path string) (bool, error) {
	sess, err := client.NewSession()
	if err != nil {
		return false, fmt.Errorf("new session: %w", err)
	}
	defer sess.Close()

	err = sess.Run("test -e " + Shellescape(path))
	if err != nil {
		return false, nil
	}
	return true, nil
}
