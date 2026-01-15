package remote

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
	"golang.org/x/exp/maps"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var NewRemoteClient = newRemoteClientFunc

// RemoteClient represents a client for remote connections.
type RemoteClient struct {
	Conns map[string]*ssh.Client
}

// newRemoteClientFunc creates a new RemoteClient instance with the given list of hosts and port.
// It establishes SSH connections to each host using the provided SSH client configuration.
func newRemoteClientFunc(hosts []string, port int) (*RemoteClient, error) {
	sshClientConfig, err := getSSHClientConfig()
	if err != nil {
		return nil, err
	}

	sshConns := make(map[string]*ssh.Client)
	for _, host := range hosts {
		conn, err := getSSHConn(net.JoinHostPort(host, strconv.Itoa(port)), sshClientConfig)
		if err != nil {
			for _, conn := range sshConns {
				_ = conn.Close()
			}

			return nil, fmt.Errorf("failed to establish ssh connection to host %s: %s", host, err)
		}

		sshConns[host] = conn
	}

	return &RemoteClient{
		Conns: sshConns,
	}, nil
}

// ExecuteRemoteCmd executes a remote command on multiple hosts and returns the results.
func ExecuteRemoteCmd(hosts []string, cmd string) (map[string]string, error) {
	results := make(map[string]string)
	remoteClient, err := NewRemoteClient(hosts, 22)
	if err != nil {
		return results, err
	}
	defer remoteClient.Close()

	return remoteClient.ExecCommand(cmd)
}

// ExecuteRemoteCopy copies a file from the local machine to remote hosts.
// The source parameter specifies the path of the file on the local machine,
// and the destination parameter specifies the path where the file should be copied on the remote hosts.
func ExecuteRemoteCopy(hosts []string, source, destination string) error {
	remoteClient, err := NewRemoteClient(hosts, 22)
	if err != nil {
		return err
	}
	defer remoteClient.Close()

	return remoteClient.Copy(source, destination)
}

// ExecCommand executes a command on multiple remote hosts concurrently.
// It takes a command string as input and returns a map of host names to command outputs.
func (r *RemoteClient) ExecCommand(cmd string) (map[string]string, error) {
	var wg sync.WaitGroup
	var mu sync.Mutex
	results := make(map[string]string)
	errs := make(chan error, len(r.Conns))

	for host := range r.Conns {
		wg.Add(1)
		go func(host string) {
			defer wg.Done()
			out, err := r.runSSHCmd(host, cmd)
			if err != nil {
				errs <- fmt.Errorf("host %s: %w", host, err)
				return
			}

			mu.Lock()
			defer mu.Unlock()
			results[host] = out
		}(host)
	}

	wg.Wait()
	close(errs)

	var err error
	for e := range errs {
		err = errors.Join(err, e)
	}

	return results, err
}

// Copy copies a file from the source to the destination on multiple remote hosts concurrently.
func (r *RemoteClient) Copy(source, destination string) error {
	var wg sync.WaitGroup
	errs := make(chan error, len(r.Conns))

	for host := range r.Conns {
		wg.Add(1)
		go func(host string) {
			defer wg.Done()
			err := r.runCopy(host, source, destination)
			if err != nil {
				errs <- fmt.Errorf("host %s: %w", host, err)
			}
		}(host)
	}

	wg.Wait()
	close(errs)

	var err error
	for e := range errs {
		err = errors.Join(err, e)
	}

	return err
}

// runSSHCmd executes a remote command over SSH on the specified host.
// It returns the output of the command as a string.
func (r *RemoteClient) runSSHCmd(host string, cmd string) (string, error) {
	session, err := r.Conns[host].NewSession()
	if err != nil {
		return "", err
	}
	defer func() { _ = session.Close() }()

	stdout := new(bytes.Buffer)
	stderr := new(bytes.Buffer)

	session.Stdout = stdout
	session.Stderr = stderr

	gplog.Debug("Executing remote command %q on host %s", cmd, host)
	err = session.Run(cmd)
	if err != nil {
		return "", fmt.Errorf("failed to execute command %q: %s, %w", cmd, stderr, err)
	}
	gplog.Debug("Successfully executed remote command %q on host %s. Output: %s", cmd, host, stdout)

	return strings.TrimSpace(stdout.String()), nil
}

// runCopy copies a file from the local system to a remote host using SFTP.
// It takes the host, source file path, and destination file path as parameters.
// If the source and destination paths are the same and the host resolves to the
// local host, then this is a no-op.
func (r *RemoteClient) runCopy(host, source, destination string) error {
	gplog.Debug("Copying %s to %s:%s", source, host, destination)

	localFile, err := utils.System.Open(source)
	if err != nil {
		return fmt.Errorf("failed to open local file %s: %w", source, err)
	}
	defer func() { _ = localFile.Close() }()

	sftpClient, err := sftp.NewClient(r.Conns[host])
	if err != nil {
		return err
	}
	defer func() { _ = sftpClient.Close() }()

	// Skip copy if the source and destination files are the same and on same host
	if source == destination {
		if isLocal, err := isLocalSftpClient(sftpClient); err != nil {
			return err
		} else if isLocal {
			gplog.Debug("File %s already exists, skipping remote copy on host %s", destination, host)
			return nil
		}
	}

	// Create the directory on the remote if it does not exist
	err = sftpClient.MkdirAll(filepath.Dir(destination))
	if err != nil {
		return err
	}

	remoteFile, err := sftpClient.Create(destination)
	if err != nil {
		return err
	}
	defer func() { _ = remoteFile.Close() }()

	_, err = io.Copy(remoteFile, localFile)
	if err != nil {
		return err
	}

	gplog.Debug("Successfully copied %s to %s:%s", source, host, destination)
	return nil
}

// Close closes the remote SSH connections for the hosts associated with the RemoteClient.
func (r *RemoteClient) Close() {
	gplog.Debug("Closing remote connections for hosts %+v", maps.Keys(r.Conns))
	for _, conn := range r.Conns {
		_ = conn.Close()
	}
}

// getSSHClientConfig returns the SSH client configuration used for establishing an SSH connection.
// It retrieves the current user, reads the SSH private key file, and creates an SSH client configuration
// with the user's username, the parsed private key, and other necessary settings.
func getSSHClientConfig() (*ssh.ClientConfig, error) {
	errPrefix := "failed to get SSH client"

	user, err := utils.System.CurrentUser()
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	sshPrivateKeyPath := filepath.Join(user.HomeDir, ".ssh", "id_rsa")
	file, err := utils.System.ReadFile(sshPrivateKeyPath)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	signer, err := ssh.ParsePrivateKey(file)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", errPrefix, err)
	}

	sshConfig := &ssh.ClientConfig{
		User: user.Username,
		Auth: []ssh.AuthMethod{
			ssh.PublicKeys(signer),
		},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(),
		Timeout:         5 * time.Second,
	}

	return sshConfig, nil
}

// getSSHConn establishes an SSH connection to the specified address using the provided client configuration.
// It returns a pointer to an ssh.Client.
func getSSHConn(address string, clientConfig *ssh.ClientConfig) (*ssh.Client, error) {
	conn, err := ssh.Dial("tcp", address, clientConfig)
	if err != nil {
		return nil, err
	}

	return conn, nil
}

// isLocalSftpClient checks if the provided sftp.Client is a local SFTP client.
// It does this by creating a temporary file on the local filesystem and
// attempting to stat it using the provided SFTP client. If the stat operation
// succeeds, it indicates that the SFTP client can access the local filesystem.
func isLocalSftpClient(sftpClient *sftp.Client) (bool, error) {
	tempFile, err := os.CreateTemp("", time.Now().GoString())
	if err != nil {
		return false, err
	}
	defer func() {
		_ = tempFile.Close()
		_ = os.Remove(tempFile.Name())
	}()

	_, err = sftpClient.Stat(tempFile.Name())
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}

		return false, err
	}

	return true, nil
}

func SetRemoteClient(sshConns map[string]*ssh.Client) {
	NewRemoteClient = func(hosts []string, port int) (*RemoteClient, error) {
		return &RemoteClient{
			Conns: sshConns,
		}, nil
	}
}

func ResetRemoteClient() {
	NewRemoteClient = newRemoteClientFunc
}
