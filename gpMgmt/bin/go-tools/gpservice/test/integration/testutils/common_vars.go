package testutils

import (
	"os"
	"path/filepath"

	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
)

func init() {
	gpBaseDir, _ := greenplum.GetBaseDir()
	DefaultConfigurationFile = filepath.Join(gpBaseDir, "gpservice.conf")
}

const (
	// DEFAULT_COORDINATOR_PORT and DEFAULT_COORDINATOR_DATADIR are used by the
	// gpservice_cli integration tests and CI environments (GPDB7 / multi-host).
	DEFAULT_COORDINATOR_PORT    = 7000
	DEFAULT_COORDINATOR_DATADIR = "/data/qddir/gpseg-1"

	// GP6X integration tests run against the GPDB6 demo cluster which uses the
	// 6000-series port range. These constants are used by the gpctl delete mirrors
	// integration tests when targeting a pre-existing GPDB6 cluster.
	DEFAULT_GP6_COORDINATOR_PORT  = 6000
	DEFAULT_GP6_PRIMARY_PORT_BASE = 6002
	DEFAULT_GP6_MIRROR_PORT_BASE  = 6005
)

var (
	DefaultConfigurationFile string
	GpHome                   = os.Getenv("GPHOME")
	DefaultHost              = "localhost"
	CertificateParams        = []string{
		"--ca-certificate", "/tmp/certificates/ca-cert.pem",
		"--server-certificate", "/tmp/certificates/server-cert.pem",
		"--server-key", "/tmp/certificates/server-key.pem",
	}
	CommonHelpText  = []string{"Usage:", "Flags:", "Global Flags:"}
	DefaultHostfile = "/tmp/hostlist"
)
