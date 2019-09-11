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

type HistoryOptions struct {
	Config *Config
	Start  time.Time
	End    time.Time
	Limit  int64
	Mode   RequestMode
	Htp    HistoryTableProvider
}

func GetLoadHistory(opts *HistoryOptions) []KafkaHistoryRecordV1 {
	// TODO handle err, remove panic
	conn, _ := setupDBConn(opts.Config)
	records := []KafkaHistoryRecordV1{}

	historySchema := opts.Config.Kafka.Metadata.Schema
	historyTable := opts.Htp.GetHistoryTable(opts.Config)
	historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)

	isExist, err := conn.CheckTableExist(historySchema, historyTable)
	gplog.FatalOnError(err, "Failed to check table exist")
	fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
	if isExist {
		var sql string
		switch opts.Mode {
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
			err := conn.Select(&records, sql, opts.Start, opts.End, opts.Limit)
			gplog.FatalOnError(err)
		}
	}
	return records
}
