package remote_test

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/user"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"
	"golang.org/x/exp/maps"

	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/pkg/sftp"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestNewRemoteClient(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("correctly returns a new remote client object with SSH connections", func(t *testing.T) {
		utils.System.CurrentUser = func() (*user.User, error) {
			return &user.User{
				Username: "user",
				HomeDir:  testutils.GenerateSSHKey(t),
			}, nil
		}
		defer utils.ResetSystemFunctions()

		expectedPort := testutils.GetPort(t)
		testutils.CreateMockSSHServer(t, testutils.SSHSuccess(""), sftp.InMemHandler(), expectedPort)

		hosts := []string{"localhost"}
		result, err := remote.NewRemoteClient(hosts, expectedPort)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		defer result.Close()

		if len(hosts) != len(result.Conns) {
			t.Fatalf("expected number of connections %d to be equal to number of hosts %d", len(result.Conns), len(hosts))
		}

		_, actualPort, _ := net.SplitHostPort(result.Conns[hosts[0]].RemoteAddr().String())
		if actualPort != strconv.Itoa(expectedPort) {
			t.Fatalf("got %s, want %d", actualPort, expectedPort)
		}
	})

	t.Run("returns error when fails to create an SSH connection", func(t *testing.T) {
		utils.System.CurrentUser = func() (*user.User, error) {
			return &user.User{
				Username: "user",
				HomeDir:  testutils.GenerateSSHKey(t),
			}, nil
		}
		defer utils.ResetSystemFunctions()

		expectedPort := testutils.GetPort(t)
		hosts := []string{"localhost"}
		_, err := remote.NewRemoteClient(hosts, expectedPort)
		expectedErr := "failed to establish ssh connection to host localhost: dial tcp .*: connect: connection refused"
		if err == nil {
			t.Fatalf("expected error: %v", expectedErr)
		}

		match, err := regexp.MatchString(expectedErr, err.Error())
		if !match {
			t.Fatalf("got %q, want %q", err.Error(), expectedErr)
		}
	})

	t.Run("returns error when not able to get the client config", func(t *testing.T) {
		expectedErr := errors.New("error")
		utils.System.CurrentUser = func() (*user.User, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		expectedPort := testutils.GetPort(t)
		hosts := []string{"localhost"}
		_, err := remote.NewRemoteClient(hosts, expectedPort)

		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})
}

func TestExecuteRemoteCmd(t *testing.T) {
	testhelper.SetupTestLogger()

	hosts := []string{"sdw1", "sdw2"}

	t.Run("successfully executes the commands on remote host", func(t *testing.T) {
		expectedCmd := "test"

		mockConns := make(map[string]*ssh.Client)
		for _, host := range hosts {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHSuccessWithVerifier(func(cmd string) {
				if cmd != expectedCmd {
					t.Errorf("got %s, want %s", cmd, expectedCmd)
				}
			}))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		_, err := remote.ExecuteRemoteCmd(hosts, expectedCmd)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}
	})

	t.Run("correctly returns the stdout of the command", func(t *testing.T) {
		expected := map[string]string{
			hosts[0]: hosts[0],
			hosts[1]: hosts[1],
		}
		expectedCmd := "test"

		mockConns := make(map[string]*ssh.Client)
		for _, host := range hosts {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHSuccess(expected[host]))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		result, err := remote.ExecuteRemoteCmd(hosts, expectedCmd)
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		if !reflect.DeepEqual(result, expected) {
			t.Errorf("got %+v, want %+v", result, expected)
		}
	})

	t.Run("when command fails on one of the hosts", func(t *testing.T) {
		mockConns := make(map[string]*ssh.Client)
		for _, host := range hosts {
			mockConns[host] = testutils.NewMockSSHClient(t, testutils.SSHSuccess(""))
		}

		expectedStderr := "stderr"
		failedHost := hosts[1]
		mockConns[failedHost] = testutils.NewMockSSHClient(t, testutils.SSHFailure(expectedStderr))
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		expectedCmd := "test"
		_, err := remote.ExecuteRemoteCmd(hosts, expectedCmd)

		var expectedErr *ssh.ExitError
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %T, wamt %T", err, expectedErr)
		}

		expectedErrPrefix := fmt.Sprintf(`host sdw2: failed to execute command %q: %s`, expectedCmd, expectedStderr)
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}
	})
}

func TestExecuteRemoteCopy(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("successfully copies the file to the remote hosts", func(t *testing.T) {
		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}

		mockConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		expectedContent := "foo bar"
		expectedLocalFile := "localFile"
		utils.System.Open = func(name string) (*os.File, error) {
			if name != expectedLocalFile {
				t.Fatalf("got %s, want %s", name, expectedLocalFile)
			}

			reader, writer, _ := os.Pipe()
			_, _ = writer.WriteString(expectedContent) // nolint
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		expectedRemoteFile := "remoteFile"
		err := remote.ExecuteRemoteCopy(maps.Keys(mockFSHostMap), expectedLocalFile, expectedRemoteFile)
		if err != nil {
			t.Fatalf("unexepected error: %v", err)
		}

		mockFSHostMap["sdw1"].AssertFileContent(expectedRemoteFile, string(expectedContent))
		mockFSHostMap["sdw2"].AssertFileContent(expectedRemoteFile, string(expectedContent))
	})

	t.Run("returns error when fails to copy on one of the hosts", func(t *testing.T) {
		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}
		mockFSHostMap["sdw2"].SetError(os.ErrPermission)

		mockConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		expectedContent := "foo bar"
		expectedLocalFile := "localFile"
		utils.System.Open = func(name string) (*os.File, error) {
			if name != expectedLocalFile {
				t.Fatalf("got %s, want %s", name, expectedLocalFile)
			}

			reader, writer, _ := os.Pipe()
			_, _ = writer.WriteString(expectedContent) // nolint
			_ = writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		expectedRemoteFile := "remoteFile"
		err := remote.ExecuteRemoteCopy(maps.Keys(mockFSHostMap), expectedLocalFile, expectedRemoteFile)

		var expectedErr *sftp.StatusError
		if !errors.As(err, &expectedErr) {
			t.Errorf("got %T, want %T", err, expectedErr)
		}

		expectedErrPrefix := "host sdw2"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Errorf("got %v, want %s", err, expectedErrPrefix)
		}

		mockFSHostMap["sdw1"].AssertFileContent(expectedRemoteFile, string(expectedContent))

		if mockFSHostMap["sdw2"].FileExists(expectedRemoteFile) {
			t.Errorf("expected %s to not exist on host sdw2", expectedRemoteFile)
		}
	})

	t.Run("when fails to read the local file", func(t *testing.T) {
		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}

		mockConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}
		remote.SetRemoteClient(mockConns)
		defer remote.ResetRemoteClient()

		expectedErr := errors.New("error")
		expectedLocalFile := "localFile"
		utils.System.Open = func(name string) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		expectedRemoteFile := "remoteFile"
		err := remote.ExecuteRemoteCopy(maps.Keys(mockFSHostMap), expectedLocalFile, expectedRemoteFile)
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		if mockFSHostMap["sdw1"].FileExists(expectedRemoteFile) {
			t.Errorf("expected %s to not exist on host sdw1", expectedRemoteFile)
		}
		if mockFSHostMap["sdw2"].FileExists(expectedRemoteFile) {
			t.Errorf("expected %s to not exist on host sdw2", expectedRemoteFile)
		}
	})
}
