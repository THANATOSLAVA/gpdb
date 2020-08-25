package executor

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"

	gpss "github.com/pivotal/gp-stream-server"
	"github.com/pivotal/gp-stream-server/utils/db"
)

// NewUpdateExecutor creates an UpdateExecutor instance
// updateMode: whether do update only or not.
// extparam: external table, target table, db connection.
// match: match column names, usually primary key of target table.
// update: update column names, columns to update if matched.
// condition: filter rows in update stage.
func NewUpdateExecutor(conn db.GPDBConnection, destTable, srcTable *TableExpression,
	match []string, update []string, order []string,
	mapping Mapping, condition string, filter string) (*UpdateExecutor, error) {
	empty, _ := conn.IsEmptyTable(destTable.String())
	if empty {
		return nil, fmt.Errorf("Update operation is invalid for empty table: %s", destTable)
	}

	r := make([]byte, 16)
	_, err := rand.Read(r)
	if err != nil {
		return nil, fmt.Errorf("fail to generate random numbers %v", err)
	}
	tempTable := NewTableExpression("", "gpsstmp_"+hex.EncodeToString(r))
	sql := fmt.Sprintf("CREATE TEMP TABLE %s (LIKE %s)", tempTable, destTable)
	_, err = conn.Exec(sql)
	if err != nil {
		return nil, fmt.Errorf("fail to create temp table %v", err)
	}
	insert, exprs := mapping.Pairs()
	intoTemp := createIntoTempQuery(srcTable, tempTable, insert, exprs, match, order, filter)
	normalUpdate := createUpdateQuery(destTable, tempTable, update, match, condition)
	truncate := NewTruncateQuery(tempTable)
	steps := []SQLQuery{intoTemp, normalUpdate, truncate}
	affected := make([]int64, len(steps))

	return &UpdateExecutor{
		conn:     conn,
		steps:    steps,
		affected: affected,
	}, nil
}

// UpdateExecutor implements UpdateExecutor
type UpdateExecutor struct {
	conn     db.GPDBConnection
	steps    []SQLQuery
	affected []int64
}

// Exec starts update execution.
func (ex *UpdateExecutor) Exec() (sql.Result, error) {
	for i, step := range ex.steps {
		sql := step.Construct()
		result, err := ex.conn.Exec(sql)
		if err != nil {
			return nil, err
		}
		ex.affected[i], _ = result.RowsAffected()
	}
	return execResult(ex.affected[1]), nil
}

// Check simulates execution SQL and check for syntax error.
func (ex *UpdateExecutor) Check() error {
	for _, step := range ex.steps {
		if step.IsDDL() {
			continue
		}
		q := "EXPLAIN " + step.Construct()
		gpss.Glogger.Debugln("SQL syntax check:", q)
		_, err := ex.conn.Exec(q)

		if err != nil {
			return err
		}
	}

	return nil
}
