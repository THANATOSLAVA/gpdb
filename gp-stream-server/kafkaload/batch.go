package kafkaload

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pkg/errors"
)

type BatchOffset struct {
	beginning int64
	ending    int64
}

type Batch struct {
	targetTable      string
	externalTable    string
	targetColumnList string
	extColumnList    string
	dbconn           db.GPDBConnection
	errorChan        chan error
	rowsInserted     int64
	startTime        string
	endTime          string
	filter           string
}

// BatchOptions
type BatchOptions struct {
	targetTable      string
	externalTable    string
	targetColumnList string
	extColumnList    string
	dbconn           db.GPDBConnection
	filter           string
}

func (loadBatch *Batch) loadIntoDatabase() {
	defer func() {
		if err := recover(); err == nil {
			loadBatch.errorChan <- nil
		} else {
			errMsg, ok := err.(string)
			if ok {
				loadBatch.errorChan <- errors.Errorf("%v", ParseErrorMessage(errMsg))
			} else {
				loadBatch.errorChan <- errors.Errorf("Panic in batch routine %v", err)
			}
		}
	}()

	sql := fmt.Sprintf("INSERT INTO %s %s SELECT %s FROM %s %s", loadBatch.targetTable, loadBatch.targetColumnList, loadBatch.extColumnList, loadBatch.externalTable, loadBatch.filter)
	result, err := loadBatch.dbconn.Exec(sql)
	//Question: Should the job be aborted when a batch failed?
	gplog.FatalOnError(err, "Failed to execute SQL")
	loadBatch.rowsInserted, _ = result.RowsAffected()

	err = loadBatch.dbconn.Get(&loadBatch.endTime, "SELECT now()::text")
	gplog.FatalOnError(err, "Failed to get batch end time from DB")
}

func (loadBatch *Batch) Start() {
	//record start time
	err := loadBatch.dbconn.Get(&loadBatch.startTime, "SELECT now()::text")
	gplog.FatalOnError(err, "Failed to get batch start time from DB")

	loadBatch.dbconn.MustBegin()
	go loadBatch.loadIntoDatabase()
}

func (loadBatch *Batch) RecordHistory(historyTable, historyTableVersion, topic string, offset BatchOffset, partition int32) {
	sql := fmt.Sprintf("INSERT INTO %s VALUES ('%s', '%s', %d, %d, %d, '%s', '%s')", historyTable, loadBatch.startTime, loadBatch.endTime, offset.beginning, offset.ending, partition, topic, historyTableVersion)
	gplog.Debug("insert record history: %s", sql)

	_, err := loadBatch.dbconn.Exec(sql)
	gplog.FatalOnError(err, "Failed to insert history table")
}

func (loadBatch *Batch) Commit() {
	loadBatch.dbconn.MustCommit()
}

func (loadBatch *Batch) Rollback() {
	loadBatch.dbconn.MustRollback()
}

func NewBatch(options *BatchOptions) *Batch {
	return &Batch{
		targetTable:      options.targetTable,
		externalTable:    options.externalTable,
		targetColumnList: options.targetColumnList,
		extColumnList:    options.extColumnList,
		dbconn:           options.dbconn,
		filter:           options.filter,
		errorChan:        make(chan error),
	}
}
