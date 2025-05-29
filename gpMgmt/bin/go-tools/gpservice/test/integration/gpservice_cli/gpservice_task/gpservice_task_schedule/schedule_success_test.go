package schedule

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestScheduleSuccess(t *testing.T) {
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

	InitialConfigurationTestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "Successfully schedules all the tasks in pause state with --pause-all flag",
			cliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			expectedOut: []string{
				"All the configured tasks are paused on request",
			},
		},
		{
			name: "Successfully schedules all the tasks in scheduled state without any pause flag",
			cliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			expectedOut: []string{
				"Task ADD is successful with below status",
				"sample_task1 : SUCCESS",
			},
		},
	}
	for _, testcase := range InitialConfigurationTestCases {
		t.Run(testcase.name, func(t *testing.T) {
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

			// Running the gpservice task schedule command
			result, err := testutils.RuntaskSchedule("y\n", testcase.cliParams...)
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

	ReConfigurationCleanupTestCases := []struct {
		name           string
		oldConfigData  []byte
		oldCliParams   []string
		oldExpectedOut []string
		newConfigData  []byte
		newCliParams   []string
		newExpectedOut []string
	}{
		{
			name: "Successfully deletes all the scheduled task with delete-all flag",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			oldExpectedOut: []string{
				"All the configured tasks are paused on request",
			},
			newConfigData: []byte(``),
			newCliParams: []string{
				"--delete-all",
			},
			newExpectedOut: []string{
				"Successfully deleted the old task configuration",
			},
		},
		{
			name: "Successfully deletes all the configured task if empty file is given for reconfiguration",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			oldExpectedOut: []string{
				"",
			},
			newConfigData: []byte(``),
			newCliParams: []string{
				"--config-file", fd.Name(),
			},
			newExpectedOut: []string{
				"",
			},
		},
	}
	for _, testcase := range ReConfigurationCleanupTestCases {
		t.Run(testcase.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)

			err := testutils.OverWriteTaskConfigFileContent(fd, testcase.oldConfigData)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err := testutils.RuntaskSchedule("y\n", testcase.oldCliParams...)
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
			if string(content) != string(testcase.oldConfigData) {
				t.Errorf("\nExpected string: %v \nGot: %v", string(testcase.oldConfigData), string(content))
			}

			err = testutils.OverWriteTaskConfigFileContent(fd, testcase.newConfigData)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err = testutils.RuntaskSchedule("y\n", testcase.newCliParams...)
			if err != nil {
				t.Errorf("\nexpected no error but got %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
			}

			// Check file is removed successfully
			isFileExists = utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
			if isFileExists {
				t.Errorf("\nExpected file exists: %v \nGot: %v", false, isFileExists)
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

	ReConfigurationUpdateTestCases := []struct {
		name           string
		oldConfigData  []byte
		oldCliParams   []string
		oldExpectedOut []string
		newConfigData  []byte
		newCliParams   []string
		newExpectedOut []string
	}{
		{
			name: "Successfully deletes the task if the task is not scheduled or in paused state",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
  
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
				"--verbose",
			},
			oldExpectedOut: []string{
				"Task ADD is successful with below status",
				"sample_task2 : SUCCESS",
			},
			newConfigData: []byte(`- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			newCliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			newExpectedOut: []string{
				"Summary of changed task configuration for DELETE: \"sample_task1\"",
			},
		},
		{
			name: "Successfully updates the task if it is scheduled",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			oldExpectedOut: []string{
				"Task ADD is successful with below status",
				"sample_task1 : SUCCESS",
			},
			newConfigData: []byte(`- name: sample_task1
  cmd:  echo "Running Greenplum Command"
  schedule: '25 13 * * *'`),
			newCliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			newExpectedOut: []string{
				"Task UPDATE is successful with below status",
				"sample_task1 : SUCCESS",
			},
		},
		{
			name: "Should successfully schedule new task added as part of reconfiguration",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			oldExpectedOut: []string{
				"All the configured tasks are paused on request",
			},
			newConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
  
- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			newCliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			newExpectedOut: []string{
				"Task ADD is successful with below status",
				"sample_task2 : SUCCESS",
			},
		},
		{
			name: "Should skip calling schedule RPC if task updated is not scheduled",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			oldExpectedOut: []string{
				"All the configured tasks are paused on request",
			},
			newConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Updated PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			newCliParams: []string{
				"--config-file", fd.Name(),
				"--verbose",
			},
			newExpectedOut: []string{
				"No action required from gpservice since the schedule request is empty",
			},
		},
		{
			name: "Successfully schedules the new task configuration without any action if new configuration is same as old configuration",
			oldConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			oldCliParams: []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1",
			},
			oldExpectedOut: []string{
				"All the configured tasks are paused on request",
			},
			newConfigData: []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			newCliParams: []string{
				"--config-file", fd.Name(),
			},
			newExpectedOut: []string{
				"No changes were identified in the new task configuration file",
			},
		},
	}
	for _, testcase := range ReConfigurationUpdateTestCases {
		t.Run(testcase.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)

			err := testutils.OverWriteTaskConfigFileContent(fd, testcase.oldConfigData)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err := testutils.RuntaskSchedule("y\n", testcase.oldCliParams...)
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
			if string(content) != string(testcase.oldConfigData) {
				t.Errorf("\nExpected string: %v \nGot: %v", string(testcase.oldConfigData), string(content))
			}

			for _, item := range testcase.oldExpectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			err = testutils.OverWriteTaskConfigFileContent(fd, testcase.newConfigData)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err = testutils.RuntaskSchedule("y\n", testcase.newCliParams...)

			// check for command result
			if err != nil {
				t.Errorf("\nexpected no error but got %#v", err)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected exit code: %v \nGot: %+v", 0, result)
			}

			isFileExists = utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
			if !isFileExists {
				t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
			}

			for _, item := range testcase.newExpectedOut {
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

	t.Run("gprecoverseg command should execute successfully without any failure", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		// FIXME: replace with 'gprecoverseg -a' once environmental variable for coordinator datadir and port is fixed
		validConfig := []byte(`- name: sample_task1
  cmd:  gprecoverseg --help
  schedule: '* * * * *'`)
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

		// Wait until the task gets triggered and assert if it fails
		err = WaitAndErrorOutIfTaskFails("sample_task1")
		if err != nil {
			t.Errorf("\nExpected no error but \nGot: %+v", err)
		}

		result, err = testutils.RuntaskPause("--all", "--force")
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, output:%s", err, result.OutputMsg)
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

func WaitAndErrorOutIfTaskFails(taskName string) error {
	waitTimeout := 300 * time.Second
	currentTime := 0 * time.Second
	waitInterval := 500 * time.Millisecond
	ticker := time.NewTicker(waitInterval)
	defer func() {
		ticker.Stop()
	}()

	for ; currentTime < waitTimeout; <-ticker.C {
		// Run the command
		output, err := testutils.RuntaskStatus("--detail")
		if err != nil {
			return fmt.Errorf("failed to run gpservice status: %v", err)
		}

		taskStatusMap := testutils.ParseTaskStatusLogData(output.OutputMsg)
		// Check if the Last Triggered time is not null then check the execution status else keep trying
		if taskStatusMap[taskName][0]["End_Time"] != "NA" {
			parts := strings.SplitN(taskStatusMap[taskName][0]["RunID:Execution_Status"], ":", 2)
			if len(parts) == 2 && parts[1] == "Succeeded" {
				return nil
			} else if taskStatusMap[taskName][0]["Execution_Status"] == "Failed" {
				return fmt.Errorf("expected task execution status as %s but not found in log %s", "Succeeded", output.OutputMsg)
			}
		}

		currentTime += waitInterval
	}

	return fmt.Errorf("timed out waiting for task %s to execute", taskName)
}
