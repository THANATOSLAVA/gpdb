package schedule

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestScheduleFailure(t *testing.T) {
	defaultTaskConfigFilePath, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		t.Fatalf("could not get default task config file path: %s", err)
	}
	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	InvalidConfigFileTestCases := []struct {
		name        string
		configData  []byte
		cliParams   []string
		expectedOut []string
	}{
		{
			name:       "error out if given empty configuration file during initial configuration",
			configData: []byte(``),
			cliParams: []string{
				"--config-file", fd.Name(),
			},
			expectedOut: []string{
				"task configuration file should contain atleast one valid task but found zero or empty",
			},
		},
		{
			name: "Initial configuration error out if the task configuration does not have a valid task configuration",
			configData: []byte(`- name: sample_task1
  schedule: '25 13 * * *'`),
			cliParams: []string{
				"--config-file", fd.Name(),
			},
			expectedOut: []string{
				"configuration validation of task sample_task1 failed: main task command cannot be empty",
			},
		},
		{
			name: "Should fail if configuration file has extra fields",
			configData: []byte(`NewExtraParamter : some value
- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'`),
			cliParams: []string{
				"--config-file", fd.Name(),
			},
			expectedOut: []string{
				"error decoding YAML configuration file",
			},
		},
	}
	for _, testcase := range InvalidConfigFileTestCases {
		t.Run(testcase.name, func(t *testing.T) {
			testutils.TestSetupInitAndStartService(t, *hostfile)

			err := testutils.OverWriteTaskConfigFileContent(fd, testcase.configData)
			if err != nil {
				t.Errorf("\nExpected no error Got: %#v", err)
			}

			// Running the gpservice task schedule command
			result, err := testutils.RuntaskSchedule("y\n", testcase.cliParams...)
			// check for command result
			if err == nil {
				t.Errorf("\nexpected error but no error was returned")
			}
			if result.ExitCode == 0 {
				t.Errorf("\nExpected exit code: %v \nGot: %+v with output:%s", 0, result, result.OutputMsg)
			}

			isFileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
			if isFileExists {
				t.Errorf("\nExpected file exists: %v \nGot: %v", true, isFileExists)
			}

			for _, item := range testcase.expectedOut {
				if !strings.Contains(result.OutputMsg, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result.OutputMsg)
				}
			}

			result, err = testutils.RunGpserviceStop()
			if err != nil {
				t.Errorf("\nexpected no error but got: %#v result:%s", err, result.OutputMsg)
			}
			if result.ExitCode != 0 {
				t.Errorf("\nExpected: %v \nGot: %+v with output:%s ", 0, result, result.OutputMsg)
			}

			_ = os.RemoveAll(defaultTaskConfigFilePath)
		})
	}

	t.Run("Should fail if schedule is called for a non-configured gpservice", func(t *testing.T) {
		//remove the gpservice configuration file
		_ = os.Remove(filepath.Join(testutils.GpHome, constants.ConfigFileName))

		cliParams := []string{
			"--delete-all",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		// check for command result
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "gpservice is not initialized. Execute the 'gpservice init' command to initialise the services"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

	})

	t.Run("Should fail if delete-all is used without initial task configuration", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		cliParams := []string{
			"--delete-all",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "delete-all flag can only be used if tasks have already been scheduled. Please run 'gpservice task schedule --config-file /path/to/task.yaml' to schedule tasks"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nexpected no error but got %#v, result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}
	})

	t.Run("Should fail if schedule is called for a stopped gpservice", func(t *testing.T) {
		testutils.TestSetupInitService(t, *hostfile, true, nil)

		cliParams := []string{
			"--delete-all",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		// check for command result
		if err == nil {
			t.Errorf("expected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}
		expectedErrMsg := "gpservice is not running. Please run \"gpservice start\" to start the service and re-run this command"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}
	})

	t.Run("Should fail if delete-all is used with pause flag", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		cliParams := []string{
			"--delete-all",
			"--pause", "task",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "Error: --delete-all cannot be used with --pause-all/--pause"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

	})

	t.Run("Should fail if delete-all is used with config-file option", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--delete-all",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("expected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "Error: --delete-all cannot be used together with --config-file"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}
	})

	t.Run("Should fail if given invalid task name in pause arg during initial configuration", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--pause", "invalid_task1",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", false, isfileExists)
		}

		expectedErrMsg := "pause list must contain valid task names from the provided task configuration file but failed with error: could not find a scheduled task with name 'invalid_task1'"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Should fail if try to remove scheduled task as part of reconfiguration", func(t *testing.T) {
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
			"--pause", "sample_task2",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if !isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", true, isfileExists)
		}

		// Check the content
		content, err := os.ReadFile(defaultTaskConfigFilePath)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if string(content) != string(validConfig) {
			t.Errorf("\nExpected: %v \nGot: %v", string(validConfig), string(content))
		}

		validConfig = []byte(`- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err = testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams = []string{
			"--config-file", fd.Name(),
		}

		// Running the gpservice task schedule command
		result, err = testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		// the Error contains ANSI sequence to colour text and hence need to remove this for comparision
		removeAnsiChar := regexp.MustCompile(`\x1b\[[0-9;]*m`)
		expectedErrMsg := "Task(s) sample_task1 are currently scheduled and hence cannot be deleted. Please pause the task(s) using 'gpservice task pause --name sample_task1' and then re-run this command"
		if !strings.Contains(removeAnsiChar.ReplaceAllString(result.OutputMsg, ""), expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Should fail if pause list contains deleted task name", func(t *testing.T) {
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
			"--pause", "sample_task2",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if !isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", true, isfileExists)
		}

		// Check the content
		content, err := os.ReadFile(defaultTaskConfigFilePath)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if string(content) != string(validConfig) {
			t.Errorf("\nExpected: %v \nGot: %v", string(validConfig), string(content))
		}

		validConfig = []byte(`- name: sample_task2
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err = testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams = []string{
			"--config-file", fd.Name(),
			"--pause", "sample_task1",
		}

		// Running the gpservice task schedule command
		result, err = testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "pause list must contain valid task names from the provided task configuration file but failed with error: could not find a scheduled task with name 'sample_task1'"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Should fail if pause list contain task name from old configuration, during reconfiguration", func(t *testing.T) {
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
			"--pause", "sample_task2",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if !isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", true, isfileExists)
		}

		// Check the content
		content, err := os.ReadFile(defaultTaskConfigFilePath)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if string(content) != string(validConfig) {
			t.Errorf("\nExpected: %v \nGot: %v", string(validConfig), string(content))
		}

		validConfig = []byte(`- name: sample_task3
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err = testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams = []string{
			"--config-file", fd.Name(),
			"--pause", "sample_task1,sample_task3",
		}

		// Running the gpservice task schedule command
		result, err = testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		expectedErrMsg := "pause list must contain valid task names from the provided task configuration file"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Should not get configured if user aborts the operation", func(t *testing.T) {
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
			"--pause", "sample_task2",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("n\n", cliParams...)
		if err != nil {
			t.Errorf("\nUnexpected error: %#v", err)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", false, isfileExists)
		}

		expectedErrMsg := "User aborted the operation"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})

	t.Run("Should fail if given invalid task name during initial configuration", func(t *testing.T) {
		testutils.TestSetupInitAndStartService(t, *hostfile)

		validConfig := []byte(`- name: InV@LidName123
  pre_hook: echo "Running PreHook"
  post_hook: echo "Running posthook"
  schedule: '25 13 * * *'
`)
		err := testutils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		cliParams := []string{
			"--config-file", fd.Name(),
			"--pause", "invalid_task1",
		}

		// Running the gpservice task schedule command
		result, err := testutils.RuntaskSchedule("y\n", cliParams...)
		if err == nil {
			t.Errorf("\nexpected error but got no error")
		}
		if result.ExitCode == 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 1, result.ExitCode, result.OutputMsg)
		}

		// Check file is copied successfully
		isfileExists := utils.System.FileExistsAndIsReadable(defaultTaskConfigFilePath)
		if isfileExists {
			t.Errorf("\nExpected: %v \nGot: %v", false, isfileExists)
		}

		expectedErrMsg := "task name should contain only alphanumeric characters with spaces, hyphen and underscores"
		if !strings.Contains(result.OutputMsg, expectedErrMsg) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedErrMsg, result.OutputMsg)
		}

		result, err = testutils.RunGpserviceStop()
		if err != nil {
			t.Errorf("\nUnexpected error: %#v result:%s", err, result.OutputMsg)
		}
		if result.ExitCode != 0 {
			t.Errorf("\nExpected: %v \nGot: %v with output:%s", 0, result.ExitCode, result.OutputMsg)
		}

		_ = os.RemoveAll(defaultTaskConfigFilePath)
	})
}
