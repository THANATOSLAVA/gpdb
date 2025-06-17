package hub_test

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/constants"

	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"

	"context"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestPushNotificationToScheduledTaskUpdate(t *testing.T) {
	_, _, testLogfile := testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Should be successful if no Scheduled task is running and update status message should be failed", func(t *testing.T) {
		dummyTaskList := []string{"sample_task1", "sample_task2", "sample_task3"}
		updateStatus, err := hubServer.PushNotificationToScheduledTaskUpdate(dummyTaskList)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Status should be in failed state, since nothing has updated
		for _, status := range updateStatus {
			if status.Status != task_utils.FAILURE {
				t.Fatalf("got %v, expected %v", status.Status, task_utils.FAILURE)
			}
		}

		testutils.AssertLogMessage(t, testLogfile, "No Scheduled task running, skipping the Scheduled task configuration update")
	})

	t.Run("Should error out if task validation fails", func(t *testing.T) {
		expectedErr := errors.New("mock error out for validation failure")
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", &hub.TaskDescriptor{})
		if err != nil {
			t.Fatalf("got no error but expected error %s", err)
		}

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return nil, expectedErr
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		_, err = hubServer.PushNotificationToScheduledTaskUpdate([]string{"sample_task1"})
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got no error but expected error %s", err)
		}

		expectedErrorMsgPrefix := "mock error out for validation failure"
		if !strings.Contains(err.Error(), expectedErrorMsgPrefix) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsgPrefix)
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got no error but expected error %s", err)
		}
	})

	t.Run("Should update the new configuration if task is running", func(t *testing.T) {
		oldTaskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}

		newTaskConfigOptions := []task_utils.Task{
			{
				Name:     "sample_task2",
				PreHook:  "New test Configuration",
				PostHook: "New test Configuration",
				GpCmd:    "New test Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task1",
				PreHook:  "New Updated Configuration",
				PostHook: "New Updated Configuration",
				GpCmd:    "New Updated Configuration",
				Schedule: "* * * * *",
			},
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions

		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, task_utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		updateStatus, err := hubServer.PushNotificationToScheduledTaskUpdate([]string{"sample_task1"})
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// status should be successful
		if updateStatus[0].Status != task_utils.SUCCESS {
			t.Fatalf("got %v, expected %v", updateStatus[0].Status, task_utils.SUCCESS)
		}

		//wait for till the timeout to check config is updated
		waitTimeout := 360 * time.Second
		currentTime := 0 * time.Second
		waitInterval := 500 * time.Millisecond
		ticker := time.NewTicker(waitInterval)
		defer func() {
			ticker.Stop()
		}()

		for ; currentTime < waitTimeout; <-ticker.C {
			//check if configuration is updated
			task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
			if task.TaskConfigOptions.PreHook == "New Updated Configuration" &&
				task.TaskConfigOptions.PostHook == "New Updated Configuration" &&
				task.TaskConfigOptions.GpCmd == "New Updated Configuration" &&
				task.TaskConfigOptions.Schedule == "* * * * *" {
				err := hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
				if err != nil {
					t.Fatalf("got %v, expected no error", err)
				}
				break
			}
			currentTime += waitInterval
		}

		// check task is listed in Scheduled tasks list in Paused state
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || (task.ScheduleState != task_utils.PAUSED) {
			t.Fatalf("expected the task should be in Paused state")
		}
	})
}

func TestScheduleTasks(t *testing.T) {
	_, _, testLogfile := testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("RPC should be successful if there is no Scheduled task", func(*testing.T) {
		newTaskConfigOptions := []task_utils.Task{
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
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFilePath string) ([]task_utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		updateRequest := map[string]*idl.TasksNameList{}
		updateRequest["UPDATE"] = &idl.TasksNameList{TaskList: []string{"sample_task1"}}
		result, err := hubServer.ScheduleTasks(context.Background(), &idl.ScheduleTasksRequest{ScheduleRequestArg: updateRequest})
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		updateRes, isFound := result.ReturnStatus["UPDATE"]
		if !isFound {
			t.Fatalf("didn't find the entry for update result")
		}

		if updateRes.Status != task_utils.SUCCESS {
			t.Fatalf("got %v, expected %v", updateRes.Status, task_utils.SUCCESS)
		}

		testutils.AssertLogMessage(t, testLogfile, "No Scheduled task running, skipping the Scheduled task configuration update")
	})

	t.Run("RPC status should be set to failed for a failed update", func(*testing.T) {
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", &hub.TaskDescriptor{})
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return nil, fmt.Errorf("mock error out for validation failure")
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		updateRequest := map[string]*idl.TasksNameList{}
		updateRequest["UPDATE"] = &idl.TasksNameList{TaskList: []string{"sample_task1"}}
		result, err := hubServer.ScheduleTasks(context.Background(), &idl.ScheduleTasksRequest{ScheduleRequestArg: updateRequest})
		if err != nil {
			t.Fatalf("got no error but got error %v", err)
		}
		updateRes, isFound := result.ReturnStatus["UPDATE"]
		if !isFound {
			t.Fatalf("didn't find the entry for update result")
		}

		if updateRes.Status != task_utils.FAILURE {
			t.Fatalf("got %v, expected %v", updateRes.Status, task_utils.FAILURE)
		}
	})
}

func TestNextScheduledTime(t *testing.T) {
	testhelper.SetupTestLogger()

	t.Run("Should error out for wrong schedule string", func(t *testing.T) {
		_, err := hub.NextScheduledTime("test1", "* * * * * * * *")
		if err == nil {
			t.Fatalf("got no error  but expected error")
		}

		expectedErrMsg := "error parsing task test1 schedule: expected exactly 5 fields, found 8: [* * * * * * * *]"
		if err.Error() != expectedErrMsg {
			t.Fatalf("got %v, expected %s", err, expectedErrMsg)
		}

	})

	t.Run("Schedule should give correct results", func(*testing.T) {
		nextScheduledTime, err := hub.NextScheduledTime("test1", "0 * * * *")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// get the duration from current time
		duration := time.Until(nextScheduledTime)
		if duration < 55 && duration > 61 {
			t.Fatalf("got %v, expected no error", err)
		}
	})
}

func TestResumeTasksHandler(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Resume should fail if any initial setup fails", func(t *testing.T) {

		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return nil, fmt.Errorf("mock error out for validation failure")
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		_, err := hubServer.ResumeTasksHandler([]string{"sample_task1"}, false)
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}

	})
}

func TestExecuteCommand(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	baseDir, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	err := os.WriteFile(filepath.Join(baseDir, constants.GPDBConfigDirName, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
	if err != nil {
		t.Fatal(err)
	}

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Should give a correct error on failure", func(t *testing.T) {
		utils.System.ExecCommand = exectest.NewCommand(exectest.Failure)
		defer utils.ResetSystemFunctions()

		taskArg := hub.NewTaskDescriptor()
		taskStatus := &hub.TaskExecutionHistory{}
		err := hubServer.ExecuteCommand(hub.PostHook, taskArg, taskStatus, nil)
		if err == nil {
			t.Fatalf("got no error but expected error")
		}

	})

	t.Run("Should give a correct pid on success", func(t *testing.T) {
		utils.System.ExecCommand = exectest.NewCommand(DummyCommand)
		defer utils.ResetSystemFunctions()

		taskArg := hub.NewTaskDescriptor()
		taskStatus := &hub.TaskExecutionHistory{}
		err := hubServer.ExecuteCommand(hub.PostHook, taskArg, taskStatus, nil)
		if err != nil {
			t.Fatalf("got no error but expected error")
		}
	})
}

func TestExecuteCommandHandler(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	baseDir, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	err := os.WriteFile(filepath.Join(baseDir, constants.GPDBConfigDirName, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
	if err != nil {
		t.Fatal(err)
	}

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Correct task state should be set on success", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		// mock the exec
		utils.System.ExecCommand = exectest.NewCommand(exectest.Success)
		defer utils.ResetSystemFunctions()

		err := hubServer.ExecuteCommandHandler(hub.PreHook, taskArg, nil)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		if (*taskArg.TaskCmdStatus)[0].PreHook.Status != task_utils.SUCCEEDED {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].PostHook.Status)
		}
	})

	t.Run("Correct task state should be set on failure ", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		// mock the exec
		utils.System.ExecCommand = exectest.NewCommand(exectest.Failure)
		defer utils.ResetSystemFunctions()

		err := hubServer.ExecuteCommandHandler(hub.PreHook, taskArg, nil)
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}

		if (*taskArg.TaskCmdStatus)[0].PreHook.Status != task_utils.FAILED {
			t.Fatalf("got %v, expected no error", err)
		}
	})
}

func TestExecuteTask(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	baseDir, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	err := os.WriteFile(filepath.Join(baseDir, constants.GPDBConfigDirName, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
	if err != nil {
		t.Fatal(err)
	}

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Given Prehook the command should be executed", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		// mock the exec
		utils.System.ExecCommand = exectest.NewCommand(exectest.Success)
		defer utils.ResetSystemFunctions()

		err := hubServer.ExecuteTask(taskArg, nil)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		if (*taskArg.TaskCmdStatus)[0].PreHook.Status != task_utils.SUCCEEDED {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].PreHook.Status)
		}
		if (*taskArg.TaskCmdStatus)[0].GpCmd.Status != task_utils.SUCCEEDED {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].GpCmd.Status)
		}
		if (*taskArg.TaskCmdStatus)[0].PostHook.Status != task_utils.SUCCEEDED {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].PostHook.Status)
		}
	})

	t.Run("Gpcommand should not be executed if Prehook fails", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		// mock the exec
		utils.System.ExecCommand = exectest.NewCommand(exectest.Failure)
		defer utils.ResetSystemFunctions()

		err := hubServer.ExecuteTask(taskArg, nil)
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}
		if (*taskArg.TaskCmdStatus)[0].PreHook.Status != task_utils.FAILED {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].PreHook.Status)
		}
		if (*taskArg.TaskCmdStatus)[0].GpCmd.Status != task_utils.NA {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].GpCmd.Status)
		}
		if (*taskArg.TaskCmdStatus)[0].PostHook.Status != task_utils.NA {
			t.Fatalf("got %v, expected success", (*taskArg.TaskCmdStatus)[0].PostHook.Status)
		}
	})
}

func TestInitializeAndStartTask(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	baseDir, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	err := os.WriteFile(filepath.Join(baseDir, constants.GPDBConfigDirName, constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
	if err != nil {
		t.Fatal(err)
	}

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Should error out if schedule fails", func(t *testing.T) {
		// mock or send invalid schedule
		expectedErr := errors.New("mock to fail parsing the schedule string")
		hub.NextScheduledTime = func(taskName string, schedule string) (time.Time, error) {
			return time.Time{}, expectedErr
		}
		defer func() { hub.NextScheduledTime = hub.NextScheduledTimeFn }()

		newTaskConfigOptions := []task_utils.Task{
			{
				Name:     "sample_task2",
				PreHook:  "New test Configuration",
				PostHook: "New test Configuration",
				GpCmd:    "New test Configuration",
				Schedule: "* * * * * * * * * * * *",
			},
			{
				Name:     "sample_task1",
				PreHook:  "New Updated Configuration",
				PostHook: "New Updated Configuration",
				GpCmd:    "New Updated Configuration",
				Schedule: " * * * * * * * * * * *",
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		status := idl.TaskStatusResult{}
		err := hubServer.InitializeAndStartTask(&status, "sample_task1", nil, false)
		if err == nil {
			t.Fatalf("expected err but no error")
		}
		if !errors.Is(err, expectedErr) {
			t.Fatalf("expected %s but  got error %s ", expectedErr, err)
		}

		if status.Status != task_utils.FAILURE {
			t.Fatalf("expected status FAILURE but got %v", status.Status)
		}
	})

	t.Run("Should be added to Scheduled task list if schedule is successful", func(t *testing.T) {
		newTaskConfigOptions := []task_utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "echo \"New Updated Configuration\"",
				PostHook: "New Updated Configuration",
				GpCmd:    "New Updated Configuration",
				Schedule: " 40 * * * * ",
			},
		}
		task_utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]task_utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer task_utils.ResetLoadTaskConfigurationFile()

		status := idl.TaskStatusResult{}
		err := hubServer.InitializeAndStartTask(&status, "sample_task1", nil, false)
		if err != nil {
			t.Fatalf("expected no err but got error %s", err)
		}

		if status.Status != task_utils.SUCCESS {
			t.Fatalf("expected status SUCCESS but got %v", status.Status)
		}

		taskArg := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if taskArg == nil {
			t.Fatalf("expected taskArg but got nil")
		}

		_, err = hubServer.PauseTaskHandler(context.Background(), []string{"sample_task1"}, idl.PauseTaskMode_ForceMode, true)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		testutils.MustWaitForCondition(t, func() bool {
			taskArg := hubServer.GetTaskFromTaskRegistryList("sample_task1")
			if taskArg == nil {
				t.Fatalf("expected taskArg but got nil")
			}
			return taskArg.ScheduleState == task_utils.PAUSED
		}, 500*time.Millisecond, 10*time.Second)
	})

}

func TestGetNextScheduledTaskDuration(t *testing.T) {
	_, _, logfile := testhelper.SetupTestLogger()

	// Store original timezone to restore it later
	originalTZ := os.Getenv("TZ")
	// Set a specific timezone for this test
	os.Setenv("TZ", "Asia/Kolkata")
	defer func() {
		os.Setenv("TZ", originalTZ)
	}()

	t.Run("honors a future nextScheduledTime in local timezone", func(t *testing.T) {
		taskArgs := hub.NewTaskDescriptor()
		taskArgs.TaskConfigOptions.Name = "future_task"
		taskArgs.TaskConfigOptions.Schedule = "*/5 * * * *"

		// Define a future time in the local timezone (Asia/Kolkata)
		futureTime := time.Now().Add(2 * time.Minute)
		nextScheduledTime := futureTime.Format(hub.SCHEDULE_TIME_FORMAT)

		duration, err := hub.GetNextScheduledTaskDuration(taskArgs, nextScheduledTime)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// The duration should be approximately 2 minutes, check for a reasonable range to avoid flaky tests.
		if duration < (2*time.Minute-5*time.Second) || duration > (2*time.Minute+5*time.Second) {
			t.Errorf("expected duration to be around 2 minutes, but got %v", duration)
		}

		// Verify log messages for honoring existing future schedule
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Found existing schedule: .*`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Parsed time of next schedule: .*`)
	})

	t.Run("reschedules a past-due nextScheduledTime in local timezone", func(t *testing.T) {
		taskArgs := hub.NewTaskDescriptor()
		taskArgs.TaskConfigOptions.Name = "past_task"
		taskArgs.TaskConfigOptions.Schedule = "*/5 * * * *"

		// Define a past time in the local timezone (Asia/Kolkata)
		pastTime := time.Now().Add(-2 * time.Minute)
		nextScheduledTime := pastTime.Format(hub.SCHEDULE_TIME_FORMAT)

		duration, err := hub.GetNextScheduledTaskDuration(taskArgs, nextScheduledTime)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// The duration should be > 0, indicating the new schedule is setup for the task's nextScheduledTime was in past.
		if duration <= 0 {
			t.Errorf("expected duration to be > 0 for a past schedule, but got %v", duration)
		}

		// Check that the task's next scheduled time was updated
		updatedSchedule := hub.GetLatestStatusInstance(taskArgs).ScheduledTime
		if updatedSchedule == nextScheduledTime {
			t.Errorf("expected next scheduled time to be different from original schedule time '%s', but got '%s'", nextScheduledTime, updatedSchedule)
		}

		// Verify log messages for rescheduling past-due task
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Calculating next schedule: provided nextScheduledTime .* is acceptable: false`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Received schedule value \*/5 \* \* \* \* for task past_task`)
	})

	t.Run("reschedules a nextScheduledTime less than buffer window in local timezone", func(t *testing.T) {
		taskArgs := hub.NewTaskDescriptor()
		taskArgs.TaskConfigOptions.Name = "buffer_task"
		taskArgs.TaskConfigOptions.Schedule = "*/5 * * * *"

		// Define a buffer window time in the local timezone (Asia/Kolkata)
		bufferWindowTime := time.Now().Add(hub.RESCHEDULE_TIME_WINDOW_BUFFER - 10 * time.Second)
		nextScheduledTime := bufferWindowTime.Format(hub.SCHEDULE_TIME_FORMAT)

		duration, err := hub.GetNextScheduledTaskDuration(taskArgs, nextScheduledTime)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}

		// The duration should be > RESCHEDULE_TIME_WINDOW_BUFFER, indicating the new schedule is setup for the task's nextScheduledTime was within buffer window.
		// Check for a reasonable range to avoid flaky tests.
		if duration < (hub.RESCHEDULE_TIME_WINDOW_BUFFER - 10 * time.Second) {
			t.Errorf("expected duration to be > %v for a buffer window schedule, but got %v", hub.RESCHEDULE_TIME_WINDOW_BUFFER, duration)
		}

		// Check that the task's next scheduled time was updated
		updatedSchedule := hub.GetLatestStatusInstance(taskArgs).ScheduledTime
		if updatedSchedule == nextScheduledTime {
			t.Errorf("expected next scheduled time to be different from original schedule time '%s', but got '%s'", nextScheduledTime, updatedSchedule)
		}

		// Verify log messages for rescheduling within buffer window
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Calculating next schedule: provided nextScheduledTime .* is acceptable: false`)
		testutils.AssertLogMessage(t, logfile, `\[DEBUG\]:-Received schedule value \*/5 \* \* \* \* for task buffer_task`)
	})
}

func TestAddTaskToTaskRegistryList(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Should add the valid task", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil {
			t.Fatalf("got %v, expected nil", task)
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

	})

	t.Run("Should not add the invalid existing task", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		err = hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err == nil {
			t.Fatalf("got %v, expected error", err)
		}
	})

}

func TestGetTaskFromTaskRegistryList(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	t.Run("Should return nil for an invalid task", func(t *testing.T) {
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task != nil {
			t.Fatalf("got %v, expected nil", task)
		}
	})

	t.Run("Should return correct task descriptor for a valid task", func(t *testing.T) {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "task Configuration",
			PostHook: "task Configuration",
			GpCmd:    "task Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil {
			t.Fatalf("got %v, expected nil", task)
		}

		if !reflect.DeepEqual(task, taskArg) {
			t.Fatalf("got %v, expected %v  ", task, taskArg)
		}
	})
}

func TestDeleteTaskFromTaskRegistryList(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	// Setup function to initialize common variables and operations
	setupTest := func() {
		taskConfigOptions := task_utils.Task{
			Name:     "sample_task1",
			PreHook:  "old Configuration",
			PostHook: "old Configuration",
			GpCmd:    "old Configuration",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions

		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("Setup failed: %v", err)
		}

	}

	t.Run("Should delete the valid task", func(t *testing.T) {
		// Setup
		setupTest()

		err := hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("DeleteTaskFromTaskRegistryList failed: %v", err)
		}

		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task != nil && hubServer.GetLengthOfTaskRegistryList() == 0 {
			t.Fatalf("Expected task to be nil, got: %v", task)
		}
	})

	t.Run("Should not delete the invalid task", func(t *testing.T) {
		// Setup
		setupTest()

		// Test logic
		err := hubServer.DeleteTaskFromTaskRegistryList("invalid_task1")
		if err == nil {
			t.Fatalf("Expected error, but got nil")
		}

		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil && hubServer.GetLengthOfTaskRegistryList() == 1 {
			t.Fatalf("Expected task to exist, got nil")
		}
	})
}
