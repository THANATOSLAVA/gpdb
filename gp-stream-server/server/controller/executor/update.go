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
}

func NewUpdateExecutor(table, extTable string, match []string, update []string, condition string, conn db.GPDBConnection) UpdateExecutor {
	return &UpdateExecutorImpl{
		table:     table,
		extTable:  extTable,
		match:     match,
		update:    update,
		condition: condition,
		conn:      conn,
	}
}

type UpdateExecutorImpl struct {
	table, extTable string
	match           []string
	update          []string
	condition       string
	conn            db.GPDBConnection
}

func (ex *UpdateExecutorImpl) ExecUpdate() (sql.Result, error) {
	query := generateUpdateSQL(ex.table, ex.extTable, ex.match, ex.update, ex.condition)
	gplog.Info("Update query: %v", query)
	return ex.conn.Connection().Exec(query)
}

// table, extTable have been quoted
func generateUpdateSQL(table, extTable string, match []string, update []string, condition string) string {
	updateSub := make([]string, len(update))
	for i, s := range update {
		updateSub[i] = fmt.Sprintf("%s = ext.%s", db.QuoteIdentifier(s), db.QuoteIdentifier(s))
	}
	updateClause := strings.Join(updateSub, ",")

	matchSub := make([]string, len(match))
	for i, s := range match {
		matchSub[i] = fmt.Sprintf("into_table.%s = ext.%s", db.QuoteIdentifier(s), db.QuoteIdentifier(s))
	}
	matchClause := strings.Join(matchSub, " AND ")

	query := fmt.Sprintf("UPDATE %s AS into_table SET %s FROM %s ext WHERE %s", table, updateClause, extTable, matchClause)
	cond := strings.TrimSpace(condition)
	if len(cond) > 0 {
		query += fmt.Sprintf(" AND (%s)", cond)
	}

	return query
}
