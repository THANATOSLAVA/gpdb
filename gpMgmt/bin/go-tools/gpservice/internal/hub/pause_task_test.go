package hub_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/constants"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/internal/hub"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/greenplum-db/gpdb/gpservice/testutils"
	"github.com/greenplum-db/gpdb/gpservice/testutils/exectest"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/testhelper"
)

func TestPauseTasks(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	//Create temp task environment config
	utils.GetServiceTasksEnvironmentConfigPath = func() string {
		return t.TempDir()
	}
	defer func() {
		utils.GetServiceTasksEnvironmentConfigPath = utils.GetServiceTasksEnvironmentConfigPathFn
	}()
	err := os.WriteFile(filepath.Join(utils.GetServiceTasksEnvironmentConfigPath(), constants.TaskEnvironmentConfigFileName), []byte(""), 0777)
	if err != nil {
		t.Fatal(err)
	}

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("errors out if task list is empty", func(t *testing.T) {
		_, err := hubServer.PauseTasks(context.Background(), &idl.PauseTasksRequest{})
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}

		expectedErrorMsg := "given task list is empty"
		if !strings.Contains(err.Error(), expectedErrorMsg) {
			t.Fatalf("got %v, expected %s", err, expectedErrorMsg)
		}
	})

	t.Run("returns correct status for not scheduled task", func(t *testing.T) {
		newTaskConfigOptions := []utils.Task{
			{
				Name:     "sample_task1",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
			{
				Name:     "sample_task2",
				PreHook:  "task1 Configuration",
				PostHook: "task1 Configuration",
				GpCmd:    "task1 Configuration",
				Schedule: "* * * * *",
			},
		}
		utils.LoadTaskConfigurationFile = func(serviceConfigFile string) ([]utils.Task, error) {
			return newTaskConfigOptions, nil
		}
		defer utils.ResetLoadTaskConfigurationFile()

		res, err := hubServer.PauseTasks(context.Background(), &idl.PauseTasksRequest{TaskList: []string{"sample_task1"}})
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		if res.TaskStatus[0].Status != utils.FAILURE {
			t.Fatalf("got %s, expected %s", res.TaskStatus[0].Status, utils.FAILURE)
		}
	})
}

func TestForcePauseTask(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))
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

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Successfully stops if there is no Scheduled command running", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			PostHook: "Some Command",
			GpCmd:    "task main command",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		err = hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

	})

	t.Run("Successfully force stop if there is Scheduled command running", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			PostHook: "Some Command",
			GpCmd:    "task main command",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// mock the task running
		utils.System.ExecCommand = func(name string, arg ...string) *exec.Cmd {
			dummyCmd := exectest.NewCommand(DummyWaitCommand)
			return dummyCmd("")
		}
		defer utils.ResetSystemFunctions()

		errChan := make(chan error, 1)
		doneChan := make(chan bool, 1)
		go func() {
			// TODO: handle error
			taskStatus := hub.TaskExecutionHistory{}
			err := hubServer.ExecuteCommand(hub.GpCmd, taskArg, &taskStatus, nil)
			if err != nil {
				errChan <- err
			}

			doneChan <- true
		}()

		err = hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		select {
		case err := <-errChan:
			if err != nil {
				t.Fatalf("unexpected error: %#v", err)
			}
		case <-time.After(240 * time.Second):
			t.Log("timeout happened ")
		case <-doneChan:
			t.Log("command finished")
		}

	})

	t.Run("Errors out if PreHook kill fails", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			GpCmd:    "task main command",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// mock the task running
		expectedErr := errors.New("mock kill failed")
		utils.System.FindProcess = func(pid int) (*os.Process, error) {
			return nil, expectedErr
		}
		(*taskArg.TaskCmdStatus)[0].PreHook.Status = utils.RUNNING
		(*taskArg.TaskCmdStatus)[0].PreHook.Pid = 1234

		dummyCmd := exectest.NewCommand(DummyCommand)
		utils.System.ExecCommand = func(name string, arg ...string) *exec.Cmd {
			return dummyCmd("")
		}
		defer utils.ResetSystemFunctions()

		taskStatus := &hub.TaskExecutionHistory{}
		err = hubServer.ExecuteCommand(hub.PreHook, taskArg, taskStatus, nil)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		err = hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %v, expected %v", err, expectedErr)
		}

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

	})

	t.Run("Errors out if GpCommand kill fails", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			PostHook: "Some Command",
			GpCmd:    "task main command",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// mock the task running
		expectedErr := errors.New("mock kill failed")
		utils.System.FindProcess = func(pid int) (*os.Process, error) {
			return nil, expectedErr
		}
		(*taskArg.TaskCmdStatus)[0].GpCmd.Status = utils.RUNNING
		(*taskArg.TaskCmdStatus)[0].GpCmd.Pid = 1234

		dummyCmd := exectest.NewCommand(DummyCommand)
		utils.System.ExecCommand = func(name string, arg ...string) *exec.Cmd {
			return dummyCmd("")
		}
		defer utils.ResetSystemFunctions()

		taskStatus := &hub.TaskExecutionHistory{}
		err = hubServer.ExecuteCommand(hub.GpCmd, taskArg, taskStatus, nil)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		err = hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %v, expected %v", err, expectedErr)
		}

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}
	})

	t.Run("Errors out if PostHook kill fails", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			PostHook: "Some Command",
			GpCmd:    "task main command",
			Schedule: "* 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// mock the task running
		expectedErr := errors.New("mock kill failed")
		utils.System.FindProcess = func(pid int) (*os.Process, error) {
			return nil, expectedErr
		}
		(*taskArg.TaskCmdStatus)[0].PostHook.Status = utils.RUNNING
		(*taskArg.TaskCmdStatus)[0].PostHook.Pid = 1234

		dummyCmd := exectest.NewCommand(DummyCommand)
		utils.System.ExecCommand = func(name string, arg ...string) *exec.Cmd {
			return dummyCmd("")
		}
		defer utils.ResetSystemFunctions()

		taskStatus := &hub.TaskExecutionHistory{}
		err = hubServer.ExecuteCommand(hub.PostHook, taskArg, taskStatus, nil)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		err = hubServer.InterruptedTaskPause(context.Background(), idl.PauseTaskMode_ForceMode, true, taskArg)
		if err == nil {
			t.Fatalf("got %v, expected no error", err)
		}
		if !errors.Is(err, expectedErr) {
			t.Fatalf("got %v, expected %v", err, expectedErr)
		}

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}
	})
}

func TestPauseTask(t *testing.T) {
	testhelper.SetupTestLogger()
	hubServer := hub.New(testutils.CreateDummyServiceConfig(t))

	_, cleanup := testutils.SetupMockGPDBBaseDir(t)
	defer cleanup()

	sm, err := program.NewStateManager("test", false)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	hubServer.SetTaskStateManager(sm)

	t.Run("Should gracefully stop the task", func(t *testing.T) {
		taskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "task Configuration",
			PostHook: "task Configuration",
			GpCmd:    "task Configuration",
			Schedule: "* 10 * * *",
		}

		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = taskConfigOptions
		taskArg.ScheduleState = utils.SCHEDULED
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		response, _ := hubServer.PauseTaskHandler(context.Background(), []string{"sample_task1"}, idl.PauseTaskMode_DefaultMode, true)
		if response[0].Status != utils.SUCCESS {
			t.Fatalf("got %s, expected %s", response[0].Status, utils.SUCCESS)
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}
	})

	t.Run("Should force stops the task", func(t *testing.T) {
		oldTaskConfigOptions := utils.Task{
			Name:     "sample_task1",
			PreHook:  "Some Command",
			GpCmd:    "task main command",
			Schedule: "40 10 * * *",
		}
		taskArg := hub.NewTaskDescriptor()
		taskArg.TaskConfigOptions = oldTaskConfigOptions
		taskArg.ScheduleState = utils.SCHEDULED
		err := hubServer.AddTaskToTaskRegistryList("sample_task1", taskArg)
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// Call the schedule function where the configuration parameters are updated
		err = hubServer.ScheduleTaskHandler(taskArg, utils.NA.String())
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}

		// mock the task running
		utils.System.ExecCommand = exectest.NewCommand(exectest.Success)
		defer utils.ResetSystemFunctions()

		response, _ := hubServer.PauseTaskHandler(context.Background(), []string{"sample_task1"}, idl.PauseTaskMode_ForceMode, true)
		if response[0].Status != utils.SUCCESS {
			t.Fatalf("got %s, expected %s", response[0].Status, utils.SUCCESS)
		}

		// Sleep since once pause signal is received, it takes some time to update the state.
		time.Sleep(4 * time.Second)

		// check task is listed in Scheduled tasks list
		task := hubServer.GetTaskFromTaskRegistryList("sample_task1")
		if task == nil || task.ScheduleState != utils.PAUSED {
			t.Fatalf("expected the task should be in Paused state")
		}

		err = hubServer.DeleteTaskFromTaskRegistryList("sample_task1")
		if err != nil {
			t.Fatalf("got %v, expected no error", err)
		}
	})

	t.Run("Should send correct status response for not scheduled task", func(t *testing.T) {
		response, _ := hubServer.PauseTaskHandler(context.Background(), []string{"paused_task"}, idl.PauseTaskMode_DefaultMode, true)
		if response[0].Status != utils.FAILURE {
			t.Fatalf("got %s, expected %s", response[0].Status, utils.FAILURE)
		}
	})

}

func DummyWaitCommand() {
	os.Stdout.WriteString("stdout")
	time.Sleep(360 * time.Millisecond)
	os.Stderr.WriteString("stderr")

	os.Exit(0)
}
