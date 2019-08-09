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
	Executor
}

func NewInsertExecutor(table, extTable string,
	targetColumns []string, extColumns []string, filter string,
	conn db.GPDBConnection) InsertExecutor {
	return &InsertExecutorImpl{
		table:         table,
		extTable:      extTable,
		targetColumns: targetColumns,
		extColumns:    extColumns,
		filter:        filter,
		conn:          conn,
	}
}

type InsertExecutorImpl struct {
	table         string
	extTable      string
	targetColumns []string
	extColumns    []string
	filter        string
	conn          db.GPDBConnection
}

func (ex *InsertExecutorImpl) ExecInsert() (sql.Result, error) {
	query := ex.generateInsertSQL()
	gplog.Info("Insert query: %v", query)
	return ex.conn.Exec(query)
}

func (ex *InsertExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateInsertSQL()
	gplog.Info("Test INSERT query: %v", query)
	_, err := ex.conn.Exec(query)
	return err
}

func (ex *InsertExecutorImpl) Exec() (sql.Result, error) {
	return ex.ExecInsert()
}

func (ex *InsertExecutorImpl) generateInsertSQL() string {
	targetColumnList := ""
	if ex.targetColumns != nil && len(ex.targetColumns) > 0 {
		targetColumnList = "(" + strings.Join(ex.targetColumns, ", ") + ")"
	}
	extColumnList := "*"
	if ex.extColumns != nil && len(ex.extColumns) > 0 {
		extColumnList = strings.Join(ex.extColumns, ", ")
	}
	filter := ""
	if ex.filter != "" {
		filter = " where " + ex.filter
	}
	return fmt.Sprintf("INSERT INTO %s%s SELECT %s FROM %s %s;",
		ex.table, targetColumnList, extColumnList, ex.extTable, filter)
}
