package schedule

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var (
	taskConfig = filepath.Join(testutils.GpHome, constants.TaskConfigFileName)
	hostfile   = flag.String("hostfile", "", "file containing list of hosts")
)

func TestMain(m *testing.M) {
	flag.Parse()
	// if hostfile is not provided as input argument, create it with default host
	if *hostfile == "" {
		*hostfile = testutils.DefaultHostfile
		_ = os.WriteFile(*hostfile, []byte(testutils.DefaultHost), 0644)
	}
	exitVal := m.Run()
	testutils.RunGpServiceDelete() //nolint
	os.RemoveAll(taskConfig)       //nolint

	os.Exit(exitVal)
}
