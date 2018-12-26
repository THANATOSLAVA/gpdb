package kafkaload

import (
	"fmt"
	"time"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	. "github.com/pivotal/gp-stream-server/common/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
)

type RequestMode int

const (
	Latest RequestMode = iota
	All
	Default
)

func GetLoadHistory(config *Config, start time.Time, end time.Time, limit int64, mode RequestMode) []HistoryRecordV1 {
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
		switch mode {
		case Latest:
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
			err := conn.Select(&records, sql)
			gplog.FatalOnError(err)
		case All:
			sql = fmt.Sprintf(`
			SELECT x.startTime,
			       x.endTime,
			       x.beginOffset,
			       x.endOffset,
				   x.partitionid
			FROM %s x
			WHERE x.beginOffset <> x.endOffset
			ORDER BY x.startTime, x.partitionid;
			`, historyQuotedTable)
			err := conn.Select(&records, sql)
			gplog.FatalOnError(err)
		case Default:
			sql = fmt.Sprintf(`
			SELECT x.startTime,
			       x.endTime,
			       x.beginOffset,
			       x.endOffset,
				   x.partitionid
			FROM %s x
			WHERE x.beginOffset <> x.endOffset
			and x.startTime >= $1
			and x.endTime <= $2
			ORDER BY x.partitionid limit $3;
			`, historyQuotedTable)
			err := conn.Select(&records, sql, start, end, limit)
			gplog.FatalOnError(err)
		}
	}
	return records
}
