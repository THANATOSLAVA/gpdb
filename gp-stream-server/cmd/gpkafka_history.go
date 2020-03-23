package cmd

import (
	"os"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig"
	"github.com/pivotal/gp-stream-server/server/controller"
	"github.com/spf13/cobra"
)

// checkCmd represents the check command
var checkCmd = &cobra.Command{
	Use:   "history [config file]",
	Short: "show job history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errLackOfConfigFile
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		initGpkafkaLogger()
		file := args[0]
		/*
		 origin flow of check command:
		 check is the history cmd
		 strat a gpss process
		 GetConfig(file) -> jobapi.JobConfig
		 start a rpc process
		 controller.GenLoadHistory()
		 controller.GetJobConifg(jobapi.JobConfig) -> kafkaconfig.Config
		 combine to kafkaload.HistoryOptions(ho)
		 kafkaload.GetLoadHistory(ho)
		 parse config
		 req = kafkaload.GetLoadHistory()
		 return convert2RpcResponse()
		 print result
		*/

		/*
		 new flow:
		 GenConfig()
		 call kafkaload.GetLoadHistory()
		 print result
		*/
		config, err := jobconfig.ParseConfig(file)
		gplog.FatalOnError(err, "gpkafka history parse config failed")
		if config.Kafka == nil {
			gplog.Error("gpkafka history only supports kafka config")
			os.Exit(2)
		}
		mode := getHistoryModeInt()
		records, err := controller.GetKafkaHistoryByConfigAndMode(config.Kafka, mode)
		if nil != err {
			gplog.Error("gpkafka history get records failed, reason: %v", err)
			os.Exit(2)
		}
		if len(records) == 0 {
			printHistoryEmpty()
			return
		}
		printHistoryHeader()
		for _, record := range records {
			printHistoryRecord(record.PartitionID, record.StartTime.Format(time.RFC3339Nano), record.EndTime.Format(time.RFC3339Nano),
				record.BeginOffset, record.EndOffset)
		}
	},
}

func init() {
	gpkafkaCmd.AddCommand(checkCmd)
	flags := getHistoryCmdFlags()
	checkCmd.PersistentFlags().AddFlagSet(flags)
}
