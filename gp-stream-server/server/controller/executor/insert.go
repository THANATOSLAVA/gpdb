package executor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
)

type InsertExecutor interface {
	ExecInsert() (sql.Result, error)
	Executor
}

func NewInsertExecutor(extparams *ExternalTableParameter,
	targetColumns []string, extColumns []string, filter string) InsertExecutor {
	return &InsertExecutorImpl{
		params:        extparams,
		targetColumns: targetColumns,
		extColumns:    extColumns,
		filter:        filter,
	}
}

type InsertExecutorImpl struct {
	params        *ExternalTableParameter
	targetColumns []string
	extColumns    []string
	filter        string
}

func (ex *InsertExecutorImpl) ExecInsert() (sql.Result, error) {
	query := ex.generateInsertSQL()
	gplog.Debug("Insert query: %v", query)
	return ex.params.conn.Exec(query)
}

func (ex *InsertExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateInsertSQL()
	gplog.Debug("Test INSERT query: %v", query)
	_, err := ex.params.conn.Exec(query)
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
		ex.params.destTable, targetColumnList, extColumnList, ex.params.srcTable, filter)
}
