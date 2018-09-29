package kafkaload

import (
	"fmt"

	"github.com/pivotal/gp-stream-server/utils/db"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/kafkaload/common"
	"github.com/pkg/errors"
	"github.com/spf13/cobra"
)

var CheckCmd = &cobra.Command{
	Use:   "check [config file]",
	Short: "check gpkafka load history",
	Args: func(cmd *cobra.Command, args []string) error {
		if len(args) != 1 {
			return errors.New("load needs one config file for command")
		}
		return nil
	},
	Run: func(cmd *cobra.Command, args []string) {
		configFile := args[0]
		config := ParseConfig(configFile)
		conn := setupDBConn(config)
		records := []HistoryRecordV1{}

		historySchema := config.Kafka.Metadata.Schema
		historyTable := getHistoryTable(config)
		historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)

		isExist, err := conn.CheckTableExist(historySchema, historyTable)
		gplog.FatalOnError(err, "Failed to check table exist")
		fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
		if isExist {
			var sql string
			switch checkHistoryMode {
			case "latest":
				sql = fmt.Sprintf(`
			SELECT x.startTime,
				   x.endTime,
				   x.beginOffset,
				   x.endOffset,
				   x.partitionid
			FROM %s x, 
			(SELECT partitionid, max(endOffset) as lastOffset
			   FROM %s 
			   GROUP BY partitionid) m 
			WHERE x.partitionid = m.partitionid
			AND x.endOffset = m.lastOffset
			AND x.beginOffset <> x.endOffset
			ORDER BY x.partitionid;
			`, historyQuotedTable, historyQuotedTable)
			case "all":
				sql = fmt.Sprintf(`
			SELECT x.startTime,
			       x.endTime,
			       x.beginOffset,
			       x.endOffset,
				   x.partitionid
			FROM %s x
			WHERE x.beginOffset <> x.endOffset
			ORDER BY x.partitionid;
			`, historyQuotedTable)
			}

			err := conn.Connection().Select(&records, sql)
			gplog.FatalOnError(err)

			for _, record := range records {
				fmt.Println(record.Format())
			}
		}
	},
}

var checkHistoryMode string

func init() {
	CheckCmd.PersistentFlags().StringVar(&checkHistoryMode, "show-commit-history", "latest",
		"all: print all commit history\nlatest: print commit history of last batch\n")
}
