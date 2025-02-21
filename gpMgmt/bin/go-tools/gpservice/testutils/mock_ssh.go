package testutils

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"google.golang.org/grpc/test/bufconn"
)

type SSHHandler func(session *sshSession)

type sshSession struct {
	Exec   string
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	channel ssh.Channel
}

func SSHSuccess(stdout string) SSHHandler {
	return func(session *sshSession) {
		defer session.Exit(0)                  // nolint
		io.WriteString(session.Stdout, stdout) // nolint
	}
}

func SSHSuccessWithVerifier(verifier func(cmd string)) SSHHandler {
	return func(session *sshSession) {
		defer session.Exit(0) // nolint
		verifier(session.Exec)
	}
}

func SSHFailure(stderr string) SSHHandler {
	return func(session *sshSession) {
		defer session.Exit(1)                  // nolint
		io.WriteString(session.Stderr, stderr) // nolint
	}
}

func (s *sshSession) Exit(code int) error {
	status := struct{ Status uint32 }{uint32(code)}
	payload := ssh.Marshal(&status)

	_, err := s.channel.SendRequest("exit-status", false, payload)
	if err != nil {
		return err
	}

	return s.channel.Close()
}

func (s *sshSession) Close() error {
	return s.channel.Close()
}

func getMockClient(t *testing.T, sshHandler SSHHandler, sftpHandler sftp.Handlers) *ssh.Client {
	config := ssh.ClientConfig{
		User: "mock",
		Auth: []ssh.AuthMethod{
			ssh.Password(""),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
	}

	serverConn := CreateMockSSHServer(t, sshHandler, sftpHandler, 0)
	conn, chans, reqs, err := ssh.NewClientConn(serverConn, "mock", &config)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	return ssh.NewClient(conn, chans, reqs)
}

func NewMockSSHClient(t *testing.T, sshHandler SSHHandler) *ssh.Client {
	return getMockClient(t, sshHandler, sftp.InMemHandler())
}

func NewMockSFTPClient(t *testing.T, sftpHandler sftp.Handlers) *ssh.Client {
	return getMockClient(t, SSHSuccess(""), sftpHandler)
}

type mockSSHServer struct {
	testHandler *testing.T
	config      ssh.ServerConfig
	sshHandler  SSHHandler
	sftpHandler sftp.Handlers
	server      *ssh.ServerConn
}

func CreateMockSSHServer(t *testing.T, sshHandler SSHHandler, sftpHandler sftp.Handlers, port int) net.Conn {
	m := mockSSHServer{
		testHandler: t,
		config: ssh.ServerConfig{
			PasswordCallback: func(c ssh.ConnMetadata, pass []byte) (*ssh.Permissions, error) {
				return nil, nil
			},
			PublicKeyCallback: func(conn ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
				return nil, nil
			},
		},
		sshHandler:  sshHandler,
		sftpHandler: sftpHandler,
	}
	m.config.AddHostKey(generateSSHSigner(t))

	if port != 0 {
		go m.handleServerConn(nil, port) // nolint
		return nil

	}

	serverConn, clientConn := createBufferedConn(&testing.T{})
	go m.handleServerConn(serverConn) // nolint

	return clientConn
}

func (m *mockSSHServer) handleServerConn(conn net.Conn, port ...int) {
	if len(port) > 0 {
		listener, err := net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(port[0])))
		if err != nil {
			m.testHandler.Fatalf("unexpected error: %v", err) // nolint
		}

		conn, err = listener.Accept()
		if err != nil {
			m.testHandler.Fatalf("unexpected error: %v", err)
		}
	}

	serverConn, chans, reqs, err := ssh.NewServerConn(conn, &m.config)
	if err != nil {
		m.testHandler.Fatalf("unexpected error: %v", err)
	}
	m.server = serverConn

	go ssh.DiscardRequests(reqs)

	for newChannel := range chans {
		go m.handleServerChannel(newChannel) // nolint
	}
}

func (m *mockSSHServer) handleServerChannel(newChannel ssh.NewChannel) {
	if newChannel.ChannelType() != "session" {
		newChannel.Reject(ssh.UnknownChannelType, "unknown channel type") // nolint
		return
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		m.testHandler.Fatalf("unexpected error: %v", err) // nolint
		return
	}

	go handleSFTP(channel, m.sftpHandler)

	session := &sshSession{
		Stdin:   channel,
		Stdout:  channel,
		Stderr:  channel.Stderr(),
		channel: channel,
	}

	for req := range requests {
		if session == nil {
			req.Reply(false, nil) // nolint
		}

		switch req.Type {
		case "exec":
			v := struct{ Value string }{}
			if err := ssh.Unmarshal(req.Payload, &v); err != nil {
				req.Reply(false, nil) // nolint
			} else {
				session.Exec = v.Value
				req.Reply(true, nil) // nolint
				go m.sshHandler(session)
			}
			session = nil
		case "subsystem":
			req.Reply(true, nil) // nolint
		default:
			req.Reply(false, nil) // nolint
		}
	}
}

func handleSFTP(channel ssh.Channel, handler sftp.Handlers) {
	server := sftp.NewRequestServer(channel, handler)
	if err := server.Serve(); err == io.EOF {
		server.Close()
	} else if err != nil {
		log.Println("SFTP server completed with error:", err)
	}
}

func generateSSHSigner(t *testing.T) ssh.Signer {
	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	keyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		},
	)
	signer, err := ssh.ParsePrivateKey(keyPEM)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	return signer
}

func GenerateSSHKey(t *testing.T) string {
	t.Helper()

	key, err := rsa.GenerateKey(rand.Reader, 4096)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	dir := t.TempDir()
	err = os.Mkdir(filepath.Join(dir, ".ssh"), 0777)
	if err != nil {
		t.Fatalf("unexepected error: %v", err)
	}

	keyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		},
	)
	err = os.WriteFile(filepath.Join(dir, ".ssh", "id_rsa"), keyPEM, 0777)
	if err != nil {
		t.Fatalf("unexepected error: %v", err)
	}

	t.Cleanup(func() {
		os.RemoveAll(dir)
	})

	return dir
}

func createBufferedConn(t *testing.T) (net.Conn, net.Conn) {
	listener := bufconn.Listen(1024 * 1024)

	acceptChan := make(chan struct {
		conn net.Conn
		err  error
	})

	go func() {
		server, err := listener.Accept()
		acceptChan <- struct {
			conn net.Conn
			err  error
		}{server, err}
	}()

	clientConn, err := listener.Dial()
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	result := <-acceptChan
	if result.err != nil {
		clientConn.Close()
		t.Fatalf("unexpected error: %v", err)
	}

	return result.conn, clientConn
}
