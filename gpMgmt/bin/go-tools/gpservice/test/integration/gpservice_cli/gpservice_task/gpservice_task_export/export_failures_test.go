package export

import (
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestExportFailure(t *testing.T) {

	t.Run("Error out if export is called without scheduled task", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		result, err := testutils.RuntaskExport()
		if err == nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
		}

		expectedOutStr := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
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
