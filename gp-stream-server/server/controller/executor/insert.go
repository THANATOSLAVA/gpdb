package executor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"

	"github.com/pivotal/gp-stream-server/utils/db"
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
	gplog.Info("Insert query: %v", query)
	return ex.conn.Connection().Exec(query)
}

func (ex *InsertExecutorImpl) generateInsertSQL() string {
	columnList := strings.Join(ex.columns, ",")
	return fmt.Sprintf("INSERT INTO %s(%s) SELECT %s FROM %s;",
		ex.table, columnList, columnList, ex.extTable)
}
