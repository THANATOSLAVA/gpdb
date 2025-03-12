package hub_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"

	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDispatchInstantTasks(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Successfully streams all the data to client", func(t *testing.T) {
		utils.System.ExecCommand = exectest.NewCommand(DummyStreamWaitCommand)
		defer utils.ResetSystemFunctions()

		configTaskOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  `echo "Running Prehook"`,
				PostHook: `echo "Running Greenplum Command"`,
				GpCmd:    `echo "Running PostHook"`,
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return configTaskOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()
		//Create temp task environment config
		tmpDir := t.TempDir()
		utils.GetServiceTasksEnvironmentConfigPath = func() string {
			return tmpDir
		}
		defer func() {
			utils.GetServiceTasksEnvironmentConfigPath = utils.GetServiceTasksEnvironmentConfigPathFn
		}()
		err := os.WriteFile(filepath.Join(tmpDir, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
		if err != nil {
			t.Fatal(err)
		}

		req := &idl.DispatchInstantTasksRequest{
			Task: "sample_task1",
		}

		_, stream := testutils.NewMockStream()
		envFile := filepath.Join(utils.GetServiceTasksEnvironmentConfigPath(), constants.TaskEnvironmentConfigFileName)
		err = os.WriteFile(envFile, []byte(""), 0777)
		if err != nil {
			t.Fatal(err)
		}

		err = hubServer.DispatchInstantTasks(req, stream)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Since the same task execution instance is used as a pointer,
		// all the buffer in the stream will point to same instance.
		// At the end a final result is reflected, though client see's
		// the intermediate result since it is displayed in another context.
		expectedTaskExecutionStatus := &idl.TaskExecutionStatus{
			Name:                   "sample_task1",
			CurrentExecutionStatus: "Succeeded",
			PreHookStatus: &idl.TaskCommandStatus{
				Status: "Succeeded",
			},
			GpCmdStatus: &idl.TaskCommandStatus{
				Status: "Succeeded",
			},
			PostHookStatus: &idl.TaskCommandStatus{
				Status: "Succeeded",
			},
		}

		expectedTaskStatusResult := &idl.TaskStatusResult{
			Status: utils.SUCCEEDED.String(),
		}

		for _, streamData := range stream.GetBuffer() {
			actualTaskExecutionStatus := streamData.Message.(*idl.HubReply_RunTaskResponseMsg).RunTaskResponseMsg.TaskRetStatus
			actualTaskStatusResult := streamData.Message.(*idl.HubReply_RunTaskResponseMsg).RunTaskResponseMsg.TaskStatus

			if !compareTaskExecutionStatus(actualTaskExecutionStatus, expectedTaskExecutionStatus) {
				t.Errorf("TaskExecutionStatus values do not match. Expected: %v, Actual: %v", expectedTaskExecutionStatus, actualTaskExecutionStatus)
			}

			if !compareTaskStatusResult(actualTaskStatusResult, expectedTaskStatusResult) {
				t.Errorf("TaskStatusResult values do not match. Expected: %v, Actual: %v", expectedTaskStatusResult, actualTaskStatusResult)
			}
		}
	})

	t.Run("Errors out if provided an invalid task name", func(t *testing.T) {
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

		req := &idl.DispatchInstantTasksRequest{
			Task: "invalid_task_name",
		}
		//Create temp task environment config
		tmpDir := t.TempDir()
		utils.GetServiceTasksEnvironmentConfigPath = func() string {
			return tmpDir
		}
		defer func() {
			utils.GetServiceTasksEnvironmentConfigPath = utils.GetServiceTasksEnvironmentConfigPathFn
		}()
		err := os.WriteFile(filepath.Join(tmpDir, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
		if err != nil {
			t.Fatal(err)
		}

		err = hubServer.DispatchInstantTasks(req, nil)
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}
		expectedErrMsg := "could not find a scheduled task with name 'invalid_task_name'"
		if err.Error() != expectedErrMsg {
			t.Fatalf("expected %s but got %s", expectedErrMsg, err.Error())
		}
	})
}

func TestRunTasks(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Should error out if task configuration fetching fails ", func(t *testing.T) {
		expectedErr := errors.New("some read error")
		utils.LoadTaskConfigurationFile = func(serviceConfigFilePath string) ([]utils.Task, error) {
			return nil, expectedErr
		}
		defer utils.ResetLoadTaskConfigurationFile()

		err := hubServer.RunTasks(&idl.DispatchInstantTasksRequest{Task: "sample_task1"}, nil)
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}
		if !errors.Is(err, expectedErr) {
			t.Fatalf("expected %s but  got error %s ", expectedErr, err)
		}
	})
}

func compareTaskExecutionStatus(actual, expected *idl.TaskExecutionStatus) bool {
	return actual.Name == expected.Name &&
		actual.CurrentExecutionStatus == expected.CurrentExecutionStatus &&
		actual.PreHookStatus.Status == expected.PreHookStatus.Status &&
		actual.GpCmdStatus.Status == expected.GpCmdStatus.Status &&
		actual.PostHookStatus.Status == expected.PostHookStatus.Status
}

func compareTaskStatusResult(actual, expected *idl.TaskStatusResult) bool {
	return actual.Status == expected.Status
}

func DummyStreamWaitCommand() {
	os.Stdout.WriteString("stdout")
	time.Sleep(2 * time.Second)
	os.Stderr.WriteString("stderr")

	os.Exit(0)
}
