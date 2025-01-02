package cli_test

import (
	"os"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
	"golang.org/x/crypto/ssh"
)

func TestMain(m *testing.M) {
	os.Exit(exectest.Run(m))
}

func TestInitCmd(t *testing.T) {
	t.Run("successfully configures the services with --no-tls flag", func(t *testing.T) {
		testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		platform := &testutils.MockPlatform{}
		cli.SetPlatform(platform)
		defer cli.ResetPlatform()

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()

			return writer, nil
		}
		utils.System.Open = func(name string) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		_, cleanup := testutils.SetupMockGPDBBaseDir(t)
		defer cleanup()

		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}

		mockSFTPConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockSFTPConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}

		var called bool
		remote.NewRemoteClient = func(hosts []string, port int) (*remote.RemoteClient, error) {
			if !called {
				called = true
				return &remote.RemoteClient{
					Conns: map[string]*ssh.Client{
						"sdw1": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
						"sdw2": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
					},
				}, nil
			}

			return &remote.RemoteClient{
				Conns: mockSFTPConns,
			}, nil

		}
		defer remote.ResetRemoteClient()

		_, err := testutils.ExecuteCobraCommand(t, cli.RootCommand(), "init", "--no-tls", "--host", "localhost", "--gphome", t.TempDir())
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("successfully configures the services", func(t *testing.T) {
		testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		platform := &testutils.MockPlatform{}
		cli.SetPlatform(platform)
		defer cli.ResetPlatform()

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()

			return writer, nil
		}
		utils.System.Open = func(name string) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			writer.Close()

			return reader, nil
		}
		utils.System.Stat = func(name string) (os.FileInfo, error) {
			return nil, nil
		}
		defer utils.ResetSystemFunctions()

		_, cleanup := testutils.SetupMockGPDBBaseDir(t)
		defer cleanup()

		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}

		mockSFTPConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockSFTPConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}

		var called bool
		remote.NewRemoteClient = func(hosts []string, port int) (*remote.RemoteClient, error) {
			if !called {
				called = true
				return &remote.RemoteClient{
					Conns: map[string]*ssh.Client{
						"sdw1": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
						"sdw2": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
					},
				}, nil
			}

			return &remote.RemoteClient{
				Conns: mockSFTPConns,
			}, nil

		}
		defer remote.ResetRemoteClient()

		args := []string{"init", "--host", "localhost", "--server-key", "tmp", "--server-certificate", "tmp", "--ca-certificate", "tmp", "--gphome", t.TempDir()}

		_, err := testutils.ExecuteCobraCommand(t, cli.RootCommand(), args...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("successfully configures --no-tls when no flag is specified", func(t *testing.T) {
		testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		platform := &testutils.MockPlatform{}
		cli.SetPlatform(platform)
		defer cli.ResetPlatform()

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()

			return writer, nil
		}
		utils.System.Open = func(name string) (*os.File, error) {
			reader, writer, _ := os.Pipe()
			writer.Close()

			return reader, nil
		}
		defer utils.ResetSystemFunctions()

		_, cleanup := testutils.SetupMockGPDBBaseDir(t)
		defer cleanup()

		mockFSHostMap := map[string]*testutils.MockFS{
			"sdw1": testutils.NewMockFS(t),
			"sdw2": testutils.NewMockFS(t),
		}

		mockSFTPConns := make(map[string]*ssh.Client)
		for host, fs := range mockFSHostMap {
			mockSFTPConns[host] = testutils.NewMockSFTPClient(t, testutils.NewMockSFTPHandler(fs))
		}

		var called bool
		remote.NewRemoteClient = func(hosts []string, port int) (*remote.RemoteClient, error) {
			if !called {
				called = true
				return &remote.RemoteClient{
					Conns: map[string]*ssh.Client{
						"sdw1": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
						"sdw2": testutils.NewMockSSHClient(t, testutils.SSHSuccess("")),
					},
				}, nil
			}

			return &remote.RemoteClient{
				Conns: mockSFTPConns,
				}, nil

			}
			defer remote.ResetRemoteClient()

			_, err := testutils.ExecuteCobraCommand(t, cli.RootCommand(), "init", "--gphome", t.TempDir())
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
}
