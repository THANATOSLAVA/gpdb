package cli

import (
	"context"
	"fmt"
	"os"
	"text/tabwriter"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

const (
	STOPPED = "Stopped"
	RUNNING = "Running"
)

// Header for the status output
const (
	TASK_NAME_HEADER               = "Task_Name"
	SCHEDULE_HEADER                = "Schedule"
	SCHEDULE_STATUS_HEADER         = "Schedule_Status"
	EXECUTION_STATUS_HEADER        = "Execution_Status"
	LAST_TRIGGERED_TIME            = "Last_Triggered_Time"
	NEXT_SCHEDULED_TIME            = "Next_Scheduled_Time"
	RUN_ID_HEADER                  = "RunID"
	PREVIOUS_TRIGGERED_TIME_HEADER = "Previous_Triggered_Time"
	NEXT_SCHEDULED_TIME_HEADER     = "Next_Scheduled_Time"
	START_TIME_HEADER              = "Start_Time"
	END_TIME_HEADER                = "End_Time"
	PRE_HOOK_PID_STATUS_HEADER     = "Pre-Hook_PID:Status"
	CMD_PID_STATUS_HEADER          = "Cmd_PID:Status"
	POST_HOOK_PID_STATUS_HEADER    = "Post-Hook_PID:Status"
)

type TaskOutputStatus struct {
	name            string
	schedule        string
	scheduleStatus  string
	executionStatus string
	LastTriggered   string
	NextSchedule    string
	runID           int64
	startTime       string
	endTime         string
	preHook         string
	preHookPID      int32
	gpCmd           string
	gpCmdPID        int32
	postHook        string
	postHookPID     int32
}

func GetNewDefaultTaskStats(name string, schedule string) *TaskOutputStatus {
	return &TaskOutputStatus{
		name:            name,
		schedule:        schedule,
		scheduleStatus:  "Paused",
		executionStatus: "NA",
		LastTriggered:   "NA",
		runID:           -1,
		startTime:       "NA",
		endTime:         "NA",
		NextSchedule:    "NA",
		preHook:         "NA",
		preHookPID:      -1,
		gpCmd:           "NA",
		gpCmdPID:        -1,
		postHook:        "NA",
		postHookPID:     -1,
	}
}

func StatusTaskCmd() *cobra.Command {
	var namesFlag []string
	var detailFlag bool

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Display execution status of configured gpservice tasks",
		Args:  cobra.NoArgs,
		Example: `To display the current status of gpservice tasks run below command
$ gpservice task status

To get more detailed information about previous 9 execution status, run below command and also
to see more information on current running task
$ gpservice task status --detail

To get filterd output for a specific task run below command, 
$ gpservice task status --name task_name1,task_name2
`,
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoStatusTasks(namesFlag, detailFlag)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	statusCmd.Flags().StringSliceVar(&namesFlag, "name", []string{},
		`Specify the status for one or more task.`)
	statusCmd.Flags().BoolVar(&detailFlag, "detail", false, "Displays the detailed task status")

	return statusCmd
}

func DoStatusTasks(namesFlag []string, detailFlag bool) error {
	gplog.Verbose("Fetching the status of gpservice tasks")

	// validation
	err := doStatusValidation(namesFlag)
	if err != nil {
		return err
	}

	// fetch the gRPC service status
	result, err := DoCallGetTaskStatusRPC(detailFlag)
	if err != nil {
		return err
	}
	serviceStatus := STOPPED
	if result != nil {
		serviceStatus = RUNNING
	}

	if detailFlag {
		err = displayDetailedTaskStatus(serviceStatus, result, namesFlag)
	} else {
		err = displayTaskStatus(serviceStatus, result, namesFlag)
	}
	if err != nil {
		return err
	}

	return nil
}

func doStatusValidation(namesFlag []string) error {
	err := DoCommonValidation(namesFlag)
	if err != nil {
		return err
	}

	return nil
}

func GetMapForTaskList(taskList []string) map[string]bool {
	if taskList == nil {
		return map[string]bool{}
	}

	// return the map of list of tasks
	taskListMap := map[string]bool{}
	for _, task := range taskList {
		taskListMap[task] = true
	}

	return taskListMap
}

func GetScheduledAndPausedStatusList(serviceStatus string, result *idl.GetTaskStatusReply, namesFlag []string) (map[string][]*TaskOutputStatus, map[string][]*TaskOutputStatus, []string, error) {
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, nil, nil, err
	}

	// Load the service configuration file for Validation purpose
	configTaskOptions, err := task_utils.LoadTaskConfigurationFile(taskConfigFile)
	if err != nil {
		return nil, nil, nil, err
	}

	scheduledStatsList := make(map[string][]*TaskOutputStatus)
	pausedStatsList := make(map[string][]*TaskOutputStatus)
	statusTaskListMap := GetMapForTaskList(namesFlag)
	order := []string{}

	//fetch the task list
	for _, task := range configTaskOptions {
		if len(namesFlag) > 0 {
			if _, isTaskFound := statusTaskListMap[task.Name]; !isTaskFound {
				continue
			}
		}

		list := []*TaskOutputStatus{}
		order = append(order, task.Name)
		defaultTaskStats := GetNewDefaultTaskStats(task.Name, task.Schedule)
		if serviceStatus == RUNNING {
			if _, isTaskFound := result.TaskStatus[task.Name]; isTaskFound {
				taskExecutionStatusHistoryList := result.TaskStatus[task.Name]
				for _, taskStatus := range taskExecutionStatusHistoryList.RunInstanceList {
					// Skip the entry for Not Started result, since it is not required for detailed output
					if len(taskExecutionStatusHistoryList.RunInstanceList) > 1 &&
						taskStatus.CurrentExecutionStatus == "Not Started" {
						continue
					}
					newTaskStatsEntry := GetNewDefaultTaskStats(task.Name, task.Schedule)
					newTaskStatsEntry.scheduleStatus = taskStatus.ScheduleState
					newTaskStatsEntry.executionStatus = taskStatus.CurrentExecutionStatus
					newTaskStatsEntry.LastTriggered = taskStatus.LastTriggeredTime
					newTaskStatsEntry.NextSchedule = taskStatus.NextScheduledTime
					newTaskStatsEntry.runID = taskStatus.RunID
					newTaskStatsEntry.startTime = taskStatus.StartTime
					newTaskStatsEntry.endTime = taskStatus.EndTime
					newTaskStatsEntry.preHook = taskStatus.PreHookStatus.Status
					newTaskStatsEntry.preHookPID = taskStatus.PreHookStatus.Pid
					newTaskStatsEntry.gpCmd = taskStatus.GpCmdStatus.Status
					newTaskStatsEntry.gpCmdPID = taskStatus.GpCmdStatus.Pid
					newTaskStatsEntry.postHook = taskStatus.PostHookStatus.Status
					newTaskStatsEntry.postHookPID = taskStatus.PostHookStatus.Pid
					list = append(list, newTaskStatsEntry)
				}
			}
		}

		if len(list) == 0 || (len(list) > 0 && list[0].scheduleStatus == "Paused") {
			if len(list) == 0 {
				pausedStatsList[task.Name] = append(pausedStatsList[task.Name], defaultTaskStats)
			} else {
				pausedStatsList[task.Name] = list
			}
		} else {
			scheduledStatsList[task.Name] = list
		}
	}
	gplog.Verbose("Found status for schedule task list:%+v and paused task list:%+v\n", scheduledStatsList, pausedStatsList)
	return scheduledStatsList, pausedStatsList, order, nil
}

func getNewTabWriterHeader(headerString string) *tabwriter.Writer {
	w := new(tabwriter.Writer)
	w.Init(os.Stdout, 18, 0, 2, ' ', 0)
	_, _ = fmt.Fprint(w, headerString)
	return w
}

func getCurrentFormattedOutput(w *tabwriter.Writer, scheduleTaskStatusList map[string][]*TaskOutputStatus, order []string) {
	for _, name := range order {
		statusList, exists := scheduleTaskStatusList[name]
		if !exists {
			continue
		}

		status := statusList[len(statusList)-1]
		_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\n",
			status.name, status.schedule, status.scheduleStatus, status.executionStatus, status.LastTriggered, status.NextSchedule)
	}
}

func FormatAndPrintCurrentStatus(order []string, scheduleTaskStatusList map[string][]*TaskOutputStatus, pauseTaskStatusList map[string][]*TaskOutputStatus) error {
	CurrentOutputHeader := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\n",
		TASK_NAME_HEADER, SCHEDULE_HEADER, SCHEDULE_STATUS_HEADER, EXECUTION_STATUS_HEADER, LAST_TRIGGERED_TIME, NEXT_SCHEDULED_TIME)
	w := getNewTabWriterHeader(CurrentOutputHeader)

	getCurrentFormattedOutput(w, scheduleTaskStatusList, order)
	getCurrentFormattedOutput(w, pauseTaskStatusList, order)

	err := w.Flush()
	if err != nil {
		return fmt.Errorf("failed to flush status to console: %w", err)
	}

	return nil
}

func displayTaskStatus(serviceStatus string, result *idl.GetTaskStatusReply, namesFlag []string) error {
	scheduledTaskStatusList, pausedTaskStatusList, order, err := GetScheduledAndPausedStatusList(serviceStatus, result, namesFlag)
	if err != nil {
		return fmt.Errorf("failed to get tasks status: %w", err)
	}

	err = FormatAndPrintCurrentStatus(order, scheduledTaskStatusList, pausedTaskStatusList)
	if err != nil {
		return err
	}

	return nil
}

func getCommandOutputStatusWithValue(value int64, status string) string {
	if value == -1 {
		return "NA"
	}

	return fmt.Sprintf("%d:%s", value, status)
}

func getDetailedFormattedOutput(w *tabwriter.Writer, scheduleTaskStatusList map[string][]*TaskOutputStatus, order []string) {
	for _, name := range order {
		statusList, exists := scheduleTaskStatusList[name]
		if !exists {
			continue
		}

		for index, status := range statusList {
			if index == 0 {
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					status.name, status.schedule, status.scheduleStatus, getCommandOutputStatusWithValue(status.runID, status.executionStatus),
					status.LastTriggered, status.startTime, status.endTime, status.NextSchedule,
					getCommandOutputStatusWithValue(int64(status.preHookPID), status.preHook),
					getCommandOutputStatusWithValue(int64(status.gpCmdPID), status.gpCmd),
					getCommandOutputStatusWithValue(int64(status.postHookPID), status.postHook))
			} else {
				_, _ = fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
					"", "", "", getCommandOutputStatusWithValue(status.runID, status.executionStatus),
					status.LastTriggered, status.startTime, status.endTime, status.NextSchedule,
					getCommandOutputStatusWithValue(int64(status.preHookPID), status.preHook),
					getCommandOutputStatusWithValue(int64(status.gpCmdPID), status.gpCmd),
					getCommandOutputStatusWithValue(int64(status.postHookPID), status.postHook))
			}
		}
	}
}

func FormatAndPrintDetailedStatus(order []string, scheduleTaskStatusList map[string][]*TaskOutputStatus, pauseTaskStatusList map[string][]*TaskOutputStatus) error {
	detailedOutputHeader := fmt.Sprintf("%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
		TASK_NAME_HEADER, SCHEDULE_HEADER, SCHEDULE_STATUS_HEADER, RUN_ID_HEADER+":"+EXECUTION_STATUS_HEADER, PREVIOUS_TRIGGERED_TIME_HEADER, START_TIME_HEADER, END_TIME_HEADER, NEXT_SCHEDULED_TIME_HEADER, PRE_HOOK_PID_STATUS_HEADER, CMD_PID_STATUS_HEADER, POST_HOOK_PID_STATUS_HEADER)
	w := getNewTabWriterHeader(detailedOutputHeader)

	getDetailedFormattedOutput(w, scheduleTaskStatusList, order)
	getDetailedFormattedOutput(w, pauseTaskStatusList, order)

	err := w.Flush()
	if err != nil {
		return fmt.Errorf("failed to flush status to console: %w", err)
	}

	return nil
}

func displayDetailedTaskStatus(serviceStatus string, result *idl.GetTaskStatusReply, namesFlag []string) error {
	scheduledTaskStatusList, pausedTaskStatusList, order, err := GetScheduledAndPausedStatusList(serviceStatus, result, namesFlag)
	if err != nil {
		return fmt.Errorf("failed to get tasks status: %w", err)
	}

	err = FormatAndPrintDetailedStatus(order, scheduledTaskStatusList, pausedTaskStatusList)
	if err != nil {
		return err
	}

	return nil
}

func DoCallGetTaskStatusRPC(isDetailedStatus bool) (*idl.GetTaskStatusReply, error) {
	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return nil, fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	result, err := client.GetTaskStatus(context.Background(), &idl.GetTaskStatusRequest{DetailedStatus: isDetailedStatus})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			gplog.Info("Scheduled tasks are paused since gpservice is unavailable")
			return result, nil
		} else {
			return nil, err
		}
	}

	return result, nil
}
