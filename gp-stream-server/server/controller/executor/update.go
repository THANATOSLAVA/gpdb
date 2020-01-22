package executor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/db"
)

type UpdateExecutor interface {
	ExecUpdate() (sql.Result, error)
	Executor
}

func NewUpdateExecutor(extparams *ExternalTableParameter, match []string, update []string, condition string) UpdateExecutor {
	return &UpdateExecutorImpl{
		params:    extparams,
		match:     match,
		update:    update,
		condition: condition,
	}
}

type UpdateExecutorImpl struct {
	params    *ExternalTableParameter
	match     []string
	update    []string
	condition string
}

func (ex *UpdateExecutorImpl) ExecUpdate() (sql.Result, error) {
	query := ex.generateUpdateSQL()
	gplog.Debug("Update query: %v", query)
	return ex.params.conn.Exec(query)
}

func (ex *UpdateExecutorImpl) Exec() (sql.Result, error) {
	return ex.ExecUpdate()
}

func (ex *UpdateExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateUpdateSQL()
	gplog.Debug("Test UPDATE query: %v", query)
	_, err := ex.params.conn.Exec(query)
	return err
}

// table, extTable have been quoted
func (ex *UpdateExecutorImpl) generateUpdateSQL() string {
	updateSub := make([]string, len(ex.update))
	for i, s := range ex.update {
		updateSub[i] = fmt.Sprintf("%s = ext.%s", db.QuoteIdentifier(s), db.QuoteIdentifier(s))
	}
	updateClause := strings.Join(updateSub, ",")

	matchSub := make([]string, len(ex.match))
	for i, s := range ex.match {
		matchSub[i] = fmt.Sprintf("into_table.%s = ext.%s", db.QuoteIdentifier(s), db.QuoteIdentifier(s))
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
