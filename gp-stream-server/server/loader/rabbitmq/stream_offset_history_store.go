package rabbitmqload

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/pivotal/gp-stream-server/common/jobconfig/rabbitmqconfig"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pivotal/gp-stream-server/version"
)

var _ common.OffsetHistoryStore = (*RabbitMQHistoryStore)(nil)

var databaseHistoryTableColumnsV1 = [...]db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamptz", Distributed: false},
	{ColName: "endTime", ColType: "timestamptz", Distributed: false},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	// super stream and stream have similar relationship with kafka topic and partition
	// if super stream is not enabled, super stream and stream have same names
	// if super stream is enabled, they look like the following example:
	//  super stream: invoice
	//  stream: invoice-1, invoice-2 ...
	// we can treat stream as "partition" of super stream
	{ColName: "stream", ColType: "text", Distributed: true},
	{ColName: "superStream", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

var historyTableVersion string

func init() {
	historyTableVersion = version.GetBuildTag()
}

type RabbitMQHistoryStore struct {
	services.JobLogger
	config *rabbitmqconfig.ForeignSourceJobConfig

	conn db.GPDBConnection
	// target table -> history table map
	targetHistoryTables map[string]string
}

// StreamOffset is a generic placeholder for a Stream+Offset and optionally Offset.
type StreamOffset struct {
	SuperStream *string
	Stream      *string
	Offset      int64
}

func (hs *RabbitMQHistoryStore) QueryOffset() ([]common.TableOffsets, error) {
	targetOffsets := make([]common.TableOffsets, 0)
	for target, history := range hs.targetHistoryTables {
		var offsets []StreamOffset
		sql := fmt.Sprintf(
			`SELECT superStream AS SuperStream, stream AS Stream, endOffset AS Offset 
					FROM (
						SELECT *, RANK() OVER
						(
							PARTITION BY stream 
							ORDER BY endTime DESC 
						) AS rank 
						FROM %s
					) AS temp
					WHERE temp.rank = 1`, history)
		hs.Debugf("select record history from table %s", history)
		if err := hs.conn.Select(&offsets, sql); err != nil {
			return nil, util.ErrWrap(err, "select from gpdb error")
		}
		offs := make(map[string]int64)
		for _, v := range offsets {
			offs[*v.Stream] = v.Offset
		}
		targetOffsets = append(targetOffsets, common.NewTableOffsets(offs, target))
	}
	// strong consistency requires all offsets are aligned, if not aligned, throw an error,
	// so user knows something unexpected happened, they should process this case manually
	if err := hs.assertOffsetsAligned(targetOffsets); err != nil {
		return nil, err
	}
	return targetOffsets, nil
}

func (hs *RabbitMQHistoryStore) SaveOffset(beginOffsets, endOffsets map[string]int64, startTime string, endTime string) (err error) {
	var values []string
	for stream, endOffset := range endOffsets {
		var (
			source      = hs.config.Source
			beginOffset = beginOffsets[stream]
			superStream = source.SuperStream
		)
		// for stream job, column superStream and stream values are same, both are stream name
		// for super stream job, column superStream value is super stream name, column stream value is partition name
		// e.g. if there are 2 jobs, one stream job from "student",
		// one super stream job from "students" with partitions "students-0" and "students-1"
		// the history table may look like:
		//
		// starttime          |          endtime           | beginoffset | endoffset |   stream   | superstream | version
		//----------------------------+----------------------------+-------------+-----------+------------+-------------+---------
		//2024-06-25 16:15:01.22+08  | 2024-06-25 16:15:01.707+08 |         143 |       144 | student | student    | 1.10.0
		//2024-06-25 16:14:59.711+08 | 2024-06-25 16:15:00.215+08 |         143 |       144 | students-0 | students    | 1.10.0
		//2024-06-25 16:14:59.711+08 | 2024-06-25 16:15:00.215+08 |         101 |       115 | students-1 | students    | 1.10.0
		if len(superStream) == 0 {
			superStream = stream
		}
		if beginOffset <= endOffset {
			value := fmt.Sprintf("('%s', '%s', %d, %d, '%s', '%s', '%s')",
				startTime, endTime, beginOffset, endOffset+1, stream, superStream, historyTableVersion)
			values = append(values, value)
		}
	}
	if len(values) == 0 {
		return
	}
	for _, table := range hs.targetHistoryTables {
		sql := fmt.Sprintf("INSERT INTO %s VALUES %s", table, strings.Join(values, ","))
		hs.Debugf("insert record history: %s", sql)
		if _, err = hs.conn.Exec(sql); err != nil {
			err = util.ErrWrap(err, "Failed to insert history table")
			return
		}
	}
	return
}

// NewRabbitMQHistoryStore returns a RabbitMQHistoryStore instance
func NewRabbitMQHistoryStore(config *rabbitmqconfig.ForeignSourceJobConfig, conn db.GPDBConnection) *RabbitMQHistoryStore {
	store := &RabbitMQHistoryStore{
		config:              config,
		conn:                conn,
		targetHistoryTables: make(map[string]string),
	}
	return store
}

// Initialize performs init operations for history store
// 1.migrate exist history
// 2.create history table
func (hs *RabbitMQHistoryStore) Initialize() error {
	if err := hs.migrateExistHistory(); err != nil {
		return err
	}
	if err := hs.createHistoryTable(); err != nil {
		return err
	}
	return nil
}

func (hs *RabbitMQHistoryStore) migrateExistHistory() (err error) {
	hs.Info("no exist offset history needs to be migrated")
	return
}

// Return history table name with schema
func (hs *RabbitMQHistoryStore) createHistoryTable() (err error) {
	htp := hs.config.NewDefaultHistoryTableProvider()
	historySchema := hs.config.Metadata.Schema
	tables := htp.GetHistoryTables()
	// create all history tables and init target to history table map
	for targetTable, historyTable := range tables {
		hs.Infof("try to create history table:%s", historyTable)
		historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)
		var isExist bool
		isExist, err = hs.conn.CheckTableExist(historySchema, historyTable)
		if err != nil {
			err = util.ErrWrap(err, "Failed to check table exist")
			return
		}
		if !isExist {
			//create table
			hs.Infof("history table:%s not exist, create a new table", historyTable)
			_, err = hs.conn.CreateTable(historyQuotedTable, databaseHistoryTableColumnsV1[0:])
			if err != nil {
				err = util.ErrWrap(err, "Failed to create history table")
				return
			}
		} else {
			hs.Infof("history table:%s already exist, reuse it", historyTable)
		}
		hs.targetHistoryTables[targetTable] = historyQuotedTable
		hs.Infof("target table:%s -> history table:%s", targetTable, historyQuotedTable)
	}
	return
}

// Lock will lock history table by pg_advisory_lock
// The lock id is the first 16 bytes of config key
func (hs *RabbitMQHistoryStore) Lock() (err error) {
	keys := hs.config.GetConfigKeys()
	if len(keys) < 1 {
		return
	}
	for _, key := range keys {
		var id uint64
		// parse the first 16 bytes of key as uint64, then convert to int64
		id, err = strconv.ParseUint(key[0:16], 16, 64)
		if err != nil {
			return util.ErrWrapf(err, fmt.Sprintf("fail to convert %s", key[0:16]))
		}
		sid := int64(id)
		sql := fmt.Sprintf("SELECT pg_try_advisory_lock(%d)", sid)
		var getLock []bool
		err = hs.conn.Select(&getLock, sql)
		if err != nil {
			return util.ErrWrapf(err, "lock history sql failed")
		}
		if len(getLock) == 0 || len(getLock) > 0 && !getLock[0] {
			return fmt.Errorf("fail to get advisory lock %x", id)
		}
	}
	return nil
}

// Unlock will unlock history table
func (hs *RabbitMQHistoryStore) Unlock() (err error) {
	keys := hs.config.GetConfigKeys()
	if len(keys) < 1 {
		return
	}
	for _, key := range keys {
		var id uint64
		id, err = strconv.ParseUint(key[0:16], 16, 64)
		if err != nil {
			return util.ErrWrapf(err, fmt.Sprintf("fail to convert %s", key[0:16]))
		}
		sid := int64(id)
		sql := fmt.Sprintf("SELECT pg_advisory_unlock(%d)", sid)
		var unlocked []bool
		err = hs.conn.Select(&unlocked, sql)
		if err != nil {
			return util.ErrWrapf(err, "unlock history sql failed")
		}
		if len(unlocked) == 0 || len(unlocked) > 0 && !unlocked[0] {
			hs.Warnf("you don't own %x lock", id)
		}
	}
	return nil
}

// assertOffsetsAligned asserts all offsets are aligned, the offsets are aligned if:
// 1. each stream is contained by every table
// 2. each stream's offset in each table is same
func (hs *RabbitMQHistoryStore) assertOffsetsAligned(tableOffsets []common.TableOffsets) (err error) {
	defer func() {
		if err != nil {
			hs.Errorf("table offsets are not aligned: %v", tableOffsets)
		}
	}()
	// e.g.
	//	table: tbl-1
	//	offsets:
	//		- stream: test-0
	//		  offset: 123
	//		- stream: test-1
	//		  offset: 456

	//	table: tbl-2
	//	offsets:
	//		- stream: test-0
	//		  offset: 123
	//		- stream: test-1
	//		  offset: 456
	var (
		streamOffsets        = make(map[string]int64)
		streamCounts         = make(map[string]int)
		errOffsetsNotAligned = errors.New("offsets are not aligned")
	)
	for _, tableOffset := range tableOffsets {
		for stream, offset := range tableOffset.GetOffsets() {
			if count, ok := streamCounts[stream]; ok {
				streamCounts[stream] = count + 1
				if expectedOffset, ok := streamOffsets[stream]; !ok || expectedOffset != offset {
					return errOffsetsNotAligned
				}
			} else {
				streamCounts[stream] = 1
				streamOffsets[stream] = offset
			}
		}
	}
	for _, v := range streamCounts {
		if v != len(tableOffsets) {
			return errOffsetsNotAligned
		}
	}
	return nil
}
