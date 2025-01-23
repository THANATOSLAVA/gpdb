package utils_test

import (
	"github.com/greenplum-db/gpdb/gpservice/constants"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestValidateTaskOptions(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Should be successful for a valid configuration", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "echo \"Executing Pre hook command\"",
			PostHook: "echo \"Executing Post hook command\"",
			GpCmd:    "echo \"task any Greenplum command\"",
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err != nil {
			t.Errorf("expecting no error but got error: %v", err)
		}
	})

	t.Run("Should be successful if all mandatory fields are given", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "echo \"task any Greenplum command\"",
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err != nil {
			t.Errorf("expecting no error but got error: %v", err)
		}
	})

	t.Run("errors out if any mandatory fields are not provided", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "", // GPCMD is not provided
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}
	})

	t.Run("error out for an empty task name", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "echo \"Running GP command\"",
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}

		expectedErrorMsg := "task name cannot be empty and should be within 80 characters"
		if !strings.Contains(err.Error(), expectedErrorMsg) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsg)
		}
	})

	t.Run("error out for an invalid task name", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "Some name which has special ch@racter which is within 80 character limit",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "",
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}

		expectedErrorMsg := "task name should contain only alphanumeric characters with spaces, hyphen and underscores"
		if !strings.Contains(err.Error(), expectedErrorMsg) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsg)
		}
	})

	t.Run("error out for an invalid schedule", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "sample task name",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "echo \"Executing task gp command \"",
			Schedule: "* * 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}

		expectedErrorMsgPrefix := "schedule should be a valid cron expression"
		if !strings.Contains(err.Error(), expectedErrorMsgPrefix) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsgPrefix)
		}

	})

	t.Run("error out for an empty task gp command", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "sample task name",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "",
			Schedule: "* 10 * * *",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}

		expectedErrorMsg := "Main task command cannot be empty"
		if !strings.Contains(err.Error(), expectedErrorMsg) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsg)
		}
	})

	t.Run("error out for an empty schedule", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "task name",
			PreHook:  "",
			PostHook: "",
			GpCmd:    "echo \"Executing task gp command \"",
			Schedule: "",
		}

		err := taskConfigOptions.ValidateTaskOptions()
		if err == nil {
			t.Errorf("expecting error but got no error")
		}

		expectedErrorMsg := "schedule cannot be empty"
		if !strings.Contains(err.Error(), expectedErrorMsg) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsg)
		}
	})
}

func TestLoadTaskConfigurationFile(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Should be successful for a valid configuration file", func(t *testing.T) {
		fileContent := `
- name: task1
  pre_hook: echo "Running task2 PreHook"
  cmd: sleep 10
  post_hook: echo "Running task2 posthook"
  schedule: '* * * * *'
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		defer os.Remove(fd.Name())
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}
		defer os.Remove(fd.Name())

		_, fileName := filepath.Split(fd.Name())
		_, err = utils.LoadTaskConfigurationFileFn(filepath.Join("/tmp", fileName))
		if err != nil {
			t.Fatalf("Expected no error but got error %s", err)
		}

	})

	t.Run("Should fail for invalid configuration file with extra parameter inside task configuration", func(t *testing.T) {
		fileContent := `- name: task1
  newParameter : some value
  pre_hook: echo "Running task2 PreHook"
  cmd: sleep 10
  post_hook: echo "Running task2 posthook"
  schedule: '* * * * *'
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		defer os.Remove(fd.Name())
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}

		_, fileName := filepath.Split(fd.Name())
		_, err = utils.LoadTaskConfigurationFileFn(filepath.Join("/tmp", fileName))
		if err == nil {
			t.Fatalf("Expected error but got no error")
		}

	})

	t.Run("Should fail for invalid configuration file with extra parameter outside task configuration", func(t *testing.T) {
		fileContent := `
newParameter : some value
- name: task1
  pre_hook: echo "Running task2 PreHook"
  cmd: sleep 10
  post_hook: echo "Running task2 posthook"
  schedule: '* * * * *'
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		defer os.Remove(fd.Name())
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}

		_, fileName := filepath.Split(fd.Name())
		_, err = utils.LoadTaskConfigurationFileFn(filepath.Join("/tmp", fileName))
		if err == nil {
			t.Fatalf("Expected error but got no error")
		}

	})

	t.Run("Should fail for invalid configuration file", func(t *testing.T) {
		fileContent := `
- name: task1
  cmd:
  schedule: '* * * * *'
`
		fd, err := os.CreateTemp("/tmp", "unit-test-sample-cfg-*.yaml")
		if err != nil {
			t.Fatalf("error creating test temp file:%v", err)
		}
		defer os.Remove(fd.Name())
		_, err = fd.Write([]byte(fileContent))
		if err != nil {
			t.Fatalf("error writing to test temp file:%v", err)
		}

		_, fileName := filepath.Split(fd.Name())
		_, err = utils.LoadTaskConfigurationFileFn(filepath.Join("/tmp", fileName))
		if err == nil {
			t.Fatalf("Expected error but got no error")
		}

	})
}

func TestGetTaskConfigurationMapList(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Should fail if configuration load fails", func(t *testing.T) {
		_, err := utils.GetTaskConfigurationMapList("/invalid/path")
		if err == nil {
			t.Fatalf("Expected error but got no error")
		}
	})

	t.Run("Should be successful return the requested configuration", func(t *testing.T) {
		newTaskConfigOptions := []utils.Task{
			{
				Name:     "sample_task2",
				PreHook:  "echo \"Executing Pre hook command\"",
				PostHook: "echo \"Executing Post hook command\"",
				GpCmd:    "echo \"task any Greenplum command\"",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task1",
				PreHook:  "echo \"Executing Pre hook command\"",
				PostHook: "echo \"Executing Post hook command\"",
				GpCmd:    "echo \"task any Greenplum command\"",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()

		taskConfigMap, err := utils.GetFilteredTaskConfigurationMapList("/invalid/path", []string{"sample_task1"})
		if err != nil {
			t.Fatalf("Expected no error but error %s", err)
		}

		if _, isTaskFound := taskConfigMap["sample_task1"]; !isTaskFound {
			t.Fatalf("Expected configuration should present but no configuration found")
		}

		if len(taskConfigMap) != 1 {
			t.Fatalf("Expected single configuration but got %d", len(taskConfigMap))
		}
	})

	t.Run("Should be successful return all the configuration", func(t *testing.T) {
		newTaskConfigOptions := []utils.Task{
			{
				Name:     "sample_task2",
				PreHook:  "echo \"Executing Pre hook command\"",
				PostHook: "echo \"Executing Post hook command\"",
				GpCmd:    "echo \"task any Greenplum command\"",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task1",
				PreHook:  "echo \"Executing Pre hook command\"",
				PostHook: "echo \"Executing Post hook command\"",
				GpCmd:    "echo \"task any Greenplum command\"",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFilePath string) ([]utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()

		taskConfigMap, err := utils.GetTaskConfigurationMapList("/invalid/path")
		if err != nil {
			t.Fatalf("Expected no error but got error %s", err)
		}

		if _, isTaskFound := taskConfigMap["sample_task1"]; !isTaskFound {
			t.Fatalf("Expected configuration but got no configuration for sample_task1")
		}
		if _, isTaskFound := taskConfigMap["sample_task2"]; !isTaskFound {
			t.Fatalf("Expected configuration but got no configuration for sample_task2")
		}

		if len(taskConfigMap) != 2 {
			t.Fatalf("Expected two configuration but got %d", len(taskConfigMap))
		}
	})
}

func TestValidateTaskList(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Successfully validates the given task list", func(t *testing.T) {
		configTaskOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task2",
				PreHook:  "task2 Configuration",
				PostHook: "task2 Configuration",
				GpCmd:    "task2 Configuration",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return configTaskOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()
		taskList := []string{"sample_task1", "sample_task2"}
		err := utils.ValidateTaskList(taskList, "/task/config/path")
		if err != nil {
			t.Fatalf("Expected no error but got error %s", err)
		}
	})

	t.Run("Errors out for invalid task", func(t *testing.T) {
		configTaskOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task2",
				PreHook:  "task2 Configuration",
				PostHook: "task2 Configuration",
				GpCmd:    "task2 Configuration",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return configTaskOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()
		taskList := []string{"invalid_task1", "sample_task2"}
		err := utils.ValidateTaskList(taskList, "/task/config/path")
		if err == nil {
			t.Fatalf("Expected no error but got error %s", err)
		}
		expectedError := "could not find a scheduled task with name 'invalid_task1'"
		if err.Error() != expectedError {
			t.Fatalf("Expected error '%s' but got '%s'", expectedError, err.Error())
		}
	})

	t.Run("Errors out if task list is empty", func(t *testing.T) {
		configTaskOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task2",
				PreHook:  "task2 Configuration",
				PostHook: "task2 Configuration",
				GpCmd:    "task2 Configuration",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return configTaskOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()
		taskList := []string{""}
		err := utils.ValidateTaskList(taskList, "/task/config/path")
		if err == nil {
			t.Fatalf("Expected no error but got error %s", err)
		}
		expectedError := "could not find a scheduled task with name ''"
		if err.Error() != expectedError {
			t.Fatalf("Expected error '%s' but got '%s'", expectedError, err.Error())
		}
	})

	t.Run("Errors out if configuration path is empty", func(t *testing.T) {
		configTaskOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task2",
				PreHook:  "task2 Configuration",
				PostHook: "task2 Configuration",
				GpCmd:    "task2 Configuration",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return configTaskOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()
		taskList := []string{"invalid_task1", "sample_task2"}
		err := utils.ValidateTaskList(taskList, "")
		if err == nil {
			t.Fatalf("Expected no error but got error %s", err)
		}
		expectedError := "task configuration file path is empty"
		if err.Error() != expectedError {
			t.Fatalf("Expected error '%s' but got '%s'", expectedError, err.Error())
		}
	})
}

func TestCheckInSkipList(t *testing.T) {
	testhelper.SetupTestLogger()
	t.Run("returns true if the given env var is in the skiplist", func(t *testing.T) {
		retVal := utils.CheckInSkipList("USER")
		if retVal != true {
			t.Fatalf("Expected true but got false for env var 'USER'")
		}
	})
	t.Run("returns false if the given env var is not in the skiplist", func(t *testing.T) {
		retVal := utils.CheckInSkipList("NONEXISTENT_VAR")
		if retVal != false {
			t.Fatalf("Expected false but got true for env var 'NONEXISTENT_VAR'")
		}
	})
}
func TestPrintCurrentTaskEnv(t *testing.T) {
	tempDirPath := "/tmp/"
	envFile := filepath.Join(tempDirPath, constants.TaskEnvironmentConfigFileName)
	utils.GetServiceTasksEnvironmentConfigPath = func() string {
		return tempDirPath
	}
	defer func() {
		utils.GetServiceTasksEnvironmentConfigPath = utils.GetServiceTasksEnvironmentConfigPathFn
	}()

	testhelper.SetupTestLogger()

	t.Run("returns success when no error in opening file", func(t *testing.T) {
		data := []byte("A=a\nBB=bb\nCC=cc")
		err := os.WriteFile(envFile, data, 0777)
		if err != nil {
			t.Fatal(err)
		}
		defer func(name string) {
			err := os.Remove(name)
			if err != nil {
				t.Fatal(err)
			}
		}(envFile)
		err = utils.PrintCurrentTaskEnv()
		if err != nil {
			t.Fatalf("expected no error, got error : %s", err.Error())
		}
	})
}
