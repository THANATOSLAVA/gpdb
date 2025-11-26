package cmd

import (
	"context"
	"errors"
	"fmt"
	"github.com/pivotal/gp-stream-server/cmd/cli"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"
	"os/signal"
	"syscall"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/parse"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/spf13/cobra"
)

// export message
const (
	// MessageGpkafkaJobStarted means gpkafka job has started
	MessageGpkafkaJobStarted = "gpkafka job has started"
	// MessageGpkafkaStoppedByUser represents the stop message
	MessageGpkafkaStoppedByUser = "gpkafka stopped by user"
	//MessageParseGpssConfigFailed pops if gpss config is invalid
	MessageParseGpssConfigFailed = "Parse gpss config failed"
	MessageJobServerStartFailed  = "job server start failed"
)

var (
	gpfdistHost               string
	gpfdistPort               int32
	errLackOfJobConfigYmlFile = errors.New("job config file must be specified")
)

// loadCmd represents the load command
var loadCmd = &cobra.Command{
	Use:   "load <job config yml file>",
	Short: "load command loads a job quickly",
	Long: `load will be discarded in the future, you should use the gpss and gpsscli command instead.
It's internally a combination of commands including:
start a gpfdist server, submit a job, start the job and show progress of the job`,
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobConfigYmlFile
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		ctx, canl := context.WithCancel(context.Background())
		defer canl()
		jobConfigFile := args[0]
		content, err := parse.ProcessPropertyAndGetContent(jobConfigFile, cli.Properties)
		cmdcommon.CheckErrAndLogExit(err, "fail to parseJobConfig")
		conf, err := parseServerConfig()
		cmdcommon.CheckErrAndLogExit(err, "fail to parseServerConfig")
		conf.SetLoggingDir(cmdcommon.LogDir) // set here, used for gpss server progress log later
		initGpkafkaLogger(conf.GetBackendLogLevel(), conf.GetFrontendLogLevel())
		//  handle ctrl+c from user
		handleSignal() // use gpkafkaLogger, must after initGpkafkaLogger()
		if debugPort != "" {
			controller.StartDebugServer(debugAddress())
		} else if conf.ListenAddress.DebugPort > 0 {
			localDebugAddress := fmt.Sprintf("%s:%d", debugHost, conf.GetDebugPort())
			controller.StartDebugServer(localDebugAddress)
		}
		intelligencer, err := services.NewIntelligencer()
		cmdcommon.CheckErrAndLogExit(err, "fail to new intelligence service")
		ctrl, err := controller.NewServerController(&controller.Options{
			Conf:          conf,
			Intelligencer: intelligencer,
			Collector:     services.NewPseudoJobCollector(),
			JobStore:      services.NewPseudoJobStore(),
		})
		cmdcommon.CheckErrAndLogExit(err, "fail to new controller")
		// start a gpfdist server inside JobServer struct
		jobServer, err := ctrl.GetGpkafkaServerWithGpfdistRunning()
		cmdcommon.CheckErrAndLogExit(err, MessageJobServerStartFailed)
		// submit a job

		resp, err := jobServer.SubmitJob(ctx, &api.SubmitJobRequest{JobName: cli.JobName, YamlContent: string(content)})
		cmdcommon.CheckErrAndLogExit(err, "gpkafka load submit job failed")
		// start a job
		req, err := cli.NewStartJobRequestByName(resp.GetJobName())
		cmdcommon.CheckErrAndLogExit(err, "gpkafka load new start job request failed")
		resp2, err := jobServer.StartJob(ctx, req)
		cmdcommon.CheckErrAndLogExit(err, "gpkafka load start job failed")
		if len(resp2.FailedJobs) > 0 {
			// Currently gpkafka only support one job
			cmdcommon.LogAndExit("gpkafka load start job failed: %s\n", resp2.FailedJobs[0].FailedReason)
		}
		gpss.Glogger.Info(MessageGpkafkaJobStarted) // start a job, after that, send a output to tell other routines ths job has started
		// show progress
		stream, err := jobServer.GetProgressStream(ctx, &api.GetCurrentProgressRequest{
			//JobId: resp.JobIdentifier.GetJobName(),
			JobIdentifier: cli.NewJobIdentifierByName(resp.GetJobName()),
		})
		cmdcommon.CheckErrAndLogExit(err, "gpkafka load show job progress fail")
		if cli.EnablePartition {
			fmt.Println(cli.WithParHeaderLineFormat)
		} else {
			fmt.Println(cli.NoParHeaderLineFormat)
		}
		for bp := range stream {
			jp, err := controller.KafkaLoadBatchProgress2APIJobProgress(bp)
			cmdcommon.CheckErrAndLogExit(err, "convert progress fail")
			cli.PrintProgress(jp)
		}

		// show job status
		status, err := jobServer.GetJobStatus(ctx, &api.GetJobStatusRequest{
			JobIdentifier: cli.NewJobIdentifierByName(resp.GetJobName()),
		})
		cmdcommon.CheckErrAndLogExit(err, "get job status failed")
		cli.PrintStatus(resp.GetJobName(), status.GetStatus())
		if status.GetStatus().Code == api.JobStatusCode_JOB_ERROR {
			os.Exit(cmdcommon.JobError)
		}
	},
}

// parseServerConfig parses flags to common config which can be used to initialize the gpfdist server
func parseServerConfig() (conf *common.Config, err error) {
	if "" != gpssConfig {
		conf, err = common.GetConfig(gpssConfig)
		cmdcommon.CheckErrAndLogExit(err, MessageParseGpssConfigFailed)
	} else {
		conf = common.NewDefaultConfig()
		err = conf.Standardize()
		cmdcommon.CheckErrAndLogExit(err, "gpkafka initialize config failed")
	}
	if 0 != gpfdistPort {
		conf.Gpfdist.Port = gpfdistPort
	}
	if "" != gpfdistHost {
		conf.Gpfdist.Host = gpfdistHost
	}
	return
}

func handleSignal() {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGINT)
	go func() {
		for {
			sig := <-sigChannel
			switch sig {
			case syscall.SIGINT:
				gpss.Glogger.Info(MessageGpkafkaStoppedByUser)
				os.Exit(cmdcommon.Success)
			default:
				gpss.Glogger.Infof("ignore sig %v", sig)
			}
		}
	}()
}

func init() {
	gpkafkaCmd.AddCommand(loadCmd)
	startCmdFlags := cli.GetStartCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(startCmdFlags)
	gpssCmdFlags := getGpssCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(gpssCmdFlags)
	submitCmdFlags := cli.GetSubmitCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(submitCmdFlags)
	progressCmdFlags := cli.GetProgressCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(progressCmdFlags)
	loadCmd.PersistentFlags().StringVar(&gpfdistHost, cmdcommon.FlagNameGpfdistHost.String(), "", "gpfdist host address. it will override the value of gpss config.")
	loadCmd.PersistentFlags().Int32Var(&gpfdistPort, cmdcommon.FlagNameGpfdistPort.String(), 0, "gpfdist host port. it will override the value of gpss config.")
}
