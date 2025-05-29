package cli_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"github.com/spf13/cobra"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDoExecuteTasks(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("should fail if task is not configured", func(t *testing.T) {
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return false
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoExecuteTasks(nil, "invalid task")
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErrMsg := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})

	t.Run("Should fail if the given invalid task name", func(t *testing.T) {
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

		err := cli.DoExecuteTasks(nil, "invalid_task")
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErr := "could not find a scheduled task with name 'invalid_task'"
		if !strings.Contains(err.Error(), expectedErr) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErr)
		}
	})

	t.Run("returns error if stream receiver returns error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		gpservice_config.ConnectToHub = func(conf *gpservice_config.Config) (idl.HubClient, error) {
			hubClient := mock_idl.NewMockHubClient(ctrl)
			hubClient.EXPECT().DispatchInstantTasks(gomock.Any(), gomock.Any()).Return(nil, nil)
			return hubClient, nil
		}
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		expectedErr := errors.New("mock stream error")
		ui.ParseStreamResponse = func(stream ui.StreamReceiver, ctrl *ui.StreamController) error {
			return expectedErr
		}
		defer func() {
			ui.ParseStreamResponse = ui.ParseStreamResponseFn
		}()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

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
		}

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		cmd := &cobra.Command{}
		err := cli.DoExecuteTasks(cmd, "sample_task1")
		if !errors.Is(err, expectedErr) {
			t.Fatalf("unexpected error: %v", err)
		}
	})
}

func TestDoCallExecuteTaskRPC(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("errors out if the server is not running", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		defer ctrl.Finish()
		gpservice_config.ConnectToHub = func(conf *gpservice_config.Config) (idl.HubClient, error) {
			hubClient := mock_idl.NewMockHubClient(ctrl)
			hubClient.EXPECT().DispatchInstantTasks(gomock.Any(), gomock.Any()).Return(nil, status.Errorf(codes.Unavailable, ""))
			return hubClient, nil
		}
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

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
		}

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		err := cli.DoCallExecuteTaskRPC("sample_task1", nil, nil)
		if !strings.Contains(err.Error(), "failed to call DispatchInstantTasks rpc: rpc error: code = Unavailable") {
			t.Fatalf("Expected error message to contain 'failed to call DispatchInstantTasks rpc: rpc error: code = Unavailable', got: %v", err)
		}
	})
}
