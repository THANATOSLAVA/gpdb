package kafkaload

import (
	"fmt"
	"time"

	jobapi "github.com/pivotal/gp-stream-server/server/api/proto/go/job"

	. "github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
)

type RequestMode int

const (
	Latest  = RequestMode(jobapi.HistoryRequestMode_REQUEST_LATEST)
	All     = RequestMode(jobapi.HistoryRequestMode_REQUEST_ALL)
	Default = RequestMode(jobapi.HistoryRequestMode_REQUEST_DEFAULT)
)

type HistoryOptions struct {
	Config *Config
	Start  time.Time
	End    time.Time
	Limit  int64
	Mode   RequestMode
}

// GetLoadHistory gets history
func GetLoadHistory(opts *HistoryOptions) (records []KafkaHistoryRecordV1, err error) {
	conn, err := setupDBConn(opts.Config)
	if nil != err {
		return
	}
	records = []KafkaHistoryRecordV1{}

	historySchema := opts.Config.Metadata.Schema
	historyTable := opts.Config.NewDefaultHistoryTableProvider().GetHistoryTable()
	historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)

	isExist, err := conn.CheckTableExist(historySchema, historyTable)
	if err != nil {
		return nil, util.ErrWrap(err, "Failed to check table exist")
	}

	//fmt.Println("PartitionID\tStartTime\tEndTime\tBeginOffset\tEndOffset")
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
			err = conn.Select(&records, sql)
			return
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
			err = conn.Select(&records, sql)
			return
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
			err = conn.Select(&records, sql, opts.Start, opts.End, opts.Limit)
			return
		}
	}

	return
}
