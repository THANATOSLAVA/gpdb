package kafkaload

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type BatchOffset struct {
	beginning int64
	ending    int64
}

type Batch struct {
	engine       *ExternalTableEngine
	rowsInserted int64
	startTime    string
	endTime      string
}

func (loadBatch *Batch) Run() {
	//record start time
	now, err := loadBatch.engine.conn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch start time from DB")
	loadBatch.startTime = now

	loadBatch.rowsInserted = loadBatch.engine.Execute()
	now, err = loadBatch.engine.conn.GetDBTime()
	gplog.FatalOnError(err, "Failed to get batch end time from DB")
	loadBatch.endTime = now
}

func (loadBatch *Batch) RecordHistory(historyTable, historyTableVersion, topic string, offset BatchOffset, partition int32) {
	sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')", historyTable, loadBatch.startTime, loadBatch.endTime, offset.beginning, offset.ending, partition, topic, historyTableVersion)
	gplog.Debug("insert record history: %s", sql)

	_, err := loadBatch.engine.conn.Exec(sql)
	gplog.FatalOnError(err, "Failed to insert history table")
}

func NewBatch(engine *ExternalTableEngine) *Batch {
	return &Batch{
		engine: engine,
	}
}
