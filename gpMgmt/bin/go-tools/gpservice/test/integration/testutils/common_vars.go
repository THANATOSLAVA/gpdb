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
	DEFAULT_COORDINATOR_PORT    = 7000
	DEFAULT_COORDINATOR_DATADIR = "/data/qddir/gpseg-1"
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
