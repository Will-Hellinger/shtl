package runner

import (
	"fmt"
	"io"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/will-hellinger/shtl/internal/config"
	"golang.org/x/crypto/ssh"
	"golang.org/x/crypto/ssh/agent"
	"golang.org/x/crypto/ssh/knownhosts"
)

func Connect(cfg *config.Config) (*ssh.Client, error) {
	auth, err := authMethods(cfg)
	if err != nil {
		return nil, err
	}

	hostKeyCallback, err := hostKeyCallback(cfg)
	if err != nil {
		return nil, err
	}

	clientCfg := &ssh.ClientConfig{
		User:            cfg.User,
		Auth:            auth,
		HostKeyCallback: hostKeyCallback,
	}

	addr := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Remote.Port))

	tcpConn, err := net.DialTimeout("tcp", addr, 30*time.Second)
	if err != nil {
		return nil, fmt.Errorf("tcp dial %s: %w", addr, err)
	}
	if tc, ok := tcpConn.(*net.TCPConn); ok {
		tc.SetNoDelay(true) //nolint:errcheck
	}

	sshConn, chans, reqs, err := ssh.NewClientConn(tcpConn, addr, clientCfg)
	if err != nil {
		tcpConn.Close()
		return nil, fmt.Errorf("ssh handshake %s: %w", addr, err)
	}
	return ssh.NewClient(sshConn, chans, reqs), nil
}

func authMethods(cfg *config.Config) ([]ssh.AuthMethod, error) {
	keyPath := config.ExpandPath(cfg.Remote.SSHKey)
	if keyPath != "" {
		data, err := os.ReadFile(keyPath)
		if err != nil {
			return nil, fmt.Errorf("reading ssh key %s: %w", keyPath, err)
		}
		signer, err := ssh.ParsePrivateKey(data)
		if err != nil {
			return nil, fmt.Errorf("parsing ssh key %s: %w", keyPath, err)
		}
		return []ssh.AuthMethod{ssh.PublicKeys(signer)}, nil
	}

	sock := os.Getenv("SSH_AUTH_SOCK")
	if sock == "" {
		return nil, fmt.Errorf("no ssh_key configured and SSH_AUTH_SOCK is not set")
	}
	conn, err := net.Dial("unix", sock)
	if err != nil {
		return nil, fmt.Errorf("connecting to SSH agent: %w", err)
	}
	return []ssh.AuthMethod{ssh.PublicKeysCallback(agent.NewClient(conn).Signers)}, nil
}

func hostKeyCallback(cfg *config.Config) (ssh.HostKeyCallback, error) {
	if !*cfg.Remote.VerifyHostKey {
		fmt.Fprintf(os.Stderr, "warning: host key verification disabled for %s\n", cfg.Host)
		return ssh.InsecureIgnoreHostKey(), nil //nolint:gosec
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("finding home dir: %w", err)
	}
	knownHostsPath := home + "/.ssh/known_hosts"
	cb, err := knownhosts.New(knownHostsPath)
	if err != nil {
		return nil, fmt.Errorf("loading known_hosts %s: %w", knownHostsPath, err)
	}
	return cb, nil
}

func RunCommand(client *ssh.Client, workDir, command string, stdout, stderr io.Writer, env map[string]string) error {
	sess, err := client.NewSession()
	if err != nil {
		return fmt.Errorf("new ssh session: %w", err)
	}
	defer sess.Close()

	for k, v := range env {
		if err := sess.Setenv(k, v); err != nil {
			command = fmt.Sprintf("export %s=%q && %s", k, v, command)
		}
	}

	sess.Stdout = stdout
	sess.Stderr = stderr

	var cmd string
	if workDir != "" {
		cmd = fmt.Sprintf("cd %s && %s", Shellescape(workDir), command)
	} else {
		cmd = command
	}
	if err := sess.Run(cmd); err != nil {
		return fmt.Errorf("remote command failed: %w", err)
	}
	return nil
}

type PortForward struct {
	listener net.Listener
	done     chan struct{}
}

func StartPortForward(client *ssh.Client, port int) (*PortForward, error) {
	l, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	if err != nil {
		return nil, fmt.Errorf("listening on local port %d: %w", port, err)
	}

	pf := &PortForward{listener: l, done: make(chan struct{})}
	go pf.accept(client, port)
	return pf, nil
}

func (pf *PortForward) accept(client *ssh.Client, remotePort int) {
	defer close(pf.done)
	for {
		local, err := pf.listener.Accept()
		if err != nil {
			return
		}
		go func() {
			defer local.Close()
			remote, err := client.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", remotePort))
			if err != nil {
				return
			}
			defer remote.Close()
			go io.Copy(remote, local) //nolint:errcheck
			io.Copy(local, remote)    //nolint:errcheck
		}()
	}
}

func (pf *PortForward) Stop() {
	pf.listener.Close()
	<-pf.done
}

func EnsureRemoteDirs(client *ssh.Client, dirs []string) error {
	if len(dirs) == 0 {
		return nil
	}
	args := make([]string, len(dirs))
	for i, d := range dirs {
		args[i] = Shellescape(d)
	}
	return runExec(client, "mkdir -p "+strings.Join(args, " "))
}

func RemoveRemoteFiles(client *ssh.Client, files []string) error {
	const batchSize = 100
	for len(files) > 0 {
		n := batchSize
		if n > len(files) {
			n = len(files)
		}
		batch := files[:n]
		files = files[n:]
		args := make([]string, len(batch))
		for i, f := range batch {
			args[i] = Shellescape(f)
		}
		if err := runExec(client, "rm -f "+strings.Join(args, " ")); err != nil {
			return err
		}
	}
	return nil
}

func runExec(client *ssh.Client, cmd string) error {
	sess, err := client.NewSession()
	if err != nil {
		return err
	}
	defer sess.Close()
	return sess.Run(cmd)
}

func Shellescape(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

func BuildEnv(cfg *config.Config) map[string]string {
	env := make(map[string]string, len(cfg.Env.Pass)+len(cfg.Env.Set))
	for _, key := range cfg.Env.Pass {
		if val, ok := os.LookupEnv(key); ok {
			env[key] = val
		}
	}
	for k, v := range cfg.Env.Set {
		env[k] = v
	}
	return env
}
