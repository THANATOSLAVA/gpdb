package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"github.com/greenplum-db/gpdb/gpservice/pkg/ui"
	"gopkg.in/yaml.v3"

	"github.com/fatih/color"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	config "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/sergi/go-diff/diffmatchpatch"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	// color code to print the diff of old task config file and new config file
	red    = color.New(color.FgRed).SprintFunc()
	green  = color.New(color.FgGreen).SprintFunc()
	yellow = color.New(color.FgYellow).SprintFunc()

	abortError           = errors.New("user aborted the operation")
	userAbortedOperation bool
)

type ErrorNoDiffInNewConfiguration struct{}

func (*ErrorNoDiffInNewConfiguration) Error() string {
	return "no changes were made to the task configuration"
}

type TaskAction struct {
	name   string
	action task_utils.TaskScheduleAction
}

func (op TaskAction) GetAction() task_utils.TaskScheduleAction {
	return op.action
}

func (op TaskAction) GetTaskName() string {
	return op.name
}

func ScheduleTaskCmd() *cobra.Command {
	userTaskConfigurationPath := ""
	pauseTaskList := []string{}
	pauseAllTasksFlag := false
	deleteAllTaskFlag := false

	scheduleCmd := &cobra.Command{
		Use:   "schedule",
		Short: "Add, update and delete gpservice tasks",
		Args:  cobra.NoArgs,
		Example: `Add, update and delete tasks using the task configuration file
## Add tasks:
To add a new task, add the task entry in the task configuration and run below command,
$ gpservice task schedule --config-file /path/to/config.yaml
Note: Any newly added tasks are scheduled by default. If you would like to explicitly pause a task, you can use the --pause or the --pause-all flag

To pause all the tasks added as part of initial configuration
$ gpservice task schedule --config-file /path/to/config.yaml --pause-all

To pause a single/multiple task added as part of initial configuration, provide a comma seperated task name as part of 'pause' flag
$ gpservice task schedule --config-file /path/to/config.yaml --pause "sample_task1,sample_task2"


## Update tasks:
To update any existing configured task, modify the task configuration as required and run below command
$ gpservice task schedule --config-file /path/to/updated/task_config.yaml
Note: All task configuration update will get updated after the current scheduled execution cycle.

## Delete tasks:
To delete all the configured tasks added as part of initial configuration, run below command
$ gpservice task schedule --delete-all
Note: delete-all should not be invoked when there is one or more scheduled task in gpservice.

To delete a single task, remove the task entry from the task configuration and run below command,
$ gpservice task schedule --config-file /path/to/updated/task_config.yaml
Note: Any old task that is deleted in updated configuration should not be in scheduled state.

Some limitations on configuration parameters are
* The 'name' parameter cannot be empty and must be a unique task name in the configuration file.
* The task name must consist only of alphanumeric characters, with optional underscores, hyphens, and/or spaces.
* The task name should not exceed 80 characters in length.
* The 'cmd' parameter is required and must specify a valid Greenplum utility command.
* The pre-hook, post-hook, log_command_output, and log_command_error parameters are optional.
* The schedule must follow a valid cron job format; refer to cron documentation for details.
`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			return validateCommandArg(userTaskConfigurationPath, pauseTaskList, pauseAllTasksFlag, deleteAllTaskFlag)
		},
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoScheduleTasks(userTaskConfigurationPath, pauseTaskList, pauseAllTasksFlag, deleteAllTaskFlag)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}

			// Do update the env file to source
			if !userAbortedOperation {
				err = displayAndUpdateTaskEnvDiff()
				if err != nil {
					utils.LogErrorAndExit(err, 1)
				}
			}

		},
	}

	scheduleCmd.Flags().StringVar(&userTaskConfigurationPath, "config-file", "",
		`Specifies the location of service task configuration file`)
	scheduleCmd.Flags().BoolVar(&pauseAllTasksFlag, "pause-all", false,
		`Specifies that all newly configured tasks should be paused after configuration`)
	scheduleCmd.Flags().StringSliceVar(&pauseTaskList, "pause", []string{},
		`Specify the new task names that needs to be paused, as all newly added tasks are scheduled by default`)
	scheduleCmd.Flags().BoolVar(&deleteAllTaskFlag, "delete-all", false,
		`Specifies that all tasks configured under the schedule command must be removed from gpservice`)
	scheduleCmd.MarkFlagsMutuallyExclusive("pause-all", "delete-all", "pause")
	scheduleCmd.MarkFlagsMutuallyExclusive("delete-all", "config-file")
	scheduleCmd.MarkFlagsOneRequired("delete-all", "config-file")

	return scheduleCmd
}

func validateCommandArg(userTaskConfigurationPath string, pauseTaskList []string, pauseAllTasksFlag bool, deleteAllTaskFlag bool) error {
	if userTaskConfigurationPath == "" {
		switch {
		case deleteAllTaskFlag && (((len(pauseTaskList) > 0) || pauseAllTasksFlag) || (len(pauseTaskList) > 0 && pauseAllTasksFlag)):
			return errors.New("--delete-all cannot be used with --pause-all/--pause")
		case (len(pauseTaskList) > 0) || pauseAllTasksFlag:
			return errors.New("--config-file option is required for --pause-all/--pause")
		case len(pauseTaskList) > 0 && pauseAllTasksFlag:
			return errors.New("--pause and --pause-all options cannot be used together")
		case !deleteAllTaskFlag:
			return errors.New("missing required argument '--config-file <path/to/task/configuration/file>' or '--delete-all'. " +
				"Please run \"gpservice task schedule --config-file /path/to/task.yaml\" to schedule tasks first and then '--delete-all' to clean up all tasks if not required")
		}
	} else {
		switch {
		case deleteAllTaskFlag:
			return errors.New("--delete-all cannot be used together with --config-file")
		case len(pauseTaskList) > 0 && pauseAllTasksFlag:
			return errors.New("--pause-all and --pause both cannot be used together with --config-file option")
		case strings.Trim(userTaskConfigurationPath, " ") == "":
			return errors.New("--config-file path should be a valid path to task configuration file")
		}
	}

	return nil
}

func DoScheduleTasks(userTaskConfigurationPath string, pauseTaskList []string, pauseAllTasksFlag bool, deleteAllTaskFlag bool) error {
	gplog.Debug("Configuring and scheduling gpservice tasks")
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	taskConfigOptionList, err := doScheduleValidation(userTaskConfigurationPath, pauseTaskList, deleteAllTaskFlag)
	if err != nil {
		if errors.Is(err, &ErrorNoDiffInNewConfiguration{}) {
			gplog.Info("No changes were identified in the new task configuration file")
			return nil
		}
		return err
	}

	if !utils.System.FileExistsAndIsReadable(taskConfigFile) {
		// Initial task configuration
		return InitializeTasks(taskConfigOptionList, userTaskConfigurationPath, pauseTaskList, pauseAllTasksFlag)
	}

	if len(taskConfigOptionList) == 0 || deleteAllTaskFlag {
		// configuration cleanup with delete-all flag or with an empty config file
		return DeleteTasks()
	}

	// Reconfigure the task configuration with New task addition or existing task update or delete
	// Update the task configuration file if it is already configured
	return UpdateTasks(userTaskConfigurationPath, pauseTaskList, pauseAllTasksFlag)
}

func doValidateConfigurationUpdate(userTaskConfigurationPath string, pauseTasks []string) error {
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	oldTaskConfig, err := task_utils.LoadTaskConfigurationFile(taskConfigFile)
	if err != nil {
		return fmt.Errorf("failed to load old task configuration file %w", err)
	}

	newTaskConfig, err := task_utils.LoadTaskConfigurationFile(userTaskConfigurationPath)
	if err != nil {
		return fmt.Errorf("failed to load new task configuration file %w", err)
	}

	// If there is no change in the new task configuration, then simply return
	if task_utils.AreTasksEqual(oldTaskConfig, newTaskConfig) {
		return &ErrorNoDiffInNewConfiguration{}
	}

	// get the task configuration option list
	oldTasks := task_utils.GetTaskList(oldTaskConfig)
	newTasks := task_utils.GetTaskList(newTaskConfig)

	// get the new task list
	taskDiff1 := task_utils.CompareTwoLists(newTasks, oldTasks)
	// get the pause task list not in new task list
	taskDiff2 := task_utils.CompareTwoLists(pauseTasks, taskDiff1.UniqueItemList1)
	if len(taskDiff2.UniqueItemList1) > 0 {
		return fmt.Errorf("pause list should not contain any previously configured task but found %s."+
			"Please provide task name added as part of new task configuration file %s",
			strings.Join(taskDiff2.UniqueItemList1, ","),
			strings.Join(taskDiff1.UniqueItemList1, ","))
	}
	return nil
}

func doScheduleValidation(userTaskConfigurationPath string, pauseTaskList []string, deleteAllTaskFlag bool) ([]task_utils.Task, error) {
	gplog.Debug("Performing validation check")
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	// Bail out early if gpservice is not running.
	isServiceRunning := config.IsGPServiceRunning(serviceConfig)
	if !isServiceRunning {
		return nil, errors.New("gpservice is not running. Please run \"gpservice start\" to start the service and re-run this command")
	}

	// delete flag is valid only for a configured gpservice task
	if deleteAllTaskFlag {
		// If task is not configured then error out
		if !utils.System.FileExistsAndIsReadable(taskConfigFile) {
			return nil, errors.New("delete-all flag can only be used if tasks have already been scheduled. Please run 'gpservice task schedule --config-file /path/to/task.yaml' to schedule tasks")
		}
	}

	// Load and Validate the configuration file
	var taskConfigOptionList []task_utils.Task
	if userTaskConfigurationPath != "" {
		if !utils.System.FileExistsAndIsReadable(userTaskConfigurationPath) {
			return nil, fmt.Errorf("task configuration file not found at %s", userTaskConfigurationPath)
		}

		// Error out if any duplicate task name found or configuration is invalid
		_, err := task_utils.GetTaskConfigurationMapList(userTaskConfigurationPath)
		if err != nil {
			return nil, err
		}

		// Load the new task configuration file
		taskConfigOptionList, err = task_utils.LoadTaskConfigurationFile(userTaskConfigurationPath)
		if err != nil {
			return nil, err
		}
	}

	// Validate the task name present in pause tasks list flag
	if len(taskConfigOptionList) > 0 && len(pauseTaskList) > 0 {
		task_utils.RemoveDuplicatesAndTrimList(pauseTaskList)

		// Verify task name is valid for initial configuration
		gplog.Verbose("Validating the pause list %+#v", strings.Join(pauseTaskList, ","))
		// Validate the task name given as part of the pause flag are valid task present in task configuration file
		err := task_utils.ValidateTaskList(pauseTaskList, userTaskConfigurationPath)
		if err != nil {
			return nil, fmt.Errorf("pause list must contain valid task names from the provided task configuration file but failed with error: %w", err)
		}
	}

	// For Reconfiguration, bail out if the pause flag contains any task name from old configuration file
	// and also if both new and old configurations have same contents
	if len(taskConfigOptionList) > 0 {
		if utils.System.FileExistsAndIsReadable(taskConfigFile) {
			err := doValidateConfigurationUpdate(userTaskConfigurationPath, pauseTaskList)
			if err != nil {
				return nil, err
			}
		}
	}

	gplog.Verbose("Successfully passed validation check")

	return taskConfigOptionList, nil
}

func InitializeTasks(taskConfigOptionList []task_utils.Task, userTaskConfigurationPath string, pauseTaskList []string, pauseAllTasksFlag bool) error {
	gplog.Verbose("Running initial configuration setup")

	// For initial configuration the task configuration file should contain atleast one valid task
	if len(taskConfigOptionList) == 0 {
		return errors.New("task configuration file should contain atleast one valid task but found zero or empty")
	}

	// Bail out here if gpservice has orphaned task. This might happen if user manually delete the
	// internal copy of task configuration file and then run schedule with the same configuration file.
	// Then configuration attempt is treated as initial attempt.
	// bail out if there is any Scheduled tasks
	scheduledTaskList, pausedTaskList, err := GetScheduledAndPreviouslyPausedTasks()
	if err != nil {
		return fmt.Errorf("failed to get previously scheduled and paused tasks: %w", err)
	}

	if len(scheduledTaskList) > 0 || len(pausedTaskList) > 0 {
		return fmt.Errorf("found orphaned task %s %s in gpservice. "+
			"This can occur if internal copy of task configuration file is deleted without"+
			" using `gpservice task schedule` to delete gracefully as per the standard workflow.",
			strings.Join(scheduledTaskList, ","), strings.Join(pausedTaskList, ","))
	}

	err = displayContentInPrettyFormatWithAck(taskConfigOptionList, true)
	if err != nil {
		if errors.Is(err, abortError) {
			gplog.Info("User aborted the operation")
			userAbortedOperation = true
			return nil
		}
		return err
	}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// Save the service configuration file
	err = utils.CopyToReadOnlyFile(taskConfigFile, userTaskConfigurationPath)
	if err != nil {
		return fmt.Errorf("failed to copy task configuration file to %s: %w", taskConfigFile, err)
	}
	gplog.Verbose("Successfully saved service configuration file")

	// If Pause flag is passed then pause all the configured tasks
	if pauseAllTasksFlag {
		gplog.Verbose("Paused task list : %s", pauseTaskList)
		gplog.Info("All the configured tasks are paused on request")
		return nil
	}

	// Schedule all the configured task if there is no explicit request to Pause
	var taskNameList []string
	for _, task := range taskConfigOptionList {
		taskNameList = append(taskNameList, task.Name)
	}

	if len(taskNameList) == len(pauseTaskList) {
		gplog.Info("All the configured tasks are paused on request")
		return nil
	}

	// dump the pause tasklist, since scheduled task list is dumped as part of schedule rpc
	if len(pauseTaskList) > 0 {
		gplog.Verbose("Paused task list : %s", pauseTaskList)
	}

	// Now Schedule the remaining task
	newTaskScheduleRequest := make(map[string][]string)
	newTaskScheduleRequest[task_utils.ADD.String()] = taskNameList
	err = DoCallScheduleRPCHandler(newTaskScheduleRequest, nil, nil, pauseTaskList, pauseAllTasksFlag)
	if err != nil {
		return err
	}

	gplog.Info("Successfully scheduled gpservice tasks")
	return nil
}

func displayContentInPrettyFormatWithAck(taskConfigOptionList []task_utils.Task, isAddContent bool) error {
	if isAddContent {
		gplog.Info("%s", yellow("Adding below configuration content"))
	} else {
		gplog.Info("%s", yellow("Removing below configuration content"))
	}

	for _, task := range taskConfigOptionList {
		taskYamlData, err := yaml.Marshal(task)
		if err != nil {
			return fmt.Errorf("failed to marshal task %v with error %w ", task, err)
		}

		if isAddContent {
			printDiff("", string(taskYamlData))
			fmt.Println()
		} else {
			printDiff(string(taskYamlData), "")
			fmt.Println()
		}
	}

	// Take acknowledgement from the user to update the task configuration file with the new configuration
	isContinue := ui.AskUserYesOrNo("Do you want to continue (y/n)? ")
	if !isContinue {
		userAbortedOperation = true
		return fmt.Errorf("error when taking acknowledgement from the user: %w", abortError)
	}

	return nil
}

func DoCallScheduleRPCHandler(arg map[string][]string, scheduleTaskList []string, pausedTaskList []string, pauseTaskList []string, pauseAllTasksFlag bool) error {
	gplog.Debug("Received task lists %v and Scheduled tasks %v", arg, strings.Join(scheduleTaskList, ","))
	newTaskScheduleRequest := make(map[string]*idl.TasksNameList)

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// ADD
	if addTaskList, isFound := arg[task_utils.ADD.String()]; isFound {
		if pauseAllTasksFlag {
			// Load the task configuration file
			configTaskOptions, err := task_utils.LoadTaskConfigurationFile(taskConfigFile)
			if err != nil {
				return err
			}

			for i := range configTaskOptions {
				//walk through configTaskOptions to get the task list
				pauseTaskList = append(pauseTaskList, configTaskOptions[i].Name)
			}
		}

		if len(pauseTaskList) > 0 {
			gplog.Verbose("Paused task list : %s", pauseTaskList)
		}

		listAdd := task_utils.FilterTasksForAddition(pauseTaskList, addTaskList)
		if len(listAdd) > 0 {
			newTaskScheduleRequest[task_utils.ADD.String()] = &idl.TasksNameList{TaskList: listAdd}
		}
	}

	//UPDATE
	if updateTaskList, isFound := arg[task_utils.UPDATE.String()]; isFound {
		listUpdate := task_utils.FilterTasksForUpdate(scheduleTaskList, updateTaskList)
		if len(listUpdate) > 0 {
			newTaskScheduleRequest[task_utils.UPDATE.String()] = &idl.TasksNameList{TaskList: listUpdate}
		}
	}

	//DELETE
	if deleteTaskList, isFound := arg[task_utils.DELETE.String()]; isFound {
		listDelete := task_utils.FilterTasksForDelete(pausedTaskList, deleteTaskList)
		if len(listDelete) > 0 {
			newTaskScheduleRequest[task_utils.DELETE.String()] = &idl.TasksNameList{TaskList: listDelete}
		}
	}

	// There will be no task ,if there is only delete action on task configuration
	// or an update for non-scheduled tasks
	if len(newTaskScheduleRequest) == 0 {
		gplog.Verbose("No action required from gpservice since the schedule request is empty")
		return nil
	}

	// Now Schedule all the task except task that are not listed in pause task flags
	err = DoCallScheduleRPC(newTaskScheduleRequest)
	if err != nil {
		return err
	}

	return nil
}

func displayScheduleRequestPretty(request map[string]*idl.TasksNameList) {
	var outputBuf bytes.Buffer

	for action, list := range request {
		outputBuf.WriteString(fmt.Sprintf("%8s : %#v \n", action, strings.Join(list.TaskList, ",")))
	}
	gplog.Verbose("Calling gpservice to schedule following task actions:\n%s", outputBuf.String())
}

func GetScheduleRequestMaxTaskNameLength(request map[string]*idl.TasksNameList) int {
	maxTaskNameLength := 0
	currentMaxLength := 0
	for _, list := range request {
		currentMaxLength = task_utils.GetMaxStringLengthOfSlice(list.TaskList)
		if maxTaskNameLength < currentMaxLength {
			maxTaskNameLength = currentMaxLength
		}
	}
	return maxTaskNameLength
}

func processScheduleResponse(request map[string]*idl.TasksNameList, response map[string]*idl.ScheduleReturnStatus) error {
	// walkthrough the result and check if any action failed
	isTaskActionFailed := false
	maxTaskNameLength := GetScheduleRequestMaxTaskNameLength(request)
	var outputBuf bytes.Buffer

	// Check the returned response
	for action, retStatus := range response {
		if retStatus.Status == task_utils.FAILURE {
			isTaskActionFailed = true
			outputBuf.WriteString(fmt.Sprintf("Task %s failed with error:%s\n", action, retStatus.ErrorMsg))
			taskList := request[action]
			// print each task status if available
			for index, status := range retStatus.TaskReturnStatus {
				if status.Status == task_utils.FAILURE {
					outputBuf.WriteString(fmt.Sprintf("%-*s : %s - %s\n", maxTaskNameLength, taskList.TaskList[index], status.Status, status.ErrorMsg))
				} else {
					outputBuf.WriteString(fmt.Sprintf("%-*s : %s\n", maxTaskNameLength, taskList.TaskList[index], status.Status))
				}

			}
		} else {
			outputBuf.WriteString(fmt.Sprintf("Task %s is successful with below status\n", action))
			taskList := request[action]
			// print each task status if available
			for index, status := range retStatus.TaskReturnStatus {
				outputBuf.WriteString(fmt.Sprintf("%-*s : %s\n", maxTaskNameLength, taskList.TaskList[index], status.Status))
			}
		}
	}

	if isTaskActionFailed {
		return fmt.Errorf("schedule operation failed on one or more requested task actions :\n%s", outputBuf.String())
	}

	gplog.Verbose("service response is\n%s", outputBuf.String())

	return nil
}

func DoCallScheduleRPC(req map[string]*idl.TasksNameList) error {
	displayScheduleRequestPretty(req)

	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	var result *idl.ScheduleTasksReply
	result, err = client.ScheduleTasks(context.Background(), &idl.ScheduleTasksRequest{ScheduleRequestArg: req})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return utils.NewHelpErr(fmt.Errorf("failed to call schedule rpc: %w", err),
				"gpservice must be running to schedule the configured task. If it is not, start the services using the 'gpservice start' command. "+
					"Then Please use 'gpservice task resume' to schedule the task")
		}
		return fmt.Errorf("failed to call schedule task rpc:%w", err)
	}

	err = processScheduleResponse(req, result.ReturnStatus)
	if err != nil {
		return err
	}

	return nil
}

func GetScheduledAndPreviouslyPausedTasks() ([]string, []string, error) {
	var pausedTaskList, scheduledTaskList []string
	result, err := DoCallGetTaskStatusRPC(false)
	if err != nil {
		return nil, nil, fmt.Errorf("error fetching service status to get scheduled and paused task list: %w", err)
	}

	if result != nil && len(result.TaskStatus) > 0 {
		// create the Scheduled  and paused task list
		for name, status := range result.TaskStatus {
			if status.RunInstanceList[0].ScheduleState == "Paused" {
				pausedTaskList = append(pausedTaskList, name)
				continue
			}
			scheduledTaskList = append(scheduledTaskList, name)
		}
	}

	if len(pausedTaskList) > 0 {
		gplog.Debug("Scheduled task list : %s", scheduledTaskList)
	}
	if len(pausedTaskList) > 0 {
		gplog.Debug("Paused task list : %s", pausedTaskList)
	}

	return scheduledTaskList, pausedTaskList, nil
}

func DeleteTasks() error {
	// bail out if there is any Scheduled tasks
	scheduledTaskList, pausedTaskList, err := GetScheduledAndPreviouslyPausedTasks()
	if err != nil {
		return err
	}

	if len(scheduledTaskList) > 0 {
		return fmt.Errorf("cannot delete scheduled tasks %s because they are not paused. Please run the pause command and then re-run this command", "\""+strings.Join(scheduledTaskList, "\", \"")+"\"")
	}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// Load the old configuration file
	oldTaskConfigOptionList, err := task_utils.LoadTaskConfigurationFile(taskConfigFile)
	if err != nil {
		return err
	}

	err = displayContentInPrettyFormatWithAck(oldTaskConfigOptionList, false)
	if err != nil {
		if !errors.Is(err, abortError) {
			userAbortedOperation = true
			return err
		}
		gplog.Info("User aborted the task cleanup operation")
		return nil
	}

	// Remove the paused task entry from the gpservice task manager
	if len(pausedTaskList) > 0 {
		deletePausedTaskRequest := map[string]*idl.TasksNameList{
			task_utils.DELETE.String(): {TaskList: pausedTaskList},
		}

		err = DoCallScheduleRPC(deletePausedTaskRequest)
		if err != nil {
			return err
		}
	}

	// If there is zero task in new task configuration then delete the old configuration,
	// since no point in having empty task configuration file.
	err = utils.System.Remove(taskConfigFile)
	if err != nil {
		return fmt.Errorf("failed to delete old task configuration file %s : %s", taskConfigFile, err.Error())
	}

	gplog.Info("Successfully cleaned up the task configuration")
	return nil
}

// task Configuration updates handles then below 3 actions
// 1. Delete
// 2. Update
// 3. Add
func UpdateTasks(userTaskConfigurationPath string, pauseTaskList []string, pauseAllTasksFlag bool) error {
	gplog.Info("Attempting to update existing task configuration with the new configuration")

	// Get the Scheduled and previously paused task list
	scheduledTaskList, pausedTaskList, err := GetScheduledAndPreviouslyPausedTasks()
	if err != nil {
		return err
	}

	// check if there is any Scheduled task running and error out if it is deleted.
	err = ValidateTasksToDeleteScheduledTask(scheduledTaskList, userTaskConfigurationPath)
	if err != nil {
		return err
	}

	// print the diff in pretty format
	tasksByActionsMap, err := displayAndGetTaskConfigDiffWithAck(userTaskConfigurationPath)
	if err != nil {
		if errors.Is(err, abortError) {
			userAbortedOperation = true
			gplog.Info("User aborted the operation")
			return nil
		}
		return err
	}

	for action, list := range tasksByActionsMap {
		if action != "NA" {
			gplog.Verbose("Summary of changed task configuration for %s: %#v", action, strings.Join(list, ","))
		}
	}

	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return err
	}

	// copy new config
	err = utils.CopyToReadOnlyFile(taskConfigFile, userTaskConfigurationPath)
	if err != nil {
		return err
	}
	gplog.Verbose("Successfully saved the new service configuration file")

	// Now Schedule all the task except task that are listed in pause task flags
	// FIXME : Need to revert back the old configuration file if RPC for update fails
	err = DoCallScheduleRPCHandler(tasksByActionsMap, scheduledTaskList, pausedTaskList, pauseTaskList, pauseAllTasksFlag)
	if err != nil {
		return err
	}

	gplog.Info("Successfully updated the new task configuration file")
	return nil
}

// Check any scheduled task is being deleted in the new configuration without pausing it.
// Error out if found one/more.
func ValidateTasksToDeleteScheduledTask(scheduledTaskList []string, userTaskConfigurationPath string) error {
	gplog.Info("Checking if any scheduled tasks are being deleted")

	// If there is no scheduled task then return
	if len(scheduledTaskList) == 0 {
		return nil
	}

	// Read the new task configuration
	newTaskConfigMap, err := task_utils.GetTaskConfigurationMapList(userTaskConfigurationPath)
	if err != nil {
		return err
	}

	// Iterate over a scheduled task list to know any running tasks being deleted in the new task configuration file.
	var deletedTaskList []string
	for _, name := range scheduledTaskList {
		if _, exists := newTaskConfigMap[name]; !exists {
			deletedTaskList = append(deletedTaskList, name)
		}
	}

	if len(deletedTaskList) != 0 {
		return fmt.Errorf("Task(s) %[1]s are currently scheduled and hence cannot be deleted. "+
			"Please pause the task(s) using 'gpservice task pause --name %[1]s' and then re-run this command", strings.Join(deletedTaskList, ","))
	}

	return nil
}

func GetTaskWithActionMappingList(oldTaskConfig []task_utils.Task, newTaskConfig []task_utils.Task) ([]TaskAction, error) {
	var taskActions []TaskAction

	newTaskConfigList := make(map[string]task_utils.Task)
	for _, task := range newTaskConfig {
		newTaskConfigList[task.Name] = task
	}

	// Iterate over old oldTask configurations and check if any oldTask is updated/deleted in new oldTask configurations.
	for _, oldTask := range oldTaskConfig {
		// check if old config oldTask exists in new configuration
		newTask, isTaskFound := newTaskConfigList[oldTask.Name]
		if isTaskFound {
			// If change in oldTask parameters then add to the appropriate list
			if newTask.Equals(oldTask) { //NA
				taskActions = append(taskActions, TaskAction{name: oldTask.Name, action: task_utils.NONE})
			} else { // UPDATE
				taskActions = append(taskActions, TaskAction{name: oldTask.Name, action: task_utils.UPDATE})
			}

			// delete the oldTask from new oldTask config list, so that at the end we are left with new tasks only
			delete(newTaskConfigList, oldTask.Name)
		} else { // DELETE
			taskActions = append(taskActions, TaskAction{name: oldTask.Name, action: task_utils.DELETE})
		}
	}

	// Any left-over oldTask in new oldTask configuration list are new tasks addition
	for _, task := range newTaskConfigList { //ADD
		taskActions = append(taskActions, TaskAction{name: task.Name, action: task_utils.ADD})
	}

	return taskActions, nil
}

func DisplayTaskDiffToConsole(taskToActionList []TaskAction, oldTaskConfig []task_utils.Task, newTaskConfig []task_utils.Task) error {
	newTaskConfigListMap := make(map[string]task_utils.Task)
	for _, task := range newTaskConfig {
		newTaskConfigListMap[task.Name] = task
	}

	oldTaskConfigListMap := make(map[string]task_utils.Task)
	for _, task := range oldTaskConfig {
		oldTaskConfigListMap[task.Name] = task
	}

	for _, list := range taskToActionList {
		name := list.name
		oldTaskConfig := oldTaskConfigListMap[name]
		newTaskConfig := newTaskConfigListMap[name]

		oldTaskYamlData, err := yaml.Marshal(oldTaskConfig)
		if err != nil {
			return fmt.Errorf("failed to marshal task %v with error %w ", oldTaskConfig, err)
		}

		newTaskYamlData, err := yaml.Marshal(newTaskConfig)
		if err != nil {
			return fmt.Errorf("failed to marshal task %v with error %w ", newTaskConfig, err)
		}

		switch list.action {
		case task_utils.NONE:
			fmt.Println(yellow(fmt.Sprintf("\nNo Change for Task \"%s\":", name)))
			printDiff(string(oldTaskYamlData), string(newTaskYamlData))
		case task_utils.ADD:
			fmt.Println(yellow(fmt.Sprintf("\nNew Task \"%s\" added:", name)))
			printDiff("", string(newTaskYamlData))
		case task_utils.DELETE:
			fmt.Println(yellow(fmt.Sprintf("\nTask \"%s\" is deleted:", name)))
			printDiff(string(oldTaskYamlData), "")
		case task_utils.UPDATE:
			fmt.Println(yellow(fmt.Sprintf("\nTask \"%s\" has changed:", name)))
			printDiff(string(oldTaskYamlData), string(newTaskYamlData))
		}
	}
	return nil
}

func printDiff(oldDataStr, newDataStr string) {
	gplog.Debug("old configuration:\n %s\n, new configuration:\n %s\n", oldDataStr, newDataStr)

	// New task
	if oldDataStr == "" {
		lines := strings.Split(newDataStr, "\n")
		// Print each line with prefix "+"
		for _, line := range lines {
			if line != "" {
				fmt.Println(green(fmt.Sprintf("+ %s", line)))
			}
		}
		return
	}

	// Deleted task
	if newDataStr == "" {
		lines := strings.Split(oldDataStr, "\n")
		// Print each line with prefix '-', since it is deleted.
		for _, line := range lines {
			if line != "" {
				fmt.Println(red(fmt.Sprintf("- %s", line)))
			}
		}
		return
	}

	// For Update, Generate the diff by creating a new object
	diffObject := diffmatchpatch.New()
	oldStrLines, newStrLines, strlineArray := diffObject.DiffLinesToChars(oldDataStr, newDataStr)
	diffs := diffObject.DiffMain(oldStrLines, newStrLines, false)

	// Convert the differences back to text
	diffText := diffObject.DiffCharsToLines(diffs, strlineArray)

	// Print the diff text with original text
	for _, d := range diffText {
		switch d.Type {
		case diffmatchpatch.DiffEqual:
			fmt.Print(d.Text)
		case diffmatchpatch.DiffDelete:
			printDiff(d.Text, "")
		case diffmatchpatch.DiffInsert:
			printDiff("", d.Text)
		}
	}
}

func displayAndUpdateTaskEnvDiff() error {
	// Collect current environment and show the diff to the user, ask for confirmation
	osEnv := os.Environ()
	sort.Strings(osEnv)
	// skip the items from the os env and update the list
	filteredEnv := task_utils.FilterEnv(osEnv)

	envFilePath, err := task_utils.GetServiceTaskEnvFile()
	if err != nil {
		return err
	}
	// Try reading environment variables from the file
	fileEnv, err := task_utils.ReadFileToArray(envFilePath)
	if err != nil {
		if os.IsNotExist(err) {
			// File does not exist, create it with current environment variables
			gplog.Debug("Service task scheduler environment file is newly created at %s", envFilePath)
			gplog.Debug("Following changes are added to task environment:%s", filteredEnv)

			err = task_utils.WriteArrayToFile(envFilePath, filteredEnv)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
			return nil
		} else {
			utils.LogErrorAndExit(err, 1)
		}
	}

	// For Update, Generate the diff by comparing two environments
	listDiff := task_utils.CompareTwoLists(fileEnv, filteredEnv)

	// Print the diff text with original text

	if len(listDiff.UniqueItemList1) == 0 && len(listDiff.UniqueItemList2) == 0 {
		gplog.Info("No changes were identified in the scheduled task environment file")
		return nil
	} else {
		gplog.Info("Following changes are updated to task environment:")
		// Print deleted variables
		for _, envVar := range listDiff.UniqueItemList1 {
			fmt.Println(red(fmt.Sprintf("- %s", envVar)))
		}

		// Print newly added env variables
		for _, envVar := range listDiff.UniqueItemList2 {
			fmt.Println(green(fmt.Sprintf("+ %s", envVar)))
		}
	}

	err = task_utils.WriteArrayToFile(envFilePath, filteredEnv)
	if err != nil {
		utils.LogErrorAndExit(err, 1)
	}
	return nil
}

func displayAndGetTaskConfigDiffWithAck(userTaskConfigurationPath string) (map[string][]string, error) {
	gplog.Info("Identified below task configuration changes with the new configuration")
	configActionToTaskListMap := make(map[string][]string)
	taskConfigFile, err := task_utils.GetTaskConfigFilepath()
	if err != nil {
		return nil, err
	}

	// Read the old task configuration file
	oldTaskConfig, err := task_utils.LoadTaskConfigurationFile(taskConfigFile)
	if err != nil {
		return nil, fmt.Errorf("failed to read old task configuration: %w", err)
	}

	// Read new task configuration file
	newTaskConfig, err := task_utils.LoadTaskConfigurationFile(userTaskConfigurationPath)
	if err != nil {
		return nil, fmt.Errorf("failed to read new task configuration: %w", err)
	}

	// Get the task diff list
	taskActionList, err := GetTaskWithActionMappingList(oldTaskConfig, newTaskConfig)
	if err != nil {
		return nil, err
	}

	// display the diff to console
	err = DisplayTaskDiffToConsole(taskActionList, oldTaskConfig, newTaskConfig)
	if err != nil {
		return nil, err
	}

	// Take acknowledgement from the user to update the task configuration file with the new configuration
	isContinue := ui.AskUserYesOrNo("Do you want to continue (y/n)? ")
	if !isContinue {
		userAbortedOperation = true
		return nil, abortError
	}

	// create a configActionToTaskListMap
	for _, list := range taskActionList {
		configActionToTaskListMap[list.action.String()] = append(configActionToTaskListMap[list.action.String()], list.name)
	}

	return configActionToTaskListMap, nil
}
