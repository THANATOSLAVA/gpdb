package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/greenplum-db/gpdb/gpservice/pkg/task_utils"

	"time"

	"github.com/greenplum-db/gpdb/gpservice/pkg/program"

	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"

	"github.com/greenplum-db/gpdb/gpservice/idl"
	config "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
	"github.gwd.broadcom.net/TNZ/gp-common-go-libs/gplog"
)

var (
	DoCallPauseTasksRPC = DoCallPauseTasksRPCFn
)

const (
	minPauseTimeoutValue = 1 * time.Minute
	maxPauseTimeoutValue = 2400 * time.Hour
)

func PauseTaskCmd() *cobra.Command {
	var allTasksFlag, forcePause, gracefulPause bool
	var namesFlag []string
	var pauseTimeout time.Duration

	pauseCmd := &cobra.Command{
		Use:   "pause",
		Short: "Pause the scheduled gpservice tasks",
		Args:  cobra.NoArgs,
		Example: `Pause scheduled task
## Single Task:
To pause single task say sample_task1, pass the task name to --name option
$ gpservice task pause --name sample_task1

## Multiple Tasks:
To pause multiple tasks say sample_task1 and sample_task2, pass the tasks name to --name option
$ gpservice task pause --name "sample_task1,sample_task2"
NOTE: Pause operation is performed sequentially in the order of the given task list.

To pause all the scheduled tasks
$ gpservice task pause --all

Note: 
There are three pause modes for running tasks:
  1.--graceful: Terminates the running process by sending SIGTERM signal to the running task and then pauses it
  2.--force: Forcefully kills the running process by sending SIGKILL signal to the running task and then pauses it
  3.default(none of the above two flags are specified): Waits until the running task completes and then pauses it
`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case allTasksFlag && len(namesFlag) > 0:
				return errors.New("--all cannot be used together with --name")
			case len(namesFlag) == 0 && !allTasksFlag:
				return errors.New("either --all or --name is required")
			case forcePause && gracefulPause:
				return errors.New("--force and --graceful cannot be used together")
			}
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoPauseTasks(allTasksFlag, gracefulPause, forcePause, namesFlag, pauseTimeout)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	pauseCmd.Flags().BoolVar(&allTasksFlag, "all", false,
		`Specifies that all scheduled tasks needs to be paused.`)
	pauseCmd.Flags().StringSliceVar(&namesFlag, "name", []string{},
		`Specify one or more task that needs to be gracefully paused.`)
	pauseCmd.Flags().BoolVar(&gracefulPause, "graceful", false, "gracefully pause the scheduled task by sending terminate signal"+
		" to running tasks by giving an opportunity for the process to perform any cleanup.")
	pauseCmd.Flags().BoolVar(&forcePause, "force", false, "Force pause the scheduled task by killing all the running tasks "+
		"and the process is terminated immediately without allowing it to clean up")
	pauseCmd.MarkFlagsOneRequired("name", "all")
	pauseCmd.MarkFlagsMutuallyExclusive("name", "all")
	pauseCmd.Flags().DurationVar(&pauseTimeout, "timeout", maxPauseTimeoutValue,
		fmt.Sprintf("Specify how long a pause command should wait to pause the requested tasks. "+
			"Valid units are s, m, and h. The minimum permitted value is %s.",
			minPauseTimeoutValue))
	pauseCmd.MarkFlagsMutuallyExclusive("force", "graceful")
	pauseCmd.Flags().MarkHidden("timeout") //nolint

	return pauseCmd
}

func DoPauseTasks(allTasksFlag, gracefulPause, forcePause bool, namesFlag []string, pauseTimeout time.Duration) error {
	err := doPauseValidation(allTasksFlag, namesFlag, pauseTimeout)
	if err != nil {
		return err
	}

	// Handle the signal
	timeoutCtx, timeoutCancel := context.WithTimeout(context.Background(), pauseTimeout)
	ctx, cancel := context.WithCancel(timeoutCtx)
	defer func() {
		timeoutCancel()
		cancel()
	}()

	program.SetSignalHandler(nil, func() {
		timeoutCancel()
		cancel()
		gplog.Verbose("User interrupted the pause operation")
	})

	err = DoCallPauseTasksRPC(ctx, namesFlag, gracefulPause, forcePause, allTasksFlag)
	if err != nil {
		return err
	}

	return nil
}

func doPauseValidation(allTasksFlag bool, namesFlag []string, pauseTimeout time.Duration) error {
	if pauseTimeout < minPauseTimeoutValue {
		return fmt.Errorf("pause timeout duration must be greater than or equal to %.2f minutes", minPauseTimeoutValue.Minutes())
	}

	err := DoCommonValidation(namesFlag)
	if err != nil {
		return err
	}

	// Bail out early if gpservice is not running.
	isServiceRunning := config.IsGPServiceRunning(serviceConfig)
	if !isServiceRunning {
		return errors.New("gpservice is not running. Please run \"gpservice start\" to start the service and re-run this command")
	}

	return nil
}

func DoCallPauseTasksRPCFn(ctx context.Context, namesFlag []string, gracefulPause, forcePause bool, allTasksFlag bool) error {
	gplog.Verbose("Calling gpservice to pause tasks")

	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	taskStr := "all"
	if !allTasksFlag {
		taskStr = fmt.Sprintf("%+#v", strings.Join(namesFlag, ","))
	}

	var result *idl.PauseTasksReply
	pauseMode := idl.PauseTaskMode_DefaultMode
	if forcePause {
		gplog.Info("forcefully killing %s scheduled task to initiate a pause", taskStr)
		pauseMode = idl.PauseTaskMode_ForceMode
	} else if gracefulPause {
		gplog.Info("gracefully terminating %s scheduled tasks to initiate a pause", taskStr)
		pauseMode = idl.PauseTaskMode_GracefulMode
	} else {
		gplog.Info("Waiting for %s scheduled tasks to complete before pausing", taskStr)
	}

	result, err = client.PauseTasks(ctx, &idl.PauseTasksRequest{PauseMode: pauseMode, TaskList: namesFlag, AllTasksIncluded: allTasksFlag})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return utils.NewHelpErr(fmt.Errorf("failed to call pause rpc: %w", err),
				"gpservice must be running to pause task. If it is not, start the services using the 'gpservice start' command")
		}

		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return errors.New("timeout happened while waiting for tasks to complete")
		} else if errors.Is(ctx.Err(), context.Canceled) {
			gplog.Info("Pause request aborted by the user")
			return nil
		}
		return fmt.Errorf("pause tasks RPC failed with error :%w", err)
	}

	output, succededTasksList, isPauseFailed := FormatReturnStatusWithFailureIndicator(result.TaskStatus)
	if isPauseFailed {
		return fmt.Errorf("failed to pause one or more task:\n%s", output)
	}
	if len(output) == 0 {
		gplog.Info("No Scheduled task found to pause")
	} else {
		gplog.Verbose("service response is:\n%s", output)
		gplog.Info("Successfully paused the gpservice tasks %s", strings.Join(succededTasksList, ", "))
	}

	return nil
}

func FormatReturnStatusWithFailureIndicator(taskStatuses []*idl.TaskStatusResult) (string, []string, bool) {
	tasksList := make([]string, len(taskStatuses))
	var succededTasksList []string
	for i, status := range taskStatuses {
		tasksList[i] = status.Name
	}

	var outputBuf bytes.Buffer
	isCmdFailed := false
	maxTaskNameLength := task_utils.GetMaxStringLengthOfSlice(tasksList)
	for i, outStatus := range taskStatuses {
		outputBuf.WriteString(fmt.Sprintf("%-*s : %s\n", maxTaskNameLength, tasksList[i], outStatus.Status))
		if outStatus.Status == task_utils.FAILURE {
			isCmdFailed = true
			outputBuf.WriteString(fmt.Sprintf("%-*s   Error Message: %s\n", maxTaskNameLength, "", outStatus.ErrorMsg))
		} else {
			succededTasksList = append(succededTasksList, tasksList[i])
		}
	}

	return outputBuf.String(), succededTasksList, isCmdFailed
}
