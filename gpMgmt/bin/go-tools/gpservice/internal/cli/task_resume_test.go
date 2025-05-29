package cli_test

import (
	"errors"
	"strings"
	"testing"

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

func TestDoCallResumeTasksRPC(t *testing.T) {

	t.Run("resume should be successful for the given resume list ", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ResumeTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ResumeTasksReply{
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

		err := cli.DoCallResumeTasksRPC(taskList, false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedStatusOutput := `service response is:
task1 : SUCCESS
task2 : SUCCESS
task3 : SUCCESS
`

		testutils.AssertLogMessage(t, logfile, expectedStatusOutput)

	})

	t.Run("resume should fail for the invalid resume task name list", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ResumeTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ResumeTasksReply{
			TaskStatus: []*idl.TaskStatusResult{
				{
					Name:     "task1",
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
				},
				{
					Name:     "task2",
					Status:   task_utils.FAILURE,
					ErrorMsg: "mocked resume rpc error message",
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

		expectedErrMsg := `failed to resume one or more task:
task1 : SUCCESS
task2 : FAILURE
        Error Message: mocked resume rpc error message
task3 : SUCCESS
`
		err := cli.DoCallResumeTasksRPC(taskList, false)
		if err == nil || !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})
}

func TestDoResumeTasks(t *testing.T) {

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

		err := cli.DoResumeTasks(nil, false, []string{"invalid_task"})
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

		err := cli.DoResumeTasks(nil, false, []string{"invalid_task"})
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErrMsg := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})

	t.Run("Should fail if resume rpc fails", func(t *testing.T) {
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

		expectedErr := errors.New("mocked resume rpc error message")
		cli.DoCallResumeTasksRPC = func(s []string, allTask bool) error {
			return expectedErr
		}

		err := cli.DoResumeTasks(nil, false, []string{"sample_task1"})
		if !errors.Is(err, expectedErr) {
			t.Fatalf("Expected error")
		}

	})

	t.Run("should be successful if resume is successful", func(t *testing.T) {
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

		cli.DoCallResumeTasksRPC = func(s []string, allTask bool) error {
			return nil
		}

		err := cli.DoResumeTasks(nil, false, []string{"sample_task1"})
		if err != nil {
			t.Fatalf("Expected error")
		}
	})

}
