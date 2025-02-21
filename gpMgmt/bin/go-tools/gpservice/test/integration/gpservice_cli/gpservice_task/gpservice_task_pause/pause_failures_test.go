package pause

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestPauseFailure(t *testing.T) {
	defaultTaskConfigFilePath := fmt.Sprintf("%s/%s", testutils.GpHome, constants.TaskConfigFileName)
	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	t.Run("Errors out if paused is called without scheduled task", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		cliParams := []string{
			"--name", "non_configured_task_name1",
			"--verbose",
		}

		// Now pause the task
		result, err := testutils.RuntaskPause(cliParams...)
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

	t.Run("Errors out if pause is called with invalid task  name", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '59 * * * *'`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		configCliParams := []string{
			"--config-file", fd.Name(),
			"--verbose",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", configCliParams...)
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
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

		cliParams := []string{
			"--name", "invalid_task",
			"--verbose",
		}

		// Now pause the task
		result, err = testutils.RuntaskPause(cliParams...)
		if err == nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		item := "provided task list should contain valid task name only,but task validation failed with error could not find a scheduled task with name 'invalid_task'"
		if !strings.Contains(result.OutputMsg, item) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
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
