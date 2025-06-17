package schedule

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/greenplum"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var TASK_STATUS_HEADER_REGEXP = `Task_Name\s+Schedule\s+Schedule_Status\s+RunID:Execution_Status\s+Previous_Triggered_Time\s+Start_Time\s+End_Time\s+Next_Scheduled_Time\s+Pre-Hook_PID:Status\s+Cmd_PID:Status\s+Post-Hook_PID:Status\s*\n`
var TASK_STATUS_VALUES_REGEXP_TEMPLATE = `(?m)%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s*\n`

func TestTaskStatePersistence(t *testing.T) {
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
			"sample_task2",           // Task_Name - "sample_task2"
			`25\s+13\s+\*\s+\*\s+\*`, // Schedule - "25 13 * * *")
			"Scheduled",              // Schedule_Status
			`0:Not Started`,          // RunID:Execution_Status
			"NA",                     // Previous_Triggered_Time
			"NA",                     // Start_Time
			"NA",                     // End_Time
			"NA",                     // Next_Scheduled_Time
			"NA",                     // Pre-Hook_PID:Status
			"NA",                     // Cmd_PID:Status
			"NA",                     // Post-Hook_PID:Status
			"sample_task1",           // Task_Name - "sample_task1"
			`25\s+13\s+\*\s+\*\s+\*`, // Schedule - "25 13 * * *")
			"Paused",                 // Schedule_Status
			"NA",                     // RunID:Execution_Status
			"NA",                     // Previous_Triggered_Time
			"NA",                     // Start_Time
			"NA",                     // End_Time
			"NA",                     // Next_Scheduled_Time
			"NA",                     // Pre-Hook_PID:Status
			"NA",                     // Cmd_PID:Status
			"NA",                     // Post-Hook_PID:Status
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

	t.Run("ensures a scheduled task executes and a paused task does not after a hub restart", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		logFileTask1 := filepath.Join("/tmp", fmt.Sprintf("task1_output_%d.log", time.Now().UnixNano()))
		logFileTask2 := filepath.Join("/tmp", fmt.Sprintf("task2_output_%d.log", time.Now().UnixNano()))

		validConfig := []byte(fmt.Sprintf(`- name: sample_task1_paused
  cmd: echo "task1 executed" > %s
  schedule: '*/2 * * * *'

- name: sample_task2_scheduled
  cmd:  echo "task2 executed" > %s
  schedule: '*/2 * * * *'`, logFileTask1, logFileTask2))

		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Fatalf("failed to write to temp task file: %v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--pause", "sample_task1_paused",
			"--verbose",
		}
		//Running the gpservice task schedule command
		_, err = testutils.RuntaskSchedule("y\n", cliParams...)
		if err != nil {
			t.Fatalf("failed to schedule task: %v", err)
		}

		// Clean up any log files that might have been created by a pre-restart run.
		preRestartCmd := fmt.Sprintf("rm -f %s %s", logFileTask1, logFileTask2)
		_, _ = testutils.ExecuteOnHost("", preRestartCmd)

		//Restart the gpservice hub to simulate a failure/restart
		_, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Fatalf("failed to stop service: %v", err)
		}

		_, err = testutils.RunGpserviceStart()
		if err != nil {
			t.Fatalf("failed to start service: %v", err)
		}

		// Wait for the scheduled task to execute
		WaitUntilAnyTaskHasNExecutionsInState(t, 1, task_utils.SUCCEEDED)

		// Verify task execution status
		result, err := testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Fatalf("failed to get task status: %v", err)
		}

		taskStatusMap := testutils.ParseTaskStatusLogData(result.OutputMsg)
		
		// Verify scheduled task state
		if taskStatusMap["sample_task2_scheduled"][0]["Schedule_Status"] != "Scheduled" {
			t.Errorf("expected scheduled task to be in Scheduled state but found %s", taskStatusMap["sample_task2_scheduled"][0]["Schedule_Status"])
		}
		
		// Verify paused task state
		if taskStatusMap["sample_task1_paused"][0]["Schedule_Status"] != "Paused" {
			t.Errorf("expected paused task to be in Paused state but found %s", taskStatusMap["sample_task1_paused"][0]["Schedule_Status"])
		}

		// Verify the scheduled task (sample_task2_scheduled) ran
		verifyCmd2 := fmt.Sprintf("ls %s", logFileTask2)
		result, err = testutils.ExecuteOnHost("", verifyCmd2)
		if err != nil {
			// An error is expected if the file doesn't exist, so we only fail on unexpected errors.
			if !strings.Contains(err.Error(), "exit status") {
				t.Fatalf("failed to execute verification command for scheduled task: %v", err)
			}
		}
		if result.ExitCode != 0 {
			t.Errorf("Scheduled task did not run. Verification file '%s' was not found.", logFileTask2)
		}

		// Verify the paused task (sample_task1_paused) did NOT run
		verifyCmd1 := fmt.Sprintf("ls %s", logFileTask1)
		result, err = testutils.ExecuteOnHost("", verifyCmd1)
		if err != nil && !strings.Contains(err.Error(), "exit status") {
			t.Fatalf("failed to execute verification command for paused task: %v", err)
		}
		if result.ExitCode == 0 {
			t.Errorf("Paused task ran, but it should not have. Verification file '%s' was found.", logFileTask1)
		}

		cleanupCmd := fmt.Sprintf("rm -f %s %s %s", logFileTask1, logFileTask2, defaultTaskConfigFilePath)
		_, _ = testutils.ExecuteOnHost("", cleanupCmd)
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

		WaitUntilAnyTaskHasNExecutionsInState(t, 2, task_utils.SUCCEEDED)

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

		WaitUntilAnyTaskHasNExecutionsInState(t, 1, task_utils.RUNNING)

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
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Next_Scheduled_Time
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
			`\d{4}-\d{2}-\d{2}\s+\d{2}:\d{2}:\d{2}`, // Start_Time
			"NA",                                    // End_Time
			"NA",                                    // Next_Scheduled_Time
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

func WaitUntilAnyTaskHasNExecutionsInState(t *testing.T, n int, state task_utils.TaskExecutionState) {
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

		// Find any task that has at least N executions in the desired state
		found := false
		for _, taskStatus := range taskStatusMap {
			if len(taskStatus) < n {
				continue
			}

			// Count how many executions are in the desired state
			executionsInState := 0
			for _, status := range taskStatus {
				runIDExecutionStatus, exists := status["RunID:Execution_Status"]
				if !exists {
					continue
				}

				parts := strings.SplitN(runIDExecutionStatus, ":", 2)
				if len(parts) == 2 && parts[1] == state.String() {
					executionsInState++
				}
			}

			if executionsInState >= n {
				found = true
				break
			}
		}

		if found {
			return
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf("Timed out after %d seconds while waiting for task execution count %d", 300-numTries, n)
}
