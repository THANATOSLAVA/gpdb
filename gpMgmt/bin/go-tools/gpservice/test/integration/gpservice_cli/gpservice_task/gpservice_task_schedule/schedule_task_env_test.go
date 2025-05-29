package schedule

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestScheduleEnvFunctionality(t *testing.T) {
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

	validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`)
	err = testutils.OverWriteTaskConfigFileContent(fd, validConfig)
	if err != nil {
		t.Errorf("\nExpected no error Got: %#v", err)
	}

	// Running the gpservice task schedule command
	err = os.Setenv("TESTVAR", "1234")
	if err != nil {
		t.Errorf("Error setting env var TESTVAR: %v", err)
	}

	// Initialize gpservices
	testutils.TestSetupInitAndStartService(t, *hostfile)

	// Run schedule task
	result, err := testutils.RuntaskSchedule("y\n", "--config-file", fd.Name())
	if err != nil {
		t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
	}

	// Tasks environment config checks
	homeDir, err := os.UserHomeDir()
	if err != nil {
		t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
	}
	taskEnvFile := filepath.Join(homeDir, "greenplum-6", "config", constants.TaskEnvironmentConfigFileName)
	isFileExists := utils.System.FileExistsAndIsReadable(taskEnvFile)
	if !isFileExists {
		t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
	}
	content, err := os.ReadFile(taskEnvFile)
	validEnv := "TESTVAR=1234"
	if err != nil {
		t.Errorf("\nexpected no error but got %#v", err)
	}
	if !strings.Contains(string(content), string(validEnv)) {
		t.Errorf("\nExpected string: %v \nGot: %v", string(validEnv), string(content))
	}

	// Run show-env command
	result, err = testutils.RuntaskShowEnv()
	if err != nil {
		t.Errorf("\nexpected no error but got %#v", err)
	}
	expectedOut := []string{"TESTVAR=1234"}
	for _, item := range expectedOut {
		if !strings.Contains(result.OutputMsg, item) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
		}
	}

	// update env variable TESTVAR and confirm if schedule task shows the diff
	err = os.Setenv("TESTVAR", "4321")
	if err != nil {
		t.Errorf("Error setting env var TESTVAR: %v", err)
	}

	result, err = testutils.RuntaskSchedule("y\n", "--config-file", fd.Name())
	if err != nil {
		t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
	}

	// Tasks environment config checks
	isFileExists = utils.System.FileExistsAndIsReadable(taskEnvFile)
	if !isFileExists {
		t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
	}
	content, err = os.ReadFile(taskEnvFile)
	validEnv = "TESTVAR=4321"
	if err != nil {
		t.Errorf("\nexpected no error but got %#v", err)
	}
	if !strings.Contains(string(content), string(validEnv)) {
		t.Errorf("\nExpected string: %v \nGot: %v", string(validEnv), string(content))
	}
	expectedOut = []string{"- TESTVAR=1234", "+ TESTVAR=4321"}
	for _, item := range expectedOut {
		if !strings.Contains(result.OutputMsg, item) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
		}
	}

	// Remove env-config file and confirm the message on show-env command
	err = os.Remove(taskEnvFile)
	if err != nil {
		t.Errorf("error removing task env file:%v", err)
	}

	result, err = testutils.RuntaskShowEnv()
	if err != nil {
		t.Errorf("\nexpected no error but got %#v", err)
	}
	expectedOut = []string{"No environment is set for task scheduler currently. The file will be created when scheduling task"}
	for _, item := range expectedOut {
		if !strings.Contains(result.OutputMsg, item) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
		}
	}

	result, err = testutils.RunGpserviceStop()
	if err != nil {
		t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
	}
	if result.ExitCode != 0 {
		t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
	}
	_ = os.RemoveAll(defaultTaskConfigFilePath)

}
