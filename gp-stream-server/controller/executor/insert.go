package executor

import (
	"database/sql"
	"fmt"
	"log"
	"strings"

	"github.com/greenplum-db/gpss/controller/db"
)

type InsertExecutor interface {
	ExecInsert() (sql.Result, error)
}

func NewInsertExecutor(table, extTable string, columns []string, conn db.GPDBConnection) InsertExecutor {
	return &InsertExecutorImpl{
		table:    table,
		extTable: extTable,
		columns:  columns,
		conn:     conn,
	}
}

type InsertExecutorImpl struct {
	table    string
	extTable string
	columns  []string
	conn     db.GPDBConnection
}

func (ex *InsertExecutorImpl) ExecInsert() (sql.Result, error) {
	query := ex.generateInsertSQL()
	log.Println("Insert query:", query)
	return ex.conn.Connection().Exec(query)
}

func (ex *InsertExecutorImpl) generateInsertSQL() string {
	columnList := strings.Join(ex.columns, ",")
	return fmt.Sprintf("INSERT INTO %s(%s) SELECT %s FROM %s;",
		ex.table, columnList, columnList, ex.extTable)
}
