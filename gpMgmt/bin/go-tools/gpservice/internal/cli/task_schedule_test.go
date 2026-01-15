package cli_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	integrationTestUtils "github.com/greenplum-db/gpdb/gpservice/test/integration/testutils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDoCallScheduleRPC(t *testing.T) {

	t.Run("schedule tasks returns successful result for add and update task action", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ScheduleTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ScheduleTasksReply{
			ReturnStatus: map[string]*idl.ScheduleReturnStatus{
				task_utils.ADD.String(): {
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
					},
				},
				task_utils.UPDATE.String(): {
					Status:   "Success",
					ErrorMsg: "",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status: task_utils.SUCCESS,
						},
						{
							Status: task_utils.SUCCESS,
						},
						{
							Status: task_utils.SUCCESS,
						},
					},
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		req := make(map[string]*idl.TasksNameList)
		req[task_utils.ADD.String()] = &idl.TasksNameList{
			TaskList: []string{"task1", "task2", "task3"},
		}
		req[task_utils.UPDATE.String()] = &idl.TasksNameList{
			TaskList: []string{"task1", "task2", "task3"},
		}
		err := cli.DoCallScheduleRPC(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedAddOutput := `Task ADD is successful with below status
task1 : SUCCESS
task2 : SUCCESS
task3 : SUCCESS`

		expectedUpdateOutput := `Task UPDATE is successful with below status
task1 : SUCCESS
task2 : SUCCESS
task3 : SUCCESS
`
		testutils.AssertLogMessage(t, logfile, expectedAddOutput)
		testutils.AssertLogMessage(t, logfile, expectedUpdateOutput)
	})

	t.Run("schedule tasks returns failed result for add operation and success result for update operation", func(t *testing.T) {
		testhelper.SetupTestLogger()

		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ScheduleTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ScheduleTasksReply{
			ReturnStatus: map[string]*idl.ScheduleReturnStatus{
				task_utils.ADD.String(): {
					Status:   task_utils.FAILURE,
					ErrorMsg: "mock error for schedule add failure",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status:   task_utils.FAILURE,
							ErrorMsg: "mock",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.FAILURE,
							ErrorMsg: "mock",
						},
					},
				},
				task_utils.UPDATE.String(): {
					Status:   "Success",
					ErrorMsg: "",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
					},
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		req := make(map[string]*idl.TasksNameList)
		req[task_utils.ADD.String()] = &idl.TasksNameList{
			TaskList: []string{"task1", "task2", "task3"},
		}
		req[task_utils.UPDATE.String()] = &idl.TasksNameList{
			TaskList: []string{"task1", "task2", "task3"},
		}
		err := cli.DoCallScheduleRPC(req)
		if err == nil {
			t.Fatalf("unexpected error: %v", err)
		}

		expectedAddErrMsg1 := `Task ADD failed with error:mock error for schedule add failure
task1 : FAILURE - mock
task2 : SUCCESS
task3 : FAILURE - mock`

		expectedUpdateErrMsg2 := `Task UPDATE is successful with below status
task1 : SUCCESS
task2 : SUCCESS
task3 : SUCCESS
`
		if !strings.Contains(err.Error(), expectedAddErrMsg1) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedAddErrMsg1, err.Error())
		}

		if !strings.Contains(err.Error(), expectedUpdateErrMsg2) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedUpdateErrMsg2, err.Error())
		}
	})
}

func TestScheduleCommand(t *testing.T) {

	t.Run("Successfully configures the gpservice tasks with pause all flag", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()

		config := testutils.CreateDummyServiceConfig(t)

		_, cleanup := testutils.SetupMockGPDBBaseDir(t)
		defer cleanup()

		envConfigFile, err := task_utils.GetServiceTaskEnvFile()
		if err != nil {
			t.Fatalf("Failed to get env config file: %v", err)
		}

		err = os.WriteFile(envConfigFile, []byte(""), 0777)
		if err != nil {
			t.Fatal(err)
		}

		config.HubPort = testutils.GetPort(t)
		resetConf := cli.SetConf(config)
		defer resetConf()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		resetStdin := testutils.MockStdin(t, "y\n")
		defer resetStdin()

		fd, _ := integrationTestUtils.CreateTmpTaskFile("user-task-configuration-*.yaml")
		defer func() {
			err := integrationTestUtils.DeleteTmpTaskFile(fd)
			if err != nil {
				t.Fatalf("error removing temp file:%v", err)
			}
		}()

		utils.System.WriteFile = func(name string, data []byte, perm fs.FileMode) error {
			return nil
		}
		defer utils.ResetSystemFunctions()

		validConfig := []byte(`- name: sample_task1
  pre_hook: echo "Running PreHook"
  cmd:  echo "Running Greenplum Command"
  post_hook: echo "Running PostHook"
  schedule: "* * * * *"`)
		err = integrationTestUtils.OverWriteTaskConfigFileContent(fd, validConfig)
		if err != nil {
			t.Errorf("\nExpected no error Got: %#v", err)
		}

		args := []string{"--config-file", fd.Name(), "--pause-all"}
		_, err = testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Running initial configuration setup`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Successfully saved service configuration file`)
		testutils.AssertLogMessage(t, logfile, `\[INFO\]:-All the configured tasks are paused on request`)
	})
}

func TestScheduleTasksCmd(t *testing.T) {

	t.Run("errors out if delete all is called without any scheduled task", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.OSExit = func(code int) {}
		utils.System.FileExistsAndIsReadable = func(filename string) bool {
			return false
		}
		defer utils.ResetSystemFunctions()

		expectedErrMsg := "delete-all flag can only be used if tasks have already been scheduled. Please run 'gpservice task schedule --config-file /path/to/task.yaml' to schedule tasks"
		args := []string{"--delete-all"}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})

	t.Run("errors out if an invalid task is given for the pause flag", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.OSExit = func(code int) {}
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

		tmpFile, err := os.CreateTemp("", "task.yaml")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		expectedErrMsg := "pause list must contain valid task names from the provided task configuration file but failed with error: " +
			"could not find a scheduled task with name 'invalid_task1'"
		args := []string{"--config-file", tmpFile.Name(), "--pause", "invalid_task1"}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})

	t.Run("Successfully return without any action if given same configuration content for an update", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		flag := true
		configTaskOptions := []task_utils.Task{
			{
				Name:             "sample_task1",
				PreHook:          "task1 Configuration",
				PostHook:         "task1 Configuration",
				GpCmd:            "task1 Configuration",
				Schedule:         "* * * * *",
				LogCommandOutput: &flag,
				LogCommandError:  &flag,
			},
			{
				Name:             "sample_task2",
				PreHook:          "task2 Configuration",
				PostHook:         "task2 Configuration",
				GpCmd:            "task2 Configuration",
				Schedule:         "* * * * *",
				LogCommandOutput: &flag,
				LogCommandError:  &flag,
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		tmpFile, err := os.CreateTemp("", "task.yaml")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		expectedErrMsg := "No changes were identified in the new task configuration file"
		args := []string{"--config-file", tmpFile.Name()}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})

	t.Run("Errors out if delete-all is called when a scheduled task is present", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.GetTaskStatusReply{
			TaskStatus: map[string]*idl.StatusHistory{
				"sample_task1": &idl.StatusHistory{
					RunInstanceList: []*idl.TaskExecutionStatus{
						{
							Name:                   "sample_task1",
							ScheduleState:          "Paused",
							CurrentExecutionStatus: "NA",
							StartTime:              "NA",
							EndTime:                "NA",
							PreHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							PostHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							GpCmdStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
						},
					},
				},
				"sample_task2": &idl.StatusHistory{
					RunInstanceList: []*idl.TaskExecutionStatus{
						{
							Name:                   "sample_task2",
							ScheduleState:          "Scheduled",
							CurrentExecutionStatus: "Not Started",
							StartTime:              "NA",
							EndTime:                "NA",
							PreHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							PostHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							GpCmdStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
						},
					},
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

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

		utils.System.OSExit = func(code int) {}
		defer utils.ResetSystemFunctions()

		expectedErrMsg := `\[ERROR\]:-cannot delete scheduled tasks \"sample_task2\" because they are not paused. Please run the pause command and then re-run this command`
		args := []string{"--delete-all"}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})

	t.Run("Successfully clean the task configuration if given an empty configuration as part of reconfiguration", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		utils.System.Remove = func(path string) error {
			return nil
		}
		defer utils.ResetSystemFunctions()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.GetTaskStatusReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		configTaskOptions := []task_utils.Task{}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		tmpFile, err := os.CreateTemp("", "task.yaml")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		resetStdin := testutils.MockStdin(t, "y\n")
		defer resetStdin()

		expectedErrMsg := `Successfully cleaned up the task configuration`
		args := []string{"--config-file", tmpFile.Name()}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})

	t.Run("aborts the task configuration cleanup if user aborts the cleanup", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		utils.System.Remove = func(path string) error {
			return nil
		}
		defer utils.ResetSystemFunctions()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.GetTaskStatusReply{}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		configTaskOptions := []task_utils.Task{}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return configTaskOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		tmpFile, err := os.CreateTemp("", "task.yaml")
		if err != nil {
			t.Fatalf("Failed to create temp file: %v", err)
		}
		defer func() { _ = os.Remove(tmpFile.Name()) }()

		resetStdin := testutils.MockStdin(t, "n\n")
		defer resetStdin()

		expectedErrMsg := `User aborted the task cleanup operation`
		args := []string{"--config-file", tmpFile.Name()}
		testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), args...) // nolint

		testutils.AssertLogMessage(t, logfile, expectedErrMsg)
	})
}

func TestDoCallScheduleRPCHandler(t *testing.T) {
	t.Run("Successfully schedules the newly configured task and updates existing one", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().ScheduleTasks(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.ScheduleTasksReply{
			ReturnStatus: map[string]*idl.ScheduleReturnStatus{
				task_utils.ADD.String(): {
					Status:   task_utils.SUCCESS,
					ErrorMsg: "",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
						{
							Status:   task_utils.SUCCESS,
							ErrorMsg: "",
						},
					},
				},
				task_utils.UPDATE.String(): {
					Status:   "Success",
					ErrorMsg: "",
					TaskReturnStatus: []*idl.TaskStatusResult{
						{
							Status: task_utils.SUCCESS,
						},
					},
				},
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		newTaskReq := map[string][]string{
			"ADD":    {"sample_task1", "sample_task2"},
			"UPDATE": {"sample_task3"},
		}

		task_utils.FilterTasksForAddition = func(filter []string, list1 []string) []string {
			return []string{"sample_task1", "sample_task2"}
		}
		defer task_utils.ResetFilterTasksForAddition()

		task_utils.FilterTasksForUpdate = func(filter []string, list1 []string) []string {
			return []string{"sample_task3"}
		}
		defer task_utils.ResetFilterTasksForUpdateFn()

		err := cli.DoCallScheduleRPCHandler(newTaskReq, nil, nil, nil, false)
		if err != nil {
			t.Error("Expected error but got nil")
		}

		expectedAddMsg := `Task ADD is successful with below status
sample_task1 : SUCCESS
sample_task2 : SUCCESS`
		expectedUpdateMsg := `Task UPDATE is successful with below status
sample_task3 : SUCCESS
`
		testutils.AssertLogMessage(t, logfile, expectedAddMsg)
		testutils.AssertLogMessage(t, logfile, expectedUpdateMsg)
	})
}

func TestUpdateTasks(t *testing.T) {
	t.Run("Successfully saves the new task configuration", func(t *testing.T) {
		_, _, logfile := testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.GetTaskStatusReply{
			TaskStatus: map[string]*idl.StatusHistory{
				"sample_task1": &idl.StatusHistory{
					RunInstanceList: []*idl.TaskExecutionStatus{
						{
							Name:                   "sample_task1",
							ScheduleState:          "Paused",
							CurrentExecutionStatus: "NA",
							StartTime:              "NA",
							EndTime:                "NA",
							PreHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							PostHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							GpCmdStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
						},
					},
				},
				"sample_task2": &idl.StatusHistory{
					RunInstanceList: []*idl.TaskExecutionStatus{
						{
							Name:                   "sample_task2",
							ScheduleState:          "Scheduled",
							CurrentExecutionStatus: "Not Started",
							StartTime:              "NA",
							EndTime:                "NA",
							PreHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							PostHookStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
							GpCmdStatus: &idl.TaskCommandStatus{
								Status: "NA",
								Pid:    -1,
							},
						},
					},
				},
			},
		}, nil)

		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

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

		resetStdin := testutils.MockStdin(t, "y\n")
		defer resetStdin()

		utils.CopyToReadOnlyFile = func(filePath1 string, filePath2 string) error {
			return nil
		}
		defer utils.ResetCopyToReadOnlyFile()

		err := cli.UpdateTasks("/some/dummy_path", nil, false)
		if err != nil {
			t.Errorf("Expected no error but got %+v", err)
		}

		expectedMsg := `Successfully saved the new service configuration file`
		testutils.AssertLogMessage(t, logfile, expectedMsg)
	})
}

func TestValidateCommandArg(t *testing.T) {
	TestWithoutConfigFileArgCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "error's out if --pause option is given without configuration file using --config-file",
			cliParams: []string{
				"--pause", "task1",
			},
			expectedOut: []string{
				"--config-file option is required for --pause-all/--pause",
			},
		},
		{
			name: "error's out if --pause-all option is given without configuration file using --config-file",
			cliParams: []string{
				"--pause-all",
			},
			expectedOut: []string{
				"--config-file option is required for --pause-all/--pause",
			},
		},
		{
			name: "error's out if --pause-all and --pause option is given without configuration file using --config-file",
			cliParams: []string{
				"--pause-all", "--pause", "task1",
			},
			expectedOut: []string{
				"--config-file option is required for --pause-all/--pause",
			},
		},
		{
			name: "error's out if --pause option is given with --delete-all",
			cliParams: []string{
				"--delete-all", "--pause", "task1",
			},
			expectedOut: []string{
				"--delete-all cannot be used with --pause-all/--pause",
			},
		},
		{
			name: "error's out if --pause-all option is given with --delete-all",
			cliParams: []string{
				"--delete-all", "--pause-all",
			},
			expectedOut: []string{
				"--delete-all cannot be used with --pause-all/--pause",
			},
		},
		{
			name: "error's out if --pause-all and --pause option is given with --delete-all",
			cliParams: []string{
				"--delete-all", "--pause", "task1", "--pause-all",
			},
			expectedOut: []string{
				"--delete-all cannot be used with --pause-all/--pause",
			},
		},
	}
	for _, tc := range TestWithoutConfigFileArgCases {
		t.Run(tc.name, func(t *testing.T) {

			gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
				return true
			}

			utils.System.OSExit = func(code int) {}
			defer utils.ResetSystemFunctions()

			result, err := testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), tc.cliParams...) // nolint
			if err == nil {
				t.Errorf("expected error but got not error")
			}

			for _, item := range tc.expectedOut {
				if !strings.Contains(result, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result)
				}
			}
		})
	}

	TestWithConfigFileArgCases := []struct {
		name        string
		cliParams   []string
		expectedOut []string
	}{
		{
			name: "error's out if --delete-all is used with --config-file",
			cliParams: []string{
				"--delete-all", "--config-file", "/tmp/task.yaml",
			},
			expectedOut: []string{
				"--delete-all cannot be used together with --config-file",
			},
		},
		{
			name: "error's out if --pause-all and --pause option is given with configuration file using --config-file",
			cliParams: []string{
				"--config-file", "/tmp/task.yaml", "--pause-all", "--pause", "task1",
			},
			expectedOut: []string{
				"--pause-all and --pause both cannot be used together with --config-file option",
			},
		},
		{
			name: "error's out if user task config file is space",
			cliParams: []string{
				"--config-file", "    ",
			},
			expectedOut: []string{
				"--config-file path should be a valid path to task configuration file",
			},
		},
	}
	for _, tc := range TestWithConfigFileArgCases {
		t.Run(tc.name, func(t *testing.T) {

			gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
				return true
			}

			utils.System.OSExit = func(code int) {}
			defer utils.ResetSystemFunctions()

			result, err := testutils.ExecuteCobraCommand(t, cli.ScheduleTaskCmd(), tc.cliParams...) // nolint
			if err == nil {
				t.Errorf("expected error but got not error")
			}

			for _, item := range tc.expectedOut {
				if !strings.Contains(result, item) {
					t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, result)
				}
			}
		})
	}

}

func TestGetTaskWithActionMappingList(t *testing.T) {
	TestCase := []struct {
		name           string
		oldConfig      []task_utils.Task
		newConfig      []task_utils.Task
		expectedResult map[string]string
	}{
		{
			name: "Successfully returns the correct task action for all the types",
			oldConfig: []task_utils.Task{
				{
					Name: "sample_task1",
				},
				{
					Name: "sample_task2",
				},
				{
					Name: "sample_task3",
				},
			},
			newConfig: []task_utils.Task{
				{
					Name: "sample_task1",
				},
				{
					Name:     "sample_task3",
					Schedule: "* * * * *",
				},
				{
					Name: "sample_task4",
				},
			},
			expectedResult: map[string]string{
				"sample_task1": "NA",
				"sample_task2": "DELETE",
				"sample_task3": "UPDATE",
				"sample_task4": "ADD",
			},
		},
		{
			name: "Successfully returns that nothing has changed",
			oldConfig: []task_utils.Task{
				{
					Name: "sample_task1",
				},
				{
					Name: "sample_task2",
				},
				{
					Name: "sample_task3",
				},
			},
			newConfig: []task_utils.Task{
				{
					Name: "sample_task1",
				},
				{
					Name: "sample_task2",
				},
				{
					Name: "sample_task3",
				},
			},
			expectedResult: map[string]string{
				"sample_task1": "NA",
				"sample_task2": "NA",
				"sample_task3": "NA",
			},
		},
		{
			name: "Successfully returns all are deleted",
			oldConfig: []task_utils.Task{
				{
					Name: "sample_task1",
				},
				{
					Name: "sample_task2",
				},
				{
					Name: "sample_task3",
				},
			},
			newConfig: []task_utils.Task{},
			expectedResult: map[string]string{
				"sample_task1": "DELETE",
				"sample_task2": "DELETE",
				"sample_task3": "DELETE",
			},
		},
	}
	for _, tc := range TestCase {
		t.Run(tc.name, func(t *testing.T) {
			testhelper.SetupTestLogger()

			taskByAction, err := cli.GetTaskWithActionMappingList(tc.oldConfig, tc.newConfig)
			if err != nil {
				t.Errorf("Expected no error but got %+v", err)
			}

			if len(taskByAction) != len(tc.expectedResult) {
				t.Errorf("Expected %d tasks, got %d", len(tc.expectedResult), len(taskByAction))
			}
			for _, task := range taskByAction {
				if task.GetAction().String() != tc.expectedResult[task.GetTaskName()] {
					t.Errorf("Expected %s but got %s", tc.expectedResult[task.GetTaskName()], task.GetAction().String())
				}
			}
		})
	}
}
