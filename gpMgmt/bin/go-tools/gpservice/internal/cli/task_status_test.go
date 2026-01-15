package cli_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/golang/mock/gomock"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/idl/mock_idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/cli"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestDoCallGetTaskStatusRPC(t *testing.T) {

	t.Run("should be successfull return the configuration", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		dummyData := []*idl.TaskExecutionStatus{
			{
				Name: "dummy task_execution_status",
			},
		}

		expectedStatusOutput := &idl.StatusHistory{
			RunInstanceList: dummyData,
		}

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(&idl.GetTaskStatusReply{
			TaskStatus: map[string]*idl.StatusHistory{
				"sample_task1": expectedStatusOutput,
			},
		}, nil)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		res, err := cli.DoCallGetTaskStatusRPC(false)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		if !reflect.DeepEqual(res.TaskStatus["sample_task1"], expectedStatusOutput) {
			t.Errorf("\nExpected string: %#v \nNot found in: %#v", expectedStatusOutput, res.TaskStatus["sample_task1"])
		}
	})

}

func TestDoStatusTasks(t *testing.T) {

	t.Run("should fail if task is not configured", func(t *testing.T) {
		testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return false
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoStatusTasks(nil, false)
		if err == nil {
			t.Fatalf("Expected error")
		}

		expectedErrMsg := "no tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks"
		if !strings.Contains(err.Error(), expectedErrMsg) {
			t.Fatalf("Got:%v, Want: %s", err, expectedErrMsg)
		}
	})

	t.Run("status should give the right error when status rpc fails", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		expectedErr := errors.New("mock service failure")

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, expectedErr)
		gpservice_config.SetConnectToHub(client)
		defer gpservice_config.ResetConnectToHub()

		testhelper.SetupTestLogger()
		gpservice_config.IsGPServiceRunning = func(*gpservice_config.Config) bool {
			return true
		}

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		err := cli.DoStatusTasks(nil, false)
		if !errors.Is(err, expectedErr) {
			t.Fatalf("Expected error")
		}

		expectedErrPrefix := "mock service failure"
		if !strings.HasPrefix(err.Error(), expectedErrPrefix) {
			t.Fatalf("got %#v, want %#v", err, expectedErr)
		}
	})
}

func TestFormatAndPrintDetailedStatus(t *testing.T) {

	t.Run("should display the task status with all columns aligned for a smaller task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample_task1": {
				cli.GetNewDefaultTaskStats("sample_task1", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task1", "* * * * *"),
			},
			"sample_task2": {
				cli.GetNewDefaultTaskStats("sample_task2", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task2", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3": {
				cli.GetNewDefaultTaskStats("sample_task3", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task3", "* * * * *"),
			},
			"sample_task4": {
				cli.GetNewDefaultTaskStats("sample_task4", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task4", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()
		order := []string{"sample_task1", "sample_task2", "sample_task3", "sample_task4"}
		err := cli.FormatAndPrintDetailedStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name         Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample_task1      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                      NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task2      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                      NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task3      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                      NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task4      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                      NA                      NA                       NA                NA                NA                   NA                   NA                NA",
		}
		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("should display the task status with all columns aligned for a larger task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample_task1_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task1_with_long_task_name_string_of_more_characters", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task1_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"sample_task2_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task2_with_long_task_name_string_of_more_characters", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task2_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"sample_task4_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task4_with_long_task_name_string_of_more_characters", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task4_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		order := []string{"sample_task1_with_long_task_name_string_of_more_characters", "sample_task2_with_long_task_name_string_of_more_characters",
			"sample_task3_with_long_task_name_string_of_more_characters", "sample_task4_with_long_task_name_string_of_more_characters"}
		err := cli.FormatAndPrintDetailedStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name                                                   Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample_task1_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task2_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task3_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task4_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
		}

		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("should display the task status with all columns aligned for a mixed length task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample": {
				cli.GetNewDefaultTaskStats("sample", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample", "* * * * *"),
			},
			"sample_task2": {
				cli.GetNewDefaultTaskStats("sample_task2", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task2_", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"task": {
				cli.GetNewDefaultTaskStats("task", "* * * * *"),
				cli.GetNewDefaultTaskStats("task", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		order := []string{"sample", "sample_task2", "sample_task3_with_long_task_name_string_of_more_characters", "task"}
		err := cli.FormatAndPrintDetailedStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name                                                   Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample                                                      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task2                                                * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task3_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"task                                                        * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"                                                                                                NA                      NA                       NA                NA                NA                   NA                   NA                NA",
		}

		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})
}

func TestFormatAndPrintCurrentStatus(t *testing.T) {

	t.Run("should display the task status with all columns aligned for a smaller task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample_task1": {
				cli.GetNewDefaultTaskStats("sample_task1", "* * * * *"),
			},
			"sample_task2": {
				cli.GetNewDefaultTaskStats("sample_task2", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3": {
				cli.GetNewDefaultTaskStats("sample_task3", "* * * * *"),
			},
			"sample_task4": {
				cli.GetNewDefaultTaskStats("sample_task4", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()
		order := []string{"sample_task1", "sample_task2", "sample_task3", "sample_task4"}
		err := cli.FormatAndPrintCurrentStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name         Schedule          Schedule_Status   Execution_Status  Last_Triggered_Time  Next_Scheduled_Time",
			"sample_task1      * * * * *         Paused            NA                NA                   NA",
			"sample_task2      * * * * *         Paused            NA                NA                   NA",
			"sample_task3      * * * * *         Paused            NA                NA                   NA",
			"sample_task4      * * * * *         Paused            NA                NA                   NA",
		}
		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("should display the task status with all columns aligned for a larger task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample_task1_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task1_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"sample_task2_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task2_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"sample_task4_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task4_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()
		order := []string{"sample_task1_with_long_task_name_string_of_more_characters", "sample_task2_with_long_task_name_string_of_more_characters",
			"sample_task3_with_long_task_name_string_of_more_characters", "sample_task4_with_long_task_name_string_of_more_characters"}
		err := cli.FormatAndPrintCurrentStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name                                                   Schedule          Schedule_Status   Execution_Status  Last_Triggered_Time  Next_Scheduled_Time",
			"sample_task1_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                NA                   NA",
			"sample_task2_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                NA                   NA",
			"sample_task3_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                NA                   NA",
			"sample_task4_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                NA                   NA",
		}

		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("should display the task status with all columns aligned for a mixed length task name", func(t *testing.T) {
		scheduleList := map[string][]*cli.TaskOutputStatus{
			"sample": {
				cli.GetNewDefaultTaskStats("sample", "* * * * *"),
			},
			"sample_task2": {
				cli.GetNewDefaultTaskStats("sample_task2", "* * * * *"),
			},
		}

		pauseList := map[string][]*cli.TaskOutputStatus{
			"sample_task3_with_long_task_name_string_of_more_characters": {
				cli.GetNewDefaultTaskStats("sample_task3_with_long_task_name_string_of_more_characters", "* * * * *"),
			},
			"task": {
				cli.GetNewDefaultTaskStats("task", "* * * * *"),
			},
		}

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()
		order := []string{"sample", "sample_task2", "sample_task3_with_long_task_name_string_of_more_characters", "task"}
		err := cli.FormatAndPrintCurrentStatus(order, scheduleList, pauseList)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name                                                   Schedule          Schedule_Status   Execution_Status  Last_Triggered_Time  Next_Scheduled_Time",
			"sample                                                      * * * * *         Paused            NA                NA                   NA",
			"sample_task2                                                * * * * *         Paused            NA                NA                   NA",
			"sample_task3_with_long_task_name_string_of_more_characters  * * * * *         Paused            NA                NA                   NA",
			"task                                                        * * * * *         Paused            NA                NA                   NA",
		}

		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})
}

func TestGetScheduledAndPausedStatusList(t *testing.T) {
	t.Run("Successfully returns the correct list wrt schedule state and gpservice state", func(t *testing.T) {
		for _, serviceState := range []string{cli.STOPPED, cli.RUNNING} {
			// Result
			result := &idl.GetTaskStatusReply{
				TaskStatus: map[string]*idl.StatusHistory{
					"sample_task1": {
						RunInstanceList: []*idl.TaskExecutionStatus{
							{
								Name:          "sample_task1",
								ScheduleState: "Paused",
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
					"sample_task2": {
						RunInstanceList: []*idl.TaskExecutionStatus{
							{
								Name:          "sample_task2",
								ScheduleState: "Scheduled",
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
			}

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

			res, res1, _, err := cli.GetScheduledAndPausedStatusList(serviceState, result, nil)
			if err != nil {
				t.Fatal(err)
			}

			if serviceState == cli.RUNNING {
				if res["sample_task2"] == nil {
					t.Error("Expected nil, but got non-nil for 'paused' status")
				}
				if res1["sample_task1"] == nil {
					t.Error("Expected nil, but got non-nil for 'paused' status")
				}
			} else {
				if res["sample_task2"] != nil {
					t.Error("Expected nil, but got non-nil for 'paused' status")
				}
				if res1["sample_task1"] == nil {
					t.Error("Expected nil, but got non-nil for 'paused' status")
				}
				if res1["sample_task2"] == nil {
					t.Error("Expected nil, but got non-nil for 'paused' status")
				}
			}
		}
	})
}

func TestServiceStatusTaskCmd(t *testing.T) {
	t.Run("Should return the correct detailed task status when gpservice is running", func(t *testing.T) {
		testhelper.SetupTestLogger()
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
				"sample_task1": {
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
				"sample_task2": {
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

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		args := []string{"--detail"}
		_, err := testutils.ExecuteCobraCommand(t, cli.StatusTaskCmd(), args...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name         Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample_task2      * * * * *         Scheduled         0:Not Started                                    NA                NA                                     NA                   NA                NA",
			"sample_task1      * * * * *         Paused            0:NA                                             NA                NA                                     NA                   NA                NA",
		}
		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("Should return paused state for all the task when gpservice is not running", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, status.Errorf(codes.Unavailable, ""))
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

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		args := []string{"--detail"}
		_, err := testutils.ExecuteCobraCommand(t, cli.StatusTaskCmd(), args...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := []string{"Task_Name         Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status",
			"sample_task1      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
			"sample_task2      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA",
		}
		for _, item := range expectedStdout {
			if !strings.Contains(stdout, item) {
				t.Errorf("\nExpected string: %#v \nNot found in: %#v", item, stdout)
			}
		}
	})

	t.Run("Should return detailed status for given task only", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, status.Errorf(codes.Unavailable, ""))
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

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		args := []string{"--name", "sample_task1", "--detail"}
		_, err := testutils.ExecuteCobraCommand(t, cli.StatusTaskCmd(), args...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := `Task_Name         Schedule          Schedule_Status   RunID:Execution_Status  Previous_Triggered_Time  Start_Time        End_Time          Next_Scheduled_Time  Pre-Hook_PID:Status  Cmd_PID:Status    Post-Hook_PID:Status
sample_task1      * * * * *         Paused            NA                      NA                       NA                NA                NA                   NA                   NA                NA
`
		if stdout != expectedStdout {
			t.Fatalf("got\n%s, want\n%s", stdout, expectedStdout)
		}
	})

	t.Run("Should return current status for given task only", func(t *testing.T) {
		testhelper.SetupTestLogger()
		resetConf := cli.SetConf(testutils.CreateDummyServiceConfig(t))
		defer resetConf()

		ctrl := gomock.NewController(t)
		defer ctrl.Finish()

		client := mock_idl.NewMockHubClient(ctrl)
		client.EXPECT().GetTaskStatus(
			gomock.Any(),
			gomock.Any(),
		).Return(nil, status.Errorf(codes.Unavailable, ""))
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

		buffer, writer, resetStdout := testutils.CaptureStdout(t)
		defer resetStdout()

		utils.System.FileExistsAndIsReadable = func(path string) bool {
			return true
		}
		defer utils.ResetSystemFunctions()

		args := []string{"--name", "sample_task1"}
		_, err := testutils.ExecuteCobraCommand(t, cli.StatusTaskCmd(), args...)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		_ = writer.Close()
		stdout := <-buffer

		expectedStdout := `Task_Name         Schedule          Schedule_Status   Execution_Status  Last_Triggered_Time  Next_Scheduled_Time
sample_task1      * * * * *         Paused            NA                NA                   NA
`
		if stdout != expectedStdout {
			t.Fatalf("got\n%s, want\n%s", stdout, expectedStdout)
		}
	})
}
