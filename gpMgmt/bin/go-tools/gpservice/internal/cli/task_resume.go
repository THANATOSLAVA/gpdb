package cli

import (
	"context"
	"errors"
	"fmt"
	"os/signal"
	"strings"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpdb/gpservice/idl"
	"github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	config "github.com/greenplum-db/gpdb/gpservice/pkg/gpservice_config"
	"github.com/greenplum-db/gpdb/gpservice/pkg/utils"
	"github.com/spf13/cobra"
)

var (
	DoCallResumeTasksRPC = DoCallResumeTasksRPCFn
)

func ResumeTaskCmd() *cobra.Command {
	var allTasksFlag bool
	var namesFlag []string

	resumeCmd := &cobra.Command{
		Use:   "resume",
		Short: "Resumes the configured gpservice tasks operation",
		Args:  cobra.NoArgs,
		Example: `The resume command schedules the configured gpservice tasks to run at their specified intervals
## Resume Single Task:
To resume single task say sample_task1, pass the task name to --name option
$ gpservice task resume --name sample_task1

## Resume Multiple Task:
To resume multiple task say sample_task1 and sample_task2, pass the tasks name to --name option
$ gpservice task resume --name "sample_task1,sample_task2"
NOTE: The resume operation is carried out sequentially in the order of the given task list."

To resume all the tasks which are not Scheduled, run below command
$ gpservice task resume --all
`,
		PreRunE: func(cmd *cobra.Command, args []string) error {
			switch {
			case allTasksFlag && len(namesFlag) > 0:
				return errors.New("--all cannot be used together with --name")
			case len(namesFlag) == 0 && !allTasksFlag:
				return errors.New("either --all or --name is required")
			}
			return nil
		},
		Run: func(cmd *cobra.Command, args []string) {
			// Ignore the signal
			signal.Ignore(syscall.SIGINT)
			signal.Ignore(syscall.SIGTERM)

			defer func() {
				if recoverErr := recover(); recoverErr != nil {
					utils.LogPanicErrorAndExit(recoverErr, 1)
				}
			}()

			err := DoResumeTasks(cmd, allTasksFlag, namesFlag)
			if err != nil {
				utils.LogErrorAndExit(err, 1)
			}
		},
	}

	resumeCmd.Flags().BoolVar(&allTasksFlag, "all", false,
		`Specifies that all configured tasks needs to be resumed.`)
	resumeCmd.Flags().StringSliceVar(&namesFlag, "name", []string{},
		`Specify the task that needs to be resumed.`)
	resumeCmd.MarkFlagsOneRequired("name", "all")
	resumeCmd.MarkFlagsMutuallyExclusive("name", "all")

	return resumeCmd
}

func DoResumeTasks(cmd *cobra.Command, allTasksFlag bool, namesFlag []string) error {
	gplog.Verbose("Initiating resume operation on gpservice tasks")

	err := doResumeValidation(namesFlag)
	if err != nil {
		return err
	}

	err = DoCallResumeTasksRPC(namesFlag, allTasksFlag)
	if err != nil {
		return err
	}

	return nil
}

func DoCommonValidation(taskList []string) error {
	// If task is not configured then error out
	if !utils.System.FileExistsAndIsReadable(utils.GetServiceTaskConfigPath()) {
		return fmt.Errorf("No tasks have been scheduled. Please run 'gpservice task schedule' to schedule tasks")
	}

	if len(taskList) > 0 {
		utils.RemoveDuplicatesAndTrimList(taskList)

		gplog.Verbose("Checking if the given task list has valid task names %+#v", strings.Join(taskList, ","))
		// check if the given task list have a valid task name
		err := utils.ValidateTaskList(taskList, utils.GetServiceTaskConfigPath())
		if err != nil {
			return fmt.Errorf("provided task list should contain valid task name only,but task validation failed with error %w", err)
		}
		gplog.Verbose("Successfully validated the given task list")
	}

	return nil
}

func doResumeValidation(namesFlag []string) error {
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

func DoCallResumeTasksRPCFn(namesFlag []string, allTasksFlag bool) error {
	gplog.Info("Calling gpservice to resume tasks")

	client, err := gpservice_config.ConnectToHub(serviceConfig)
	if err != nil {
		return fmt.Errorf("connecting to gpservice failed with error: %w", err)
	}

	var result *idl.ResumeTasksReply
	result, err = client.ResumeTasks(context.Background(), &idl.ResumeTasksRequest{TaskList: namesFlag, AllTasksIncluded: allTasksFlag})
	if err != nil {
		if utils.IsGrpcServerUnavailableErr(err) {
			return utils.NewHelpErr(fmt.Errorf("failed to call schedule rpc: %w", err),
				"gpservice must be running to resume task. If it is not, start the services using the 'gpservice start' command")
		}
		return fmt.Errorf("gpservice resume tasks rpc failed with error :%w", err)
	}

	output, isResumeFailed := FormatReturnStatusWithFailureIndicator(result.TaskStatus)
	if isResumeFailed {
		return fmt.Errorf("failed to resume one or more task:\n%s", output)
	}

	if len(output) == 0 {
		gplog.Info("No Paused task found to resume")
	} else {
		gplog.Verbose("service response is:\n%s", output)
		gplog.Info("Successfully resumed the gpservice tasks")
	}

	return nil
}
