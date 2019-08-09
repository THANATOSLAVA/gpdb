package executor

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/greenplum-db/gp-common-go-libs/gplog"
	"github.com/pivotal/gp-stream-server/utils/db"
	"github.com/pkg/errors"
)

type UpdateExecutor interface {
	ExecUpdate() (sql.Result, error)
	Executor
}

func NewUpdateExecutor(table, extTable, extCTE string, match []string, update []string, condition string, conn db.GPDBConnection) UpdateExecutor {
	return &UpdateExecutorImpl{
		table:     table,
		extTable:  extTable,
		extCTE:    extCTE,
		match:     match,
		update:    update,
		condition: condition,
		conn:      conn,
	}
}

type UpdateExecutorImpl struct {
	table, extTable, extCTE string
	match                   []string
	update                  []string
	condition               string
	conn                    db.GPDBConnection
}

func (ex *UpdateExecutorImpl) ExecUpdate() (sql.Result, error) {
	query := ex.generateUpdateSQL()
	gplog.Info("Update query: %v", query)
	return ex.conn.Exec(query)
}

func (ex *UpdateExecutorImpl) Exec() (sql.Result, error) {
	return ex.ExecUpdate()
}

func (ex *UpdateExecutorImpl) Check() error {
	query := "EXPLAIN " + ex.generateUpdateSQL()
	gplog.Info("Test UPDATE query: %v", query)
	_, err := ex.conn.Exec(query)
	if err != nil {
		return err
	}
	empty, err := ex.conn.IsEmptyTable(ex.table)
	if empty {
		return errors.Errorf("Update operation is invalid for empty table: %s", ex.table)
	}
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

	extTable := ex.extTable
	if ex.extCTE != "" {
		extTable = "ext_cte"
	}
	query := fmt.Sprintf("%s UPDATE %s AS into_table SET %s FROM %s AS ext WHERE %s",
		ex.extCTE, ex.table, updateClause, extTable, matchClause)
	cond := strings.TrimSpace(ex.condition)
	if len(cond) > 0 {
		query += fmt.Sprintf(" AND (%s)", cond)
	}

	return query
}
