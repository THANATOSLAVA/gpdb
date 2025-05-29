package status

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

var TASK_STATUS_HEADER_REGEXP = `Task_Name\s+Schedule\s+Schedule_Status\s+RunID:Execution_Status\s+Previous_Triggered_Time\s+Start_Time\s+End_Time\s+Next_Scheduled_Time\s+Pre-Hook_PID:Status\s+Cmd_PID:Status\s+Post-Hook_PID:Status\s*\n`
var TASK_STATUS_VALUES_REGEXP_TEMPLATE = `(?m)%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s+%s\s*\n`

func TestStatusSuccess(t *testing.T) {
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

	t.Run("should give correct result for the paused task", func(t *testing.T) {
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

		// parse the status output
		expectedOut := []string{
			"Task_Name         Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample_task1      25 13 * * *       Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
		}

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
	})

	t.Run("should give correct result for the scheduled task", func(t *testing.T) {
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

		// Now pause the task
		result, err = testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}

		fullRegex := fmt.Sprintf(
			TASK_STATUS_HEADER_REGEXP+TASK_STATUS_VALUES_REGEXP_TEMPLATE,
			"sample_task1",           // Task_Name - "sample_task1"
			`25\s+13\s+\*\s+\*\s+\*`, // Schedule - "25 13 * * *")
			"Scheduled",              // Schedule_Status
			`0:Not Started`,          // RunID:Execution_Status
			"NA",                     // Previous_Triggered_Time
			"NA",                     // Start_Time
			"NA",                     // End_Time
			`NA`,                     // Next_Scheduled_Time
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

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("should give correct next scheduled time", func(t *testing.T) {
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

		nextScheduleTimeValue, err := time.Parse(hub.SCHEDULE_TIME_FORMAT, GetLatestExecutionValue(t, "Next_Scheduled_Time"))
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		cmdEndTimeValue, err := time.Parse(hub.SCHEDULE_TIME_FORMAT, GetLatestExecutionValue(t, "End_Time"))
		if err != nil {
			t.Errorf("unexpected error: %v", err)
		}

		diff := nextScheduleTimeValue.Sub(cmdEndTimeValue)
		if diff < (time.Minute-(5*time.Second)) || diff > (time.Minute+(5*time.Second)) {
			t.Errorf("expected Next_Scheduled_Time %s to be within 1 minute of End_Time %s", nextScheduleTimeValue, cmdEndTimeValue)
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

func GetLatestExecutionValue(t *testing.T, column string) string {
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
		parts := strings.SplitN(taskStatusMap["sample_task1"][len(taskStatusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] == "Succeeded" {
			return taskStatusMap["sample_task1"][len(taskStatusMap["sample_task1"])-1][column]
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf("Timed out after %d seconds", numTries)
	return ""
}
