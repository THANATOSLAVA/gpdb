package cmd

import (
	"context"
	"errors"
	"io/ioutil"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/spf13/cobra"
)

const (
	// MessageGpkafkaJobStarted means gpkafka job has started
	MessageGpkafkaJobStarted = "gpkafka job has started"
	// MessageGpkafkaStoppedByUser represents the stop message
	MessageGpkafkaStoppedByUser = "gpkafka stopped by user"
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
		//  handle ctrl+c from user
		handleSignal()

		ctx, canl := context.WithCancel(context.Background())
		defer canl()
		initGpkafkaLogger() // init logger
		conf, kconf := parseConfigFromFile(args[0])
		// start a gpfdist server inside GpkafkaServer struct
		gpkafkaServer, err := controller.GetGpkafkaServerWithGpfdistRunning(conf)
		gplog.FatalOnError(err, "gpkafka server start failed")
		// submit a job
		submitReq := &api.SubmitJobRequest{
			Name:    jobName,
			Options: &api.SubmitOptions{Force: forceLoad},
		}
		resp, err := gpkafkaServer.SubmitJobByConfig(ctx, kconf, submitReq)
		gplog.FatalOnError(err, "gpkafka load submit job failed")
		// start a job
		req, err := newStartJobRequestByID(resp.GetJobId())
		gplog.FatalOnError(err, "gpkafka load new start job request failed")
		_, err = gpkafkaServer.StartJob(ctx, req)
		gplog.FatalOnError(err, "gpkafka load start job failed")
		gplog.Info(MessageGpkafkaJobStarted) // start a job, after that, send a output to tell other routines ths job has started
		// show progress

		stream, err := gpkafkaServer.GetProgressStream(ctx, &api.GetCurrentProgressRequest{
			JobId: resp.GetJobId(),
		})
		gplog.FatalOnError(err, "gpkafka load show job progress fail")
		for bp := range stream {
			jp, err := controller.KafkaloadBatchProgress2APIJobPregress(bp)
			gplog.FatalOnError(err, "convert progress fail")
			printProgress(jp)
		}

		// show job status

		status, err := gpkafkaServer.GetJobStatus(ctx, &api.GetJobStatusRequest{
			JobId: resp.GetJobId(),
		})
		gplog.FatalOnError(err)
		printStatus(resp.GetJobId(), status.GetStatus())
	},
	Version: currentVersion,
}

// parseConfigFromFile parse content from input file and translate it to common config which can be used to initialize the gpfdist server
func parseConfigFromFile(filename string) (conf *common.Config, kconf *kafkaconfig.Config) {
	data, err := ioutil.ReadFile(filename)
	gplog.FatalOnError(err, "gpkafka history read config file failed")
	kconf, err = kafkaconfig.ParseConfig(data)
	gplog.FatalOnError(err, "gpkafka config failed")
	conf = common.NewDefaultConfig()
	conf.ListenAddress.Port = defaultGpssPort
	conf.Gpfdist.Host = kconf.Kafka.Input.LocalHostname    // history reason, It's gpfsit host
	conf.Gpfdist.Port = int32(kconf.Kafka.Input.LocalPort) // It's gpfsit port, same above
	err = conf.FillConfigOptions()
	gplog.FatalOnError(err, "gpkafka initialize config failed")
	if 0 != gpfdistPort {
		conf.Gpfdist.Port = gpfdistPort
	}
	if "" != gpfdistHost {
		conf.Gpfdist.Host = gpfdistHost
	}
	return
}

func showProgress(jobID string) error {
	command := exec.Command("gpsscli", "progress", jobID)
	command.Stdout = os.Stdout
	err := command.Run()
	return err
}

func handleSignal() {
	sigChannel := make(chan os.Signal, 1)
	signal.Notify(sigChannel, os.Interrupt, syscall.SIGINT)
	go func() {
		for {
			sig := <-sigChannel
			switch sig {
			case syscall.SIGINT:
				gplog.Info(MessageGpkafkaStoppedByUser)
				os.Exit(1)
			default:
				gplog.Info("ingore sig %v", sig)
			}
		}
	}()
}

func init() {
	gpkafkaCmd.AddCommand(loadCmd)
	startCmdFlags := getStartCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(startCmdFlags)
	submitCmdFlags := getSubmitCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(submitCmdFlags)
	progressCmdFlags := getProgressCmdFlags()
	loadCmd.PersistentFlags().AddFlagSet(progressCmdFlags)
	loadCmd.PersistentFlags().StringVar(&gpfdistHost, FlagNameGpfdistHost.String(), "localhost", "gpfdist host address. If set, it's preferred.")
	loadCmd.PersistentFlags().Int32Var(&gpfdistPort, FlagNameGpfdistPort.String(), 8080, "gpfdist host port. If set, it's preferred.")
}
