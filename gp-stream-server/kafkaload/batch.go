package kafkaload

import (
	"fmt"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/greenplum-db/gpss/utils/db"
	"github.com/pkg/errors"
)

type Batch struct {
	targetTable   string
	externalTable string
	dbconn        db.GPDBConnection
	gpfdistChan   chan [][]byte
	errorChan     chan error
	rowsInserted  int64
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
	sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", loadBatch.targetTable, loadBatch.externalTable)
	result, err := loadBatch.dbconn.ExecuteSQL(sql)
	gplog.FatalOnError(err, "Failed to execute SQL")
	loadBatch.rowsInserted, _ = result.RowsAffected()
}

func (loadBatch *Batch) GetChannel() chan [][]byte {
	return loadBatch.gpfdistChan
}

func (loadBatch *Batch) Write(data [][]byte) {
	loadBatch.gpfdistChan <- data
}

func (loadBatch *Batch) Commit() (int64, error) {
	close(loadBatch.gpfdistChan)
	err := <-loadBatch.errorChan
	return loadBatch.rowsInserted, err
}

func (loadBatch *Batch) Start() {
	go loadBatch.loadIntoDatabase()
}

func NewBatch(targetTable string, externalTable string, conn db.GPDBConnection) *Batch {
	return &Batch{
		targetTable:   targetTable,
		externalTable: externalTable,
		dbconn:        conn,
		gpfdistChan:   make(chan [][]byte),
		errorChan:     make(chan error),
	}
}
