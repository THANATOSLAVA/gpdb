package status

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestStatusFailure(t *testing.T) {
	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	t.Run("Should give error if called without task configuration", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		result, err := testutils.RuntaskStatus()
		if err == nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
		}

		expectedOutStr := "No tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(result.OutputMsg, expectedOutStr) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOutStr, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}
	})
}
