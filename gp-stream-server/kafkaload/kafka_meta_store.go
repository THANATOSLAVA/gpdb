package kafkaload

import (
	"fmt"

	kafka "github.com/confluentinc/confluent-kafka-go/kafka"
	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pivotal/gp-stream-server/utils/flow"
	"github.com/pivotal/gp-stream-server/utils/util"
	"github.com/pivotal/gp-stream-server/version"
)

var historyTableV1 = [...]db.ColumnDesc{
	{ColName: "startTime", ColType: "timestamptz", Distributed: false},
	{ColName: "endTime", ColType: "timestamptz", Distributed: false},
	{ColName: "beginOffset", ColType: "bigint", Distributed: false},
	{ColName: "endOffset", ColType: "bigint", Distributed: false}, //it records the next insert's beginning offset
	{ColName: "partitionID", ColType: "int", Distributed: true},
	{ColName: "topic", ColType: "text", Distributed: false},
	{ColName: "version", ColType: "text", Distributed: false},
}

var HistoryTableVersion string

func init() {
	HistoryTableVersion = version.GetBuildTag()
}

type KafkaMetaStore struct {
	config *kafkaconfig.Config
	conn   db.GPDBConnection
	table  string

	// for history table
	nextInsertOffset  map[int32]int64
	firstInsertOffset map[int32]int64

	// for cli process display
	partitionMsgSize  map[int32]int64
	partitionMsgCount map[int32]int64
}

// NewKafkaMetaStore returns a KafkaMetaStore instance
func NewKafkaMetaStore(config *kafkaconfig.Config, conn db.GPDBConnection) (*KafkaMetaStore, error) {
	store := &KafkaMetaStore{
		config: config,
		conn:   conn,
	}
	// TODO: if there is init functions inside New function, then the mocks in test should also enable these functions
	err := store.migrateExistMeta()
	if err != nil {
		return nil, err
	}
	err = store.createHistoryTable()
	if err != nil {
		return nil, err
	}
	return store, nil
}

func (hs *KafkaMetaStore) Init(metadata interface{}) {
	offsets := metadata.([]kafka.TopicPartition)
	hs.firstInsertOffset = make(map[int32]int64)
	hs.nextInsertOffset = make(map[int32]int64)
	hs.partitionMsgSize = make(map[int32]int64)
	hs.partitionMsgCount = make(map[int32]int64)
	for _, topicPartition := range offsets {
		hs.firstInsertOffset[topicPartition.Partition] = int64(topicPartition.Offset)
		hs.nextInsertOffset[topicPartition.Partition] = int64(topicPartition.Offset)
		hs.partitionMsgSize[topicPartition.Partition] = 0
		hs.partitionMsgCount[topicPartition.Partition] = 0
	}
}

func (hs *KafkaMetaStore) migrateExistMeta() (err error) {
	// Wrap operation with transaction
	err = hs.conn.Begin()
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			err = util.ErrWrap(err, "meta table migration failed")
			if e := hs.conn.Rollback(); e != nil {
				gpss.Glogger.Debugf("failed to rollback with error %v+", e)
			}
		} else {
			err = hs.conn.Commit()
		}
	}()

	// if below condition is satisfied, v1.3.0's table name is equal to v1.3.2's.
	// so if v1.3.1 table was not found, no need to rename table v1.3.0->v1.3.1->v1.3.2
	// it alse avoids renaming table v1.3.2->v1.3.1->v1.3.2. That is unexpected.
	if hs.config.Output.Schema == hs.config.Metadata.Schema {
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

func (hs *KafkaMetaStore) checkV131TableExist() (exist bool, err error) {
	tableV131Prov := hs.config.NewV131HistoryTableProvider()
	tableV131 := tableV131Prov.GetHistoryTable()
	schema := hs.config.Metadata.Schema
	return hs.conn.CheckTableExist(schema, tableV131)
}

// gpss 1.3.0 changes history table name, this causes reload
// from beginning if upgrade from 1.2.6 to 1.3.0.
// We decided to rollback to 1.2.6 history table name, and
// automatically migrate data in 1.3.0 history table.
func (hs *KafkaMetaStore) migrateExistMetaAtV131() (err error) {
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

func (hs *KafkaMetaStore) migrateExistMetaAtV132() (err error) {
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

func (hs *KafkaMetaStore) renameHistoryTable(schema, oldTable, newTable string) (err error) {
	gpss.Glogger.Info("Found old history table: " + oldTable)
	gpss.Glogger.Info("Rename to: " + newTable)
	// Normal history table doesn't exist, simply rename history table.
	err = hs.conn.RenameTable(schema, oldTable, newTable)
	return
}

func (hs *KafkaMetaStore) mergeHistoryRecord(schema string, oldHistory, newHistory kafkaconfig.HistoryTableProvider) (err error) {
	oldVersion := db.GetQuotedSchemaTable(schema, oldHistory.GetHistoryTable())
	newVersion := db.GetQuotedSchemaTable(schema, newHistory.GetHistoryTable())

	gpss.Glogger.Infof("Found history records in %s, will merge into %s", oldVersion, newVersion)

	sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", newVersion, oldVersion)
	_, err = hs.conn.Exec(sql)
	if err != nil {
		return
	}

	err = hs.conn.RenameTable(schema, oldHistory.GetHistoryTable(),
		oldHistory.GetDeprecatedHistoryTable())

	return
}

//Return history table name with schema
func (hs *KafkaMetaStore) createHistoryTable() (err error) {
	htp := hs.config.NewDefaultHistoryTableProvider()
	historySchema := hs.config.Metadata.Schema
	historyTable := htp.GetHistoryTable()
	historyQuotedTable := db.GetQuotedSchemaTable(historySchema, historyTable)
	isExist, err := hs.conn.CheckTableExist(historySchema, historyTable)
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
	hs.table = historyQuotedTable
	return
}

func (hs *KafkaMetaStore) LoadHistory() (interface{}, error) {
	topic := hs.config.Source.Topic
	offsets := []kafka.TopicPartition{}
	sql := fmt.Sprintf(`SELECT partitionId AS Partition, endOffset AS Offset
	FROM (
		SELECT *, RANK() OVER(PARTITION BY partitionId ORDER BY endTime DESC) AS rank FROM  %s
	) AS temp
	WHERE temp.rank = 1
	`, hs.table)
	gpss.Glogger.Debugf("select record history from table %s", hs.table)
	err := hs.conn.Select(&offsets, sql)
	if err != nil {
		return nil, util.ErrWrap(err, "Select from gpdb error")
	}

	for i := 0; i < len(offsets); i++ {
		offsets[i].Topic = &topic
	}
	return offsets, nil
}

func (hs *KafkaMetaStore) ProcessMetadata(metadata interface{}) {
	flowData := metadata.(*flow.KafkaFlowData)
	hs.nextInsertOffset[flowData.PartitionID] = flowData.Offset
	var msgSize int64
	for _, row := range flowData.Data {
		msgSize += int64(row.Len())
	}
	if value, found := hs.partitionMsgSize[flowData.PartitionID]; !found {
		hs.partitionMsgSize[flowData.PartitionID] = msgSize
	} else {
		hs.partitionMsgSize[flowData.PartitionID] = value + msgSize
	}

	msgCount := int64(len(flowData.Data))
	if value, found := hs.partitionMsgCount[flowData.PartitionID]; !found {
		hs.partitionMsgCount[flowData.PartitionID] = msgCount
	} else {
		hs.partitionMsgCount[flowData.PartitionID] = value + msgCount
	}
}

func (hs *KafkaMetaStore) SaveHistory(start, end string) (err error) {
	for partition, endOffset := range hs.nextInsertOffset {
		beginOffset := hs.firstInsertOffset[partition]
		if beginOffset <= endOffset {
			sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')",
				hs.table, start, end, beginOffset, endOffset, partition,
				hs.config.Source.Topic, HistoryTableVersion)
			gpss.Glogger.Debugf("insert record history: %s", sql)

			_, err = hs.conn.Exec(sql)
			if err != nil {
				err = util.ErrWrap(err, "Failed to insert history table")
				return
			}
		}
	}
	return
}

func (hs *KafkaMetaStore) Reset() {
	for partition, endOffset := range hs.nextInsertOffset {
		hs.firstInsertOffset[partition] = endOffset
	}
	for partition := range hs.partitionMsgSize {
		hs.partitionMsgSize[partition] = 0
		hs.partitionMsgCount[partition] = 0
	}
}
