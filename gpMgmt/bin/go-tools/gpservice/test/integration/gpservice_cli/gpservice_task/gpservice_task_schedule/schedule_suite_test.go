package schedule

import (
	"flag"
	"os"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var (
	hostfile = flag.String("hostfile", "", "file containing list of hosts")
)

func TestMain(m *testing.M) {
	flag.Parse()
	// if hostfile is not provided as input argument, create it with default host
	if *hostfile == "" {
		*hostfile = testutils.DefaultHostfile
		_ = os.WriteFile(*hostfile, []byte(testutils.DefaultHost), 0644)
	}
	exitVal := m.Run()

	// Perform a cleanup
	_ = cleanup()

	os.Exit(exitVal)
}

func cleanup() error {
	// Service Cleanup
	_, err := testutils.RunGpServiceDelete()
	if err != nil {
		return err
	}

	// Config file cleanup
	taskConfig, err := greenplum.GetConfigDir()
	if err != nil {
		return err
	}
	err = os.RemoveAll(taskConfig)
	return err
}
