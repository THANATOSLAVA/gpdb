package hub

import (
	"context"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

// -------------------------------- GetTaskStatus RPC -----------------------------------------------------------//
// Provides the execution status of scheduled tasks
func (s *Server) GetTaskStatus(ctx context.Context, in *idl.GetTaskStatusRequest) (*idl.GetTaskStatusReply, error) {
	// fetch all the Scheduled task status
	taskStatus := make(map[string]*idl.StatusHistory)

	if in.DetailedStatus {
		s.taskMutexRWLock.RLock()
		for _, task := range s.taskRegistryList {
			statusList := &idl.StatusHistory{
				RunInstanceList: []*idl.TaskExecutionStatus{},
			}

			for _, latestTaskStatusInstance := range *task.TaskCmdStatus {
				status := &idl.TaskExecutionStatus{
					Name:                   task.TaskConfigOptions.Name,
					ScheduleState:          task.ScheduleState.String(),
					Schedule:               task.TaskConfigOptions.Schedule,
					CurrentExecutionStatus: latestTaskStatusInstance.CompleteStatus.String(),
					PreHookStatus: &idl.TaskCommandStatus{
						Status: latestTaskStatusInstance.PreHook.Status.String(),
						Pid:    int32(latestTaskStatusInstance.PreHook.Pid),
					},
					GpCmdStatus: &idl.TaskCommandStatus{
						Status: latestTaskStatusInstance.GpCmd.Status.String(),
						Pid:    int32(latestTaskStatusInstance.GpCmd.Pid),
					},
					PostHookStatus: &idl.TaskCommandStatus{
						Status: latestTaskStatusInstance.PostHook.Status.String(),
						Pid:    int32(latestTaskStatusInstance.PostHook.Pid),
					},
					LastTriggeredTime: latestTaskStatusInstance.LastTriggeredTime,
					NextScheduledTime: latestTaskStatusInstance.NextScheduledTime,
					StartTime:         latestTaskStatusInstance.CurrentStartTime,
					EndTime:           latestTaskStatusInstance.CurrentEndTime,
					RunID:             latestTaskStatusInstance.RunID,
				}
				statusList.RunInstanceList = append(statusList.RunInstanceList, status)
			}

			// Add the status history list for detailed status
			taskStatus[task.TaskConfigOptions.Name] = statusList
		}
		s.taskMutexRWLock.RUnlock()
	} else {
		s.taskMutexRWLock.RLock()
		for _, task := range s.taskRegistryList {
			latestTaskStatusInstance := GetLatestStatusInstance(task)
			status := &idl.TaskExecutionStatus{
				Name:                   task.TaskConfigOptions.Name,
				ScheduleState:          task.ScheduleState.String(),
				Schedule:               task.TaskConfigOptions.Schedule,
				CurrentExecutionStatus: latestTaskStatusInstance.CompleteStatus.String(),
				PreHookStatus: &idl.TaskCommandStatus{
					Status: latestTaskStatusInstance.PreHook.Status.String(),
					Pid:    int32(latestTaskStatusInstance.PreHook.Pid),
				},
				GpCmdStatus: &idl.TaskCommandStatus{
					Status: latestTaskStatusInstance.GpCmd.Status.String(),
					Pid:    int32(latestTaskStatusInstance.GpCmd.Pid),
				},
				PostHookStatus: &idl.TaskCommandStatus{
					Status: latestTaskStatusInstance.PostHook.Status.String(),
					Pid:    int32(latestTaskStatusInstance.PostHook.Pid),
				},
				LastTriggeredTime: latestTaskStatusInstance.LastTriggeredTime,
				NextScheduledTime: latestTaskStatusInstance.ScheduledTime,
				StartTime:         latestTaskStatusInstance.CurrentStartTime,
				EndTime:           latestTaskStatusInstance.CurrentEndTime,
				RunID:             latestTaskStatusInstance.RunID,
			}

			// Reset the Next Scheduled Time to NA for Paused task
			// Since for paused the next scheduled time is unknown and also for Currently running task
			if task.ScheduleState == task_utils.PAUSED && status.NextScheduledTime != task_utils.NA.String() ||
				task.ScheduleState == task_utils.SCHEDULED && status.CurrentExecutionStatus == task_utils.RUNNING.String() {
				status.NextScheduledTime = task_utils.NA.String()
			}

			statusList := &idl.StatusHistory{
				RunInstanceList: []*idl.TaskExecutionStatus{status},
			}

			// Add the latest status
			taskStatus[task.TaskConfigOptions.Name] = statusList
		}
		s.taskMutexRWLock.RUnlock()
	}

	gplog.Debug("Successfully retrieved the task status %+v", taskStatus)
	return &idl.GetTaskStatusReply{TaskStatus: taskStatus}, nil
}
