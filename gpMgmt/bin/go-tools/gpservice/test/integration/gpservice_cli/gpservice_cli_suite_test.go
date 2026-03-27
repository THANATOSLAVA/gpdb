package gpservice_cli

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"

	"github.com/greenplum-db/gpdb/gpservice/internal/platform"
)

var (
	defaultServiceDir string
	serviceExt        string
	defaultGPConf     gpservice_config.Config
	p                 = platform.GetPlatform()
	configCopy        = filepath.Join("/tmp", "greenplum-6", "gpservice.conf")
	hostfile          = flag.String("hostfile", "", "file containing list of hosts")
	expectedOutput    = []string{
		"Created service file directory",
		"Wrote hub service file",
		"Wrote agent service file",
		"Run 'gpservice start' to start the services",
	}
	helpTxt = []string{
		"Initialize gpservice as a systemd service",
		"Usage:",
		"Flags:",
		"Global Flags:",
	}
	mockHostFile = "hostlist"
)

func init() {
	certPath := "/tmp/certificates"
	p := platform.GetPlatform()
	defaultServiceDir, serviceExt, _ = testutils.GetServiceDetails(p)

	cred := &utils.GpCredentials{
		CACertPath:     fmt.Sprintf("%s/%s", certPath, "ca-cert.pem"),
		ServerCertPath: fmt.Sprintf("%s/%s", certPath, "server-cert.pem"),
		ServerKeyPath:  fmt.Sprintf("%s/%s", certPath, "server-key.pem"),
		TlsEnabled:     true,
	}

	logdir, err := greenplum.GetDefaultLogDir()
	if err != nil {
		fmt.Println(err)
		os.Exit(1)
	}

	defaultGPConf = gpservice_config.Config{
		HubPort:     constants.DefaultHubPort,
		AgentPort:   constants.DefaultAgentPort,
		Hostnames:   []string{},
		LogDir:      logdir,
		ServiceName: constants.DefaultServiceName,
		GpHome:      testutils.GpHome,
		Credentials: cred,
	}
}

func TestMain(m *testing.M) {
	flag.Parse()
	// if hostfile is not provided as input argument, create it with default host
	// Hostfile is required to distinguish between single host and multi host testing
	if *hostfile == "" {
		file, err := os.CreateTemp("", "")
		if err != nil {
			fmt.Printf("could not create hostfile: %v, and no hostfile provided", err)
			os.Exit(1)
		}

		*hostfile = file.Name()
		hostname, err := os.Hostname()
		if err != nil {
			fmt.Printf("could not get hostname: %v", err)
			os.Exit(1)
		}

		err = os.WriteFile(*hostfile, []byte(hostname), 0777)
		if err != nil {
			fmt.Printf("could not create hostfile: %v, and no hostfile provided", err)
			os.Exit(1)
		}

	}
	exitVal := m.Run()
	testutils.RunGpServiceDelete() //nolint
	os.RemoveAll(configCopy)       //nolint

	os.Exit(exitVal)
}
