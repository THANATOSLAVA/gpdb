package pause

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestPauseSuccess(t *testing.T) {
	defaultTaskConfigFilePath, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		t.Fatal(err)
	}

	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	fdScript, _ := testutils.CreateTmpTaskFile("mock-greenplum-command-utility-*.sh", "0755")
	if err := os.Chmod(fdScript.Name(), 0755); err != nil {
		t.Fatalf("unexpected error during changing mock script file permission: %#v", err)
	}

	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}

		err = testutils.DeleteTmpTaskFile(fdScript)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	TestCases := []struct {
		name              string
		cliScheduleParams []string
		cliPauseParams    []string
		expectedOut       []string
	}{
		{
			name: "default pauses the single scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task2,sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1", "--verbose",
			},
			expectedOut: []string{
				"Waiting for \"sample_task1\" scheduled tasks to complete before pausing",
				"sample_task1 : SUCCESS",
			},
		},
		{
			name: "default pauses the multiple scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1, sample_task2", "--verbose",
			},
			expectedOut: []string{
				"Waiting for \"sample_task1,sample_task2\" scheduled tasks to complete before pausing",
				"sample_task1 : SUCCESS",
				"sample_task2 : SUCCESS",
			},
		},
		{
			name: "forcefully pauses the single scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task2,sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1", "--force", "--verbose",
			},
			expectedOut: []string{
				"forcefully killing \"sample_task1\" scheduled task to initiate a pause",
				"sample_task1 : SUCCESS",
			},
		},
		{
			name: "forcefully pauses the multiple scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1, sample_task2", "--force", "--verbose",
			},
			expectedOut: []string{
				"forcefully killing \"sample_task1,sample_task2\" scheduled task to initiate a pause",
				"sample_task1 : SUCCESS",
				"sample_task2 : SUCCESS",
			},
		},
		{
			name: "gracefully pauses the single scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task2,sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1", "--graceful", "--verbose",
			},
			expectedOut: []string{
				"gracefully terminating \"sample_task1\" scheduled tasks to initiate a pause",
				"sample_task1 : SUCCESS",
			},
		},
		{
			name: "gracefully pauses the multiple scheduled task",
			cliScheduleParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task3",
				"--verbose",
			},
			cliPauseParams: []string{
				"--name", "sample_task1, sample_task2", "--graceful", "--verbose",
			},
			expectedOut: []string{
				"gracefully terminating \"sample_task1,sample_task2\" scheduled tasks to initiate a pause",
				"sample_task1 : SUCCESS",
				"sample_task2 : SUCCESS",
			},
		},
	}
	for _, testcase := range TestCases {
		t.Run(testcase.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)

			validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '59 * * * *'
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '59 * * * *'
- name: sample_task3
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '59 * * * *'`)
			err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err := testutils.RuntaskSchedule("y\n", testcase.cliScheduleParams...)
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

			// Now pause the task
			result, err = testutils.RuntaskPause(testcase.cliPauseParams...)
			if err != nil {
				t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
			}

			for _, item := range testcase.expectedOut {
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
	}

	t.Run("Successfully waits for the running task to complete in default pause mode", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 60
  schedule: '* * * * *'
`)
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
			"--name", "sample_task1", "--verbose",
		}
		isYEs := DoesTaskIsRunningGpCmd(t)
		if !isYEs {
			t.Errorf("\nExpected string: %v \nGot: %v", true, isYEs)
		}

		// Now pause the task in default task mode
		result, err = testutils.RuntaskPause(cliParams...)
		// check for command result
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
		}
		expectedOutStr := "sample_task1 : SUCCESS"
		if !strings.Contains(result.OutputMsg, expectedOutStr) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedOutStr, result.OutputMsg)
		}

		statusMap, isTaskInPauseState := DoesTaskIsPaused(t, "sample_task1")
		if !isTaskInPauseState {
			t.Error("expected task to be in Paused state but found different")
		}

		parts := strings.SplitN(statusMap["sample_task1"][len(statusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] != "Succeeded" {
			t.Errorf("\nExpected a Succeeded execution status but found %+v", statusMap)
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

	t.Run("gracefully terminates the running task in graceful pause mode if there is a running default pause", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 600
  schedule: '* * * * *'
`)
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

		cliParams := []string{
			"--name", "sample_task1", "--verbose",
		}

		//sleep for 30 sec
		isYEs := DoesTaskIsRunningGpCmd(t)
		if !isYEs {
			t.Errorf("\nExpected string: %v \nGot: %v", true, isYEs)
		}

		errChan := make(chan error, 1)
		doneChan := make(chan bool, 1)
		go func() {
			// Now pause the task
			result, err = testutils.RuntaskPauseWithUserInput("n\n", cliParams...)
			// check for command result
			if err == nil {
				errChan <- fmt.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
			}
			if result.ExitCode == 0 {
				errChan <- fmt.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
			}
			expectedOutStr := []string{"sample_task1 : FAILURE",
				"[WARNING]:-received an interrupt signal",
				"[DEBUG]:-Got user input as no",
				"gpservice task 'sample_task1' failed to pause for the default pause mode",
				"pause operation canceled by higher priority pause mode",
			}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
			doneChan <- true
		}()

		//sleep for 20 sec
		time.Sleep(20 * time.Second)

		isDefaultlPauseInProgress := DoesPauseInProgress(t, cliParams)
		if isDefaultlPauseInProgress {
			// Interrupt should get ignored
			result, err := testutils.SendSignal("task pause", "INT")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			// For any concurrent gracefull pause the command returns with in-progress message
			isDefaultlPauseInProgress := DoesPauseInProgress(t, cliParams)
			if !isDefaultlPauseInProgress {
				t.Error("pause was not in progress")
			}

			cliParams = append(cliParams, "--graceful", "--verbose")
			result, err = testutils.RuntaskPause(cliParams...)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			expectedOutStr := []string{"sample_task1 : SUCCESS", "Successfully paused the gpservice tasks"}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			// task should be in pause state
			// Run the command
			output, err := testutils.RuntaskStatus()
			if err != nil {
				t.Errorf("failed to run gpservice status: %v", err)
			}

			taskStatusMap := testutils.ParseTaskStatusLogData(output.OutputMsg)
			if taskStatusMap["sample_task1"][0]["Schedule_Status"] != "Paused" {
				t.Errorf("expected task should be in Paused state but found %s", output.OutputMsg)
			}
		}

		select {
		case err := <-errChan:
			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(600 * time.Second):
			t.Log("timeout happened ")
		case <-doneChan:
			t.Log("command finished")
		}

		statusMap, isTaskInPauseState := DoesTaskIsPaused(t, "sample_task1")
		if !isTaskInPauseState {
			t.Error("expected task to be in Paused state but found different")
		}

		parts := strings.SplitN(statusMap["sample_task1"][len(statusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] != "Failed" {
			t.Errorf("\nExpected a Failed execution status but found %+v", statusMap)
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

	t.Run("forcefully pauses the scheduled task which is already waiting in default pause", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 360
  schedule: '* * * * *'
`)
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
			"--name", "sample_task1", "--verbose",
		}

		//sleep for 30 sec
		isYEs := DoesTaskIsRunningGpCmd(t)
		if !isYEs {
			t.Errorf("\nExpected string: %v \nGot: %v", true, isYEs)
		}

		errChan := make(chan error, 1)
		doneChan := make(chan bool, 1)
		go func() {
			// Now pause the task
			result, err = testutils.RuntaskPauseWithUserInput("n\n", cliParams...)
			// check for command result
			if err == nil {
				errChan <- fmt.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
			}
			if result.ExitCode == 0 {
				errChan <- fmt.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
			}
			expectedOutStr := []string{"sample_task1 : FAILURE",
				"[WARNING]:-received an interrupt signal",
				"[DEBUG]:-Got user input as no",
				"gpservice task 'sample_task1' failed to pause for the default pause mode",
				"pause operation canceled by higher priority pause mode",
			}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
			doneChan <- true
		}()

		//sleep for 30 sec
		time.Sleep(20 * time.Second)
		isDefaultPauseInProgress := DoesPauseInProgress(t, cliParams)
		if isDefaultPauseInProgress {
			// Interrupt should get ignored
			result, err := testutils.SendSignal("task pause", "INT")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			// For any concurrent gracefull pause the command returns with in-progress message
			isDefaultPauseInProgress := DoesPauseInProgress(t, cliParams)
			if !isDefaultPauseInProgress {
				t.Error("pause was not in progress")
			}

			cliParams = append(cliParams, "--force", "--verbose")
			// force call the pause
			result, err = testutils.RuntaskPause(cliParams...)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			expectedOutStr := []string{"sample_task1 : SUCCESS", "Successfully paused the gpservice tasks"}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			// task should be in pause state
			// Run the command
			output, err := testutils.RuntaskStatus()
			if err != nil {
				t.Errorf("failed to run gpservice status: %v", err)
			}

			taskStatusMap := testutils.ParseTaskStatusLogData(output.OutputMsg)
			if taskStatusMap["sample_task1"][0]["Schedule_Status"] != "Paused" {
				t.Errorf("expected task should be in Paused state but found %s", output.OutputMsg)
			}
		}

		select {
		case err := <-errChan:
			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(360 * time.Second):
			t.Log("timeout happened ")
		case <-doneChan:
			t.Log("command finished")
		}

		statusMap, isTaskInPauseState := DoesTaskIsPaused(t, "sample_task1")
		if !isTaskInPauseState {
			t.Error("expected task to be in Paused state but found different")
		}

		parts := strings.SplitN(statusMap["sample_task1"][len(statusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] != "Failed" {
			t.Errorf("\nExpected a Failed execution status but found %+v", statusMap)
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

	t.Run("default pause can be interruptable and after graceful pause should be successful", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  sleep 360
  schedule: '* * * * *'
`)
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
			"--name", "sample_task1", "--verbose",
		}

		//sleep for 30 sec
		isYEs := DoesTaskIsRunningGpCmd(t)
		if !isYEs {
			t.Errorf("\nExpected string: %v \nGot: %v", true, isYEs)
		}

		errChan := make(chan error, 1)
		doneChan := make(chan bool, 1)
		go func() {
			// Now pause the task
			result, err := testutils.RuntaskPauseWithUserInput("y\n", cliParams...)
			// check for a command result
			if err == nil {
				errChan <- fmt.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
			}
			if result.ExitCode == 0 {
				errChan <- fmt.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
			}
			expectedOutStr := []string{
				"[WARNING]:-received an interrupt signal",
				"[DEBUG]:-Got user input as yes",
				"User interrupted the pause operation",
				"Pause request aborted by the user",
			}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
			doneChan <- true
		}()

		//sleep for 30 sec
		time.Sleep(20 * time.Second)

		isDefaultPauseInProgress := DoesPauseInProgress(t, cliParams)
		if isDefaultPauseInProgress {
			// Interrupt should get ignored
			result, err := testutils.SendSignal("task pause", "INT")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			time.Sleep(5 * time.Second)

			cliParams = append(cliParams, "--graceful", "--verbose")
			// force call the pause
			result, err = testutils.RuntaskPause(cliParams...)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			expectedOutStr := []string{"sample_task1 : SUCCESS", "Successfully paused the gpservice tasks"}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			// task should be in pause state
			// Run the command
			output, err := testutils.RuntaskStatus()
			if err != nil {
				t.Errorf("failed to run gpservice status: %v", err)
			}

			taskStatusMap := testutils.ParseTaskStatusLogData(output.OutputMsg)
			if taskStatusMap["sample_task1"][0]["Schedule_Status"] != "Paused" {
				t.Errorf("expected task should be in Paused state but found %s", output.OutputMsg)
			}
		}

		select {
		case err := <-errChan:
			if err == nil {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(360 * time.Second):
			t.Log("timeout happened ")
		case <-doneChan:
			t.Log("command finished")
		}

		statusMap, isTaskInPauseState := DoesTaskIsPaused(t, "sample_task1")
		if !isTaskInPauseState {
			t.Error("expected task to be in Paused state but found different")
		}

		parts := strings.SplitN(statusMap["sample_task1"][len(statusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] != "Failed" {
			t.Errorf("\nExpected a Failed execution status but found %+v", statusMap)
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

	t.Run("graceful pause can be interruptable and after force pause should be successful", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  cmd:  '%s'
  schedule: '* * * * *'
`)
		err := testutils.OverWriteTaskConfigFileContent(fd, []byte(fmt.Sprintf(string(validConfig), fdScript.Name())))
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		configCliParams := []string{
			"--config-file", fd.Name(),
			"--verbose",
		}

		scriptContent := []byte(`
#!/bin/bash

handle_sigterm() {
    echo "Parent process received SIGTERM. Ignoring."
    sleep 600
}

trap 'handle_sigterm' SIGTERM

# Function to run a subprocess
run_subprocess() {
  ignore_sigterm() {
      echo "Child Process received SIGTERM  Ignoring."
      sleep 600
  }

  trap 'ignore_sigterm' SIGTERM
  echo "Subprocess is running"
  sleep 600
}

# Start multiple subprocesses
run_subprocess & pid1=$!
run_subprocess & pid2=$!

# Print the PIDs of the subprocesses
echo "Parent Process PID : $$"
echo "Started child processes with PIDs: $pid1 and $pid2"

# Wait for all subprocesses to finish
wait $pid1
wait $pid2

echo "All subprocesses completed"
`)
		err = testutils.OverWriteTaskConfigFileContent(fdScript, scriptContent)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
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

		cliParams := []string{
			"--name", "sample_task1", "--verbose", "--graceful",
		}

		//sleep for 30 sec
		isYEs := DoesTaskIsRunningGpCmd(t)
		if !isYEs {
			t.Errorf("\nExpected string: %v \nGot: %v", true, isYEs)
		}

		errChan := make(chan error, 1)
		doneChan := make(chan bool, 1)
		go func() {
			// Now pause the task
			result, err = testutils.RuntaskPauseWithUserInput("y\n", cliParams...)
			if err != nil {
				errChan <- fmt.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
			}
			if result.ExitCode != 0 {
				errChan <- fmt.Errorf("\nExpected exit code: %v \nGot: %+v", 1, result)
			}
			expectedOutStr := []string{
				"[WARNING]:-received an interrupt signal",
				"[DEBUG]:-Got user input as yes",
				"User interrupted the pause operation",
				"Pause request aborted by the user",
			}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}
			doneChan <- true
		}()

		//sleep for 30 sec
		time.Sleep(20 * time.Second)

		isGracefullPauseInProgress := DoesPauseInProgress(t, cliParams)
		if isGracefullPauseInProgress {
			// Interrupt should get ignored
			result, err := testutils.SendSignal("task pause", "INT")
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			time.Sleep(10 * time.Second)

			cliParams := []string{
				"--name", "sample_task1", "--verbose", "--force",
			}
			// force call the pause
			result, err = testutils.RuntaskPause(cliParams...)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			}

			expectedOutStr := []string{"Successfully paused the gpservice tasks",
				"sample_task1 : SUCCESS"}
			for _, item := range expectedOutStr {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			// task should be in pause state
			// Run the command
			output, err := testutils.RuntaskStatus()
			if err != nil {
				t.Errorf("failed to run gpservice status: %v", err)
			}

			taskStatusMap := testutils.ParseTaskStatusLogData(output.OutputMsg)
			if taskStatusMap["sample_task1"][0]["Schedule_Status"] != "Paused" {
				t.Errorf("expected task should be in Paused state but found %s", output.OutputMsg)
			}
		}

		select {
		case err := <-errChan:
			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(360 * time.Second):
			t.Log("timeout happened ")
		case <-doneChan:
			t.Log("command finished")
		}

		statusMap, isTaskInPauseState := DoesTaskIsPaused(t, "sample_task1")
		if !isTaskInPauseState {
			t.Error("expected task to be in Paused state but found different")
		}

		parts := strings.SplitN(statusMap["sample_task1"][len(statusMap["sample_task1"])-1]["RunID:Execution_Status"], ":", 2)
		if len(parts) == 2 && parts[1] != "Failed" {
			t.Errorf("\nExpected a Failed execution status but found %+v", statusMap)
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

func DoesTaskIsRunningGpCmd(t *testing.T) bool {
	numTries := 240
	for numTries > 0 {
		result, err := testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
			return false
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			return false
		}

		taskStatusMap := testutils.ParseTaskStatusLogData(result.OutputMsg)
		parts := strings.SplitN(taskStatusMap["sample_task1"][len(taskStatusMap["sample_task1"])-1]["Cmd_PID:Status"], ":", 2)
		if len(parts) == 2 && parts[1] == "Running" {
			return true
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf(`Pause in progress didn't caught for about 120 second timeout`)
	return false
}

func DoesTaskIsPaused(t *testing.T, taskName string) (map[string][]map[string]string, bool) {
	numTries := 120
	for numTries > 0 {
		result, err := testutils.RuntaskStatus("--detail")
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
			return nil, false
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected exit code: %#v \nGot: %+v", 0, result)
			return nil, false
		}

		taskStatusMap := testutils.ParseTaskStatusLogData(result.OutputMsg)
		if taskStatusMap[taskName][len(taskStatusMap[taskName])-1]["Schedule_Status"] == "Paused" {
			return taskStatusMap, true
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf(`Pause in progress didn't caught for about 120 second timeout`)
	return nil, false
}

func DoesPauseInProgress(t *testing.T, cliParams []string) bool {
	numTries := 120
	for numTries > 0 {
		result, _ := testutils.RuntaskPause(cliParams...)

		expectedPattern := `Error Message: Cannot pause gpservice task '.*' in .* because a pause operation in .* is already in progress.`
		re, err := regexp.Compile(expectedPattern)
		if err != nil {
			t.Errorf("Failed to compile regex: %v\n", err)
			return false
		}

		if re.MatchString(result.OutputMsg) {
			return true
		}

		numTries -= 1
		time.Sleep(1 * time.Second)
	}

	t.Fatalf(`Pause in progress didn't caught for about 120 second timeout`)
	return false
}
