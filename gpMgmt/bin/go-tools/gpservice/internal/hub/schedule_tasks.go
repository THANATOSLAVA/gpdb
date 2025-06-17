package hub

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/robfig/cron/v3"

	"github.com/greenplum-db/gpdb/gpservice/constants"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/program"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// Required task information used for handling configured tasks.
type TaskDescriptor struct {
	ScheduleState     task_utils.TaskScheduleState `json:"ScheduleState"`
	TaskConfigOptions task_utils.Task              `json:"-"`
	TaskCmdStatus     *[]TaskExecutionHistory      `json:"TaskCmdStatus"`
	ExecutionCount    int64                        `json:"ExecutionCount"`
	pauseTaskChan     chan bool
	pauseTaskDoneChan chan bool
	pauseTaskCmdState PauseCommandState
	updateTaskChan    chan task_utils.Task
}

// Pause Command State is used to store the state of the pause command to handle
// graceful and force pause operations.
// PauseContext object is filled with the cancellable context generated from the rpc context
// So that the running context can be cancelled.
type PauseCommandState struct {
	defaultWaitPause PauseContext
	gracefulPause    PauseContext
	forcePause       PauseContext
}

type PauseContext struct {
	isRunning      bool
	runningContext CancellableContext
}

// cancellableContext encapsulates a context and its cancellation function
type CancellableContext struct {
	localCtx       context.Context
	localCtxCancel context.CancelFunc
}

type TaskCommandStatus struct {
	Status task_utils.TaskExecutionState
	Pid    int
}

// Set of Command Status with it's last and next scheduled time.
// These information needs to be stored for showing command execution history
type TaskExecutionHistory struct {
	RunID             int64
	CompleteStatus    task_utils.TaskExecutionState
	PreHook           TaskCommandStatus
	GpCmd             TaskCommandStatus
	PostHook          TaskCommandStatus
	LastTriggeredTime string
	CurrentStartTime  string
	CurrentEndTime    string
	NextScheduledTime string
	ScheduledTime     string
}

func GetLatestStatusInstance(taskData *TaskDescriptor) *TaskExecutionHistory {
	return &(*taskData.TaskCmdStatus)[len(*taskData.TaskCmdStatus)-1]
}

func GetNextRunID(taskData *TaskDescriptor) int64 {
	// Increment ExecutionCount and reset to 1 if it reaches the max value
	if taskData.ExecutionCount++; taskData.ExecutionCount == math.MaxInt64 {
		taskData.ExecutionCount = 1
	}
	return taskData.ExecutionCount
}

func AppendStatusToTaskExecutionHistory(taskCmdStatus *[]TaskExecutionHistory, nextTaskStatus *TaskExecutionHistory) {
	// Limit the number of status entry
	if len(*taskCmdStatus) >= MAX_STATUS_HISTORY {
		*taskCmdStatus = (*taskCmdStatus)[1:]
	}
	*taskCmdStatus = append(*taskCmdStatus, *nextTaskStatus)
}

// TaskOperationStatus
const (
	FAILURE = "FAILURE"
	SUCCESS = "SUCCESS"
)

const (
	SCHEDULE_TIME_FORMAT = "2006-01-02 15:04:05"
	MAX_STATUS_HISTORY   = 10
	// Used during service restart to schedule tasks at the previously calculated next scheduled time, if possible.
	// Also used during pause-resume scenarios if the time buffer falls within this range.
	// This buffer value should account for the time needed to create a goroutine for setting up the task.
	RESCHEDULE_TIME_WINDOW_BUFFER = 1 * time.Minute
)

func NewTaskExecutionHistory() *TaskExecutionHistory {
	return &TaskExecutionHistory{
		RunID:             -1,
		CompleteStatus:    task_utils.NOT_STARTED,
		PreHook:           TaskCommandStatus{Status: task_utils.NA, Pid: -1},
		GpCmd:             TaskCommandStatus{Status: task_utils.NA, Pid: -1},
		PostHook:          TaskCommandStatus{Status: task_utils.NA, Pid: -1},
		LastTriggeredTime: task_utils.NA.String(),
		ScheduledTime:     task_utils.NA.String(),
		NextScheduledTime: task_utils.NA.String(),
		CurrentStartTime:  task_utils.NA.String(),
		CurrentEndTime:    task_utils.NA.String(),
	}
}

func NewTaskDescriptor() *TaskDescriptor {
	return &TaskDescriptor{
		ExecutionCount:    -1,
		TaskConfigOptions: task_utils.Task{},
		ScheduleState:     task_utils.PAUSED,
		pauseTaskChan:     make(chan bool),
		pauseTaskDoneChan: make(chan bool),
		updateTaskChan:    make(chan task_utils.Task, 1),
		TaskCmdStatus: &[]TaskExecutionHistory{
			*NewTaskExecutionHistory(),
		},
	}
}

// -------------------------------- ScheduleTasks RPC ----------------------------------------------------------- //
// ScheduleTasks will start newly added tasks and updates any existing scheduled tasks if task is updated.
// Task Operations like add, delete or update is performed only for the requested task in the given task list
// For each action the relevant status is returned.If the action fails then the errorMsg field in ScheduleReturnStatus
// is updated with the received error message.
// Note: Caller needs to walkthrough individual action status to know the status of operation.
// RPC Request:
// ScheduleRequestArg   map[string]*TasksNameList
//      Key is the task action name like "ADD", "UPDATE" or "DELETE"
//      Value TasksNameList([]string) is the list of task for which the provided action should be performed.
//
// RPC Response:
//  ReturnStatus         map[string]*ScheduleReturnStatus
//      Key is the task action name like "ADD", "UPDATE" or "DELETE"
//      Value ScheduleReturnStatus is
//          type ScheduleReturnStatus struct {
//             Status               string // overall Status of the requested operation
//             ErrorMsg             string // If status is "Failed" then the errorMsg field contains the reason
//             TaskReturnStatus     []string
//          }

func (s *Server) ScheduleTasks(ctx context.Context, in *idl.ScheduleTasksRequest) (*idl.ScheduleTasksReply, error) {
	gplog.Debug("ScheduleTasks operation requested")
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	// initialise the state manager if the tasks are scheduled for the first time
	if s.taskStateManager == nil {
		sm, err := program.NewStateManager(constants.GpserviceTaskStateFile, false)
		if err != nil {
			return &idl.ScheduleTasksReply{}, err
		}

		s.SetTaskStateManager(sm)
	}

	returnStatus := make(map[string]*idl.ScheduleReturnStatus)
	for action, taskNameList := range in.ScheduleRequestArg {
		var scheduleTasksStatus []*idl.TaskStatusResult

		switch action {
		case task_utils.UPDATE.String():
			// For update task action, update the Scheduled task data
			gplog.Info("Updating the Scheduled task %s with latest configuration", taskNameList.TaskList)

			// if task list is empty and contains invalid task name then bail out here itself
			err = task_utils.ValidateTaskList(taskNameList.TaskList, taskConfigFile)
			if err != nil {
				returnStatus[task_utils.UPDATE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: err.Error(), TaskReturnStatus: scheduleTasksStatus}
				continue
			}

			updateTasksStatus, err := s.PushNotificationToScheduledTaskUpdate(taskNameList.TaskList)
			if err != nil {
				returnStatus[task_utils.UPDATE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: err.Error(), TaskReturnStatus: updateTasksStatus}
				continue
			}

			isUpdateFailed := false
			for _, taskStatus := range updateTasksStatus {
				if taskStatus.Status == FAILURE {
					isUpdateFailed = true
				}
			}
			if isUpdateFailed {
				returnStatus[task_utils.UPDATE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: "UPDATE operation failed on one or more task", TaskReturnStatus: updateTasksStatus}
			} else {
				returnStatus[task_utils.UPDATE.String()] = &idl.ScheduleReturnStatus{Status: SUCCESS, TaskReturnStatus: updateTasksStatus}
			}

		case task_utils.ADD.String():
			gplog.Info("Scheduling the newly added task %s", taskNameList.TaskList)
			// if task list is empty and contains invalid task name then bail out here itself
			err = task_utils.ValidateTaskList(taskNameList.TaskList, taskConfigFile)
			if err != nil {
				returnStatus[task_utils.ADD.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: err.Error(), TaskReturnStatus: scheduleTasksStatus}
				continue
			}
			// Start or Schedule the requested newly added task.
			addTasksStatus, err := s.ResumeTasksHandler(taskNameList.TaskList, false)
			if err != nil {
				returnStatus[task_utils.ADD.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: err.Error(), TaskReturnStatus: addTasksStatus}
				continue
			}

			// walk through addTasksStatus and set status accordingly
			isAddFailed := false
			for _, taskStatus := range addTasksStatus {
				if taskStatus.Status == FAILURE {
					isAddFailed = true
				}
			}
			if isAddFailed {
				returnStatus[task_utils.ADD.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: "Add operation failed on one or more task", TaskReturnStatus: addTasksStatus}
			} else {
				returnStatus[task_utils.ADD.String()] = &idl.ScheduleReturnStatus{Status: SUCCESS, TaskReturnStatus: addTasksStatus}
			}

		case task_utils.DELETE.String():
			// Delete happens in two scenarios
			// Scenario-1: During full cleanup, here the task configuration file is deleted once task is deleted from taskregistry
			// Scenario-2: During update, here first the config file is updated and then delete is called.
			gplog.Info("Deleting Paused tasks %s", taskNameList.TaskList)

			// if task list is empty, error out
			if len(taskNameList.TaskList) == 0 {
				returnStatus[task_utils.DELETE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: "delete task list is empty", TaskReturnStatus: scheduleTasksStatus}
				continue
			}

			deleteTasksStatus, err := s.DeletePausedTask(taskNameList.TaskList)
			if err != nil {
				returnStatus[task_utils.DELETE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: err.Error(), TaskReturnStatus: deleteTasksStatus}
				continue
			}

			isDeleteFailed := false
			for _, taskStatus := range deleteTasksStatus {
				if taskStatus.Status == FAILURE {
					isDeleteFailed = true
				}
			}
			if isDeleteFailed {
				returnStatus[task_utils.DELETE.String()] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: "DELETE operation failed on one or more task", TaskReturnStatus: deleteTasksStatus}
			} else {
				returnStatus[task_utils.DELETE.String()] = &idl.ScheduleReturnStatus{Status: SUCCESS, TaskReturnStatus: deleteTasksStatus}
			}

		default:
			errorMsg := "given task action is not supported"
			returnStatus[action] = &idl.ScheduleReturnStatus{Status: FAILURE, ErrorMsg: errorMsg}
		}
	}

	// cleanup the state file if the all the tasks are deleted
	if s.GetLengthOfTaskRegistryList() == 0 {
		err := s.taskStateManager.Cleanup()
		if err != nil {
			return &idl.ScheduleTasksReply{}, err
		}
		s.SetTaskStateManager(nil)
	}

	gplog.Info("ScheduleTasks operation is successful")
	return &idl.ScheduleTasksReply{ReturnStatus: returnStatus}, nil
}

func (s *Server) DeletePausedTask(taskList []string) ([]*idl.TaskStatusResult, error) {
	// For an empty task list return failure
	if len(taskList) == 0 {
		return nil, errors.New("delete task list is empty")
	}

	// Set default status to all the task given in the task list
	deleteTasksStatus := InitializeDefaultTaskRetStatus(len(taskList), FAILURE)

	// if no Paused task then simply return with error status
	s.taskMutexRWLock.RLock()
	if len(s.taskRegistryList) == 0 {
		s.taskMutexRWLock.RUnlock()
		for _, item := range deleteTasksStatus {
			item.ErrorMsg = "No Paused task found to delete"
		}
		return deleteTasksStatus, nil
	}
	s.taskMutexRWLock.RUnlock()

	// Now delete all the task from the task manager
	for index, taskToDelete := range taskList {
		err := s.DeleteTaskFromTaskRegistryList(taskToDelete)
		if err != nil {
			deleteTasksStatus[index].Status = FAILURE
			deleteTasksStatus[index].ErrorMsg = fmt.Sprintf("Error deleting task %s:%s", taskToDelete, err)
			continue
		}
		deleteTasksStatus[index].Status = SUCCESS
	}

	return deleteTasksStatus, nil
}

// Send a notification signal with the current configuration to reload
// the Scheduled task configuration options for scheduled tasks.
// For any update related error the status is set as "Failed"(default) and
// for any other error, relevant error response is sent for the caller to handle.
func (s *Server) PushNotificationToScheduledTaskUpdate(taskList []string) ([]*idl.TaskStatusResult, error) {
	// Set default status to all the task given in the task list
	scheduleTasksStatus := InitializeDefaultTaskRetStatus(len(taskList), FAILURE)

	s.taskMutexRWLock.RLock()
	// if no Scheduled task return
	if len(s.taskRegistryList) == 0 {
		s.taskMutexRWLock.RUnlock()
		gplog.Info("No Scheduled task running, skipping the Scheduled task configuration update")
		return nil, nil
	}
	s.taskMutexRWLock.RUnlock()

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	// Load the config file and get the task data
	taskFileConfigMap, err := task_utils.GetFilteredTaskConfigurationMapList(taskConfigFile, taskList)
	if err != nil {
		return nil, err
	}

	for index, taskToUpdate := range taskList {
		// Check If task is present in configuration file
		updatedTaskData, isTaskFound := taskFileConfigMap[taskToUpdate]

		// Check if task exists or not
		if !isTaskFound {
			gplog.Warn("Failed to update task %s since it hasn't been added yet", taskToUpdate)
			continue
		}

		// Send the new task configuration update request
		gplog.Info("Updating config for task %s ", taskToUpdate)
		s.taskMutexRWLock.RLock()
		taskDesc, isTaskFound := s.taskRegistryList[taskToUpdate]
		if !isTaskFound {
			s.taskMutexRWLock.RUnlock()
			gplog.Warn("Skipping update, since task %s found in configuration file but not in Scheduled task list", taskToUpdate)
			continue
		}
		s.taskMutexRWLock.RUnlock()
		taskDesc.updateTaskChan <- updatedTaskData
		scheduleTasksStatus[index].Status = SUCCESS
	}

	return scheduleTasksStatus, nil
}

func (s *Server) ResumeTasksHandler(taskList []string, isResumeContext bool) ([]*idl.TaskStatusResult, error) {
	// Schedule all the task given in the task list
	scheduleTasksStatus := InitializeDefaultTaskRetStatus(len(taskList), FAILURE)
	for index, taskName := range taskList {
		err := s.InitializeAndStartTask(scheduleTasksStatus[index], taskName, nil, isResumeContext)
		if err != nil && !errors.Is(err, ErrSchedule) {
			return scheduleTasksStatus, fmt.Errorf("failed to scheduled task %s: %s", taskName, err)
		}
	}

	return scheduleTasksStatus, nil
}

// Cron schedule parser to get the next scheduled time for task to run
// Note: Cron package has the capability to schedule the task by itself and even to support
// task at seconds level also, but here we are only limiting cron package to get the
// next scheduled time, to keep less dependency and higher control on the task operation.
// Here standard cron schedule format is used i.e., "* * * * *".
//
// TODO: Check if using the cron package as a task manager to schedule and unschedule task would be better or not.
// This might create a dependency with cron package.
// Whereas with current usage we can change the cron package to any other package or implement our own
// to eliminate the dependency.
func NextScheduledTimeFn(taskName string, schedule string) (time.Time, error) {
	gplog.Debug("Received schedule value %s for task %s", schedule, taskName)

	// Parse the cron schedule string
	parser := cron.NewParser(cron.Minute | cron.Hour | cron.Dom | cron.Month | cron.Dow)
	scheduleSpec, err := parser.Parse(schedule)
	if err != nil {
		return time.Time{}, fmt.Errorf("error parsing task %s schedule: %w", taskName, err)
	}

	// Get next schedule taking current time as the base
	// Add second to get schedule in second-level granularity
	nextSchedule := scheduleSpec.Next(time.Now()).Add(time.Second * time.Duration(time.Now().Second()))

	return nextSchedule, nil
}

func (s *Server) ExecuteCommand(cmdType TaskCommandType, taskArgs *TaskDescriptor, taskStatus *TaskExecutionHistory, streamSender *StreamArgs) error {
	var outputBuffer bytes.Buffer
	var errorBuffer bytes.Buffer
	cmdStr := GetCommandStr(cmdType, taskArgs)
	//serviceConfDir, err := greenplum.GetBaseDir()
	envConfFile, err := task_utils.GetServiceTaskEnvFile()
	if err != nil {
		return err
	}

	_, err = os.Stat(envConfFile)
	if err != nil {
		return fmt.Errorf("task Environment file does not exists. Please schedule tasks again to create the task environment file. Error %s", err.Error())

	}

	cmdStrSourced := fmt.Sprintf("set -a; source %s; %s", envConfFile, cmdStr)
	cmd := utils.System.ExecCommand("bash", "-c", cmdStrSourced)
	cmd.Stdout = &outputBuffer
	cmd.Stderr = &errorBuffer
	cmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
		Pgid:    0,
	}

	// Execute the given command in background
	gplog.Debug("Running command: %s ", cmdStr)
	err = cmd.Start()
	if err != nil {
		return fmt.Errorf("command `%s` failed with error: %s and output: %s", cmdStr, err, outputBuffer.String())
	}

	// Set the command process ID
	err = SetCommandPID(cmdType, taskStatus, cmd.Process.Pid)
	if err != nil {
		return err
	}
	gplog.Debug("Waiting for command %s with process ID %d to complete ", cmdStr, cmd.Process.Pid)

	// do not persist the state in case of instant execution request
	if streamSender == nil {
		err := s.taskStateManager.Put(taskArgs.TaskConfigOptions.Name, taskArgs)
		if err != nil {
			return err
		}
	}

	// Check if the optional argument is provided and send the in-progress stream buffer to client
	// This stream buffer output which contains the PID of the command is used to kill process manually
	// if the implicit command cleanup(task command cleanup) fails for some reason.
	sendStreamData(streamSender, taskArgs)

	// Wait for the command to finish executing
	err = cmd.Wait()
	if err != nil {
		if taskArgs.TaskConfigOptions.LogCommandError != nil && !*taskArgs.TaskConfigOptions.LogCommandError {
			gplog.Error("command '%s' failed", cmdStr)
		}
		return fmt.Errorf("command '%s' failed \nerror:%s stdout:%s\nstderror:%s\n", cmdStr, err, outputBuffer.String(), errorBuffer.String())
	}

	// Retrieve output from buffers and display if explicitly enabled in task configuration settings
	if taskArgs.TaskConfigOptions.LogCommandOutput != nil && *taskArgs.TaskConfigOptions.LogCommandOutput {
		gplog.Info("Command '%s' stdout:\n%s", cmdStr, outputBuffer.String())
	}

	return nil
}

func (s *Server) ExecuteCommandHandler(cmdType TaskCommandType, taskArgs *TaskDescriptor, streamSender *StreamArgs) error {
	taskStatus := GetLatestStatusInstance(taskArgs)

	// Bailout if force pause is requested
	if taskArgs.pauseTaskCmdState.forcePause.isRunning || taskArgs.pauseTaskCmdState.gracefulPause.isRunning {
		return errors.New("skipping since pause is requested in interrupted mode")
	}

	// task will be switched to running state
	setErr := SetCommandStatus(cmdType, taskStatus, task_utils.RUNNING)
	if setErr != nil {
		return setErr
	}

	err := s.ExecuteCommand(cmdType, taskArgs, taskStatus, streamSender)
	if err != nil {
		setErr := SetCommandStatus(cmdType, taskStatus, task_utils.FAILED)
		if setErr != nil {
			return setErr
		}
	} else {
		gplog.Debug("Successfully executed the task \"%s\" command \"%s\"", taskArgs.TaskConfigOptions.Name, GetCommandStr(cmdType, taskArgs))
		setErr := SetCommandStatus(cmdType, taskStatus, task_utils.SUCCEEDED)
		if setErr != nil {
			return setErr
		}
	}

	// do not persist the state in case of instant execution request
	if streamSender == nil {
		err := s.taskStateManager.Put(taskArgs.TaskConfigOptions.Name, taskArgs)
		if err != nil {
			return err
		}
	}

	// Check if the optional argument is provided and send the command successful stream buffer to client
	sendStreamData(streamSender, taskArgs)

	return err
}

// Handle all the command execution of the task like Pre-Hook, Main task Command and Post-Hook.
// If any of the command fails then next command is not executed.
// There is a chain between each commands "Pre-Hook -- Main task Command -- Post-Hook".
func (s *Server) ExecuteTask(taskArgs *TaskDescriptor, streamSender *StreamArgs) error {
	gplog.Debug("ExecuteTask called for task %+v", taskArgs)
	var err error

	//-----------------Pre-Hook Command---------------------------
	// Run the pre hook command if it is configured
	if taskArgs.TaskConfigOptions.PreHook != "" {
		err = s.ExecuteCommandHandler(PreHook, taskArgs, streamSender)
		if err != nil {
			return err
		}
	}

	//-----------------Main GP Task Command---------------------------
	// Run the main command If pre-hook is successful
	// Check if the optional argument is provided
	err = s.ExecuteCommandHandler(GpCmd, taskArgs, streamSender)
	if err != nil {
		return err
	}

	//-----------------Post-Hook Command---------------------------
	// Run the post hook if it is configured and above gp command is successful
	if taskArgs.TaskConfigOptions.PostHook != "" {
		err = s.ExecuteCommandHandler(PostHook, taskArgs, streamSender)
		if err != nil {
			return err
		}
	}

	return nil
}

// During service restart if the next schedule fetched from the previous task instance is within or equal
// to the current time, then use the same schedule for the next task instance. If there is less time available
// to set up the resume context(RESCHEDULE_TIME_WINDOW_BUFFER) then calculate new schedule by taking current time into account.
func IsScheduleTimeAcceptable(nextScheduleTime string, bufferWindowInMinutes time.Duration) (bool, error) {
	// Parse the given time string to time.Time
	nextScheduleTimeValue, err := time.ParseInLocation(SCHEDULE_TIME_FORMAT, nextScheduleTime, time.Local)
	if err != nil {
		return false, err
	}

	// Determine the maximum allowable time window for the next schedule to remain valid
	currentTimeWithBuffer := time.Now().Add(bufferWindowInMinutes).Format(SCHEDULE_TIME_FORMAT)
	currentTimeWithBufferValue, err := time.ParseInLocation(SCHEDULE_TIME_FORMAT, currentTimeWithBuffer, time.Local)
	if err != nil {
		return false, err
	}

	gplog.Debug("Provided next scheduled time is %s and current time %s with %s min buffer has %s difference",
		nextScheduleTime, currentTimeWithBuffer, bufferWindowInMinutes.String(), currentTimeWithBufferValue.Sub(nextScheduleTimeValue))
	// Check if the given time is within the buffer range
	return currentTimeWithBufferValue.Before(nextScheduleTimeValue) || currentTimeWithBufferValue.Equal(nextScheduleTimeValue), nil
}

// GetNextScheduledTaskDuration calculates the duration until the next scheduled execution of a task.
// This function handles two scenarios:
// 1. New schedule calculation: When nextScheduledTime is "NA" or within the time buffer window, it calculates a new schedule based on the task's cron expression.
// 2. Resume from previous schedule: When nextScheduledTime is outside the time buffer window, it uses the previously saved schedule time (useful during service restart).
func GetNextScheduledTaskDuration(taskArgs *TaskDescriptor, nextScheduledTime string) (time.Duration, error) {
	// Check if the provided schedule time is acceptable to use
	isScheduleTimeAcceptable := false
	if nextScheduledTime != task_utils.NA.String() {
		var err error
		isScheduleTimeAcceptable, err = IsScheduleTimeAcceptable(nextScheduledTime, RESCHEDULE_TIME_WINDOW_BUFFER)
		if err != nil {
			return 0, err
		}
	}

	// Fetch the NextSchedule time and configure the timer to run the task
	var duration time.Duration
	if nextScheduledTime == task_utils.NA.String() || !isScheduleTimeAcceptable {
		gplog.Debug("Calculating next schedule: provided nextScheduledTime '%s' is acceptable: %t", nextScheduledTime, isScheduleTimeAcceptable)
		newScheduleTime, err := NextScheduledTime(taskArgs.TaskConfigOptions.Name, taskArgs.TaskConfigOptions.Schedule)
		if err != nil {
			return 0, fmt.Errorf("error getting next schedule time: %w", err)
		}

		// Set timer to next schedule
		duration = time.Until(newScheduleTime)

		// set the scheduled time for the next instance
		GetLatestStatusInstance(taskArgs).ScheduledTime = newScheduleTime.Format(SCHEDULE_TIME_FORMAT)
	} else { // For the NextSchedule fetched from history file during grpc service crash recovery
		gplog.Debug("Found existing schedule: %s", nextScheduledTime)
		// Parse the string into a time.Time value
		// this scenarios is applicable when a task is reloaded during service crash
		parsedTime, err := time.ParseInLocation(SCHEDULE_TIME_FORMAT, nextScheduledTime, time.Local)
		if err != nil {
			return 0, fmt.Errorf("error parsing time: %s", err)
		}

		// Set timer to next schedule
		gplog.Debug("Parsed time of next schedule: %s", parsedTime)
		duration = time.Until(parsedTime)
	}

	return duration, nil
}

// Core functionality of the task is implemented here. For each task, a new goroutine is executed
// which handles the subsequent task execution in the background according to the configured schedule.
//
// Tasks are scheduled in blocking mode when it is initially added to the framework.
// There are two modes of creating an interval for the task:
//
// Method-1: Schedule between two execution entity
// Once the task is scheduled to run, the next interval is decided based on the current execution finished time.
//
// Method-2:(pg_cron) Interval as per its schedule
// Task interval is created as per its schedule.If the previous interval bypasses the next interval,
// the execution is queued, and then the task executed immediately after current execution ends.
// This aligns with pg_cron style of scheduling task.
//
// Here Method-1 is used to schedule task
func (s *Server) ScheduleTaskHandler(taskArgs *TaskDescriptor, nextScheduledTime string) error {
	// Create a channel to receive errors from the goroutine if task pre-configuration fails
	errChan := make(chan error)
	doneChan := make(chan bool)

	// Run a Task continuously at the scheduled time till the task is paused
	go func() {
		defer func() {
			//go doesn’t allow recovering from a goroutine unless there is an explicit defer and recover in that goroutine.
			if recoverErr := recover(); recoverErr != nil {
				gplog.Error("panic with error: %s, stack trace: %s", recoverErr, string(debug.Stack()))
			}
		}()

		// Get the next duration of the task to execute
		nextDuration, err := GetNextScheduledTaskDuration(taskArgs, nextScheduledTime)
		if err != nil {
			errChan <- err
		}

		//Create a timer for the next scheduled task.
		timer := time.NewTimer(nextDuration)
		defer timer.Stop()

		// Initial setup is successful, now the caller can be unblocked
		doneChan <- true

		for {
			select {
			case timerTick := <-timer.C:
				GetLatestStatusInstance(taskArgs).CompleteStatus = task_utils.RUNNING
				startFormattedTime := timerTick.Format(SCHEDULE_TIME_FORMAT)
				GetLatestStatusInstance(taskArgs).CurrentStartTime = time.Now().Format(SCHEDULE_TIME_FORMAT)
				gplog.Verbose("RunID [%d]: task %s execution started with timer ticked at %s", GetLatestStatusInstance(taskArgs).RunID, taskArgs.TaskConfigOptions.Name, startFormattedTime)

				// For any error, the retry will be done in the next attempt
				err := s.ExecuteTask(taskArgs, nil)
				if err != nil {
					GetLatestStatusInstance(taskArgs).CompleteStatus = task_utils.FAILED
					// display error by default and not if turned off in task configuration
					if taskArgs.TaskConfigOptions.LogCommandError == nil || (taskArgs.TaskConfigOptions.LogCommandError != nil && *taskArgs.TaskConfigOptions.LogCommandError) {
						gplog.Error("RunID [%d]: Task %s execution failed with: %s", GetLatestStatusInstance(taskArgs).RunID, taskArgs.TaskConfigOptions.Name, err)
					}
				} else {
					GetLatestStatusInstance(taskArgs).CompleteStatus = task_utils.SUCCEEDED
				}

				// Update the duration for the next scheduled time
				nextSchedule, err := NextScheduledTime(taskArgs.TaskConfigOptions.Name, taskArgs.TaskConfigOptions.Schedule)
				if err != nil {
					gplog.Error("RunID [%d]: error getting next schedule time for task %s with: %s", GetLatestStatusInstance(taskArgs).RunID, taskArgs.TaskConfigOptions.Name, err)
					return
				}

				// Reset the timer to the new interval
				durationUntilNext := time.Until(nextSchedule)
				timer.Reset(durationUntilNext)

				nextTaskStatus := NewTaskExecutionHistory()
				nextTaskStatus.LastTriggeredTime = startFormattedTime
				nextTaskStatus.ScheduledTime = nextSchedule.Format(SCHEDULE_TIME_FORMAT)
				GetLatestStatusInstance(taskArgs).CurrentEndTime = time.Now().Format(SCHEDULE_TIME_FORMAT)
				GetLatestStatusInstance(taskArgs).NextScheduledTime = nextTaskStatus.ScheduledTime

				AppendStatusToTaskExecutionHistory(taskArgs.TaskCmdStatus, nextTaskStatus)
				GetLatestStatusInstance(taskArgs).RunID = GetNextRunID(taskArgs)

				gplog.Debug("Task %s scheduled to run in another %s at %s", taskArgs.TaskConfigOptions.Name, durationUntilNext, nextTaskStatus.ScheduledTime)
			case task := <-taskArgs.updateTaskChan:
				gplog.Verbose("Updating the task %s", taskArgs.TaskConfigOptions.Name)
				s.taskMutexRWLock.Lock()
				taskArgs.TaskConfigOptions.PreHook = task.PreHook
				taskArgs.TaskConfigOptions.GpCmd = task.GpCmd
				taskArgs.TaskConfigOptions.PostHook = task.PostHook
				taskArgs.TaskConfigOptions.LogCommandError = task.LogCommandError
				taskArgs.TaskConfigOptions.LogCommandOutput = task.LogCommandOutput

				// Schedule needs to be changed explicitly  to reflect the current value.
				if taskArgs.TaskConfigOptions.Schedule != task.Schedule {
					taskArgs.TaskConfigOptions.Schedule = task.Schedule
					// Update the duration for the next scheduled time
					nextSchedule, err := NextScheduledTime(taskArgs.TaskConfigOptions.Name, taskArgs.TaskConfigOptions.Schedule)
					if err != nil {
						gplog.Error("error getting next schedule time for task %s: %s", taskArgs.TaskConfigOptions.Name, err)
					}

					durationUntilNext := time.Until(nextSchedule)
					timer.Reset(durationUntilNext)
					GetLatestStatusInstance(taskArgs).ScheduledTime = nextSchedule.Format(SCHEDULE_TIME_FORMAT)
					gplog.Verbose("Updated Task %s schedule to run in another %s at %s", taskArgs.TaskConfigOptions.Name, durationUntilNext, GetLatestStatusInstance(taskArgs).ScheduledTime)
				}
				s.taskMutexRWLock.Unlock()
				gplog.Verbose("Successfully updated the task %s", taskArgs.TaskConfigOptions.Name)
			case <-taskArgs.pauseTaskChan:
				// pause the task
				timer.Stop()
				taskArgs.ScheduleState = task_utils.PAUSED
				gplog.Info("Received Shutdown signal, Shutting down task %s", taskArgs.TaskConfigOptions.Name)
				taskArgs.pauseTaskDoneChan <- true // indicate the pause initiator that the task has been paused
				return
			}

			err := s.taskStateManager.Put(taskArgs.TaskConfigOptions.Name, taskArgs)
			if err != nil {
				gplog.Error("failed to persist the state for task %s: %v", taskArgs.TaskConfigOptions.Name, err)
			}
		}
	}()

	// Handle initial errors of scheduling
	select {
	case err := <-errChan:
		if err != nil {
			return err
		}
	case <-doneChan:
	}

	err := s.taskStateManager.Put(taskArgs.TaskConfigOptions.Name, taskArgs)
	if err != nil {
		return err
	}

	return nil
}

func (s *Server) ReScheduleTask(taskDescriptor *TaskDescriptor) error {
	// Reset pause fields
	taskDescriptor.pauseTaskCmdState.defaultWaitPause.isRunning = false
	taskDescriptor.pauseTaskCmdState.gracefulPause.isRunning = false
	taskDescriptor.pauseTaskCmdState.forcePause.isRunning = false

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// Update the task configuration
	taskFileConfigMap, err := task_utils.GetFilteredTaskConfigurationMapList(taskConfigFile, []string{taskDescriptor.TaskConfigOptions.Name})
	if err != nil {
		return err
	}

	taskConfig, isTaskFound := taskFileConfigMap[taskDescriptor.TaskConfigOptions.Name]
	if !isTaskFound {
		return fmt.Errorf("task %s not found", taskDescriptor.TaskConfigOptions.Name)
	}

	// If Schedule is changed then don't consider previous next schedule value
	var nextScheduledTime string
	if taskDescriptor.TaskConfigOptions.Schedule != taskConfig.Schedule {
		nextScheduledTime = task_utils.NA.String()
	} else {
		nextScheduledTime = GetLatestStatusInstance(taskDescriptor).ScheduledTime
	}
	taskDescriptor.TaskConfigOptions = taskConfig

	err = s.ScheduleTaskHandler(taskDescriptor, nextScheduledTime)
	if err != nil {
		return fmt.Errorf("error rescheduling task %s: %s", taskDescriptor.TaskConfigOptions.Name, err)
	}

	return nil
}

// Most of the task parameters are taken since this function can be reused during service crash where
// the previous data is loaded here as argument.
func (s *Server) InitializeAndStartTask(statusResponse *idl.TaskStatusResult, taskName string, defaultStatus *[]TaskExecutionHistory, isResumeContext bool) error {
	gplog.Info("Initializing the task %s", taskName)

	statusResponse.Name = taskName

	s.taskMutexRWLock.RLock()
	// Check if any existing task is present, if yes then return
	if taskDescriptor, ok := s.taskRegistryList[taskName]; ok {
		if taskDescriptor.ScheduleState == task_utils.SCHEDULED { // Resume Called for Already Scheduled Task
			s.taskMutexRWLock.RUnlock()
			statusResponse.Status = FAILURE
			statusResponse.ErrorMsg = fmt.Sprintf("task %s is already scheduled", taskName)
			gplog.Debug("task %s already Scheduled", taskName)
			return nil
		} else if isResumeContext { // Resume Called for Paused task
			taskDescriptor.ScheduleState = task_utils.SCHEDULED
			s.taskMutexRWLock.RUnlock()
			err := s.ReScheduleTask(taskDescriptor)
			if err != nil {
				statusResponse.Status = FAILURE
				statusResponse.ErrorMsg = fmt.Sprintf("failed to re-schedule task %s with error: %s", taskName, err)
				return fmt.Errorf("%w: %w", ErrSchedule, err)
			}
			statusResponse.Status = SUCCESS

			gplog.Debug("task %s rescheduled successfully", taskName)
			return nil
		} else { // task found for Schedule context
			// This should never happen.
			// If it happens means a task gets deleted from task configuration file
			// but not cleaned up in taskRegistry list
			statusResponse.Status = FAILURE
			statusResponse.ErrorMsg = fmt.Sprintf("An existing Task %s with the same name is found in the Paused state ", taskName)
			gplog.Error("An existing Task %s with the same name is found in the Paused state ", taskName)
			return nil
		}
	}
	s.taskMutexRWLock.RUnlock()

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}
	// Load the config file and get the task data
	taskFileConfigMap, err := task_utils.GetTaskConfigurationMapList(taskConfigFile)
	if err != nil || len(taskFileConfigMap) == 0 {
		return fmt.Errorf("%w: %s", ErrConfigFile, err)
	}

	// add the task to Scheduled task list and schedule the task to run
	gplog.Debug("Adding task %s to Scheduled task list", taskName)
	task, isTaskFound := taskFileConfigMap[taskName]
	if !isTaskFound {
		return fmt.Errorf("task %s configuration not found: %s", taskName, err)
	}

	// Construct a task descriptor
	taskArg := NewTaskDescriptor()
	taskArg.TaskConfigOptions = task
	GetLatestStatusInstance(taskArg).RunID = GetNextRunID(taskArg)
	nextScheduledTime := task_utils.NA.String()

	// populate all the previous status
	if defaultStatus != nil {
		for _, history := range *defaultStatus {
			//*taskArg.TaskCmdStatus = append(*taskArg.TaskCmdStatus, history)
			AppendStatusToTaskExecutionHistory(taskArg.TaskCmdStatus, &history)
			nextScheduledTime = history.ScheduledTime
		}
	}

	// Schedule the task to run as per it's configured interval
	// For error the status is marked as FAILED in the caller
	err = s.ScheduleTaskHandler(taskArg, nextScheduledTime)
	if err != nil {
		statusResponse.Status = FAILURE
		statusResponse.ErrorMsg = fmt.Sprintf("failed to schedule task %s with error %s: %s", taskName, ErrSchedule, err)
		return fmt.Errorf("%w: %w", ErrSchedule, err)
	}

	// Add new scheduled task to Scheduled task list
	err = s.AddTaskToTaskRegistryList(task.Name, taskArg)
	if err != nil {
		// If add fails, mostly there already a context for this task, then cleanup the current new context.
		close(taskArg.pauseTaskChan)
		close(taskArg.pauseTaskDoneChan)
		statusResponse.Status = FAILURE
		statusResponse.ErrorMsg = fmt.Sprintf("failed to add task %s to scheduled task list with error %s: %s", taskName, ErrSchedule, err)
		return fmt.Errorf("%w: %s", ErrSchedule, err)
	}
	statusResponse.Status = SUCCESS
	taskArg.ScheduleState = task_utils.SCHEDULED

	err = s.taskStateManager.Put(task.Name, taskArg)
	if err != nil {
		return err
	}

	gplog.Info("Successfully scheduled tasks %s", taskName)

	return nil
}

func InitializeDefaultTaskRetStatus(size int, value string) []*idl.TaskStatusResult {
	var taskStatus []*idl.TaskStatusResult
	for i := 0; i < size; i++ {
		status := idl.TaskStatusResult{Status: value}
		taskStatus = append(taskStatus, &status)
	}
	return taskStatus
}

func GetCommandStr(cmdType TaskCommandType, taskArgs *TaskDescriptor) string {
	switch cmdType {
	case PreHook:
		return taskArgs.TaskConfigOptions.PreHook
	case GpCmd:
		return taskArgs.TaskConfigOptions.GpCmd
	case PostHook:
		return taskArgs.TaskConfigOptions.PostHook
	default:
		return ""
	}
}

func GetCommandStatusRef(cmdType TaskCommandType, taskStatus *TaskExecutionHistory) *task_utils.TaskExecutionState {
	switch cmdType {
	case PreHook:
		return &taskStatus.PreHook.Status
	case GpCmd:
		return &taskStatus.GpCmd.Status
	case PostHook:
		return &taskStatus.PostHook.Status
	default:
		return nil
	}
}

func SetCommandStatus(cmdType TaskCommandType, taskStatus *TaskExecutionHistory, state task_utils.TaskExecutionState) error {
	switch cmdType {
	case PreHook:
		taskStatus.PreHook.Status = state
	case GpCmd:
		taskStatus.GpCmd.Status = state
	case PostHook:
		taskStatus.PostHook.Status = state
	default:
		return errors.New("invalid command type")
	}

	return nil
}

func GetCommandPIDRef(cmdType TaskCommandType, taskStatus *TaskExecutionHistory) *int {
	switch cmdType {
	case PreHook:
		return &taskStatus.PreHook.Pid
	case GpCmd:
		return &taskStatus.GpCmd.Pid
	case PostHook:
		return &taskStatus.PostHook.Pid
	default:
		return nil
	}
}

func SetCommandPID(cmdType TaskCommandType, taskStatus *TaskExecutionHistory, pid int) error {
	switch cmdType {
	case PreHook:
		taskStatus.PreHook.Pid = pid
	case GpCmd:
		taskStatus.GpCmd.Pid = pid
	case PostHook:
		taskStatus.PostHook.Pid = pid
	default:
		return errors.New("invalid command type")
	}

	return nil
}

// --------------- Scheduled Task List handler functions --------------------------------
func (s *Server) AddTaskToTaskRegistryList(taskName string, taskArg *TaskDescriptor) error {
	gplog.Debug("Adding task %s to Scheduled task list with value %+v", taskName, taskArg)
	s.taskMutexRWLock.Lock()
	_, isTaskFound := s.taskRegistryList[taskName]
	if isTaskFound {
		s.taskMutexRWLock.Unlock()
		return fmt.Errorf("task %s already exists", taskName)
	}
	s.taskRegistryList[taskName] = taskArg
	s.taskMutexRWLock.Unlock()

	return nil
}

func (s *Server) DeleteTaskFromTaskRegistryList(taskName string) error {
	gplog.Debug("Deleting task %s from Scheduled task list", taskName)
	s.taskMutexRWLock.Lock()
	_, isTaskFound := s.taskRegistryList[taskName]
	if !isTaskFound {
		s.taskMutexRWLock.Unlock()
		return fmt.Errorf("task %s does not exists", taskName)
	}
	delete(s.taskRegistryList, taskName)

	err := s.taskStateManager.Delete(taskName)
	if err != nil {
		return err
	}
	s.taskMutexRWLock.Unlock()

	return nil
}

func (s *Server) GetTaskFromTaskRegistryList(taskName string) *TaskDescriptor {
	s.taskMutexRWLock.Lock()
	defer s.taskMutexRWLock.Unlock()

	gplog.Debug("Fetching the %s task descriptor", taskName)
	taskDataPtr, isTaskFound := s.taskRegistryList[taskName]
	if !isTaskFound {
		return nil
	}
	taskData := *taskDataPtr

	return &taskData
}

func (s *Server) GetLengthOfTaskRegistryList() int {
	return len(s.taskRegistryList)
}

func (s *Server) SetTaskStateManager(sm *program.StateManager) {
	s.taskStateManager = sm
}
