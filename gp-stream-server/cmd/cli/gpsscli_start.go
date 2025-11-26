package cli

import (
	"context"
	"errors"
	"fmt"
	cmdcommon "github.com/pivotal/gp-stream-server/cmd/common"
	"os"
	"sync"

	gpss "github.com/pivotal/gp-stream-server"
	api "github.com/pivotal/gp-stream-server/server/api/proto/go"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

var (
	startCmdFlagsInit   sync.Once
	skipExpl            bool
	qeof                bool
	ForceResetEarliest  bool
	ForceResetLatest    bool
	ForceResetTimestamp string
	startAll            bool
)

var (
	errMsgTooManyForceResets = errors.New("too many Force reset flags")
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
		initDefaultGpsscliLogger()
		conn := grpcDial()
		client := api.NewJobServiceClient(conn)
		pclient := api.NewPublicClient(conn)
		failedJobs := make([]*api.JobResponse, 0)
		if startAll {
			req := &api.StartAllJobRequest{}
			resp, err := client.StartAllJobs(context.Background(), req)
			cmdcommon.CheckErrAndLogExit(err, "start all jobs failed")

			if len(resp.FailedJobs) == 0 {
				gpss.Glogger.Info("all Jobs are started")
			} else {
				for _, jobResponse := range resp.FailedJobs {
					gpss.Glogger.Errorf("start the following jobs failed: %s", jobResponse.GetJobName())
				}
				failedJobs = append(failedJobs, resp.FailedJobs...)
			}
			printResp(resp)
		} else {
			req := &api.StartJobRequest{}
			err := setStartJobRequestExtraOption(req)
			cmdcommon.CheckErrAndLogExit(err, "setStartJobRequestExtraOption failed")
			for _, identifier := range args {
				var head = startJobFailedMessage(identifier)
				req.JobIdentifier = NewJobIdentifierByName(identifier)
				resp, err := pclient.StartJob(context.Background(), req)
				if err != nil {
					checkRPCError(err, head)
				} else {
					if len(resp.FailedJobs) == 0 {
						gpss.Glogger.Infof("Job %v is started", identifier)
					} else {
						gpss.Glogger.Errorf("%s, reason: %s\n", head, resp.FailedJobs[0].GetFailedReason())
						failedJobs = append(failedJobs, resp.FailedJobs...)
					}
				}
			}
		}
		if len(failedJobs) > 0 {
			os.Exit(cmdcommon.JobError)
		}
	},
}

func init() {
	gpsscliCmd.AddCommand(startCmd)
	initStartCmdFlags()
}

func initStartCmdFlags() {
	startCmdFlagsInit.Do(func() {
		startCmd.PersistentFlags().BoolVar(&skipExpl, cmdcommon.FlagNameSkipExplain.String(), false, "skip using explain to check SQL")
		startCmd.PersistentFlags().BoolVar(&qeof, cmdcommon.FlagNameQeof.String(), false, "quit after reading kafka EOF")
		startCmd.PersistentFlags().BoolVar(&ForceResetEarliest, cmdcommon.FlagNameForceResetEarliest.String(), false, "continue to load from earliest available message")
		startCmd.PersistentFlags().BoolVar(&ForceResetLatest, cmdcommon.FlagNameForceResetLatest.String(), false, "continue to load from new messages")
		startCmd.PersistentFlags().StringVar(&ForceResetTimestamp, cmdcommon.FlagNameForceResetTimestamp.String(), "", "continue to load from offset corresponding to the input timestamp, the timestamp should be millisecond format")
		startCmd.Flags().BoolVar(&startAll, cmdcommon.FlagNameAll.String(), false, "start all jobs")
	})
}

func GetStartCmdFlags() *pflag.FlagSet {
	initStartCmdFlags()
	return startCmd.PersistentFlags()
}

// startJobFailedMessage returns the failure message of the start
func startJobFailedMessage(jobIdentifier string) string {
	return fmt.Sprintf("start job: %s failed", jobIdentifier)
}

// NewStartJobRequestByName return start job request by name(string)
func NewStartJobRequestByName(name string) (req *api.StartJobRequest, err error) {
	req = &api.StartJobRequest{}
	req.JobIdentifier = NewJobIdentifierByName(name)
	err = setStartJobRequestExtraOption(req)
	return
}

func setStartJobRequestExtraOption(req *api.StartJobRequest) error {
	extraOption, err := newStartExtraOption()
	if nil != err {
		return err
	}
	req.ExtraOption = extraOption
	return nil
}

func newStartExtraOption() (extraOption *api.ExtraOption, err error) {
	kafkaReset, err := newKafkaReset()
	if nil != err {
		return
	}
	extraOption = &api.ExtraOption{
		Unit: &api.ExtraOption_Kafka{
			Kafka: &api.KafkaSourceExtraOption{
				QuitAtEof:  qeof,
				KafkaReset: kafkaReset,
			},
		},
		SkipExplain: skipExpl,
	}
	return
}

// newKafkaReset rerurn Force reset flag, if there are more than one Force reset flag, an error is return
func newKafkaReset() (reset *api.KafkaReset, err error) {
	var ForceNum int
	reset = new(api.KafkaReset)
	defer func() {
		if ForceNum != 1 {
			reset = nil
		}
	}()
	if ForceResetEarliest {
		reset.Unit = &api.KafkaReset_Earliest{Earliest: true}
		ForceNum++
	}
	if ForceResetLatest {
		reset.Unit = &api.KafkaReset_Latest{Latest: true}
		ForceNum++
	}
	if ForceResetTimestamp != "" {
		reset.Unit = &api.KafkaReset_Timestamp{Timestamp: ForceResetTimestamp}
		ForceNum++
	}
	if ForceNum > 1 {
		err = errMsgTooManyForceResets
	}
	return
}
