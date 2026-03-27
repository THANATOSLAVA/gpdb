package hub

import (
	"context"
	"errors"
	"fmt"
	"runtime/debug"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

type StreamArgs struct {
	hubStream *HubStream
	status    *idl.TaskStatusResult
	stream    idl.Hub_DispatchInstantTasksServer
	response  *idl.TaskExecutionStatus
	taskArg   *TaskDescriptor
}

// -------------------------------- DispatchInstantTasks RPC -----------------------------------------------------------//
// Instantly execute the given task and stream the response
func (s *Server) DispatchInstantTasks(in *idl.DispatchInstantTasksRequest, stream idl.Hub_DispatchInstantTasksServer) error {
	gplog.Debug("ExecuteTasks operation requested with arg %v", in.Task)

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// Validate the given list of tasks
	err = task_utils.ValidateTaskList([]string{in.Task}, taskConfigFile)
	if err != nil {
		return err
	}

	// Create a cancellable context
	localCtx, localCancel := context.WithCancel(stream.Context())
	defer localCancel()

	// Monitor the context
	s.HandleRPCContextCancellation(stream.Context(), localCtx, func() {
		// kill the running task since execute was interrupted
		returnStatus, err := s.PauseTaskHandler(stream.Context(), []string{in.Task}, idl.PauseTaskMode_ForceMode, false)
		if err != nil {
			gplog.Error("failed to pause the tasks: %v", err)
		}
		gplog.Debug("return status of execute task list pause is %+v", returnStatus)
	})

	err = s.RunTasks(in, stream)
	if err != nil {
		return err
	}

	return nil
}

func createTaskExecutionResponseTemplate(task string) *idl.TaskExecutionStatus {
	// output of the task status
	var returnStatus *idl.TaskExecutionStatus

	// Construct a task configuration parameters
	taskArg := NewTaskDescriptor()
	taskStatus := GetLatestStatusInstance(taskArg)

	//Construct the return status
	returnStatus = &idl.TaskExecutionStatus{
		Name:                   task,
		CurrentExecutionStatus: task_utils.NOT_STARTED.String(),
		PreHookStatus: &idl.TaskCommandStatus{
			Status: taskStatus.PreHook.Status.String(),
			Pid:    int32(taskStatus.PreHook.Pid),
		},
		GpCmdStatus: &idl.TaskCommandStatus{
			Status: taskStatus.GpCmd.Status.String(),
			Pid:    int32(taskStatus.GpCmd.Pid),
		},
		PostHookStatus: &idl.TaskCommandStatus{
			Status: taskStatus.PostHook.Status.String(),
			Pid:    int32(taskStatus.PostHook.Pid),
		},
	}

	return returnStatus
}

func sendStreamData(streamArgs *StreamArgs, taskArg *TaskDescriptor) {
	taskStatus := GetLatestStatusInstance(taskArg)
	if streamArgs == nil ||
		(streamArgs != nil &&
			(errors.Is(streamArgs.stream.Context().Err(), context.Canceled) ||
				errors.Is(streamArgs.stream.Context().Err(), context.DeadlineExceeded))) {
		return
	}

	// fill the response with pid for taskArg
	streamArgs.response.PreHookStatus.Status = taskStatus.PreHook.Status.String()
	streamArgs.response.GpCmdStatus.Status = taskStatus.GpCmd.Status.String()
	streamArgs.response.PostHookStatus.Status = taskStatus.PostHook.Status.String()
	streamArgs.response.CurrentExecutionStatus = streamArgs.status.Status
	streamArgs.response.PreHookStatus.Pid = int32(taskStatus.PreHook.Pid)
	streamArgs.response.GpCmdStatus.Pid = int32(taskStatus.GpCmd.Pid)
	streamArgs.response.PostHookStatus.Pid = int32(taskStatus.PostHook.Pid)

	// send the stream
	streamArgs.hubStream.StreamRunTaskResponse(streamArgs.status, streamArgs.response)
}

// Instantly Execute the given task
// One cases where the execution is not possible,
//  1. When already same task in-progress by previous instant execution
//
// TODO: Multiple task can be parallelized here.Currently instant task execution is serialized.
func (s *Server) RunTasks(in *idl.DispatchInstantTasksRequest, stream idl.Hub_DispatchInstantTasksServer) error {
	runTasksStatus := &idl.TaskStatusResult{Status: task_utils.NOT_STARTED.String()}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// Load the config file and get the task data
	taskFileConfigMap, err := task_utils.GetFilteredTaskConfigurationMapList(taskConfigFile, []string{in.Task})
	if err != nil || len(taskFileConfigMap) == 0 {
		return fmt.Errorf("error fetching task configuration: %w", err)
	}

	// create a stream handler required response template for streaming the intermittent results
	response := createTaskExecutionResponseTemplate(in.Task)
	hubStream := NewHubStream(stream)
	// Create a stream data
	streamArgInfo := StreamArgs{
		hubStream: &hubStream,
		stream:    stream,
		status:    runTasksStatus,
		response:  response,
	}

	// Construct a task configuration parameters
	taskArg := NewTaskDescriptor()

	// Handle interrupt
	err = stream.Context().Err()
	if errors.Is(err, context.Canceled) {
		gplog.Debug("Stream context canceled, skipping task %s instant execution", in.Task)
		return nil
	}

	// Check if any existing instant task is running, if yes then skip
	// Since each instant task is tracked by its name and to handle interrupt
	// this entry is used to abort the task.To support multiple instance of the same
	// task a separate mapping needs to be added.
	s.taskMutexRWLock.RLock()
	if _, ok := s.instantTaskRunList[in.Task]; ok {
		s.taskMutexRWLock.RUnlock()
		gplog.Info("Another instance of this task %s is running through the execute command", in.Task)
		runTasksStatus.Status = task_utils.FAILED.String()
		runTasksStatus.ErrorMsg = fmt.Sprintf("Another instance of this task %s is running through the execute command", in.Task)
		sendStreamData(&streamArgInfo, taskArg)
		return nil
	}
	s.taskMutexRWLock.RUnlock()

	// get the task configuration to run
	task, isTaskFound := taskFileConfigMap[in.Task]
	if !isTaskFound {
		gplog.Error("task %s configuration not found: %s", in.Task, err)
		runTasksStatus.Status = task_utils.FAILED.String()
		runTasksStatus.ErrorMsg = fmt.Sprintf("task %s configuration not found: %s", in.Task, err)
		// Send the task completion message for each instant task
		sendStreamData(&streamArgInfo, taskArg)
		return nil
	}

	taskArg.TaskConfigOptions = task
	taskArg.ScheduleState = task_utils.SCHEDULED

	runTasksStatus.Status = task_utils.RUNNING.String()

	s.taskMutexRWLock.Lock()
	s.instantTaskRunList[task.Name] = taskArg
	s.taskMutexRWLock.Unlock()

	// Create a stream data
	streamArgInfo.taskArg = taskArg

	err = s.ExecuteTask(taskArg, &streamArgInfo)
	if err != nil {
		gplog.Error("Error: %s", err.Error())
		runTasksStatus.Status = task_utils.FAILED.String()
		runTasksStatus.ErrorMsg = fmt.Sprintf("%s", err)
	} else {
		runTasksStatus.Status = task_utils.SUCCEEDED.String()
	}

	// Send the task completion message for each instant task
	sendStreamData(&streamArgInfo, taskArg)

	s.taskMutexRWLock.Lock()
	delete(s.instantTaskRunList, task.Name)
	s.taskMutexRWLock.Unlock()

	return nil
}

// If the user cancels the execute operation than localcontext will be canceled.
// This local context is derived from the stream context.
func (s *Server) HandleRPCContextCancellation(rpcCtx context.Context, localCtx context.Context, cleanup func()) {
	go func() {
		defer func() {
			if recoverErr := recover(); recoverErr != nil {
				gplog.Error("panic with error: %s, stack trace: %s", recoverErr, string(debug.Stack()))
			}
		}()

		for {
			select {
			case <-localCtx.Done():
				// Handle local context cancellation or timeout
				switch {
				case errors.Is(localCtx.Err(), context.Canceled):
					gplog.Debug("Local context canceled, cleaning up resources")
				case errors.Is(localCtx.Err(), context.DeadlineExceeded):
					gplog.Debug("Local context deadline exceeded, cleaning up resources")
				}
				return
			case <-rpcCtx.Done():
				// Handle RPC context cancellation or timeout
				switch {
				case errors.Is(rpcCtx.Err(), context.Canceled):
					gplog.Debug("RPC context canceled, cleaning up resources")
				case errors.Is(rpcCtx.Err(), context.DeadlineExceeded):
					gplog.Debug("RPC context deadline exceeded, cleaning up resources")
				}

				cleanup()
				return
			}
		}
	}()
}
