package hub

import (
	"context"
	"errors"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

type TaskCommandType int

const (
	PreHook TaskCommandType = iota
	GpCmd
	PostHook
)

var (
	ErrConfigFile     = errors.New("failed to fetch configuration")
	ErrSchedule       = errors.New("failed to schedule task")
	NextScheduledTime = NextScheduledTimeFn
)

// -------------------------------- ResumeTasks RPC -----------------------------------------------------------//
// Resume the task to run on configured interval/time.
func (s *Server) ResumeTasks(ctx context.Context, in *idl.ResumeTasksRequest) (*idl.ResumeTasksReply, error) {
	gplog.Info("ResumeTasks operation requested")

	// If allTask is requested,then populate the task list accordingly by iterating through task registry
	if in.AllTasksIncluded {
		err := s.GetAllPausedTasks(&in.TaskList)
		if err != nil {
			return nil, err
		}

		// If all task are already scheduled then return without any action
		if len(in.TaskList) == 0 {
			return &idl.ResumeTasksReply{}, nil
		}
	}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	// if task list is empty and contains invalid task name then bail out here itself
	err = task_utils.ValidateTaskList(in.TaskList, taskConfigFile)
	if err != nil {
		return &idl.ResumeTasksReply{}, err
	}

	// Schedule all the task given in the task list
	scheduleTasksStatus, err := s.ResumeTasksHandler(in.TaskList, true)
	if err != nil {
		return &idl.ResumeTasksReply{}, err
	}

	return &idl.ResumeTasksReply{TaskStatus: scheduleTasksStatus}, err
}

func (s *Server) GetAllPausedTasks(grpcTaskList *[]string) error {
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	taskFileConfigMap, err := task_utils.GetTaskConfigurationMapList(taskConfigFile)
	if err != nil {
		return err
	}

	taskList := []string{}
	s.taskMutexRWLock.RLock()
	for _, task := range s.taskRegistryList {
		if task.ScheduleState == task_utils.SCHEDULED {
			delete(taskFileConfigMap, task.TaskConfigOptions.Name)
		}
	}
	s.taskMutexRWLock.RUnlock()

	for name := range taskFileConfigMap {
		taskList = append(taskList, name)
	}

	*grpcTaskList = make([]string, len(taskList))
	copy(*grpcTaskList, taskList)
	return nil
}
