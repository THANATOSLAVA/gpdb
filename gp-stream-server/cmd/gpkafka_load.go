package cmd

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/parse"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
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
	MessageParseGpssConfigFailed    = "Parse gpss config failed"
	MessageGpkafkaServerStartFailed = " gpkafka server start failed"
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
		jconf, err := parseJobConfig(jobConfigFile)
		checkErrAndLogExit(err, "fail to parseJobConfig")
		conf, err := parseServerConfig()
		checkErrAndLogExit(err, "fail to parseServerConfig")
		conf.SetLoggingDir(logDir) // set here, used for gpss server progress log later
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
		checkErrAndLogExit(err, "fail to new intelligence service")
		ctrl, err := controller.NewServerController(&controller.Options{
			Conf:          conf,
			Intelligencer: intelligencer,
			Collector:     services.NewPseudoJobCollector(),
			JobStore:      services.NewPseudoJobStore(),
		})
		checkErrAndLogExit(err, "fail to new controller")
		// start a gpfdist server inside GpkafkaServer struct
		gpkafkaServer, err := ctrl.GetGpkafkaServerWithGpfdistRunning()
		checkErrAndLogExit(err, MessageGpkafkaServerStartFailed)
		// submit a job
		resp, err := gpkafkaServer.SubmitJobByConfig(ctx, jconf, jobName)
		checkErrAndLogExit(err, "gpkafka load submit job failed")
		// start a job
		req, err := newStartJobRequestByName(resp.GetJobName())
		checkErrAndLogExit(err, "gpkafka load new start job request failed")
		resp2, err := gpkafkaServer.StartJob(ctx, req)
		checkErrAndLogExit(err, "gpkafka load start job failed")
		if len(resp2.FailedJobs) > 0 {
			// Currently gpkafka only support one job
			logAndExit("gpkafka load start job failed: %s\n", resp2.FailedJobs[0].FailedReason)
		}
		gpss.Glogger.Info(MessageGpkafkaJobStarted) // start a job, after that, send a output to tell other routines ths job has started
		// show progress
		stream, err := gpkafkaServer.GetProgressStream(ctx, &jobapi.GetCurrentProgressRequest{
			//JobId: resp.JobIdentifier.GetJobName(),
			JobIdentifier: newJobIdentifierByName(resp.GetJobName()),
		})
		checkErrAndLogExit(err, "gpkafka load show job progress fail")
		if enablePartition {
			fmt.Println(withParHeaderLineFormat)
		} else {
			fmt.Println(noParHeaderLineFormat)
		}
		for bp := range stream {
			jp, err := controller.KafkaloadBatchProgress2APIJobPregress(bp)
			checkErrAndLogExit(err, "convert progress fail")
			printProgress(jp)
		}

		// show job status
		status, err := gpkafkaServer.GetJobStatus(ctx, &jobapi.GetJobStatusRequest{
			JobIdentifier: newJobIdentifierByName(resp.GetJobName()),
		})
		checkErrAndLogExit(err, "get job status failed")
		printStatus(resp.GetJobName(), status.GetStatus())
		if status.GetStatus().Code == jobapi.JobStatusCode_JOB_ERROR {
			os.Exit(jobError)
		}
	},
}

func parseJobConfig(filename string) (jconf *jobconfig.JobConfig, err error) {
	jconf, err = parse.OmniParseFileToJobConfig(filename, properties)
	if nil != err {
		return
	}
	yamlContent := jconf.YamlContent // keep the yaml content
	pb, err := common.JobConfig2SubmitJobRequest(jconf)
	if nil != err {
		return
	}
	jconf, err = common.SubmitJobRequest2JobConfig(pb)
	if nil != err {
		return
	}
	jconf.YamlContent = yamlContent
	return
}

// parseServerConfig parses flags to common config which can be used to initialize the gpfdist server
func parseServerConfig() (conf *common.Config, err error) {
	if "" != gpssConfig {
		conf, err = common.GetConfig(gpssConfig)
		checkErrAndLogExit(err, MessageParseGpssConfigFailed)
	} else {
		conf = common.NewDefaultConfig()
		err = conf.FillConfigOptions()
		checkErrAndLogExit(err, "gpkafka initialize config failed")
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
				os.Exit(success)
			default:
				gpss.Glogger.Infof("ignore sig %v", sig)
			}
		}
	}()
}

func init() {
	gpkafkaCmd.AddCommand(loadCmd)
	startCmdFlags := getStartCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(startCmdFlags)
	gpssCmdFlags := getGpssCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(gpssCmdFlags)
	submitCmdFlags := getSubmitCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(submitCmdFlags)
	progressCmdFlags := getProgressCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(progressCmdFlags)
	loadCmd.PersistentFlags().StringVar(&gpfdistHost, FlagNameGpfdistHost.String(), "", "gpfdist host address. it will override the value of gpss config.")
	loadCmd.PersistentFlags().Int32Var(&gpfdistPort, FlagNameGpfdistPort.String(), 0, "gpfdist host port. it will override the value of gpss config.")
	loadCmd.PersistentFlags().StringVar(&gpssConfig, FlagNameConfig.String(), "", "gpss json configuration file. it's preferred to be set.")
}
