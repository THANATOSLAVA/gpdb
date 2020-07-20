package executor

import (
	"database/sql"
	"fmt"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
)

// InsertExecutor is an Executor with extra ExecInsert
type InsertExecutor interface {
	ExecInsert() (sql.Result, error)
	Executor
}

// NewInsertExecutor creates InsertExecutor instance.
// extparam: external table, target table, db conneciton.
// targetColumns: target column name, usually all columns of target table.
// extColumns: external table column names, with mapping applied.
// filter: filter rows in insert temp stage.
func NewInsertExecutor(extparams *ExternalTableParameter,
	targetColumns []string, extColumns []string, filter string) InsertExecutor {
	return &InsertExecutorImpl{
		params:        extparams,
		targetColumns: targetColumns,
		extColumns:    extColumns,
		filter:        filter,
	}
}

// InsertExecutorImpl implements InsertExecutor
type InsertExecutorImpl struct {
	params        *ExternalTableParameter
	targetColumns []string
	extColumns    []string
	filter        string
}

// ExecInsert starts insert query
func (ex *InsertExecutorImpl) ExecInsert() (sql.Result, error) {
	query := ex.generateInsertSQL()
	gpss.Glogger.Debugf("Insert query: %v", query)
	return ex.params.conn.Exec(query)
}

// Check simulates execution SQL and check for syntax error.
func (ex *InsertExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateInsertSQL()
	gpss.Glogger.Debugf("Test INSERT query: %v", query)
	_, err := ex.params.conn.Exec(query)
	return err
}

// Exec starts insert execution.
func (ex *InsertExecutorImpl) Exec() (sql.Result, error) {
	return ex.ExecInsert()
}

// Generate SQL for insert. Mapping is done here, so extColumns may
// contain expression like (value->>'x')::int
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
