package kafkaload

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/server/loader/common"
	"github.com/pivotal/gp-stream-server/services"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pivotal/gp-stream-server/version"
)

var historyTableV1 = [...]db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamptz", Distributed: false},
	{ColName: "endTime", ColType: "timestamptz", Distributed: true},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	{ColName: "partitionID", ColType: "int", Distributed: true},
	{ColName: "topic", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

var HistoryTableVersion string

var (
	errOffsetsDisordered = errors.New("the partition offsets are disordered!")
)

func init() {
	HistoryTableVersion = version.GetBuildTag()
}

type tableOffsets struct {
	offsets map[int32]int64
	table   string
}

type KafkaHistoryStore struct {
	services.JobLogger

	config              *kafkaconfig.ForeignSourceJobConfig
	conn                db.GPDBConnection
	targetHistoryTables map[string]string //target to history map
	targetOffsets       []tableOffsets
	partOffsets         map[int32][]int64

	// for history table
	nextInsertOffset  map[int32]int64
	firstInsertOffset map[int32]int64

	// for cli process display
	partitionMsgSize  map[int32]int64
	partitionMsgCount map[int32]int64
}

// NewKafkaMetaStore returns a KafkaMetaStore instance
func NewKafkaMetaStore(config *kafkaconfig.ForeignSourceJobConfig, conn db.GPDBConnection, dryrun bool) (*KafkaHistoryStore, error) {
	store := &KafkaHistoryStore{
		config:              config,
		conn:                conn,
		targetOffsets:       make([]tableOffsets, 0),
		targetHistoryTables: make(map[string]string),
	}
	// TODO: if there is init functions inside New function, then the mocks in test should also enable these functions
	if !dryrun {
		err := store.migrateExistMeta()
		if err != nil {
			return nil, err
		}
	}
	err := store.createHistoryTable()
	if err != nil {
		return nil, err
	}
	return store, nil
}

func (hs *KafkaHistoryStore) Init(offsets map[int32]int64) {
	hs.firstInsertOffset = make(map[int32]int64)
	hs.nextInsertOffset = make(map[int32]int64)
	hs.partitionMsgSize = make(map[int32]int64)
	hs.partitionMsgCount = make(map[int32]int64)
	for part, off := range offsets {
		hs.firstInsertOffset[part] = off
		hs.nextInsertOffset[part] = off
		hs.partitionMsgSize[part] = 0
		hs.partitionMsgCount[part] = 0
	}
}

func (hs *KafkaHistoryStore) migrateExistMeta() (err error) {
	// Wrap operation with transaction
	err = hs.conn.Begin()
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			err = util.ErrWrap(err, "meta table migration failed")
			if e := hs.conn.Rollback(); e != nil {
				hs.Debugf("failed to rollback with error %v+", e)
			}
		} else {
			err = hs.conn.Commit()
		}
	}()

	// if below condition is satisfied, v1.3.0's table name is equal to v1.3.2's.
	// so if v1.3.1 table was not found, no need to rename table v1.3.0->v1.3.1->v1.3.2
	// it also avoids renaming table v1.3.2->v1.3.1->v1.3.2. That is unexpected.
	if hs.config.GetGreenplumOutput().Schema == hs.config.Metadata.Schema {
		var exist bool
		exist, err = hs.checkV131TableExist()
		if err != nil || !exist {
			return
		}
	}

	if err = hs.migrateExistMetaAtV131(); err != nil {
		return
	}

	err = hs.migrateExistMetaAtV132()
	return

}

func (hs *KafkaHistoryStore) checkV131TableExist() (exist bool, err error) {
	tableV131Prov := hs.config.NewV131HistoryTableProvider()
	tableV131 := tableV131Prov.GetHistoryTable()
	schema := hs.config.Metadata.Schema
	return hs.conn.CheckTableExist(schema, tableV131)
}

// gpss 1.3.0 changes history table name, this causes reload
// from beginning if upgrade from 1.2.6 to 1.3.0.
// We decided to rollback to 1.2.6 history table name, and
// automatically migrate data in 1.3.0 history table.
func (hs *KafkaHistoryStore) migrateExistMetaAtV131() (err error) {
	tableV130Prov := hs.config.NewV130HistoryTableProvider()
	tableV131Prov := hs.config.NewV131HistoryTableProvider()
	tableV130 := tableV130Prov.GetHistoryTable()
	tableV131 := tableV131Prov.GetHistoryTable()
	schema := hs.config.Metadata.Schema
	var ok bool
	ok, err = hs.conn.CheckTableExist(schema, tableV130)
	if err != nil {
		return
	}
	if !ok {
		// No history table from v1.3.0, no actions.
		return
	}

	ok, err = hs.conn.CheckTableExist(schema, tableV131)
	if err != nil {
		return
	}

	if ok {
		// Both 1.3.0 and 1.2.6/1.3.1 exist, merge history table data.
		err = hs.mergeHistoryRecord(schema, tableV130Prov, tableV131Prov)
	} else {
		// Only 1.3.0 exist, just rename history table.
		err = hs.renameHistoryTable(schema, tableV130, tableV131)
	}

	return
}

func (hs *KafkaHistoryStore) migrateExistMetaAtV132() (err error) {
	tableV132Prov := hs.config.NewV132HistoryTableProvider()
	tableV132 := tableV132Prov.GetHistoryTable()
	schema := hs.config.Metadata.Schema
	var v132ok, v131ok bool
	v132ok, err = hs.conn.CheckTableExist(schema, tableV132)
	if err != nil {
		return
	}

	tableV131Prov := hs.config.NewV126HistoryTableProvider()
	tableV131 := tableV131Prov.GetHistoryTable()
	v131ok, err = hs.conn.CheckTableExist(schema, tableV131)
	if err != nil {
		return
	}

	if v131ok {
		if v132ok {
			// if v1.3.1 table and v1.3.2 table both exists, downgrade happens, merge table
			err = hs.mergeHistoryRecord(schema, tableV131Prov, tableV132Prov)
		} else {
			//if v1.3.1 table exist and v1.3.2 table does not exist, rename existed table name as v1.3.2
			err = hs.renameHistoryTable(schema, tableV131, tableV132)
		}
	}
	return
}

func (hs *KafkaHistoryStore) renameHistoryTable(schema, oldTable, newTable string) (err error) {
	hs.Info("Found old history table: " + oldTable)
	hs.Info("Rename to: " + newTable)
	// Normal history table doesn't exist, simply rename history table.
	err = hs.conn.RenameTable(schema, oldTable, newTable)
	return
}

func (hs *KafkaHistoryStore) mergeHistoryRecord(schema string, oldHistory, newHistory kafkaconfig.HistoryTableProvider) (err error) {
	oldVersion := db.GetQuotedSchemaTable(schema, oldHistory.GetHistoryTable())
	newVersion := db.GetQuotedSchemaTable(schema, newHistory.GetHistoryTable())

	hs.Infof("Found history records in %s, will merge into %s", oldVersion, newVersion)

	sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", newVersion, oldVersion)
	_, err = hs.conn.Exec(sql)
	if err != nil {
		return
	}

	err = hs.conn.RenameTable(schema, oldHistory.GetHistoryTable(),
		oldHistory.GetDeprecatedHistoryTable())

	return
}

// Return history table name with schema
func (hs *KafkaHistoryStore) createHistoryTable() (err error) {
	htp := hs.config.NewDefaultHistoryTableProvider()
	historySchema := hs.config.Metadata.Schema
	tables := htp.GetHistoryTables()
	// create all history tables and init target to history table map
	for targetTable, historyTable := range tables {
		historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)
		var isExist bool
		isExist, err = hs.conn.CheckTableExist(historySchema, historyTable)
		if err != nil {
			err = util.ErrWrap(err, "Failed to check table exist")
			return
		}
		if !isExist {
			//create table
			_, err = hs.conn.CreateTable(historyQuotedTable, historyTableV1[0:])
			if err != nil {
				err = util.ErrWrap(err, "Failed to create history table")
				return
			}
		}
		hs.targetHistoryTables[targetTable] = historyQuotedTable
	}

	return
}

// LockHistory lock history table by pg_advisory_lock
// The lock id is the first 16 bytes of config key
func (hs *KafkaHistoryStore) LockHistory() (err error) {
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

// UnlockHistory unlock history table
func (hs *KafkaHistoryStore) UnlockHistory() (err error) {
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

// LoadHistory gets partiton and offset from history table
func (hs *KafkaHistoryStore) LoadHistory(ctx context.Context) (targetOffsets []tableOffsets, err error) {
	targetOffsets, err = KafkaLoadHistory(ctx, hs.conn, hs.targetHistoryTables)
	hs.targetOffsets = targetOffsets
	return
}

// KafkaGetTargetHistoryTables returns target table to history table map
func KafkaGetTargetHistoryTables(config *kafkaconfig.ForeignSourceJobConfig) (targetHistoryTables map[string]string) {
	htp := config.NewDefaultHistoryTableProvider()
	historySchema := config.Metadata.Schema
	tables := htp.GetHistoryTables()
	targetHistoryTables = make(map[string]string)
	// create all history tables and init target to history table map
	for targetTable, historyTable := range tables {
		historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)
		targetHistoryTables[targetTable] = historyQuotedTable
	}
	return
}

// SetPartitionOffsets sorts target offsets and transform it as partOffsets
func (hs *KafkaHistoryStore) SetPartitionOffsets(targetOffsets []tableOffsets) (err error) {
	hs.targetOffsets = sortTargetOffsets(targetOffsets)
	hs.Debugf("sorted table offsets %v", hs.targetOffsets)
	//get the sorted offsets of each partition
	hs.partOffsets, err = transformPartitionOffsets(hs.targetOffsets)
	return
}

// KafkaLoadHistory returns kafka partition offset in db
func KafkaLoadHistory(ctx context.Context, dbconn db.GPDBConnection, targetHistoryTables map[string]string) (targetOffsets []tableOffsets, err error) {
	logger := services.ContextEffectiveLogger(ctx)
	targetOffsets = make([]tableOffsets, 0)
	for target, history := range targetHistoryTables {
		offsets := []kafka.TopicPartition{}
		sql := fmt.Sprintf(`SELECT partitionId AS Partition, endOffset AS Offset
	FROM (
		SELECT *, RANK() OVER(PARTITION BY partitionId ORDER BY endTime DESC) AS rank FROM  %s
	) AS temp
	WHERE temp.rank = 1
	`, history)
		logger.Debugf("select record history from table %s", history)
		err := dbconn.Select(&offsets, sql)
		if err != nil {
			return nil, util.ErrWrap(err, "select from gpdb error")
		}
		offs := offsetSlice2Map(offsets)
		tOffsets := tableOffsets{
			offsets: offs,
			table:   target,
		}
		targetOffsets = append(targetOffsets, tOffsets)
	}
	return
}

// GetPartitionOffsets returns offsets of all partitions
func (hs *KafkaHistoryStore) GetPartitionOffsets() map[int32][]int64 {
	return hs.partOffsets
}

func sortTargetOffsets(targetOffsets []tableOffsets) []tableOffsets {
	parts := make([]int32, 0)
	// find the full partition list
	for _, toffs := range targetOffsets {
		if len(toffs.offsets) > len(parts) {
			newParts := make([]int32, 0)
			for part := range toffs.offsets {
				newParts = append(newParts, part)
			}
			parts = newParts
		}
	}
	// fill empty offsets for each partition
	for _, toffs := range targetOffsets {
		for _, part := range parts {
			if _, ok := toffs.offsets[part]; !ok {
				// set offset as -1 if there is no record in db
				toffs.offsets[part] = -1
			}
		}
	}

	for _, toffs := range targetOffsets {
		offsets := toffs.offsets
		for part := range offsets {
			sort.Slice(targetOffsets, func(i, j int) bool { return targetOffsets[i].offsets[part] < targetOffsets[j].offsets[part] })
		}
	}
	// sorted target offsets
	return targetOffsets
}

// transformPartitionOffsets returns sorted offset list of each partition
func transformPartitionOffsets(targetOffsets []tableOffsets) (map[int32][]int64, error) {
	result := make(map[int32][]int64)
	for _, toffs := range targetOffsets {
		offsets := toffs.offsets
		for part, offset := range offsets {
			if offs, ok := result[part]; !ok {
				offs = []int64{offset}
				result[part] = offs
			} else {
				l := len(offs)
				if offset < offs[l-1] {
					return nil, errOffsetsDisordered
				}
				// only append the bigger offsets, no duplication
				if offset > offs[l-1] {
					result[part] = append(offs, offset)
				}
			}
		}
	}

	return result, nil
}

// GetTargetByOffsets returns the target tables whose partiton offset is less than data offset
func (hs *KafkaHistoryStore) GetTargetByOffsets(info KafkaDataInfo) []string {
	tables := make([]string, 0)
	for _, toffs := range hs.targetOffsets {
		for p, o := range toffs.offsets {
			// info.Offset and toffs.offsets are the next offsets
			if p == info.PartitionID && info.Offset > o {
				tables = append(tables, toffs.table)
				break
			}
		}
	}
	return tables
}

// GetHistoryByTarget returns the history offsets by target table
func (hs *KafkaHistoryStore) GetHistoryByTarget(target string) (map[int32]int64, error) {
	for _, toffs := range hs.targetOffsets {
		if toffs.table == target {
			return toffs.offsets, nil
		}
	}
	return nil, errors.New("can't find offsets by target table")
}

func (hs *KafkaHistoryStore) ProcessMetadata(info KafkaDataInfo) {
	hs.nextInsertOffset[info.PartitionID] = info.Offset
	var msgSize int64
	for _, row := range info.MessageSize {
		msgSize += int64(row)
	}
	if value, found := hs.partitionMsgSize[info.PartitionID]; !found {
		hs.partitionMsgSize[info.PartitionID] = msgSize
	} else {
		hs.partitionMsgSize[info.PartitionID] = value + msgSize
	}

	msgCount := int64(len(info.MessageSize))
	if value, found := hs.partitionMsgCount[info.PartitionID]; !found {
		hs.partitionMsgCount[info.PartitionID] = msgCount
	} else {
		hs.partitionMsgCount[info.PartitionID] = value + msgCount
	}
}

func (hs *KafkaHistoryStore) SaveHistory(start, end string) (err error) {
	values := []string{}
	for partition, endOffset := range hs.nextInsertOffset {
		beginOffset := hs.firstInsertOffset[partition]
		if beginOffset <= endOffset {
			values = append(values, fmt.Sprintf("('%s', '%s', %d, %d, %d, '%s', '%s')", start, end, beginOffset, endOffset, partition,
				hs.config.Source.Topic, HistoryTableVersion))
		}
	}

	if len(values) > 0 {
		for _, table := range hs.targetHistoryTables {
			sql := fmt.Sprintf("INSERT INTO %s VALUES %s", table, strings.Join(values, ","))
			hs.Debugf("insert record history: %s", sql)
			_, err = hs.conn.Exec(sql)
			if err != nil {
				err = util.ErrWrap(err, "Failed to insert history table")
				return
			}
		}
	}
	return
}

func (hs *KafkaHistoryStore) Reset() {
	for partition, endOffset := range hs.nextInsertOffset {
		hs.firstInsertOffset[partition] = endOffset
	}
	for partition := range hs.partitionMsgSize {
		hs.partitionMsgSize[partition] = 0
		hs.partitionMsgCount[partition] = 0
	}
}

func (hs *KafkaHistoryStore) GetRecord(startTime, endTime time.Time) []common.ProgressRecord {
	records := make([]common.ProgressRecord, 0)
	var offset common.BatchOffset
	for partition, endOffset := range hs.nextInsertOffset {
		offset.Beginning = hs.firstInsertOffset[partition]
		offset.Ending = hs.nextInsertOffset[partition]
		if offset.Beginning <= endOffset {
			records = append(records, common.ProgressRecord{
				JobHistoryRecordV1: common.JobHistoryRecordV1{
					StartTime:   startTime,
					EndTime:     endTime,
					BeginOffset: offset.Beginning,
					EndOffset:   offset.Ending,
					PartitionID: partition},
				MsgSize:  hs.partitionMsgSize[partition],
				MsgCount: hs.partitionMsgCount[partition]})
		}
	}
	return records
}

func (hs *KafkaHistoryStore) GetTotalMsgs() int64 {
	var total int64
	for _, count := range hs.partitionMsgCount {
		total += count
	}
	return total
}

func (hs *KafkaHistoryStore) Report(plogger gpss.Logger) {
	topic := hs.config.Source.Topic
	broker := hs.config.Source.Brokers
	plogger.Infof("Broker: %v", broker)
	plogger.Infof("Topic: %v", topic)
	for partition, offset := range hs.nextInsertOffset {
		plogger.Infof("Partition %v at offset %v", partition, offset-1)
	}
}
