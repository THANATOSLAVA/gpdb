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

	channel     ssh.Channel
	testHandler *testing.T
}

func SSHSuccess(stdout string) SSHHandler {
	return func(session *sshSession) {
		_, err := session.Stdout.Write([]byte(stdout))
		if err != nil {
			session.testHandler.Fatalf("unexpected error: %v", err)
		}

		session.Exit(0)
	}
}

func SSHSuccessWithVerifier(verifier func(cmd string)) SSHHandler {
	return func(session *sshSession) {
		defer session.Exit(0)
		verifier(session.Exec)
	}
}

func SSHFailure(stderr string) SSHHandler {
	return func(session *sshSession) {
		_, err := session.Stderr.Write([]byte(stderr))
		if err != nil {
			session.testHandler.Fatalf("unexpected error: %v", err)
		}

		session.Exit(1)
	}
}

func (s *sshSession) Exit(code int) {
	status := struct{ Status uint32 }{uint32(code)}
	payload := ssh.Marshal(&status)

	_, err := s.channel.SendRequest("exit-status", false, payload)
	if err != nil {
		s.testHandler.Fatalf("unexpected error: %v", err)
	}

}

func (s *sshSession) Close() {
	s.channel.Close() //nolint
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
		go func() {
			err := m.handleServerConn(nil, port)
			if err != nil {
				t.Errorf("unexpected error: %v", err)
			}
		}()
		return nil
	}

	serverConn, clientConn := createBufferedConn(t)
	go func() {
		err := m.handleServerConn(serverConn)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	}()

	return clientConn
}

func (m *mockSSHServer) handleServerConn(conn net.Conn, port ...int) error {
	if len(port) > 0 {
		listener, err := net.Listen("tcp", net.JoinHostPort("", strconv.Itoa(port[0])))
		if err != nil {
			return err
		}
		defer func() { _ = listener.Close() }()

		conn, err = listener.Accept()
		if err != nil {
			return err
		}
	}

	_, chans, reqs, err := ssh.NewServerConn(conn, &m.config)
	if err != nil {
		return err
	}

	go ssh.DiscardRequests(reqs)

	for newChannel := range chans {
		err := m.handleServerChannel(newChannel)
		if err != nil {
			m.testHandler.Fatalf("unexpected error: %v", err)
		}
	}

	return nil
}

func (m *mockSSHServer) handleServerChannel(newChannel ssh.NewChannel) error {
	if newChannel.ChannelType() != "session" {
		return newChannel.Reject(ssh.UnknownChannelType, "unknown channel type")
	}

	channel, requests, err := newChannel.Accept()
	if err != nil {
		return err
	}

	go handleSFTP(channel, m.sftpHandler)

	session := &sshSession{
		Stdin:       channel,
		Stdout:      channel,
		Stderr:      channel.Stderr(),
		channel:     channel,
		testHandler: m.testHandler,
	}

	for req := range requests {
		switch req.Type {
		case "exec":
			v := struct{ Value string }{}
			if err := ssh.Unmarshal(req.Payload, &v); err != nil {
				req.Reply(false, nil) // nolint
			} else {
				session.Exec = v.Value
				req.Reply(true, nil) // nolint
				m.sshHandler(session)
			}
		case "subsystem":
			req.Reply(true, nil) // nolint
		default:
			req.Reply(false, nil) // nolint
		}
	}

	return nil
}

func handleSFTP(channel ssh.Channel, handler sftp.Handlers) {
	server := sftp.NewRequestServer(channel, handler)
	if err := server.Serve(); err == io.EOF {
		_ = server.Close()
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
		t.Fatalf("unexpected error: %v", err)
	}

	keyPEM := pem.EncodeToMemory(
		&pem.Block{
			Type:  "RSA PRIVATE KEY",
			Bytes: x509.MarshalPKCS1PrivateKey(key),
		},
	)
	err = os.WriteFile(filepath.Join(dir, ".ssh", "id_rsa"), keyPEM, 0777)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	t.Cleanup(func() {
		_ = os.RemoveAll(dir)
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
		_ = clientConn.Close()
		t.Fatalf("unexpected error: %v", result.err)
	}

	return result.conn, clientConn
}
