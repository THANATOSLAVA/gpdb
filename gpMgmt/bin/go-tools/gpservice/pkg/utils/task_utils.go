package utils

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/constants"

	"github.com/robfig/cron/v3"

	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	LoadTaskConfigurationFile = LoadTaskConfigurationFileFn
	FilterTasksForAddition    = FilterTasksForAdditionFn
	FilterTasksForUpdate      = FilterTasksForUpdateFn
	FilterTasksForDelete      = FilterTasksForDeleteFn
	GetServiceTaskConfigPath  = GetServiceTaskConfigPathFn
)

type TaskScheduleAction int

const (
	NONE TaskScheduleAction = iota
	ADD
	DELETE
	UPDATE
)

func (ts TaskScheduleAction) String() string {
	return [...]string{"NA", "ADD", "DELETE", "UPDATE"}[ts]
}

// Initially all the scheduled task execution will have "Not Started".
// Based on their execution state further state is assigned.
type TaskExecutionState int

const (
	NA TaskExecutionState = iota
	NOT_STARTED
	RUNNING
	FAILED
	SUCCEEDED
)

func (ts TaskExecutionState) String() string {
	return [...]string{"NA", "Not Started", "Running", "Failed", "Succeeded"}[ts]
}

type TaskScheduleState int

const (
	PAUSED TaskScheduleState = iota
	SCHEDULED
)

func (ts TaskScheduleState) String() string {
	return [...]string{"Paused", "Scheduled"}[ts]
}

// TaskOperationStatus
const (
	FAILURE = "FAILURE"
	SUCCESS = "SUCCESS"
)

// Required task configuration parameters collected from the user
type Task struct {
	// Mandatory parameter and should be unique
	// Current hard limitation is maximum 80 characters (alpha-numeric characters, space,underscore)
	Name string `yaml:"name"`
	// Optional parameter to be triggered before running the gp command
	PreHook string `yaml:"pre_hook,omitempty"`
	// Mandatory parameter to be triggered after running the pre-hook command
	GpCmd string `yaml:"cmd"`
	// Optional parameter to run after running the gp command
	PostHook string `yaml:"post_hook,omitempty"`
	// Optional parameter to log command stderr in log file
	LogCommandError *bool `yaml:"log_command_error,omitempty"`
	// Optional parameter to log command stdout in log file
	LogCommandOutput *bool `yaml:"log_command_output,omitempty"`
	// Mandatory parameter.Standard cron job style schedule.See cron docs.
	Schedule string `yaml:"schedule"`
}

func (task *Task) Equals(otherTask Task) bool {
	return task.Name == otherTask.Name &&
		task.PreHook == otherTask.PreHook &&
		task.GpCmd == otherTask.GpCmd &&
		task.PostHook == otherTask.PostHook &&
		((task.LogCommandError == nil && otherTask.LogCommandError == nil) ||
			(task.LogCommandError != nil && otherTask.LogCommandError != nil && *task.LogCommandError == *otherTask.LogCommandError)) &&
		((task.LogCommandOutput == nil && otherTask.LogCommandOutput == nil) ||
			(task.LogCommandOutput != nil && otherTask.LogCommandOutput != nil && *task.LogCommandOutput == *otherTask.LogCommandOutput)) &&
		task.Schedule == otherTask.Schedule
}

// if both lists are empty, return true.
// Since reflect.DeepEqual also returns true and good to follow their design
func AreTasksEqual(taskList1, taskList2 []Task) bool {
	if len(taskList1) != len(taskList2) {
		return false
	}

	// Check each element's equality
	for index, item := range taskList1 {
		if !item.Equals(taskList2[index]) {
			return false
		}
	}

	return true
}

// Validate the service task configuration parameters
// Only Mandatory fields are validated here.
// TODO: For optional parameters if it requires any validation needs to be added here.
func (c *Task) ValidateTaskOptions() error {
	// check task name is not empty
	// Currently the task name is limited to 80 characters.
	// Can also be increased, but 80 characters seems good value.
	// FIXME: Check if there should be any limitation on task name length
	if strings.TrimSpace(c.Name) == "" || len(strings.TrimSpace(c.Name)) > 80 {
		return errors.New("task name cannot be empty and should be within 80 characters")
	}

	// Check if the string contains only AlphaNumeric characters, underscore and space.
	// task name can contain only AlphaNumeric characters, underscore and space.
	// FIXME : Check if task name should be restricted for some characters or not
	pattern := "^[a-zA-Z0-9_ -]+$"
	re := regexp.MustCompile(pattern)
	if !re.MatchString(c.Name) {
		return errors.New("task name should contain only alphanumeric characters with spaces, hyphen and underscores")
	}

	// check the main task command is provided or not
	if strings.TrimSpace(c.GpCmd) == "" {
		return errors.New("Main task command cannot be empty")
	}

	// check schedule is not empty and validate schedule is correct or not
	if strings.TrimSpace(c.Schedule) == "" {
		return errors.New("schedule cannot be empty")
	}

	// Parse and validate the cron expression
	_, err := cron.ParseStandard(c.Schedule)
	if err != nil {
		return fmt.Errorf("schedule should be a valid cron expression: %w", err)
	}

	return nil
}

// If any one of the task configuration validation fails then the whole task configuration
// file is treated as a invalid.
func LoadTaskConfigurationFileFn(serviceConfigFilePath string) ([]Task, error) {
	var fileStatus string
	if serviceConfigFilePath == GetServiceTaskConfigPath() {
		fileStatus = "existing"
	} else {
		fileStatus = "updated"
	}
	gplog.Debug("Loading %s service task configuration file from %s ", fileStatus, serviceConfigFilePath)

	var taskList []Task
	err := ReadYamlFile(&taskList, serviceConfigFilePath)
	if err != nil {
		return taskList, fmt.Errorf("error loading task configuration file %s: %w", serviceConfigFilePath, err)
	}

	// Validate the config parameters for all the tasks
	validationErrorMsg := strings.Builder{}
	for _, task := range taskList {
		// Validate the config parameters
		err = task.ValidateTaskOptions()
		if err != nil {
			validationErrorMsg.WriteString(fmt.Sprintf("configuration validation of task %s failed: %v", task.Name, err))
		}
	}

	if validationErrorMsg.Len() != 0 {
		return taskList, fmt.Errorf("%s", validationErrorMsg.String())
	}

	// Configuration is valid
	gplog.Debug("Successfully validated the %s service task configuration file", fileStatus)

	return taskList, nil
}

func GetTaskConfigurationMapList(taskConfigFilePath string) (map[string]Task, error) {
	tasksByName := make(map[string]Task)

	// Load the config file and get the task configuration options
	configTaskOptions, err := LoadTaskConfigurationFile(taskConfigFilePath)
	if err != nil {
		return tasksByName, err
	}

	// Results for all task in configuration file
	duplicateTaskList := []string{}
	for _, taskConfig := range configTaskOptions {
		if _, isTaskFound := tasksByName[taskConfig.Name]; isTaskFound {
			duplicateTaskList = append(duplicateTaskList, taskConfig.Name)
		}
		tasksByName[taskConfig.Name] = taskConfig
	}
	// Error out if the same task name is given twice
	if len(duplicateTaskList) > 0 {
		return nil, fmt.Errorf("task name should be unique but found duplicate task name %s in the task configuration file", "\""+strings.Join(duplicateTaskList, "\", \"")+"\"")
	}

	return tasksByName, nil
}

func GetFilteredTaskConfigurationMapList(taskConfigFilePath string, filterList []string) (map[string]Task, error) {
	allConfigs, err := GetTaskConfigurationMapList(taskConfigFilePath)
	if err != nil {
		return nil, err
	}

	filteredConfigs := make(map[string]Task)
	for _, taskName := range filterList {
		if _, found := allConfigs[taskName]; found {
			filteredConfigs[strings.TrimSpace(taskName)] = allConfigs[taskName]
		} else {
			return nil, fmt.Errorf("invalid task name provided: %s", taskName)
		}
	}

	return filteredConfigs, nil
}

func ValidateTaskList(taskList []string, taskConfigFilePath string) error {
	// if task list is empty then bail out here itself
	if len(taskList) == 0 {
		return errors.New("given task list is empty")
	}

	if taskConfigFilePath == "" {
		return errors.New("task configuration file path is empty")
	}

	// Load the config file and get the task list
	taskFileConfigMap, err := GetTaskConfigurationMapList(taskConfigFilePath)
	if err != nil || len(taskFileConfigMap) == 0 {
		return fmt.Errorf("error fetching task configuration: %w", err)
	}

	// Slice to store the keys for debugging purposes
	var taskNameListInMap []string
	for key := range taskFileConfigMap {
		taskNameListInMap = append(taskNameListInMap, key)
	}

	gplog.Verbose("validating received task list %+#v in configuration task list %+#v",
		strings.Join(taskList, ","), strings.Join(taskNameListInMap, ","))
	// Iterate through all task and if found any task not valid, throw an error
	for _, taskName := range taskList {
		gplog.Debug("validating task %s in task List %+#v", taskName, taskNameListInMap)

		if _, isTaskFound := taskFileConfigMap[strings.TrimSpace(taskName)]; !isTaskFound {
			return fmt.Errorf("could not find a scheduled task with name '%s'", taskName)
		}
	}
	gplog.Verbose("Successfully validated the given task list")

	return nil
}

type ListComparisionResult struct {
	Intersection    []string
	UniqueItemList1 []string
	UniqueItemList2 []string
}

func CompareTwoLists(list1, list2 []string) ListComparisionResult {
	// If list1 is empty then return list 2
	if len(list1) == 0 {
		return ListComparisionResult{
			Intersection:    []string{},
			UniqueItemList1: []string{},
			UniqueItemList2: list2,
		}
	} else if len(list2) == 0 {
		return ListComparisionResult{
			Intersection:    []string{},
			UniqueItemList1: list1,
			UniqueItemList2: []string{},
		}
	}

	// Create maps to store the elements of the slices
	map1 := make(map[string]bool)
	map2 := make(map[string]bool)

	// Fill the maps with elements from the slices
	for _, item := range list1 {
		map1[item] = true
	}
	for _, item := range list2 {
		map2[item] = true
	}

	// Initialize slices for the result
	intersection := []string{}
	differenceInlist1 := []string{}
	differenceInlist2 := []string{}

	// Find intersection and difference from list1
	for _, item := range list1 {
		if map2[item] {
			intersection = append(intersection, item)
		} else {
			differenceInlist1 = append(differenceInlist1, item)
		}
	}

	// Find difference from slice2
	for _, item := range list2 {
		if !map1[item] {
			differenceInlist2 = append(differenceInlist2, item)
		}
	}

	gplog.Debug("List comparision result : intersection{%v}, list1List{%v}, list2List{%v}",
		intersection, differenceInlist1, differenceInlist2)
	return ListComparisionResult{
		Intersection:    intersection,
		UniqueItemList1: differenceInlist1,
		UniqueItemList2: differenceInlist2,
	}
}

func FilterTasksForAdditionFn(pauseTasks []string, addTasks []string) []string {
	result := CompareTwoLists(addTasks, pauseTasks)
	return result.UniqueItemList1
}

func FilterTasksForUpdateFn(scheduledTaskList []string, updatedTaskConfigList []string) []string {
	result := CompareTwoLists(scheduledTaskList, updatedTaskConfigList)
	return result.Intersection
}

func FilterTasksForDeleteFn(scheduledTaskList []string, updatedTaskConfigList []string) []string {
	result := CompareTwoLists(scheduledTaskList, updatedTaskConfigList)
	return result.Intersection
}

// This is used to align all task entries for logging.
// The maximum character length is set to the length of the longest task name in the task name list.
// task1      : SUCCESS
// task_name2 : FAILURE
func GetMaxStringLengthOfSlice(stringList []string) int {
	maxLength := 0
	for _, str := range stringList {
		if len(str) > maxLength {
			maxLength = len(str)
		}
	}
	return maxLength
}

func GetTaskList(taskConfigOptionList []Task) []string {
	taskList := []string{}
	for _, taskConfig := range taskConfigOptionList {
		taskList = append(taskList, taskConfig.Name)
	}
	return taskList
}

func ResetFilterTasksForAddition() {
	FilterTasksForAddition = FilterTasksForAdditionFn
}

func ResetFilterTasksForUpdateFn() {
	FilterTasksForUpdate = FilterTasksForUpdateFn
}

func ResetLoadTaskConfigurationFile() {
	LoadTaskConfigurationFile = LoadTaskConfigurationFileFn
}

func RemoveDuplicatesAndTrimList(list []string) {
	listMap := make(map[string]bool)
	duplicates := []string{}
	// Keeps track of the next index to overwrite in the original slice
	index := 0

	for _, str := range list {
		trimmedStr := strings.TrimSpace(str)
		if _, exists := listMap[trimmedStr]; !exists && trimmedStr != "" {
			listMap[trimmedStr] = true
			// Overwrite the slice in-place and move to next index
			list[index] = trimmedStr
			index++
		} else {
			duplicates = append(duplicates, trimmedStr)
		}
	}

	// Resize the original slice to remove extra elements
	list = list[:index] //nolint

	if len(duplicates) > 0 {
		gplog.Info("Ignored duplicate task %#v that appeared more than once and counted as a single entry",
			strings.Join(duplicates, ","))
	}
}

func CheckInSkipList(inputVar string) bool {
	// List of the env variables to be skipped
	skipList := []string{
		"LDFLAGS", "SSH", "TERM", "SHELL", "CPPFLAGS", "TMPDIR", "OLDPWD", "CURRENT_SRC_DIR", "USER", "PWD", "HOME", "SECURITY", "BASH_FUNC",
	}
	for _, filterVar := range skipList {
		if strings.HasPrefix(inputVar, filterVar) {
			return true
		}
	}
	return false
}

// ReadFileToArray reads the content of a file into a string array.
func ReadFileToArray(filePath string) ([]string, error) {
	file, err := os.Open(filePath)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	var lines []string
	for scanner.Scan() {
		lines = append(lines, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return lines, nil
}

// WriteArrayToFile writes an array of strings to a file.
func WriteArrayToFile(filePath string, content []string) error {
	file, err := os.Create(filePath)
	if err != nil {
		return err
	}
	defer file.Close()

	writer := bufio.NewWriter(file)
	for _, line := range content {
		_, err := writer.WriteString(line + "\n")
		if err != nil {
			return err
		}
	}
	return writer.Flush()
}

func FilterEnv(env []string) []string {
	var filteredEnv []string
	for _, item := range env {
		if strings.Contains(item, "\n") {
			gplog.Debug("Unsupported multiline env variable skipped:%s", item)
			continue
		}
		parts := strings.SplitN(item, "=", 2)
		if len(parts) == 2 {
			key := parts[0]
			value := parts[1]
			if !CheckInSkipList(key) {
				if strings.Contains(value, " ") {
					value = fmt.Sprintf("\"%s\"", value)
				}
				filteredEnv = append(filteredEnv, fmt.Sprintf("%s=%s", key, value))
			}
		}
	}
	return filteredEnv
}

// GetServiceTaskConfigPathFn returns the path of greenplum config directory
// TODO to move this function to greenplum library and rename as GetConfigDir
func GetServiceTaskConfigPathFn() string {
	baseDir, err := GetBaseDir()
	if err != nil {
		//TODO to return proper error and handle error in parent if this fails
		gplog.Error("while getting greenplum base directory: %s", err.Error())
		return "/nonexistent-path"
	}

	return filepath.Join(baseDir, constants.GPDBConfigDirName, constants.TaskConfigFileName)
}

/*
GetBaseDir returns greenplum base directory
This function is exact copy of GetBaseDir:pkg/greenplum/utils.go
A copy is made to avoid circular dependency insertion of utils and greenplum packages.
TODO To remove this function and refactor to resolve circular dependency
*/
func GetBaseDir() (string, error) {
	var baseDir string
	var err error

	value, ok := os.LookupEnv(constants.GPDBBaseHomeEnv)
	if !ok {
		baseDir, err = System.UserHomeDir()
		if err != nil {
			return "", fmt.Errorf("failed to get GPDB base directory: %w", err)
		}
	} else {
		baseDir = strings.TrimSpace(value)
		if value == "" {
			return "", fmt.Errorf("value for GREENPLUM_BASE_HOME environment variable cannot be empty")
		}
	}

	return filepath.Join(baseDir, fmt.Sprintf("greenplum-%d", constants.GPDBMajorVersion)), nil
}
