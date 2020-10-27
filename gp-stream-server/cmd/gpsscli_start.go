package cmd

import (
	"context"
	"errors"
	"strings"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	startCmdFlagsInit   sync.Once
	qeof                bool
	forceResetEarliest  bool
	forceResetLatest    bool
	forceResetTimestamp string
	startAll            bool
)

var (
	errMsgTooManyForceResets = errors.New("too many force reset flags")
)

// startCmd represents the start command
var startCmd = &cobra.Command{
	Use:   "start [job name | job ID]",
	Short: "Start loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 && !startAll {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		req := &jobapi.StartJobRequest{}

		if startAll {
			req.AllJobs = startAll
		} else {
			req.JobIdentifier = getJobIdentifier(args[0], client)
		}

		err := setStartJobRequestExtraOption(req)
		checkErrAndLogExit(err, "setStartJobRequestExtraOption failed")

		resp, err := client.StartJob(context.Background(), req)
		checkErrAndLogExit(err, "start job failed")

		if len(resp.SuccessJobIdentifiers) > 0 && startAll {
			successJobIds := make([]string, 0)
			for _, identifier := range resp.SuccessJobIdentifiers {
				successJobIds = append(successJobIds, identifier.GetJobId())
			}

			gpss.Glogger.Infof("start the following jobs successfully: %s ", strings.Join(successJobIds, ","))
		}

		err = checkStartJobResponse(resp)
		checkErrAndLogExit(err, "start job failed")

		if !startAll {
			gpss.Glogger.Infof("Job %v is started", args[0])
			return
		} else {
			gpss.Glogger.Info("all Jobs are started")
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(startCmd)
	initStartCmdFlags()
}

func initStartCmdFlags() {
	startCmdFlagsInit.Do(func() {
		startCmd.PersistentFlags().BoolVar(&qeof, FlagNameQeof.String(), false, "quit after reading kafka EOF")
		startCmd.PersistentFlags().BoolVar(&forceResetEarliest, FlagNameForceResetEarliest.String(), false, "continue to load from earliest available message")
		startCmd.PersistentFlags().BoolVar(&forceResetLatest, FlagNameForceResetLatest.String(), false, "continue to load from new messages")
		startCmd.PersistentFlags().StringVar(&forceResetTimestamp, FlagNameForceResetTimestamp.String(), "", "continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format")
		startCmd.PersistentFlags().BoolVar(&startAll, FlagNameAll.String(), false, "start all jobs")
	})
}

func getStartCmdFlags() *pflag.FlagSet {
	initStartCmdFlags()
	return startCmd.PersistentFlags()
}

// newStartJobRequestByName return start job request by name(string)
func newStartJobRequestByName(name string) (req *jobapi.StartJobRequest, err error) {
	req = &jobapi.StartJobRequest{}
	req.JobIdentifier = newJobIdentifierByName(name)
	err = setStartJobRequestExtraOption(req)
	return
}

func setStartJobRequestExtraOption(req *jobapi.StartJobRequest) error {
	extraOption, err := newStartExtraOption()
	if nil != err {
		return err
	}
	req.ExtraOption = extraOption
	return nil
}

func newStartExtraOption() (extraOption *jobapi.ExtraOption, err error) {
	kafkaReset, err := newKafkaReset()
	if nil != err {
		return
	}
	extraOption = &jobapi.ExtraOption{
		Unit: &jobapi.ExtraOption_Kafka{
			Kafka: &jobapi.KafkaSourceExtraOption{
				QuitAtEof:  qeof,
				KafkaReset: kafkaReset,
			},
		},
	}
	return
}

// newKafkaReset rerurn force reset flag, if there are more than one force reset flag, an error is return
func newKafkaReset() (reset *jobapi.KafkaReset, err error) {
	var forceNum int
	reset = new(jobapi.KafkaReset)
	defer func() {
		if forceNum != 1 {
			reset = nil
		}
	}()
	if forceResetEarliest {
		reset.Unit = &jobapi.KafkaReset_Earliest{Earliest: true}
		forceNum++
	}
	if forceResetLatest {
		reset.Unit = &jobapi.KafkaReset_Latest{Latest: true}
		forceNum++
	}
	if forceResetTimestamp != "" {
		reset.Unit = &jobapi.KafkaReset_Timestamp{Timestamp: forceResetTimestamp}
		forceNum++
	}
	if forceNum > 1 {
		err = errMsgTooManyForceResets
	}
	return
}

func checkStartJobResponse(resp *jobapi.StartJobResponse) error{
	if len(resp.FailedJobIdentifiers) > 0 {
		failedJobIds := make([]string, 0)
		for _, identifier := range resp.FailedJobIdentifiers {
			failedJobIds = append(failedJobIds, identifier.GetJobId())
		}

		gpss.Glogger.Infof("start the following jobs failed: %s ", strings.Join(failedJobIds, ","))
		errorMessages := strings.Join(resp.ErrorMessages, ",")

		return errors.New(errorMessages)
	}
	return nil
}