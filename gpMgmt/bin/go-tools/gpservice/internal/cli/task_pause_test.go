package cli_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDoCallPauseTasksRPC(t *testing.T) {

	t.Run("pause should be successfull for the given pause list ", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().PauseTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.PauseTasksReply{
			TaskStatus: []*idl.TaskStatusResult{
				{
					Name:     "task1",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
				{
					Name:     "task2",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
				{
					Name:     "task3",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		taskList := []string{"task1", "task2", "task3"}

		err := cli.DoCallPauseTasksRPC(nil, taskList, false, false, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedStatusOutput := `service response is:
task1 : SUCCESS
task2 : SUCCESS
task3 : SUCCESS
`
		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-Waiting for "task1,task2,task3" scheduled tasks to complete before pausing`)
		testutils.AssertLogMessage(t, logfile, expectedStatusOutput)
	})

	t.Run("pause should fail for the invalid pause task name list", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().PauseTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.PauseTasksReply{
			TaskStatus: []*idl.TaskStatusResult{
				{
					Name:     "task1",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
				{
					Name:     "task2",
					Status:   task_utils.FAILURE,
					ErrorMsg: "mocked pause rpc error message",
				},
				{
					Name:     "task3",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		taskList := []string{"task1", "task2", "task3"}

		expectedErrMsg := `failed to pause one or more task:
task1 : SUCCESS
task2 : FAILURE
        Error Message: mocked pause rpc error message
task3 : SUCCESS
`
		err := cli.DoCallPauseTasksRPC(nil, taskList, false, false, false)
		if err == nil || !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})
}

func TestDoPauseTasks(t *testing.T) {

	t.Run("Should fail if the given invalid task name", func(t *testing.T) {
		testhelper.SetupTestLogger()

		configTaskOptions := []task_utils.Task{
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
			{
				Name:     "sample_task3",
				PreHook:  "task3 Configuration",
				PostHook: "task3 Configuration",
				GpCmd:    "task3 Configuration",
				Schedule: "* * * * *",
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoPauseTasks(false, false, false, []string{"invalid_task"}, 20*time.Minute)
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErr := "could not find a scheduled task with name 'invalid_task'"
		if !strings.Contains(err.Error(), expectedErr) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErr)
		}
	})

	t.Run("should fail if task is not configured", func(t *testing.T) {
		testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return false
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoPauseTasks(false, false, false, []string{"invalid_task"}, 20*time.Minute)
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErrMsg := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})

	t.Run("Should fail if pause rpc fails", func(t *testing.T) {
		testhelper.SetupTestLogger()

		configTaskOptions := []task_utils.Task{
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
			{
				Name:     "sample_task3",
				PreHook:  "task3 Configuration",
				PostHook: "task3 Configuration",
				GpCmd:    "task3 Configuration",
				Schedule: "* * * * *",
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		expectedErr := errors.New("mocked pause rpc error message")
		cli.DoCallPauseTasksRPC = func(ctx context.Context, s []string, force bool, grace bool, all bool) error {
			return expectedErr
		}

		err := cli.DoPauseTasks(false, false, false, []string{"sample_task1"}, 20*time.Minute)
		if !errors.Is(err, expectedErr) {
			t.Fatalf("Expected error")
		}

	})

	t.Run("should be successful if pause rpc is successful", func(t *testing.T) {
		testhelper.SetupTestLogger()

		configTaskOptions := []task_utils.Task{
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
			{
				Name:     "sample_task3",
				PreHook:  "task3 Configuration",
				PostHook: "task3 Configuration",
				GpCmd:    "task3 Configuration",
				Schedule: "* * * * *",
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		cli.DoCallPauseTasksRPC = func(ctx context.Context, s []string, grace bool, force bool, all bool) error {
			return nil
		}

		err := cli.DoPauseTasks(false, false, false, []string{"sample_task1"}, 20*time.Minute)
		if err != nil {
			t.Fatalf("Expected no error but got %v", err)
		}

	})
}
