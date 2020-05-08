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
	Use:   "start [job name]",
	Short: "Start loading data from kafka into greenplum",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return errLackOfJobID
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpsscliLogger()

		conn, err := grpcDial()
		gplog.FatalOnError(err)
		client := jobapi.NewJobServiceClient(conn)

		req, err := newStartJobRequestByID(args[0])
		gplog.FatalOnError(err)
		_, err = client.StartJob(context.Background(), req)
		gplog.FatalOnError(err)
		gplog.Info("JobID: %v is started", args[0])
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

// newStartJobRequestByID return start job request by id(string)
func newStartJobRequestByID(id string) (req *jobapi.StartJobRequest, err error) {
	req = &jobapi.StartJobRequest{
		JobId: id,
	}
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
	resetting, err := newKafkaReset()
	if nil != err {
		return
	}
	extraOption = &jobapi.ExtraOption{
		Unit: &jobapi.ExtraOption_Kafka{
			Kafka: &jobapi.KafkaSourceExtraOption{
				QuitAtEof: qeof,
				Resetting: resetting,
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
