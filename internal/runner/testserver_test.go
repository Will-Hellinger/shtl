package runner

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

type testServer struct {
	addr      string
	hostKey   ssh.PublicKey
	rejectEnv bool
}

func startTestServer(t *testing.T) *testServer {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating host key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("host key signer: %v", err)
	}

	cfg := &ssh.ServerConfig{NoClientAuth: true}
	cfg.AddHostKey(signer)

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	t.Cleanup(func() { ln.Close() })

	srv := &testServer{addr: ln.Addr().String(), hostKey: signer.PublicKey()}

	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go srv.serveConn(conn, cfg)
		}
	}()

	return srv
}

func (s *testServer) dial(t *testing.T) *ssh.Client {
	t.Helper()
	client, err := ssh.Dial("tcp", s.addr, &ssh.ClientConfig{
		User:            "test",
		Auth:            []ssh.AuthMethod{ssh.Password("")},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	})
	if err != nil {
		t.Fatalf("dial test server: %v", err)
	}
	t.Cleanup(func() { client.Close() })
	return client
}

func (s *testServer) serveConn(conn net.Conn, cfg *ssh.ServerConfig) {
	sconn, chans, reqs, err := ssh.NewServerConn(conn, cfg)
	if err != nil {
		return
	}
	defer sconn.Close()
	go ssh.DiscardRequests(reqs)

	for newCh := range chans {
		switch newCh.ChannelType() {
		case "session":
			go s.serveSession(newCh)
		case "direct-tcpip":
			go serveDirectTCPIP(newCh)
		default:
			newCh.Reject(ssh.UnknownChannelType, "unsupported channel type") //nolint:errcheck
		}
	}
}

func (s *testServer) serveSession(newCh ssh.NewChannel) {
	ch, requests, err := newCh.Accept()
	if err != nil {
		return
	}
	defer ch.Close()

	env := os.Environ()

	for req := range requests {
		switch req.Type {
		case "env":
			if s.rejectEnv {
				if req.WantReply {
					req.Reply(false, nil) //nolint:errcheck
				}
				continue
			}
			var payload struct{ Name, Value string }
			ssh.Unmarshal(req.Payload, &payload) //nolint:errcheck
			env = append(env, payload.Name+"="+payload.Value)
			if req.WantReply {
				req.Reply(true, nil) //nolint:errcheck
			}
		case "exec":
			var payload struct{ Command string }
			ssh.Unmarshal(req.Payload, &payload) //nolint:errcheck
			if req.WantReply {
				req.Reply(true, nil) //nolint:errcheck
			}
			cmd := exec.Command("sh", "-c", payload.Command)
			cmd.Env = env
			cmd.Stdout = ch
			cmd.Stderr = ch.Stderr()
			cmd.Stdin = ch
			runErr := cmd.Run()
			code := 0
			if exitErr, ok := runErr.(*exec.ExitError); ok {
				code = exitErr.ExitCode()
			} else if runErr != nil {
				code = 1
			}
			ch.SendRequest("exit-status", false, ssh.Marshal(struct{ Status uint32 }{uint32(code)})) //nolint:errcheck
			return
		case "subsystem":
			var payload struct{ Name string }
			ssh.Unmarshal(req.Payload, &payload) //nolint:errcheck
			if payload.Name != "sftp" {
				if req.WantReply {
					req.Reply(false, nil) //nolint:errcheck
				}
				continue
			}
			if req.WantReply {
				req.Reply(true, nil) //nolint:errcheck
			}
			server, err := sftp.NewServer(ch)
			if err == nil {
				server.Serve() //nolint:errcheck
			}
			return
		default:
			if req.WantReply {
				req.Reply(false, nil) //nolint:errcheck
			}
		}
	}
}

func serveDirectTCPIP(newCh ssh.NewChannel) {
	var payload struct {
		DestAddr string
		DestPort uint32
		OrigAddr string
		OrigPort uint32
	}
	if err := ssh.Unmarshal(newCh.ExtraData(), &payload); err != nil {
		newCh.Reject(ssh.ConnectionFailed, "bad payload") //nolint:errcheck
		return
	}

	remoteConn, err := net.Dial("tcp", net.JoinHostPort(payload.DestAddr, strconv.Itoa(int(payload.DestPort))))
	if err != nil {
		newCh.Reject(ssh.ConnectionFailed, err.Error()) //nolint:errcheck
		return
	}

	ch, reqs, err := newCh.Accept()
	if err != nil {
		remoteConn.Close()
		return
	}
	go ssh.DiscardRequests(reqs)

	go func() {
		io.Copy(remoteConn, ch) //nolint:errcheck
		remoteConn.Close()
	}()
	io.Copy(ch, remoteConn) //nolint:errcheck
	ch.Close()
}

func writeTestPrivateKey(t *testing.T, dir string) (path string, pub ssh.PublicKey) {
	t.Helper()

	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("generating key: %v", err)
	}
	signer, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatalf("signer: %v", err)
	}
	block, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatalf("marshal private key: %v", err)
	}

	path = filepath.Join(dir, "id_ed25519")
	if err := os.WriteFile(path, pem.EncodeToMemory(block), 0o600); err != nil {
		t.Fatalf("write key: %v", err)
	}
	return path, signer.PublicKey()
}
