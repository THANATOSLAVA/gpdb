package kafkaload

import (
	"fmt"
	"sync"

	"github.com/greenplum-db/gpss/utils/db"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type Batch struct {
	targetTable   string
	externalTable string
	dbconn        db.GPDBConnection
	gpfdistChan   chan [][]byte
	rowsInserted  int64

	group sync.WaitGroup
}

func (loadBatch *Batch) loadIntoDatabase() {
	sql := fmt.Sprintf("INSERT INTO %s SELECT * FROM %s", loadBatch.targetTable, loadBatch.externalTable)
	result, err := loadBatch.dbconn.ExecuteSQL(sql)
	gplog.FatalOnError(err, "Failed to execute SQL")
	loadBatch.rowsInserted, _ = result.RowsAffected()

	loadBatch.group.Done()
}

func (loadBatch *Batch) GetChannel() chan [][]byte {
	return loadBatch.gpfdistChan
}

func (loadBatch *Batch) Write(data [][]byte) {
	loadBatch.gpfdistChan <- data
}

func (loadBatch *Batch) Commit() int64 {
	close(loadBatch.gpfdistChan)
	loadBatch.group.Wait()
	return loadBatch.rowsInserted
}

func (loadBatch *Batch) Start() {
	loadBatch.group.Add(1)
	go loadBatch.loadIntoDatabase()
}

func NewBatch(targetTable string, externalTable string, conn db.GPDBConnection) *Batch {
	return &Batch{
		targetTable:   targetTable,
		externalTable: externalTable,
		dbconn:        conn,
		gpfdistChan:   make(chan [][]byte),
	}
}
