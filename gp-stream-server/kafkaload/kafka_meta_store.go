package kafkaload

import (
	"fmt"
	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/common/jobconfig/kafkaconfig"
	kafka "github.com/pivotal/gp-stream-server/confluent-kafka-go/kafka"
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
	partitionMsgSize map[int32]int64
}

func NewKafkaMetaStore(config *kafkaconfig.Config, conn db.GPDBConnection) (*KafkaMetaStore, error) {
	store := &KafkaMetaStore{
		config: config,
		conn:   conn,
	}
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
	for _, topicPartition := range offsets {
		hs.firstInsertOffset[topicPartition.Partition] = int64(topicPartition.Offset)
		hs.nextInsertOffset[topicPartition.Partition] = int64(topicPartition.Offset)
		hs.partitionMsgSize[topicPartition.Partition] = 0
	}
}

// gpss 1.3.0 changes history table name, this causes reload
// from beginning if upgrade from 1.2.6 to 1.3.0.
// We decided to rollback to 1.2.6 history table name, and
// automatically migrate data in 1.3.0 history table.
func (hs *KafkaMetaStore) migrateExistMeta() (err error) {
	// Wrap operation with transaction
	err = hs.conn.Begin()
	if err != nil {
		return
	}
	defer func() {
		if err != nil {
			err = util.ErrWrap(err, "meta table migration failed")
			hs.conn.Rollback()
		} else {
			hs.conn.Commit()
		}
	}()
	tableV130Prov := hs.config.NewV130HistoryTableProvider()
	tableV126Prov := hs.config.NewDefaultHistoryTableProvider()
	tableV130 := tableV130Prov.GetHistoryTable()
	tableV126 := tableV126Prov.GetHistoryTable()
	schema := hs.config.Kafka.Metadata.Schema
	ok, err := hs.conn.CheckTableExist(schema, tableV130)
	if err != nil {
		return
	}
	if !ok {
		// No history table from v1.3.0, no actions.
		return
	}

	ok, err = hs.conn.CheckTableExist(schema, tableV126)
	if err != nil {
		return
	}

	if ok {
		// Both 1.3.0 and 1.2.6 exist, merge history table data.
		err = hs.mergeHistoryRecord(schema, tableV126Prov, tableV130Prov)
	} else {
		// Only 1.3.0 exist, just rename history table.
		err = hs.renameHistoryTable(schema, tableV126, tableV130)
	}

	return
}

func (hs *KafkaMetaStore) renameHistoryTable(schema, tableV126, tableV130 string) (err error) {
	gplog.Info("Found old history table: " + tableV130)
	gplog.Info("Rename to: " + tableV126)
	// Normal history table doesn't exist, simply rename history table.
	err = hs.conn.RenameTable(schema, tableV130, tableV126)
	return
}

func (hs *KafkaMetaStore) mergeHistoryRecord(schema string, tableV126, tableV130 kafkaconfig.HistoryTableProvider) (err error) {
	v126 := db.GetQuotedSchemaTable(schema, tableV126.GetHistoryTable())
	v130 := db.GetQuotedSchemaTable(schema, tableV130.GetHistoryTable())

	gplog.Info("Found history records in %s, will merge into %s", v130, v126)

	sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", v126, v130)
	_, err = hs.conn.Exec(sql)
	if err != nil {
		return
	}

	err = hs.conn.RenameTable(schema, tableV130.GetHistoryTable(),
		tableV130.GetDeprecatedHistoryTable())

	return
}

//Return history table name with schema
func (hs *KafkaMetaStore) createHistoryTable() (err error) {
	htp := hs.config.NewDefaultHistoryTableProvider()
	historySchema := hs.config.Kafka.Metadata.Schema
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
	topic := hs.config.Kafka.Source.Topic
	offsets := []kafka.TopicPartition{}
	sql := fmt.Sprintf(`SELECT partitionId AS Partition, endOffset AS Offset
	FROM (
		SELECT *, RANK() OVER(PARTITION BY partitionId ORDER BY endTime DESC) AS rank FROM  %s
	) AS temp
	WHERE temp.rank = 1
	`, hs.table)
	gplog.Debug("select record history from table %s", hs.table)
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
	hs.nextInsertOffset[flowData.PartitionID] = flowData.Offset + 1
	var msgSize int
	for _, row := range flowData.Data {
		msgSize += row.Len()
	}
	if value, found := hs.partitionMsgSize[flowData.PartitionID]; !found {
		hs.partitionMsgSize[flowData.PartitionID] = value
	} else {
		hs.partitionMsgSize[flowData.PartitionID] = value + int64(msgSize)
	}
}

func (hs *KafkaMetaStore) SaveHistory(start, end string) (err error) {
	for partition, endOffset := range hs.nextInsertOffset {
		beginOffset := hs.firstInsertOffset[partition]
		if beginOffset <= endOffset {
			sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')",
				hs.table, start, end, beginOffset, endOffset, partition,
				hs.config.Kafka.Source.Topic, HistoryTableVersion)
			gplog.Debug("insert record history: %s", sql)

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
	}
}
