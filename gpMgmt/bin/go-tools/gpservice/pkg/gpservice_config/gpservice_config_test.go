package gpservice_config_test

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"
	"golang.org/x/crypto/ssh"

	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/remote"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

// Enable exectest.NewCommand mocking.
func TestMain(m *testing.M) {
	os.Exit(exectest.Run(m))
}

func TestConfig(t *testing.T) {
	testhelper.SetupTestLogger()

	expected := &gpservice_config.Config{
		HubPort:     1111,
		AgentPort:   2222,
		Hostnames:   []string{"sdw1", "sdw2"},
		LogDir:      "logdir",
		ServiceName: "serviceName",
		GpHome:      "gphome",
		GPDBBaseDir: "gpBaseDir",
		Credentials: &utils.GpCredentials{
			CACertPath:     "ca-cert",
			ServerCertPath: "server-cert",
			ServerKeyPath:  "server-key",
			TlsEnabled:     true,
		},
	}

	t.Run("successfully stores the config on disk and able to read it back", func(t *testing.T) {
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

		_, cleanup := testutils.SetupMockGPDBBaseDir(t)
		defer cleanup()

		err := gpservice_config.Create(expected.HubPort, expected.AgentPort, expected.Hostnames, expected.LogDir,
			expected.ServiceName, expected.GpHome, expected.GPDBBaseDir, expected.Credentials, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		result, err := gpservice_config.Read()
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !reflect.DeepEqual(result, expected) {
			t.Fatalf("got %+v, want %+v", result, expected)
		}
	})

	t.Run("returns error when fails to create config file", func(t *testing.T) {
		expectedErr := os.ErrNotExist
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		err := expected.Write()
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "could not create service config file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to write to config file", func(t *testing.T) {
		expectedErr := os.ErrClosed
		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()
			writer.Close()

			return writer, nil
		}
		defer utils.ResetSystemFunctions()

		err := expected.Write()
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "could not write to service config file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to copy config file to agents", func(t *testing.T) {
		expectedErr := errors.New("error")

		utils.System.OpenFile = func(name string, flag int, perm os.FileMode) (*os.File, error) {
			_, writer, _ := os.Pipe()

			return writer, nil
		}
		utils.System.Open = func(name string) (*os.File, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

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

		_, addr, _ := net.ParseCIDR("127.0.0.1/8")
		utils.System.InterfaceAddrs = func() ([]net.Addr, error) {
			return []net.Addr{addr}, nil
		}
		utils.System.LookupIP = func(host string) ([]net.IP, error) {
			return []net.IP{addr.IP}, nil
		}
		defer utils.ResetSystemFunctions()

		err := expected.Write()
		if !errors.Is(err, expectedErr) {
			t.Errorf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "could not copy"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to read the config file", func(t *testing.T) {
		expectedErr := os.ErrNotExist
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return nil, expectedErr
		}
		defer utils.ResetSystemFunctions()

		_, err := gpservice_config.Read()
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}

		expectedErrPrefix := "could not open service config file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %s", err, expectedErrPrefix)
		}
	})

	t.Run("returns error when fails to parse the config file", func(t *testing.T) {
		utils.System.ReadFile = func(name string) ([]byte, error) {
			return []byte(""), nil
		}
		defer utils.ResetSystemFunctions()

		var expectedErr *json.SyntaxError
		_, err := gpservice_config.Read()
		if !errors.As(err, &expectedErr) {
			t.Fatalf("got %T, want %T", err, expectedErr)
		}

		expectedErrPrefix := "could not parse service config file"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %v, want %s", err, expectedErrPrefix)
		}
	})
}

func TestConnectToHub(t *testing.T) {
	testhelper.SetupTestLogger()

	hubConfig := testutils.CreateDummyServiceConfig(t)

	t.Run("successfully connects to hub", func(t *testing.T) {
		_, err := gpservice_config.ConnectToHub(hubConfig)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}
