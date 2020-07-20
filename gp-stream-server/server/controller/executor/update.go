package executor

import (
	"database/sql"
	"fmt"
	"strings"

	gpss "github.com/pivotal/gp-stream-server"
)

// UpdateExecutor is an executor with ExecUpdate
type UpdateExecutor interface {
	ExecUpdate() (sql.Result, error)
	Executor
}

// NewUpdateExecutor creates an UpdateExecutor instance
// updateMode: whether do update only or not.
// extparam: external table, target table, db conneciton.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// condition: filter rows in update stage.
func NewUpdateExecutor(extparams *ExternalTableParameter,
	match []string, update []string,
	condition string) UpdateExecutor {
	return &UpdateExecutorImpl{
		params:    extparams,
		match:     match,
		update:    update,
		condition: condition,
	}
}

// UpdateExecutorImpl implements UpdateExecutor
type UpdateExecutorImpl struct {
	params    *ExternalTableParameter
	match     []string
	update    []string
	condition string
}

// ExecUpdate starts update query
func (ex *UpdateExecutorImpl) ExecUpdate() (sql.Result, error) {
	query := ex.generateUpdateSQL()
	gpss.Glogger.Debugf("Update query: %v", query)
	return ex.params.conn.Exec(query)
}

// Exec starts update execution.
func (ex *UpdateExecutorImpl) Exec() (sql.Result, error) {
	return ex.ExecUpdate()
}

// Check simulates execution SQL and check for syntax error.
func (ex *UpdateExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateUpdateSQL()
	gpss.Glogger.Debugf("Test UPDATE query: %v", query)
	_, err := ex.params.conn.Exec(query)
	return err
}

// Generate SQL for update. Join target table and source table using match columns,
// then set update columns, with condition optionally.
func (ex *UpdateExecutorImpl) generateUpdateSQL() string {
	updateSub := make([]string, len(ex.update))
	for i, s := range ex.update {
		updateSub[i] = fmt.Sprintf("%s = ext.%s", s, s)
	}
	updateClause := strings.Join(updateSub, ",")

	matchSub := make([]string, len(ex.match))
	for i, s := range ex.match {
		matchSub[i] = fmt.Sprintf("into_table.%s = ext.%s", s, s)
	}
	matchClause := strings.Join(matchSub, " AND ")

	query := fmt.Sprintf("UPDATE %s AS into_table SET %s FROM %s AS ext WHERE %s",
		ex.params.destTable, updateClause, ex.params.srcTable, matchClause)
	cond := strings.TrimSpace(ex.condition)
	if len(cond) > 0 {
		query += fmt.Sprintf(" AND (%s)", cond)
	}

	return query
}
