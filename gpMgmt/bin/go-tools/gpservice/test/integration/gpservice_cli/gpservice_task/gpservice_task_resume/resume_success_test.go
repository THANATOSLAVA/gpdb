package resume

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.com/greenplum-db/gpdb/gpservice/constants"

	"github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
)

func TestResumeSuccess(t *testing.T) {
	defaultTaskConfigFilePath := fmt.Sprintf("%s/%s", testutils.GpHome, constants.TaskConfigFileName)
	fd, _ := testutils.CreateTmpTaskFile("user-task-configuration-*.yaml")
	defer func() {
		err := testutils.DeleteTmpTaskFile(fd)
		if err != nil {
			t.Fatalf("error removing temp file:%v", err)
		}
	}()

	TestCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{

		{
			name: "Successfully resumes the requested single task",
			cliParams: []string{
				"--name", "sample_task1", "--verbose",
			},
			expectedOut: []string{
				"Calling gpservice to resume tasks",
				"sample_task1 : SUCCESS",
			},
		},
		{
			name: "Successfully resumes the requested multiple task",
			cliParams: []string{
				"--name", "sample_task1,sample_task2", "--verbose",
			},
			expectedOut: []string{
				"Calling gpservice to resume tasks",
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

			configCliParams := []string{
				"--config-file", fd.Name(),
				"--pause", "sample_task1,sample_task2",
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

			result, err = testutils.RuntaskResume(testcase.cliParams...)
			// check for command result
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
}
