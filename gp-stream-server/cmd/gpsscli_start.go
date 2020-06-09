package cmd

import (
	"context"
	"errors"
	"sync"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	//gpssHost            = "127.0.0.1"
	startCmdFlagsInit   sync.Once
	qeof                bool
	forceResetEarliest  bool
	forceResetLatest    bool
	forceResetTimestamp string
)

var (
	errMsgTooManyForceResets = errors.New("too many force reset flags")
)

// startCmd represents the start command
var startCmd = &cobra.Command{
	Use:   "start [job name | job ID]",
	Short: "Start loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()
		conn := grpcDial()
		client := jobapi.NewJobServiceClient(conn)
		req := &jobapi.StartJobRequest{}
		req.JobIdentifier = getJobIdentifier(args[0], client)
		err := setStartJobRequestExtraOption(req)
		checkErrAndLogExit(err, "setStartJobRequestExtraOption failed")
		_, err = client.StartJob(context.Background(), req)
		checkErrAndLogExit(err, "start job failed")
		gplog.Info("Job %v is started", args[0])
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
