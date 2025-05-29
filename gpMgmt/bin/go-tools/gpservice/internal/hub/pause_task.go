package hub

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"syscall"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// -------------------------------- PauseTasks RPC -----------------------------------------------------------//
// Pause the scheduled task
// Two modes of termination:
// 1. Default Pause: Waiting till current execution cycle completes.
// 2. Graceful Pause: Using SIGTERM to terminate the task
// 2. Force Pause : Immedeate termination withtout waiting for the execution cycle to finish using SIGKILL.
//
// RPC request :
// Below is the parameters received ,
// PauseMode     enum{default,graceful,force}
// TaskList      []string  // list of tasks
//
// RPC response:
// Status    []string // pause status of the requested task request
func (s *Server) PauseTasks(rpcCtx context.Context, in *idl.PauseTasksRequest) (*idl.PauseTasksReply, error) {
	gplog.Debug("PauseTasks method requested for tasks %v with %s", strings.Join(in.TaskList, ","), in.GetPauseMode().String())

	// If allTask is requested,then populate the task list accordingly by iterating through task registry
	if in.AllTasksIncluded {
		err := s.GetAllScheduledTasks(&in.TaskList)
		if err != nil {
			return nil, err
		}

		// If all task are already paused then return without any action
		if len(in.TaskList) == 0 {
			return &idl.PauseTasksReply{}, nil
		}
	}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}
	// if a task list is empty and contains an invalid task name,then bail out here itself
	err = task_utils.ValidateTaskList(in.TaskList, taskConfigFile)
	if err != nil {
		return &idl.PauseTasksReply{}, err
	}

	returnStatus, err := s.PauseTaskHandler(rpcCtx, in.TaskList, in.PauseMode, true)
	if err != nil {
		return &idl.PauseTasksReply{}, err
	}

	// persist the paused state for the tasks
	for _, taskName := range in.TaskList {
		err = s.taskStateManager.Put(taskName, s.taskRegistryList[taskName])
		if err != nil {
			return nil, err
		}
	}

	gplog.Info("Successfully executed pause method for tasks %v with %s", strings.Join(in.TaskList, ","), in.GetPauseMode().String())
	return &idl.PauseTasksReply{TaskStatus: returnStatus}, nil
}

func CancelLowerModes(pauseMode idl.PauseTaskMode, taskData *TaskDescriptor) error {
	switch pauseMode {
	case idl.PauseTaskMode_ForceMode:
		if taskData.pauseTaskCmdState.gracefulPause.isRunning {
			gplog.Debug("Cancelling the running graceful pause mode")
			taskData.pauseTaskCmdState.gracefulPause.runningContext.localCtxCancel()
		}
		fallthrough
	case idl.PauseTaskMode_GracefulMode:
		if taskData.pauseTaskCmdState.defaultWaitPause.isRunning {
			gplog.Debug("Cancelling the running default pause mode")
			taskData.pauseTaskCmdState.defaultWaitPause.runningContext.localCtxCancel()
		}
	case idl.PauseTaskMode_DefaultMode:
		// No Action since this has the lowest priority
	default:
		return fmt.Errorf("Invalid pause mode %s", pauseMode)
	}
	return nil
}

// For graceful and force pause modes, once the running pid's are terminated/killed
// then we'll wait for the running task to get paused before we return.
func (s *Server) InterruptedScheduledTaskCleanup(rpcCtx context.Context, pauseMode idl.PauseTaskMode, taskData *TaskDescriptor) error {
	s.taskMutexRWLock.RLock()

	// Pause the task.
	taskData, isTaskFound := s.taskRegistryList[taskData.TaskConfigOptions.Name]
	if isTaskFound && taskData.ScheduleState == task_utils.SCHEDULED {
		s.taskMutexRWLock.RUnlock()
		if !taskData.pauseTaskCmdState.defaultWaitPause.isRunning || taskData.pauseTaskCmdState.defaultWaitPause.runningContext.localCtx.Err() != nil {
			localCtx := taskData.pauseTaskCmdState.forcePause.runningContext.localCtx
			if pauseMode == idl.PauseTaskMode_GracefulMode {
				localCtx = taskData.pauseTaskCmdState.gracefulPause.runningContext.localCtx
			}
			err := waitTillTaskPause(pauseMode, taskData.TaskConfigOptions.Name, localCtx, rpcCtx, taskData.pauseTaskChan, taskData.pauseTaskDoneChan)
			if err != nil {
				return fmt.Errorf("failed to wait till task pause: %w", err)
			}
		} else {
			gplog.Error("Skipping since already a pause in progress for task %s", taskData.TaskConfigOptions.Name)
		}
	} else {
		s.taskMutexRWLock.RUnlock()
		gplog.Debug("gpservice task %s is already paused", taskData.TaskConfigOptions.Name)
	}

	return nil
}

func TerminateProcess(pid int, signal syscall.Signal) error {
	gplog.Debug("Killing pid %d with %s", pid, signal.String())

	if pid > 0 {
		// Find the process by PID
		proc, err := utils.System.FindProcess(pid)
		if err != nil {
			return fmt.Errorf("failed to find process: %w", err)
		}

		// Send the kill signal.Only Parent process is killed.
		// FIXME: Handle child process also.
		err = utils.System.Kill(-pid, signal)
		if err != nil {
			return fmt.Errorf("failed to interrupt process with %s for pid %d: %w", signal.String(), pid, err)
		}

		// Wait for the process to terminate
		state, err := proc.Wait()
		if err != nil {
			// If the process is already terminated then return success
			if errors.Is(err, syscall.ECHILD) {
				gplog.Info("Received %s for pid %d, skipping since the process is already killed", err, pid)
				return nil
			}
			return fmt.Errorf("failed to wait for process %d to terminate: %w", pid, err)
		}

		gplog.Debug("Process state after termination: %v\n", state)
	}

	return nil
}

func (s *Server) InterruptedTaskPause(rpcCtx context.Context, pauseMode idl.PauseTaskMode, isScheduleContext bool, taskData *TaskDescriptor) error {
	taskStatus := GetLatestStatusInstance(taskData)

	// Cancel the other pause mode context based on priority
	// force have the highest priority and will terminate any ongoing lower priority pause operations for this task
	err := CancelLowerModes(pauseMode, taskData)
	if err != nil {
		return err
	}

	signal := syscall.SIGKILL
	if pauseMode == idl.PauseTaskMode_GracefulMode {
		signal = syscall.SIGTERM
	}

	// Stop the pre-hook process using the PID
	if taskStatus.PreHook.Status == task_utils.RUNNING {
		err := TerminateProcess(taskStatus.PreHook.Pid, signal)
		if err != nil {
			return err
		}
	}

	// Stop the task main command process using the PID
	if taskStatus.GpCmd.Status == task_utils.RUNNING {
		err := TerminateProcess(taskStatus.GpCmd.Pid, signal)
		if err != nil {
			return err
		}
	}

	// Stop the post-hook process using the PID
	if taskStatus.PostHook.Status == task_utils.RUNNING {
		err := TerminateProcess(taskStatus.PostHook.Pid, signal)
		if err != nil {
			return err
		}
	}

	// For instant task delete happens in the same context
	if isScheduleContext {
		err := s.InterruptedScheduledTaskCleanup(rpcCtx, pauseMode, taskData)
		if err != nil {
			return err
		}
	}

	gplog.Debug("task was paused with interruption")
	return nil
}

// Wait for the task to get's paused. The amount of time to wait is based on the pause mode.
// For default pause mode the time taken is more than other modes. During the interval
// if the user cancels the pause operation than localcontext will be canceled.
// This local context is derived from the gRPC context.
func waitTillTaskPause(pauseMode idl.PauseTaskMode, taskName string, localCtx context.Context, rpcCtx context.Context, pauseChan, pauseDoneChan chan bool) error {
	gplog.Verbose("Waiting for task to pause...")
	for {
		select {
		case <-localCtx.Done():
			var cancellationReason string
			// Capture the error
			err := localCtx.Err()
			if errors.Is(err, context.Canceled) {
				// Check if the parent context was canceled
				if errors.Is(rpcCtx.Err(), context.Canceled) {
					cancellationReason = "pause operation interrupted by the client"
				} else {
					cancellationReason = "pause operation canceled by higher priority pause mode"
				}
			} else if errors.Is(err, context.DeadlineExceeded) {
				if errors.Is(rpcCtx.Err(), context.DeadlineExceeded) {
					cancellationReason = "pasue operation timedout by the client"
				} else {
					cancellationReason = "pause operation internal timeout happened"
				}
			}
			gplog.Debug("Pause context for task %s in %s failed: %s: %s", taskName, pauseMode.String(), cancellationReason, err)
			return fmt.Errorf("Pause context for task %s in %s failed: %s: %w", taskName, pauseMode.String(), cancellationReason, err)
		case pauseChan <- true:
			gplog.Debug("Pause signal sent successfully to the task %s in %s", taskName, pauseMode.String())
			<-pauseDoneChan // wait till the task has been paused
			return nil
		}
	}
}

func (s *Server) DefaultTaskPause(rpcCtx context.Context, pauseMode idl.PauseTaskMode, taskData *TaskDescriptor) error {
	gplog.Verbose("Waiting to pause until the running task completes")

	// Pause the task.
	err := waitTillTaskPause(pauseMode, taskData.TaskConfigOptions.Name, taskData.pauseTaskCmdState.defaultWaitPause.runningContext.localCtx, rpcCtx, taskData.pauseTaskChan, taskData.pauseTaskDoneChan)
	if err != nil {
		return fmt.Errorf("failed to wait till task pause: %w", err)
	}

	return nil
}

func InitPauseContext(rpcCtx context.Context, pauseTaskContext *PauseContext) {
	// Create a cancelable context derived from the gRPC method's context
	localCtx, localCancelCtx := context.WithCancel(rpcCtx)

	pauseTaskContext.isRunning = true
	pauseTaskContext.runningContext.localCtx = localCtx
	pauseTaskContext.runningContext.localCtxCancel = localCancelCtx
}

func CleanupPauseContext(pauseTaskContext *PauseContext) {
	pauseTaskContext.isRunning = false
	pauseTaskContext.runningContext.localCtx = nil
}

func doDefaultModePreValidationCheck(taskData *TaskDescriptor, pauseReturnStatus *idl.TaskStatusResult) bool {
	if taskData.pauseTaskCmdState.defaultWaitPause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot pause gpservice task '%s' in default mode because a pause operation in default mode is already in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	if taskData.pauseTaskCmdState.gracefulPause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot pause gpservice task '%s' in default mode because a graceful pause operation is currently in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	if taskData.pauseTaskCmdState.forcePause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot pause gpservice task '%s' in default mode because a force pause operation is currently in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	return true
}

func doGracefulModePreValidationCheck(taskData *TaskDescriptor, pauseReturnStatus *idl.TaskStatusResult) bool {
	if taskData.pauseTaskCmdState.gracefulPause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot pause gpservice task '%s' in graceful mode because a pause operation in graceful mode is already in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	if taskData.pauseTaskCmdState.forcePause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot pause gpservice task '%s' in graceful mode because a force pause operation is currently in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	return true
}

func doForceModePreValidationCheck(taskData *TaskDescriptor, pauseReturnStatus *idl.TaskStatusResult) bool {
	if taskData.pauseTaskCmdState.forcePause.isRunning {
		pauseReturnStatus.Status = task_utils.FAILURE
		pauseReturnStatus.ErrorMsg = fmt.Sprintf("Cannot forcefully pause gpservice task '%s' because a forceful pause operation is already in progress.", taskData.TaskConfigOptions.Name)
		return false
	}

	return true
}

func InitializeDefaultPauseRetStatus(taskList []string, value string) []*idl.TaskStatusResult {
	var taskStatus []*idl.TaskStatusResult
	for i := 0; i < len(taskList); i++ {
		status := idl.TaskStatusResult{Name: taskList[i], Status: value}
		taskStatus = append(taskStatus, &status)
	}
	return taskStatus
}

func doPreValidationCheck(mode idl.PauseTaskMode, taskData *TaskDescriptor, pauseReturnStatus *idl.TaskStatusResult) (bool, error) {
	switch mode {
	case idl.PauseTaskMode_DefaultMode:
		return doDefaultModePreValidationCheck(taskData, pauseReturnStatus), nil
	case idl.PauseTaskMode_GracefulMode:
		return doGracefulModePreValidationCheck(taskData, pauseReturnStatus), nil
	case idl.PauseTaskMode_ForceMode:
		return doForceModePreValidationCheck(taskData, pauseReturnStatus), nil
	}

	return false, fmt.Errorf("requested pause mode is not valid: %v", mode)
}

func (s *Server) PauseTaskHandler(rpcCtx context.Context, taskList []string, pauseMode idl.PauseTaskMode, isScheduleContext bool) ([]*idl.TaskStatusResult, error) {
	gplog.Debug("Pause request for task %v in %s", strings.Join(taskList, ","), pauseMode.String())

	// Pause all the task given in the task list
	pauseReturnStatus := InitializeDefaultPauseRetStatus(taskList, task_utils.FAILURE)
	for index, taskName := range taskList {
		pauseReturnStatus[index].Status = task_utils.SUCCESS

		// Identify the task manager list.Since both Scheduled task and instantly triggered task
		// consumes this function
		var taskData *TaskDescriptor
		var isTaskFound bool
		if isScheduleContext {
			taskData, isTaskFound = s.taskRegistryList[taskName]
		} else {
			taskData, isTaskFound = s.instantTaskRunList[taskName]
		}

		if !isTaskFound {
			pauseReturnStatus[index].Status = task_utils.FAILURE
			pauseReturnStatus[index].ErrorMsg = fmt.Sprintf("gpservice task '%s' not scheduled", taskName)
			continue
		}

		if taskData.ScheduleState == task_utils.PAUSED {
			pauseReturnStatus[index].Status = task_utils.FAILURE
			pauseReturnStatus[index].ErrorMsg = fmt.Sprintf("gpservice task '%s' is already paused", taskName)
			continue
		}

		// Handle concurrent calls to any pause mode when an active context for that mode exists
		isValidationSuccess, err := doPreValidationCheck(pauseMode, taskData, pauseReturnStatus[index])
		if err != nil {
			return nil, err
		}
		if !isValidationSuccess {
			continue
		}

		switch pauseMode {
		case idl.PauseTaskMode_DefaultMode:
			if isScheduleContext {
				InitPauseContext(rpcCtx, &taskData.pauseTaskCmdState.defaultWaitPause)
				err := s.DefaultTaskPause(rpcCtx, pauseMode, taskData)
				if err != nil {
					CleanupPauseContext(&taskData.pauseTaskCmdState.defaultWaitPause)
					pauseReturnStatus[index].Status = task_utils.FAILURE
					pauseReturnStatus[index].ErrorMsg = fmt.Sprintf("gpservice task '%s' failed to pause for the default pause mode with error: %s", taskName, err)
					continue
				}
				CleanupPauseContext(&taskData.pauseTaskCmdState.defaultWaitPause)
			}
		case idl.PauseTaskMode_GracefulMode:
			InitPauseContext(rpcCtx, &taskData.pauseTaskCmdState.gracefulPause)
			err := s.InterruptedTaskPause(rpcCtx, pauseMode, isScheduleContext, taskData)
			if err != nil {
				CleanupPauseContext(&taskData.pauseTaskCmdState.gracefulPause)
				pauseReturnStatus[index].Status = task_utils.FAILURE
				pauseReturnStatus[index].ErrorMsg = fmt.Sprintf("gpservice task '%s' failed to pause for the graceful pause mode with error: %s", taskName, err)
				continue
			}
			CleanupPauseContext(&taskData.pauseTaskCmdState.gracefulPause)
		case idl.PauseTaskMode_ForceMode:
			InitPauseContext(rpcCtx, &taskData.pauseTaskCmdState.forcePause)
			err := s.InterruptedTaskPause(rpcCtx, pauseMode, isScheduleContext, taskData)
			if err != nil {
				CleanupPauseContext(&taskData.pauseTaskCmdState.forcePause)
				pauseReturnStatus[index].Status = task_utils.FAILURE
				pauseReturnStatus[index].ErrorMsg = fmt.Sprintf("gpservice task '%s' failed to pause for the forceful pause mode with error: %s", taskName, err)
				continue
			}
			CleanupPauseContext(&taskData.pauseTaskCmdState.forcePause)
		default:
			return nil, fmt.Errorf("requested pause mode is not valid: %v", pauseMode)
		}
	}

	gplog.Verbose("gpservice tasks %v paused successfully for %s", strings.Join(taskList, ","), pauseMode.String())
	return pauseReturnStatus, nil
}

func (s *Server) GetAllScheduledTasks(grpcTaskList *[]string) error {
	taskList := []string{}
	s.taskMutexRWLock.RLock()
	for _, task := range s.taskRegistryList {
		if task.ScheduleState == task_utils.SCHEDULED {
			taskList = append(taskList, task.TaskConfigOptions.Name)
		}
	}
	s.taskMutexRWLock.RUnlock()

	*grpcTaskList = make([]string, len(taskList))
	copy(*grpcTaskList, taskList)
	return nil
}
