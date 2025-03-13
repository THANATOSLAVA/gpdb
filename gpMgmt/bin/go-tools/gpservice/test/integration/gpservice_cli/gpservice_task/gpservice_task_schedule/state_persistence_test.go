package schedule

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var TASK_STATUS_HEADER_REGEXP = `Task_Name\s+Schedule\s+Schedule_Status\s+RunID:Execution_Status\s+Previous_Triggered_Time\s+Next_Scheduled_Time\s+Start_Time\s+End_Time\s+Pre-Hook_PID:Status\s+Cmd_PID:Status\s+Post-Hook_PID:Status\s*\n`
var TASK_STATUS_VALUES_REGEXP_TEMPLATE = `(?m)%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s*\n`

func TestTaskStatePersistence(t *testing.T) {
	defaultTaskConfigFilePath := utils.GetServiceTaskConfigPath()
	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	utilsDir, _ := greenplum.GetUtilsDir()
	stateFilePath := filepath.Join(utilsDir, fmt.Sprintf("%s_state.json", constants.GpserviceTaskStateFile))

	t.Run("should be able to retain the task workflow even across multiple reboots", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		if utils.System.FileExistsAndIsReadable(stateFilePath) {
			t.Errorf("expected state file to not be present")
		}

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'

- name: sample_task2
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

		// check for command result
		if err != nil {
			t.Errorf("\nexpected no error but got %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		if !utils.System.FileExistsAndIsReadable(stateFilePath) {
			t.Errorf("expected state file to be present")
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskPause("--name", "sample_task1")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskResume("--name", "sample_task1")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskPause("--all")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskSchedule("y\n", "--delete-all")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		if utils.System.FileExistsAndIsReadable(stateFilePath) {
			t.Errorf("expected state file to not be present")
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

	t.Run("should be able to persist the schedule status after hub restart", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'

- name: sample_task2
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
			"--pause", "sample_task1",
			"--verbose",
		}
		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)

		// check for command result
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

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		fullRegex := fmt.Sprintf(
			TASK_STATUS_HEADER_REGEXP+TASK_STATUS_VALUES_REGEXP_TEMPLATE+TASK_STATUS_VALUES_REGEXP_TEMPLATE,
			"sample_task2",                          // Task_Name - "sample_task2"
			`25\s+13\s+\*\s+\*\s+\*`,                // Schedule - "25 13 * * *")
			"Scheduled",                             // Schedule_Status
			`0:Not Started`,                         // RunID:Execution_Status
			"NA",                                    // Previous_Triggered_Time
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Next_Scheduled_Time
			"NA",                                    // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Pre-Hook_PID:Status
			"NA",                                    // Cmd_PID:Status
			"NA",                                    // Post-Hook_PID:Status
			"sample_task1",                          // Task_Name - "sample_task1"
			`25\s+13\s+\*\s+\*\s+\*`,                // Schedule - "25 13 * * *")
			"Paused",                                // Schedule_Status
			"NA",                                    // RunID:Execution_Status
			"NA",                                    // Previous_Triggered_Time
			"NA",                                    // Next_Scheduled_Time
			"NA",                                    // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Pre-Hook_PID:Status
			"NA",                                    // Cmd_PID:Status
			"NA",                                    // Post-Hook_PID:Status
		)

		matched, err := regexp.MatchString(fullRegex, result.OutputMsg)
		if err != nil {
			t.Errorf("Error matching regex: %v", err)
		}
		if !matched {
			t.Errorf("Output did not match expected format")
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		matched, err = regexp.MatchString(fullRegex, result.OutputMsg)
		if err != nil {
			t.Errorf("Error matching regex: %v", err)
		}
		if !matched {
			t.Errorf("Output did not match expected format")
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

	t.Run("should be able to persist the previous execution status after hub restart", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 5
  schedule: '* * * * *'`)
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

		// check for command result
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

		WaitUntilNExecution(t, 2, utils.SUCCEEDED)

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		beforeRestart := result.OutputMsg

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		afterRestart := result.OutputMsg

		if beforeRestart != afterRestart {
			t.Errorf("got %s, want %s", afterRestart, beforeRestart)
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

	t.Run("should mark the execution status as NA if hub is stopped and started during command execution", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 100
  schedule: '* * * * *'`)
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

		// check for command result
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

		WaitUntilNExecution(t, 1, utils.RUNNING)

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		fullRegex := fmt.Sprintf(
			TASK_STATUS_HEADER_REGEXP+TASK_STATUS_VALUES_REGEXP_TEMPLATE,
			"sample_task1",                          // Task_Name - "sample_task1"
			`\*\s+\*\s+\*\s+\*\s+\*`,                // Schedule - "* * * * *")
			"Scheduled",                             // Schedule_Status
			`0:Running`,                             // RunID:Execution_Status
			"NA",                                    // Previous_Triggered_Time
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Next_Scheduled_Time
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Pre-Hook_PID:Status
			`\d+:Running`,                           // Cmd_PID:Status
			"NA",                                    // Post-Hook_PID:Status
		)

		matched, err := regexp.MatchString(fullRegex, result.OutputMsg)
		if err != nil {
			t.Errorf("Error matching regex: %v", err)
		}
		if !matched {
			t.Errorf("Output did not match expected format")
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		fullRegex = fmt.Sprintf(
			TASK_STATUS_HEADER_REGEXP+TASK_STATUS_VALUES_REGEXP_TEMPLATE,
			"sample_task1",                          // Task_Name - "sample_task1"
			`\*\s+\*\s+\*\s+\*\s+\*`,                // Schedule - "* * * * *")
			"Scheduled",                             // Schedule_Status
			`0:NA`,                                  // RunID:Execution_Status
			"NA",                                    // Previous_Triggered_Time
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Next_Scheduled_Time
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Pre-Hook_PID:Status
			`\d+:NA`,                                // Cmd_PID:Status
			"NA",                                    // Post-Hook_PID:Status
		)

		matched, err = regexp.MatchString(fullRegex, result.OutputMsg)
		if err != nil {
			t.Errorf("Error matching regex: %v", err)
		}
		if !matched {
			t.Errorf("Output did not match expected format")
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

func WaitUntilNExecution(t *testing.T, n int, state utils.TaskExecutionState) {
	numTries := 300
	for numTries > 0 {
		result, err := testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Fatalf("\nExpected no error Got: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Fatalf("\nExpected exit code: %#v \nGot: %+v", 0, result)
		}

		taskStatusMap := testutils.ParseTaskStatusLogData(result.OutputMsg)
		executionCount := len(taskStatusMap[""]) + 1
		if executionCount < n {
			continue
		}

		if executionCount > n {
			t.Fatalf("Execution count exceeded")
		}

		taskName := ""
		if n == 1 {
			taskName = "sample_task1"
		}

		parts := strings.SplitN(taskStatusMap[taskName][len(taskStatusMap[taskName])-1]["Cmd_PID:Status"], ":", 2)
		if len(parts) == 2 && parts[1] == state.String() {
			return
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf("Timed out after %d seconds while waiting for task execution count %d", numTries, n)
}
