package export

import (
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestExportSuccess(t *testing.T) {
	defaultTaskConfigFilePath, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		t.Fatal(err)
	}

	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	t.Run("Successfully dumps the task configuration without gpservice interaction", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--verbose",
		}
		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)

		if err != nil {
			t.Errorf("\nexpected no error but got %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		// Check file is copied successfully
		isFileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if !isFileExists {
			t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
		}

		// Check the content
		content, err := os.ReadFile(defaultTaskConfigFilePath)
		if err != nil {
			t.Errorf("\nexpected no error but got %#v", err)
		}
		if string(content) != string(validConfig) {
			t.Errorf("\nExpected string: %v \nGot: %v", string(validConfig), string(content))
		}

		// Stop hub
		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		// Now pause the task
		result, err = testutils.RuntaskExport()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		// parse the status output
		if !strings.Contains(result.OutputMsg, string(validConfig)) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", string(validConfig), result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Successfully dumps the task configuration from gpservice using RPC", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--verbose",
		}
		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err != nil {
			t.Errorf("\nexpected no error but got %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		// Check file is copied successfully
		isFileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if !isFileExists {
			t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
		}

		// Check the content
		content, err := os.ReadFile(defaultTaskConfigFilePath)
		if err != nil {
			t.Errorf("\nexpected no error but got %#v", err)
		}
		if string(content) != string(validConfig) {
			t.Errorf("\nExpected string: %v \nGot: %v", string(validConfig), string(content))
		}

		result, err = testutils.RuntaskExport()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		// parse the status output
		if !strings.Contains(result.OutputMsg, string(validConfig)) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", string(validConfig), result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})
}
